package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-sphere/sphere-telegram-layout/internal/server/dash"
)

func TestNewEmptyConfigProvidesUsableDefaults(t *testing.T) {
	config := NewEmptyConfig()
	if config.Dash.AuthJWT == "" || config.Dash.RefreshJWT == "" {
		t.Fatal("generated authentication secrets must be non-empty")
	}
	if config.Dash.AuthJWT == config.Dash.RefreshJWT {
		t.Fatal("generated authentication secrets must be independent")
	}
	if config.Database.AutoMigrateDrop {
		t.Fatal("destructive database migration must be disabled by default")
	}
	if config.Dash.SeedUser.Username == "" || config.Dash.SeedUser.Password == "" {
		t.Fatal("default seed-user settings must be non-empty")
	}
}

func TestNewConfigValidatesRequiredSecrets(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "missing dashboard secrets",
			content: `{}`,
			wantErr: "dash auth_jwt and refresh_jwt must be non-empty",
		},
		{
			name:    "missing refresh secret",
			content: `{"dash":{"auth_jwt":"auth-secret"}}`,
			wantErr: "dash auth_jwt and refresh_jwt must be non-empty",
		},
		{
			name:    "identical dash secrets",
			content: `{"dash":{"auth_jwt":"same-secret","refresh_jwt":"same-secret"}}`,
			wantErr: "dash auth_jwt and refresh_jwt must be different",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewConfig(writeConfig(t, tt.content))
			if err == nil {
				t.Fatalf("NewConfig() error = nil, want %q", tt.wantErr)
			}
			if got := err.Error(); got != tt.wantErr {
				t.Errorf("NewConfig() error = %q, want %q", got, tt.wantErr)
			}
		})
	}
}

func TestNewConfigAppliesLogLevelDefault(t *testing.T) {
	config, err := NewConfig(writeConfig(t, `{
		"dash":{"auth_jwt":"auth-secret","refresh_jwt":"refresh-secret"}
	}`))
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}
	if got, want := config.Log.Level, "info"; got != want {
		t.Errorf("Log.Level = %q, want %q", got, want)
	}
}

func TestNewConfigLoadsSeedUserSettings(t *testing.T) {
	t.Run("omitted seed user uses default username and no password", func(t *testing.T) {
		config, err := NewConfig(writeConfig(t, `{
			"dash":{"auth_jwt":"auth-secret","refresh_jwt":"refresh-secret"}
		}`))
		if err != nil {
			t.Fatalf("NewConfig() error = %v", err)
		}
		if config.Dash.SeedUser.Username != dash.DefaultSeedUsername {
			t.Errorf("SeedUser.Username = %q, want %q", config.Dash.SeedUser.Username, dash.DefaultSeedUsername)
		}
		if config.Dash.SeedUser.Password != "" {
			t.Errorf("SeedUser.Password = %q, want empty", config.Dash.SeedUser.Password)
		}
	})
	t.Run("explicit seed user is loaded", func(t *testing.T) {
		config, err := NewConfig(writeConfig(t, `{
			"dash":{
				"auth_jwt":"auth-secret",
				"refresh_jwt":"refresh-secret",
				"seed_user":{"username":"from-file","password":"FromFile#1"}
			}
		}`))
		if err != nil {
			t.Fatalf("NewConfig() error = %v", err)
		}
		if config.Dash.SeedUser.Username != "from-file" {
			t.Errorf("SeedUser.Username = %q, want from-file", config.Dash.SeedUser.Username)
		}
		if config.Dash.SeedUser.Password != "FromFile#1" {
			t.Errorf("SeedUser.Password = %q, want FromFile#1", config.Dash.SeedUser.Password)
		}
	})
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestNewConfigLoadsHTTPServerOptions(t *testing.T) {
	config, err := NewConfig(writeConfig(t, `{"dash":{"auth_jwt":"auth-secret","refresh_jwt":"refresh-secret","http":{
		"trusted_proxies":["10.0.0.0/8"],"max_body_bytes":1024,"read_timeout_seconds":5,"idle_timeout_seconds":-1}}}`))
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}
	got := config.Dash.HTTP.Options
	if len(got.TrustedProxies) != 1 || got.TrustedProxies[0] != "10.0.0.0/8" ||
		got.MaxBodyBytes != 1024 || got.ReadTimeoutSeconds != 5 || got.IdleTimeoutSeconds != -1 {
		t.Errorf("Dash.HTTP options = %+v", got)
	}
}

func TestNewConfigRejectsInvalidTrustedProxy(t *testing.T) {
	_, err := NewConfig(writeConfig(t, `{"dash":{"auth_jwt":"auth-secret","refresh_jwt":"refresh-secret","http":{"trusted_proxies":["proxy.internal"]}}}`))
	if err == nil || !strings.Contains(err.Error(), "dash http: trusted_proxies") {
		t.Fatalf("NewConfig() error = %v, want a dash http trusted_proxies error", err)
	}
}

func TestNewConfigExpandsEnvironmentVariables(t *testing.T) {
	path := writeConfig(t, `{"dash":{"auth_jwt":"${TEST_AUTH_JWT}","refresh_jwt":"refresh-secret"}}`)
	if _, err := NewConfig(path); err == nil || !strings.Contains(err.Error(), "TEST_AUTH_JWT") {
		t.Fatalf("NewConfig() error = %v, want one that names the unset variable", err)
	}
	t.Setenv("TEST_AUTH_JWT", "from-env")
	config, err := NewConfig(path)
	if err != nil {
		t.Fatalf("NewConfig() error = %v", err)
	}
	if got, want := config.Dash.AuthJWT, "from-env"; got != want {
		t.Errorf("Dash.AuthJWT = %q, want %q", got, want)
	}
}

func TestCheckUnknownFields(t *testing.T) {
	if err := CheckUnknownFields(writeConfig(t, `{"dash":{"auth_jwt":"auth-secret","refresh_jwt":"refresh-secret","http":{"address":":1"}}}`)); err != nil {
		t.Fatalf("CheckUnknownFields() error = %v", err)
	}
	path := writeConfig(t, `{"dash":{"auth_jwt":"auth-secret","refresh_jwt":"refresh-secret","http":{"adress":":1"}}}`)
	if err := CheckUnknownFields(path); err == nil || !strings.Contains(err.Error(), "adress") {
		t.Fatalf("CheckUnknownFields() error = %v, want one that names the key", err)
	}
	if _, err := NewConfig(path); err != nil {
		t.Fatalf("NewConfig() error = %v, want the key ignored", err)
	}
}
