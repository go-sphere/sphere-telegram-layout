package dash

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	servicedash "github.com/go-sphere/sphere-telegram-layout/internal/service/dash"
)

func bearerOf(tokens authTokenData) map[string]string {
	return map[string]string{"Authorization": "Bearer " + tokens.AccessToken}
}

// createTestAdmin adds an admin as the default one and logs in as them.
func createTestAdmin(t *testing.T, baseURL, username, password string, roles ...string) authTokenData {
	t.Helper()
	root := loginTokens(t, baseURL, testAdminUsername, testAdminPassword)
	status, body := doJSONRequest(t, http.MethodPost, baseURL+"/api/admin/create", map[string]any{
		"admin": map[string]any{"username": username, "password": password, "roles": roles},
	}, bearerOf(root))
	if status != http.StatusOK {
		t.Fatalf("create %s status = %d, body=%s", username, status, body)
	}
	return loginTokens(t, baseURL, username, password)
}

// TestRoleReachesOnlyItsServices uses the one role that does not grant
// everything.
func TestRoleReachesOnlyItsServices(t *testing.T) {
	baseURL, _, cleanup := setupTestWeb(t)
	defer cleanup()

	limited := createTestAdmin(t, baseURL, "limited", "Limited#123", servicedash.RoleEditor)
	if want := []string{servicedash.PermissionKeyValues}; !slices.Equal(limited.Permissions, want) {
		t.Fatalf("permissions = %v, want %v", limited.Permissions, want)
	}
	for target, want := range map[string]int{
		"/api/key-value-store/list": http.StatusOK,
		"/api/admin/list":           http.StatusForbidden,
	} {
		if status, body := doJSONRequest(t, http.MethodGet, baseURL+target, nil, bearerOf(limited)); status != want {
			t.Errorf("GET %s status = %d, want %d, body=%s", target, status, want, body)
		}
	}
	if status, body := doJSONRequest(t, http.MethodPost, baseURL+"/api/cache/reset", map[string]any{}, bearerOf(limited)); status != http.StatusForbidden {
		t.Errorf("POST /api/cache/reset status = %d, want %d, body=%s", status, http.StatusForbidden, body)
	}
}

// TestAccountNeedsNoPermission covers what an admin without any role can do.
func TestAccountNeedsNoPermission(t *testing.T) {
	baseURL, _, cleanup := setupTestWeb(t)
	defer cleanup()

	user := createTestAdmin(t, baseURL, "ann", "Ann#12345")
	otherDevice := loginTokens(t, baseURL, "ann", "Ann#12345")

	status, body := doJSONRequest(t, http.MethodPost, baseURL+"/api/account/update", map[string]string{
		"nickname": "Ann", "avatar": "dash/ann.png",
	}, bearerOf(user))
	if status != http.StatusOK {
		t.Fatalf("update account status = %d, body=%s", status, body)
	}
	status, body = doJSONRequest(t, http.MethodGet, baseURL+"/api/account/detail", nil, bearerOf(user))
	if status != http.StatusOK {
		t.Fatalf("get account status = %d, body=%s", status, body)
	}
	var account struct {
		Data struct {
			Admin struct {
				Username string `json:"username"`
				Nickname string `json:"nickname"`
				Avatar   string `json:"avatar"`
				Password string `json:"password"`
			} `json:"admin"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &account); err != nil {
		t.Fatalf("parse account: %v, body=%s", err, body)
	}
	got := account.Data.Admin
	if got.Username != "ann" || got.Nickname != "Ann" || got.Avatar == "" || got.Password != "" {
		t.Fatalf("account = %+v, want ann with nickname and avatar and without password", got)
	}
	if status, body := doJSONRequest(t, http.MethodGet, baseURL+"/api/admin-session/list", nil, bearerOf(user)); status != http.StatusOK {
		t.Fatalf("own sessions status = %d, body=%s", status, body)
	}

	change := func(oldPassword, newPassword string) (int, string) {
		return doJSONRequest(t, http.MethodPost, baseURL+"/api/account/password", map[string]string{
			"old_password": oldPassword, "new_password": newPassword,
		}, bearerOf(user))
	}
	if status, body := change("wrong-password", "Changed#123"); status != http.StatusBadRequest {
		t.Fatalf("wrong old password status = %d, want 400, body=%s", status, body)
	}
	if status, body := change("Ann#12345", "short"); status != http.StatusBadRequest {
		t.Fatalf("short new password status = %d, want 400, body=%s", status, body)
	}
	status, body = change("Ann#12345", "Changed#123")
	if status != http.StatusOK {
		t.Fatalf("change password status = %d, body=%s", status, body)
	}
	changed := parseAuthTokens(t, body)

	// Every earlier session ends with its access token, and the new one goes on.
	for name, tokens := range map[string]authTokenData{"this device": user, "another device": otherDevice} {
		if status, body := doJSONRequest(t, http.MethodGet, baseURL+"/api/account/detail", nil, bearerOf(tokens)); status != http.StatusUnauthorized {
			t.Errorf("old access token of %s: status = %d, want 401, body=%s", name, status, body)
		}
	}
	refresh := func(tokens authTokenData) (int, string) {
		return doJSONRequest(t, http.MethodPost, baseURL+"/api/auth/refresh", map[string]string{"refresh_token": tokens.RefreshToken}, nil)
	}
	if status, body := refresh(otherDevice); status != http.StatusUnauthorized {
		t.Errorf("refresh of another device status = %d, want 401, body=%s", status, body)
	}
	status, body = refresh(changed)
	if status != http.StatusOK {
		t.Fatalf("refresh of the new session status = %d, want 200, body=%s", status, body)
	}
	user = parseAuthTokens(t, body)
	if status, body := change("Changed#123", "Again#123"); status != http.StatusOK {
		t.Errorf("the new password is not in use: status = %d, body=%s", status, body)
	}
}

// TestAccessTokenFollowsTheDatabase covers tokens that are not expired yet: a
// deleted admin could otherwise create another account with theirs.
func TestAccessTokenFollowsTheDatabase(t *testing.T) {
	baseURL, _, cleanup := setupTestWeb(t)
	defer cleanup()

	root := loginTokens(t, baseURL, testAdminUsername, testAdminPassword)
	admins := func(tokens authTokenData) int {
		status, _ := doJSONRequest(t, http.MethodGet, baseURL+"/api/admin/list", nil, bearerOf(tokens))
		return status
	}
	idOf := func(tokens authTokenData) int64 {
		status, body := doJSONRequest(t, http.MethodGet, baseURL+"/api/account/detail", nil, bearerOf(tokens))
		var account struct {
			Data struct {
				Admin struct {
					ID int64 `json:"id"`
				} `json:"admin"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(body), &account); err != nil || status != http.StatusOK {
			t.Fatalf("get account status = %d, err=%v, body=%s", status, err, body)
		}
		return account.Data.Admin.ID
	}

	demoted := createTestAdmin(t, baseURL, "demoted", "Demoted#123", servicedash.RoleAdmin)
	if status := admins(demoted); status != http.StatusOK {
		t.Fatalf("before the demotion: status = %d, want 200", status)
	}
	if status, body := doJSONRequest(t, http.MethodPost, baseURL+"/api/admin/update", map[string]any{
		"admin": map[string]any{"id": idOf(demoted), "username": "demoted", "roles": []string{servicedash.RoleEditor}},
	}, bearerOf(root)); status != http.StatusOK {
		t.Fatalf("demote status = %d, body=%s", status, body)
	}
	if status := admins(demoted); status != http.StatusForbidden {
		t.Errorf("after the demotion: status = %d, want 403", status)
	}

	deleted := createTestAdmin(t, baseURL, "deleted", "Deleted#123", servicedash.RoleAdmin)
	if status, body := doJSONRequest(t, http.MethodDelete, fmt.Sprintf("%s/api/admin/delete/%d", baseURL, idOf(deleted)), nil, bearerOf(root)); status != http.StatusOK {
		t.Fatalf("delete status = %d, body=%s", status, body)
	}
	if status, body := doJSONRequest(t, http.MethodPost, baseURL+"/api/admin/create", map[string]any{
		"admin": map[string]any{"username": "backdoor", "password": "Backdoor#1", "roles": []string{servicedash.RoleAdmin}},
	}, bearerOf(deleted)); status != http.StatusUnauthorized {
		t.Errorf("create by a deleted admin: status = %d, want 401, body=%s", status, body)
	}
}

func TestLogoutEndsTheAccessTokenOfItsSession(t *testing.T) {
	baseURL, _, cleanup := setupTestWeb(t)
	defer cleanup()

	loggedOut := loginTokens(t, baseURL, testAdminUsername, testAdminPassword)
	other := loginTokens(t, baseURL, testAdminUsername, testAdminPassword)
	if status, body := doJSONRequest(t, http.MethodPost, baseURL+"/api/auth/logout", map[string]string{
		"refresh_token": loggedOut.RefreshToken,
	}, nil); status != http.StatusOK {
		t.Fatalf("logout status = %d, body=%s", status, body)
	}
	if status, body := doJSONRequest(t, http.MethodGet, baseURL+"/api/admin/list", nil, bearerOf(loggedOut)); status != http.StatusUnauthorized {
		t.Errorf("after the logout: status = %d, want 401, body=%s", status, body)
	}
	if status, body := doJSONRequest(t, http.MethodGet, baseURL+"/api/admin/list", nil, bearerOf(other)); status != http.StatusOK {
		t.Errorf("another session of the same admin: status = %d, want 200, body=%s", status, body)
	}
}
