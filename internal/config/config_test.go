package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func clearWallosEnv(t *testing.T) {
	t.Helper()
	t.Setenv(EnvURL, "")
	t.Setenv(EnvAPIKey, "")
	t.Setenv(EnvProfile, "")
	t.Setenv(EnvFormat, "")
	t.Setenv(EnvTimeout, "")
}

func TestLoadNonExistentFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist", "config.yaml")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load non-existent returned error: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil File")
	}
	if cfg.CurrentProfile != "" {
		t.Errorf("expected empty CurrentProfile, got %q", cfg.CurrentProfile)
	}
	if cfg.Profiles == nil {
		t.Fatal("expected initialized non-nil Profiles map")
	}
	if len(cfg.Profiles) != 0 {
		t.Errorf("expected empty Profiles map, got %d entries", len(cfg.Profiles))
	}
}

func TestLoadEmptyAndInvalidYAML(t *testing.T) {
	dir := t.TempDir()

	emptyPath := filepath.Join(dir, "empty.yaml")
	if err := os.WriteFile(emptyPath, []byte("   \n\t  \n"), 0o600); err != nil {
		t.Fatalf("write empty file: %v", err)
	}
	cfg, err := Load(emptyPath)
	if err != nil {
		t.Fatalf("Load empty file returned error: %v", err)
	}
	if cfg.Profiles == nil {
		t.Fatal("expected initialized Profiles map for empty file")
	}

	noProfilesPath := filepath.Join(dir, "no-profiles.yaml")
	if err := os.WriteFile(noProfilesPath, []byte("current_profile: prod\n"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	cfg, err = Load(noProfilesPath)
	if err != nil {
		t.Fatalf("Load file without profiles returned error: %v", err)
	}
	if cfg.CurrentProfile != "prod" {
		t.Errorf("CurrentProfile = %q, want %q", cfg.CurrentProfile, "prod")
	}
	if cfg.Profiles == nil {
		t.Fatal("expected initialized Profiles map when profiles key omitted")
	}

	invalidPath := filepath.Join(dir, "invalid.yaml")
	if err := os.WriteFile(invalidPath, []byte(":\n\t- [invalid"), 0o600); err != nil {
		t.Fatalf("write invalid file: %v", err)
	}
	if _, err := Load(invalidPath); err == nil {
		t.Fatal("expected error for invalid YAML, got nil")
	}
}

func TestSaveCreatesParentDirsPermissionsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "subdir", "config.yaml")

	original := &File{
		CurrentProfile: "prod",
		Profiles: map[string]Profile{
			"default": {
				URL:     "http://localhost:8282",
				APIKey:  "local-key-123456",
				Format:  "table",
				Timeout: "15s",
			},
			"prod": {
				URL:     "https://wallos.example.com",
				APIKey:  "prod-secret-987654",
				Format:  "json",
				Timeout: "45s",
			},
		},
	}

	if err := Save(path, original); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat saved config: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("config file permissions = %04o, want 0600", perm)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load saved config returned error: %v", err)
	}
	if !reflect.DeepEqual(loaded, original) {
		t.Errorf("round-trip mismatch:\ngot:  %+v\nwant: %+v", loaded, original)
	}
}

func TestSaveNilConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nil-config.yaml")
	if err := Save(path, nil); err != nil {
		t.Fatalf("Save(nil) returned error: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load after Save(nil) returned error: %v", err)
	}
	if loaded.CurrentProfile != "" || len(loaded.Profiles) != 0 {
		t.Errorf("unexpected loaded config: %+v", loaded)
	}
}

func TestResolvePrecedence(t *testing.T) {
	cfg := &File{
		CurrentProfile: "active",
		Profiles: map[string]Profile{
			"default": {
				URL:     "https://default.example.com/",
				APIKey:  "default-key",
				Format:  "table",
				Timeout: "10s",
			},
			"active": {
				URL:     "https://active.example.com///",
				APIKey:  "active-key",
				Format:  "TABLE",
				Timeout: "20s",
			},
			"staging": {
				URL:     "https://staging.example.com/",
				APIKey:  "staging-key",
				Format:  "json",
				Timeout: "25s",
			},
		},
	}

	t.Run("defaults when empty config and no env or flags", func(t *testing.T) {
		clearWallosEnv(t)
		got, err := Resolve(nil, ResolveOptions{})
		if err != nil {
			t.Fatalf("Resolve error: %v", err)
		}
		want := Resolved{
			Profile: "",
			URL:     "",
			APIKey:  "",
			Format:  "auto",
			Timeout: DefaultTimeout,
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("falls back to default profile when CurrentProfile empty", func(t *testing.T) {
		clearWallosEnv(t)
		cfgNoCurrent := &File{
			Profiles: map[string]Profile{
				"default": cfg.Profiles["default"],
			},
		}
		got, err := Resolve(cfgNoCurrent, ResolveOptions{})
		if err != nil {
			t.Fatalf("Resolve error: %v", err)
		}
		if got.Profile != "default" || got.URL != "https://default.example.com" || got.APIKey != "default-key" || got.Format != "table" || got.Timeout != 10*time.Second {
			t.Errorf("unexpected resolved config: %+v", got)
		}
	})

	t.Run("active profile beats defaults and strips trailing slashes", func(t *testing.T) {
		clearWallosEnv(t)
		got, err := Resolve(cfg, ResolveOptions{})
		if err != nil {
			t.Fatalf("Resolve error: %v", err)
		}
		want := Resolved{
			Profile: "active",
			URL:     "https://active.example.com",
			APIKey:  "active-key",
			Format:  "table",
			Timeout: 20 * time.Second,
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("env vars override active profile", func(t *testing.T) {
		clearWallosEnv(t)
		t.Setenv(EnvProfile, "staging")
		t.Setenv(EnvURL, "  https://env.example.com///  ")
		t.Setenv(EnvAPIKey, "env-key")
		t.Setenv(EnvFormat, "JSON")
		t.Setenv(EnvTimeout, "42s")

		got, err := Resolve(cfg, ResolveOptions{})
		if err != nil {
			t.Fatalf("Resolve error: %v", err)
		}
		want := Resolved{
			Profile: "staging",
			URL:     "https://env.example.com",
			APIKey:  "env-key",
			Format:  "json",
			Timeout: 42 * time.Second,
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("WALLOS_PROFILE selects profile values when other env vars unset", func(t *testing.T) {
		clearWallosEnv(t)
		t.Setenv(EnvProfile, "staging")

		got, err := Resolve(cfg, ResolveOptions{})
		if err != nil {
			t.Fatalf("Resolve error: %v", err)
		}
		want := Resolved{
			Profile: "staging",
			URL:     "https://staging.example.com",
			APIKey:  "staging-key",
			Format:  "json",
			Timeout: 25 * time.Second,
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("CLI flags override env vars and profiles", func(t *testing.T) {
		clearWallosEnv(t)
		t.Setenv(EnvProfile, "staging")
		t.Setenv(EnvURL, "https://env.example.com")
		t.Setenv(EnvAPIKey, "env-key")
		t.Setenv(EnvFormat, "json")
		t.Setenv(EnvTimeout, "42s")

		got, err := Resolve(cfg, ResolveOptions{
			Profile: "default",
			URL:     "https://flag.example.com//",
			APIKey:  "flag-key",
			Format:  "Table",
			Timeout: "5s",
		})
		if err != nil {
			t.Fatalf("Resolve error: %v", err)
		}
		want := Resolved{
			Profile: "default",
			URL:     "https://flag.example.com",
			APIKey:  "flag-key",
			Format:  "table",
			Timeout: 5 * time.Second,
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("explicit non-existent profile via flag returns error", func(t *testing.T) {
		clearWallosEnv(t)
		_, err := Resolve(cfg, ResolveOptions{Profile: "missing"})
		if err == nil {
			t.Fatal("expected error for missing explicit profile")
		}
		if !strings.Contains(err.Error(), "missing") {
			t.Errorf("error %q should mention profile name", err.Error())
		}
		if !strings.Contains(err.Error(), "active, default, staging") {
			t.Errorf("error %q should list available profiles in sorted order", err.Error())
		}
	})

	t.Run("explicit non-existent profile via WALLOS_PROFILE returns error", func(t *testing.T) {
		clearWallosEnv(t)
		t.Setenv(EnvProfile, "ghost")
		_, err := Resolve(cfg, ResolveOptions{})
		if err == nil {
			t.Fatal("expected error for missing WALLOS_PROFILE")
		}
		if !strings.Contains(err.Error(), "ghost") {
			t.Errorf("error %q should mention profile name", err.Error())
		}
	})

	t.Run("non-explicit missing CurrentProfile does not error", func(t *testing.T) {
		clearWallosEnv(t)
		staleCfg := &File{
			CurrentProfile: "deleted",
			Profiles:       map[string]Profile{},
		}
		got, err := Resolve(staleCfg, ResolveOptions{URL: "https://cli.example.com"})
		if err != nil {
			t.Fatalf("unexpected error for stale CurrentProfile: %v", err)
		}
		if got.URL != "https://cli.example.com" {
			t.Errorf("URL = %q, want https://cli.example.com", got.URL)
		}
	})

	t.Run("invalid and non-positive timeouts return error", func(t *testing.T) {
		cases := []struct {
			name    string
			timeout string
			wantSub string
		}{
			{name: "unparseable", timeout: "notaduration", wantSub: "invalid timeout"},
			{name: "zero", timeout: "0s", wantSub: "positive"},
			{name: "negative", timeout: "-5s", wantSub: "positive"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				clearWallosEnv(t)
				_, err := Resolve(nil, ResolveOptions{Timeout: tc.timeout})
				if err == nil {
					t.Fatalf("expected error for timeout %q", tc.timeout)
				}
				if !strings.Contains(err.Error(), tc.wantSub) {
					t.Errorf("error %q does not contain %q", err.Error(), tc.wantSub)
				}
			})
		}
	})
}

func TestMaskSecret(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "", want: ""},
		{in: "   \t ", want: ""},
		{in: "a", want: "****"},
		{in: "1234", want: "****"},
		{in: "12345678", want: "****"},
		{in: "  12345678  ", want: "****"},
		{in: "123456789", want: "1234****6789"},
		{in: "abcdEFGHijkl1234", want: "abcd****1234"},
		{in: "  secret_token_9999  ", want: "secr****9999"},
	}

	for _, tc := range cases {
		if got := MaskSecret(tc.in); got != tc.want {
			t.Errorf("MaskSecret(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDefaultPathRespectsXDGConfigHome(t *testing.T) {
	customXDG := filepath.Join(t.TempDir(), "xdg-home")
	t.Setenv("XDG_CONFIG_HOME", customXDG)

	got, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath error: %v", err)
	}
	want := filepath.Join(customXDG, "wallos", "config.yaml")
	if got != want {
		t.Errorf("DefaultPath() = %q, want %q", got, want)
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	gotFallback, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath fallback error: %v", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}
	wantFallback := filepath.Join(home, ".config", "wallos", "config.yaml")
	if gotFallback != wantFallback {
		t.Errorf("DefaultPath() fallback = %q, want %q", gotFallback, wantFallback)
	}
}

func TestProfileNames(t *testing.T) {
	if names := ProfileNames(nil); names != nil {
		t.Errorf("ProfileNames(nil) = %v, want nil", names)
	}
	if names := ProfileNames(&File{}); names != nil {
		t.Errorf("ProfileNames(empty) = %v, want nil", names)
	}
	cfg := &File{
		Profiles: map[string]Profile{
			"zeta":  {},
			"alpha": {},
			"mid":   {},
		},
	}
	want := []string{"alpha", "mid", "zeta"}
	if got := ProfileNames(cfg); !reflect.DeepEqual(got, want) {
		t.Errorf("ProfileNames() = %v, want %v", got, want)
	}
}
