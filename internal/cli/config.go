package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/config"
	"github.com/cyrus/wallos-cli/internal/output"
)

func loadConfig(app *App) (string, *config.File, error) {
	cfgPath, err := app.configFilePath()
	if err != nil {
		return "", nil, err
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return "", nil, err
	}
	return cfgPath, cfg, nil
}

func lookupProfile(cfg *config.File, name string) (config.Profile, error) {
	p, ok := cfg.Profiles[name]
	if !ok {
		return config.Profile{}, UsageError("profile %q not found in config (available: %s)", name, strings.Join(config.ProfileNames(cfg), ", "))
	}
	return p, nil
}

func newConfigCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage Wallos CLI profiles and connection settings",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return app.initPrinterOnly()
		},
	}

	cmd.AddCommand(
		newConfigSetCmd(app),
		newConfigUseCmd(app),
		newConfigListCmd(app),
		newConfigShowCmd(app),
		newConfigRemoveCmd(app),
		newConfigTestCmd(app),
	)
	return cmd
}

func newConfigSetCmd(app *App) *cobra.Command {
	var (
		nameFlag       string
		setDefault     bool
		defaultFormat  string
		defaultTimeout string
	)

	cmd := &cobra.Command{
		Use:   "set [profile]",
		Short: "Create or update a named configuration profile",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && strings.TrimSpace(nameFlag) != "" && args[0] != nameFlag {
				return UsageError("specify profile either as positional argument or --name, not both")
			}
			name := strings.TrimSpace(nameFlag)
			if len(args) == 1 {
				name = strings.TrimSpace(args[0])
			}
			if name == "" {
				name = strings.TrimSpace(app.Profile)
			}
			if name == "" {
				name = config.DefaultProfileName
			}

			cfgPath, cfg, err := loadConfig(app)
			if err != nil {
				return err
			}

			p, exists := cfg.Profiles[name]
			changed := false

			if cmd.Flags().Changed("url") || strings.TrimSpace(app.URL) != "" {
				p.URL = strings.TrimRight(strings.TrimSpace(app.URL), "/")
				changed = true
			}
			if cmd.Flags().Changed("api-key") || strings.TrimSpace(app.APIKey) != "" {
				p.APIKey = strings.TrimSpace(app.APIKey)
				changed = true
			}

			if cmd.Flags().Changed("default-format") {
				fmtVal := strings.TrimSpace(defaultFormat)
				if fmtVal != "" {
					if _, err := output.ResolveFormat(fmtVal, app.Out); err != nil {
						return UsageError("%v", err)
					}
					p.Format = strings.ToLower(fmtVal)
				} else {
					p.Format = ""
				}
				changed = true
			}

			if cmd.Flags().Changed("default-timeout") {
				timeoutVal := strings.TrimSpace(defaultTimeout)
				if timeoutVal != "" {
					d, err := time.ParseDuration(timeoutVal)
					if err != nil || d <= 0 {
						return UsageError("invalid timeout %q: must be a positive duration (e.g. 30s)", timeoutVal)
					}
					p.Timeout = timeoutVal
				} else {
					p.Timeout = ""
				}
				changed = true
			}

			if !changed && !(setDefault && exists) {
				return UsageError("provide at least one setting to update (--url, --api-key, --default-format, --default-timeout, or --default)")
			}

			wasEmpty := len(cfg.Profiles) == 0
			cfg.Profiles[name] = p
			if setDefault || wasEmpty || cfg.CurrentProfile == "" {
				cfg.CurrentProfile = name
			}

			if err := config.Save(cfgPath, cfg); err != nil {
				return err
			}

			maskedKey := config.MaskSecret(p.APIKey)
			printer := app.Printer()
			if printer.IsJSON() {
				result := map[string]any{
					"success":         true,
					"config_path":     cfgPath,
					"profile":         name,
					"current_profile": cfg.CurrentProfile,
					"url":             p.URL,
					"api_key":         maskedKey,
				}
				if p.Format != "" {
					result["format"] = p.Format
				}
				if p.Timeout != "" {
					result["timeout"] = p.Timeout
				}
				return printer.PrintJSON(result)
			}
			pairs := [][2]string{
				{"Config Path", cfgPath},
				{"Profile", name},
				{"Current Profile", cfg.CurrentProfile},
				{"URL", p.URL},
				{"API Key", maskedKey},
			}
			if p.Format != "" {
				pairs = append(pairs, [2]string{"Format", p.Format})
			}
			if p.Timeout != "" {
				pairs = append(pairs, [2]string{"Timeout", p.Timeout})
			}
			return printer.PrintKV(pairs)
		},
	}

	cmd.Flags().StringVar(&nameFlag, "name", "", "Profile name (defaults to 'default')")
	cmd.Flags().BoolVar(&setDefault, "default", false, "Set this profile as the active current_profile")
	cmd.Flags().StringVar(&defaultFormat, "default-format", "", "Default output format to store in profile (auto, json, table)")
	cmd.Flags().StringVar(&defaultTimeout, "default-timeout", "", "Default HTTP timeout to store in profile (e.g. 30s)")

	return cmd
}

func newConfigUseCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "use <profile>",
		Short: "Switch the active configuration profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			cfgPath, cfg, err := loadConfig(app)
			if err != nil {
				return err
			}
			p, err := lookupProfile(cfg, name)
			if err != nil {
				return err
			}
			cfg.CurrentProfile = name
			if err := config.Save(cfgPath, cfg); err != nil {
				return err
			}

			printer := app.Printer()
			if printer.IsJSON() {
				return printer.PrintJSON(map[string]any{
					"success":         true,
					"current_profile": name,
					"url":             p.URL,
				})
			}
			return printer.PrintKV([][2]string{
				{"Current Profile", name},
				{"URL", p.URL},
			})
		},
	}
}

type configProfileItem struct {
	Name    string `json:"name"`
	Active  bool   `json:"active"`
	URL     string `json:"url"`
	APIKey  string `json:"api_key"`
	Format  string `json:"format,omitempty"`
	Timeout string `json:"timeout,omitempty"`
}

func newConfigListCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List configured profiles",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath, cfg, err := loadConfig(app)
			if err != nil {
				return err
			}

			names := config.ProfileNames(cfg)
			printer := app.Printer()
			if printer.IsJSON() {
				items := make([]configProfileItem, 0, len(names))
				for _, name := range names {
					p := cfg.Profiles[name]
					items = append(items, configProfileItem{
						Name:    name,
						Active:  name == cfg.CurrentProfile,
						URL:     p.URL,
						APIKey:  config.MaskSecret(p.APIKey),
						Format:  p.Format,
						Timeout: p.Timeout,
					})
				}
				return printer.PrintJSON(map[string]any{
					"config_path":     cfgPath,
					"current_profile": cfg.CurrentProfile,
					"profiles":        items,
				})
			}

			rows := make([][]string, 0, len(names))
			for _, name := range names {
				p := cfg.Profiles[name]
				marker := ""
				if name == cfg.CurrentProfile {
					marker = "*"
				}
				rows = append(rows, []string{marker, name, p.URL, config.MaskSecret(p.APIKey), p.Format, p.Timeout})
			}
			return printer.PrintTable([]string{"ACTIVE", "NAME", "URL", "API KEY", "FORMAT", "TIMEOUT"}, rows)
		},
	}
}

func newConfigShowCmd(app *App) *cobra.Command {
	var reveal bool

	cmd := &cobra.Command{
		Use:   "show [profile]",
		Short: "Show effective resolved config or a specific profile",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath, cfg, err := loadConfig(app)
			if err != nil {
				return err
			}

			printer := app.Printer()

			if len(args) == 1 {
				name := strings.TrimSpace(args[0])
				p, err := lookupProfile(cfg, name)
				if err != nil {
					return err
				}
				apiKey := config.MaskSecret(p.APIKey)
				if reveal {
					apiKey = p.APIKey
				}
				active := name == cfg.CurrentProfile
				if printer.IsJSON() {
					out := map[string]any{
						"config_path": cfgPath,
						"profile":     name,
						"active":      active,
						"url":         p.URL,
						"api_key":     apiKey,
					}
					if p.Format != "" {
						out["format"] = p.Format
					}
					if p.Timeout != "" {
						out["timeout"] = p.Timeout
					}
					return printer.PrintJSON(out)
				}
				pairs := [][2]string{
					{"Config Path", cfgPath},
					{"Profile", name},
					{"Active", strconv.FormatBool(active)},
					{"URL", p.URL},
					{"API Key", apiKey},
				}
				if p.Format != "" {
					pairs = append(pairs, [2]string{"Format", p.Format})
				}
				if p.Timeout != "" {
					pairs = append(pairs, [2]string{"Timeout", p.Timeout})
				}
				return printer.PrintKV(pairs)
			}

			res, err := app.resolveConfig(cfg)
			if err != nil {
				return err
			}

			apiKey := config.MaskSecret(res.APIKey)
			if reveal {
				apiKey = res.APIKey
			}
			if printer.IsJSON() {
				return printer.PrintJSON(map[string]any{
					"config_path": cfgPath,
					"profile":     res.Profile,
					"url":         res.URL,
					"api_key":     apiKey,
					"format":      res.Format,
					"timeout":     res.Timeout.String(),
				})
			}
			return printer.PrintKV([][2]string{
				{"Config Path", cfgPath},
				{"Profile", res.Profile},
				{"URL", res.URL},
				{"API Key", apiKey},
				{"Format", res.Format},
				{"Timeout", res.Timeout.String()},
			})
		},
	}

	cmd.Flags().BoolVar(&reveal, "reveal", false, "Display the full unmasked API key")
	return cmd
}

func newConfigRemoveCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "remove <profile>",
		Aliases: []string{"rm", "delete"},
		Short:   "Remove a configuration profile",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			cfgPath, cfg, err := loadConfig(app)
			if err != nil {
				return err
			}
			if _, err := lookupProfile(cfg, name); err != nil {
				return err
			}

			delete(cfg.Profiles, name)
			if cfg.CurrentProfile == name {
				remaining := config.ProfileNames(cfg)
				if len(remaining) > 0 {
					cfg.CurrentProfile = remaining[0]
				} else {
					cfg.CurrentProfile = ""
				}
			}

			if err := config.Save(cfgPath, cfg); err != nil {
				return err
			}

			printer := app.Printer()
			if printer.IsJSON() {
				return printer.PrintJSON(map[string]any{
					"success":         true,
					"removed":         name,
					"current_profile": cfg.CurrentProfile,
				})
			}
			return printer.PrintKV([][2]string{
				{"Removed", name},
				{"Current Profile", cfg.CurrentProfile},
			})
		},
	}
}

func newConfigTestCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "test",
		Short: "Verify connection and API key against the Wallos server",
		Args:  cobra.NoArgs,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return app.initRuntime()
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().GetUser(cmdContext(cmd))
			if err != nil {
				return err
			}
			if resp.DryRun != nil {
				return app.RenderResponse(resp, nil)
			}

			var userResp api.UserResponse
			if err := json.Unmarshal(resp.Raw, &userResp); err != nil {
				return fmt.Errorf("parse user response: %w", err)
			}

			res := app.Resolved()
			printer := app.Printer()
			if printer.IsJSON() {
				return printer.PrintJSON(map[string]any{
					"success": true,
					"profile": res.Profile,
					"url":     res.URL,
					"user":    userResp.User,
				})
			}

			pairs := [][2]string{
				{"Status", "ok"},
			}
			if res.Profile != "" {
				pairs = append(pairs, [2]string{"Profile", res.Profile})
			}
			pairs = append(pairs,
				[2]string{"URL", res.URL},
				[2]string{"User ID", strconv.Itoa(int(userResp.User.ID))},
				[2]string{"Username", userResp.User.Username},
				[2]string{"Email", userResp.User.Email},
			)
			if userResp.User.Language != "" {
				pairs = append(pairs, [2]string{"Language", userResp.User.Language})
			}
			return printer.PrintKV(pairs)
		},
	}
}
