package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	EnvURL     = "WALLOS_URL"
	EnvAPIKey  = "WALLOS_API_KEY"
	EnvProfile = "WALLOS_PROFILE"
	EnvFormat  = "WALLOS_FORMAT"
	EnvTimeout = "WALLOS_TIMEOUT"

	DefaultProfileName = "default"
	DefaultTimeout     = 30 * time.Second
)

// File represents the YAML config file stored on disk.
type File struct {
	CurrentProfile string             `yaml:"current_profile,omitempty" json:"current_profile,omitempty"`
	Profiles       map[string]Profile `yaml:"profiles,omitempty" json:"profiles,omitempty"`
}

// Profile holds connection settings for a single Wallos instance.
type Profile struct {
	URL     string `yaml:"url" json:"url"`
	APIKey  string `yaml:"api_key" json:"api_key"`
	Format  string `yaml:"format,omitempty" json:"format,omitempty"`
	Timeout string `yaml:"timeout,omitempty" json:"timeout,omitempty"`
}

// ResolveOptions contains explicit flag overrides passed on the CLI.
type ResolveOptions struct {
	Profile string
	URL     string
	APIKey  string
	Format  string
	Timeout string
}

// Resolved holds the effective runtime settings after merging flags, env vars, and config file.
type Resolved struct {
	Profile string        `json:"profile,omitempty"`
	URL     string        `json:"url"`
	APIKey  string        `json:"api_key"`
	Format  string        `json:"format"`
	Timeout time.Duration `json:"timeout"`
}

// DefaultPath returns ~/.config/wallos/config.yaml (respecting XDG_CONFIG_HOME).
func DefaultPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "wallos", "config.yaml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("determine home directory: %w", err)
	}
	return filepath.Join(home, ".config", "wallos", "config.yaml"), nil
}

// Load reads the config file from path. If the file does not exist, an empty File is returned.
func Load(path string) (*File, error) {
	cfg := &File{Profiles: make(map[string]Profile)}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return cfg, nil
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Profiles == nil {
		cfg.Profiles = make(map[string]Profile)
	}
	return cfg, nil
}

// Save atomically writes cfg to path with 0600 permissions.
func Save(path string, cfg *File) error {
	if cfg == nil {
		cfg = &File{Profiles: make(map[string]Profile)}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp config file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace config file %s: %w", path, err)
	}
	cleanup = false
	return nil
}

// Resolve merges CLI flags > environment variables > config profile > defaults.
func Resolve(cfg *File, opts ResolveOptions) (Resolved, error) {
	return resolveWithEnv(cfg, opts, os.Getenv)
}

func resolveWithEnv(cfg *File, opts ResolveOptions, getenv func(string) string) (Resolved, error) {
	if cfg == nil {
		cfg = &File{Profiles: make(map[string]Profile)}
	}

	profileName := strings.TrimSpace(opts.Profile)
	explicitProfile := profileName != ""
	if !explicitProfile {
		if envP := strings.TrimSpace(getenv(EnvProfile)); envP != "" {
			profileName = envP
			explicitProfile = true
		}
	}
	if profileName == "" {
		profileName = strings.TrimSpace(cfg.CurrentProfile)
	}
	if profileName == "" {
		if _, ok := cfg.Profiles[DefaultProfileName]; ok {
			profileName = DefaultProfileName
		}
	}

	var p Profile
	if profileName != "" {
		found, ok := cfg.Profiles[profileName]
		if !ok {
			if explicitProfile {
				return Resolved{}, fmt.Errorf("profile %q not found in config (available: %s)", profileName, strings.Join(ProfileNames(cfg), ", "))
			}
		} else {
			p = found
		}
	}

	urlVal := firstNonEmpty(opts.URL, getenv(EnvURL), p.URL)
	urlVal = strings.TrimRight(strings.TrimSpace(urlVal), "/")
	apiKeyVal := firstNonEmpty(opts.APIKey, getenv(EnvAPIKey), p.APIKey)
	formatVal := firstNonEmpty(opts.Format, getenv(EnvFormat), p.Format, "auto")
	timeoutStr := firstNonEmpty(opts.Timeout, getenv(EnvTimeout), p.Timeout)

	timeout := DefaultTimeout
	if timeoutStr != "" {
		d, err := time.ParseDuration(timeoutStr)
		if err != nil {
			return Resolved{}, fmt.Errorf("invalid timeout %q: %w", timeoutStr, err)
		}
		if d <= 0 {
			return Resolved{}, fmt.Errorf("timeout must be positive, got %q", timeoutStr)
		}
		timeout = d
	}

	return Resolved{
		Profile: profileName,
		URL:     urlVal,
		APIKey:  apiKeyVal,
		Format:  strings.ToLower(formatVal),
		Timeout: timeout,
	}, nil
}

// ProfileNames returns sorted profile names from cfg.
func ProfileNames(cfg *File) []string {
	if cfg == nil || len(cfg.Profiles) == 0 {
		return nil
	}
	names := make([]string, 0, len(cfg.Profiles))
	for name := range cfg.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// MaskSecret redacts sensitive tokens while leaving enough characters to identify them.
func MaskSecret(secret string) string {
	s := strings.TrimSpace(secret)
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "****" + s[len(s)-4:]
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
