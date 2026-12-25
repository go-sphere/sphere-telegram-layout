package dash

import (
	"encoding/json"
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

	// Every earlier session ends, and the new one goes on.
	refresh := func(tokens authTokenData) (int, string) {
		return doJSONRequest(t, http.MethodPost, baseURL+"/api/auth/refresh", map[string]string{"refresh_token": tokens.RefreshToken}, nil)
	}
	if status, body := refresh(otherDevice); status != http.StatusUnauthorized {
		t.Errorf("refresh of another device status = %d, want 401, body=%s", status, body)
	}
	if status, body := refresh(changed); status != http.StatusOK {
		t.Errorf("refresh of the new session status = %d, want 200, body=%s", status, body)
	}
	if status, body := change("Changed#123", "Again#123"); status != http.StatusOK {
		t.Errorf("the new password is not in use: status = %d, body=%s", status, body)
	}
}
