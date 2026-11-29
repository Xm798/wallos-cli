package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

type flagTarget[T any] struct {
	name string
	val  *T
	dst  **T
}

func bindChangedFlags[T any](cmd *cobra.Command, targets []flagTarget[T]) bool {
	f := cmd.Flags()
	changed := false
	for _, t := range targets {
		if f.Changed(t.name) {
			*t.dst = t.val
			changed = true
		}
	}
	return changed
}

func newSettingsCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "View and update user settings",
	}
	cmd.AddCommand(
		newSettingsGetCmd(app),
		newSettingsSetCmd(app),
	)
	return cmd
}

func newSettingsGetCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Get user settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().GetSettings(cmdContext(cmd))
			if err != nil {
				return err
			}
			return renderJSONResponse(app, resp, func(p *output.Printer, out api.SettingsResponse) error {
				s := out.Settings
				pairs := [][2]string{
					{"Dark Theme", formatSettingsDarkTheme(int(s.DarkTheme))},
					{"Color Theme", s.ColorTheme},
					{"Monthly Price", YesNo(s.MonthlyPrice)},
					{"Convert Currency", YesNo(s.ConvertCurrency)},
					{"Show Original Price", YesNo(s.ShowOriginalPrice)},
					{"Mobile Nav", YesNo(s.MobileNav)},
					{"Show Subscription Progress", YesNo(s.ShowSubscriptionProgress)},
					{"Week Starts Sunday", YesNo(s.WeekStartsSunday)},
					{"Disabled To Bottom", YesNo(s.DisabledToBottom)},
					{"Hide Disabled", YesNo(s.HideDisabled)},
					{"Remove Background", YesNo(s.RemoveBackground)},
				}
				if cc := s.CustomColors.Value; cc != nil {
					if cc.MainColor != "" {
						pairs = append(pairs, [2]string{"Main Color", cc.MainColor})
					}
					if cc.AccentColor != "" {
						pairs = append(pairs, [2]string{"Accent Color", cc.AccentColor})
					}
					if cc.HoverColor != "" {
						pairs = append(pairs, [2]string{"Hover Color", cc.HoverColor})
					}
				}
				if css := s.CustomCSS.Value; css != nil && css.CSS != "" {
					pairs = append(pairs, [2]string{"Custom CSS", css.CSS})
				}
				return p.PrintKV(pairs)
			})
		},
	}
}

func newSettingsSetCmd(app *App) *cobra.Command {
	var (
		darkTheme                string
		colorTheme               string
		monthlyPrice             bool
		convertCurrency          bool
		showOriginalPrice        bool
		mobileNav                bool
		showSubscriptionProgress bool
		weekStartsSunday         bool
		disabledToBottom         bool
		hideDisabled             bool
		removeBackground         bool
		mainColor                string
		accentColor              string
		hoverColor               string
		css                      string
		cssFile                  string
	)
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Update user settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			if flags.Changed("css") && flags.Changed("css-file") {
				return UsageError("cannot specify both --css and --css-file")
			}

			var req api.SettingsUpdateRequest
			changed := bindChangedFlags(cmd, []flagTarget[bool]{
				{"monthly-price", &monthlyPrice, &req.MonthlyPrice},
				{"convert-currency", &convertCurrency, &req.ConvertCurrency},
				{"show-original-price", &showOriginalPrice, &req.ShowOriginalPrice},
				{"mobile-nav", &mobileNav, &req.MobileNav},
				{"show-subscription-progress", &showSubscriptionProgress, &req.ShowSubscriptionProgress},
				{"week-starts-sunday", &weekStartsSunday, &req.WeekStartsSunday},
				{"disabled-to-bottom", &disabledToBottom, &req.DisabledToBottom},
				{"hide-disabled", &hideDisabled, &req.HideDisabled},
				{"remove-background", &removeBackground, &req.RemoveBackground},
			})
			if bindChangedFlags(cmd, []flagTarget[string]{
				{"main-color", &mainColor, &req.MainColor},
				{"accent-color", &accentColor, &req.AccentColor},
				{"hover-color", &hoverColor, &req.HoverColor},
			}) {
				changed = true
			}

			if flags.Changed("dark-theme") {
				v, err := ParseDarkTheme(darkTheme)
				if err != nil {
					return err
				}
				req.DarkTheme = &v
				changed = true
			}
			if flags.Changed("color-theme") {
				v := strings.ToLower(strings.TrimSpace(colorTheme))
				switch v {
				case "blue", "green", "red", "yellow", "purple", "custom":
					req.ColorTheme = &v
					changed = true
				default:
					return UsageError("invalid color-theme %q: use blue|green|red|yellow|purple|custom", colorTheme)
				}
			}
			if flags.Changed("css") {
				req.CSS = &css
				changed = true
			}
			if flags.Changed("css-file") {
				data, err := os.ReadFile(cssFile)
				if err != nil {
					return fmt.Errorf("read --css-file %q: %w", cssFile, err)
				}
				content := string(data)
				req.CSS = &content
				changed = true
			}

			if !changed {
				return UsageError("at least one setting flag must be provided")
			}

			resp, err := app.Client().SetSettings(cmdContext(cmd), req)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	f := cmd.Flags()
	f.StringVar(&darkTheme, "dark-theme", "", "Theme mode: light|dark|auto (or 0|1|2)")
	f.StringVar(&colorTheme, "color-theme", "", "Color scheme: blue|green|red|yellow|purple|custom")
	f.BoolVar(&monthlyPrice, "monthly-price", false, "Show monthly prices instead of full interval prices")
	f.BoolVar(&convertCurrency, "convert-currency", false, "Convert prices to main currency")
	f.BoolVar(&showOriginalPrice, "show-original-price", false, "Show original prices next to converted prices")
	f.BoolVar(&mobileNav, "mobile-nav", false, "Use bottom navigation menu on mobile")
	f.BoolVar(&showSubscriptionProgress, "show-subscription-progress", false, "Show active subscription progress bar")
	f.BoolVar(&weekStartsSunday, "week-starts-sunday", false, "Start calendar weeks on Sunday")
	f.BoolVar(&disabledToBottom, "disabled-to-bottom", false, "Move inactive subscriptions to the bottom")
	f.BoolVar(&hideDisabled, "hide-disabled", false, "Hide disabled subscriptions from dashboard")
	f.BoolVar(&removeBackground, "remove-background", false, "Remove white background from uploaded logos")
	f.StringVar(&mainColor, "main-color", "", "Custom theme primary color hex (e.g. #0000ff)")
	f.StringVar(&accentColor, "accent-color", "", "Custom theme accent color hex (e.g. #00ffff)")
	f.StringVar(&hoverColor, "hover-color", "", "Custom theme hover color hex (e.g. #00008b)")
	f.StringVar(&css, "css", "", "Custom CSS rules")
	f.StringVar(&cssFile, "css-file", "", "Read custom CSS rules from a local file")
	return cmd
}

func formatSettingsDarkTheme(v int) string {
	switch v {
	case 0:
		return "light (0)"
	case 1:
		return "dark (1)"
	case 2:
		return "auto (2)"
	default:
		return strconv.Itoa(v)
	}
}
