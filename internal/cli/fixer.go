package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

func newFixerCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fixer",
		Short: "Manage Fixer exchange-rate API settings",
	}

	cmd.AddCommand(
		newFixerGetCmd(app),
		newFixerSetCmd(app),
		newFixerClearCmd(app),
	)
	return cmd
}

func newFixerGetCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Get Fixer settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().GetFixer(cmdContext(cmd))
			if err != nil {
				return err
			}
			return renderJSONResponse(app, resp, func(p *output.Printer, res api.FixerResponse) error {
				apiKey := res.Fixer.APIKey
				if apiKey == "" {
					apiKey = "(not set)"
				}
				provider := strconv.Itoa(int(res.Fixer.Provider))
				if res.Fixer.ProviderName != "" {
					provider = fmt.Sprintf("%s (%d)", res.Fixer.ProviderName, int(res.Fixer.Provider))
				}
				return p.PrintKV([][2]string{
					{"API Key", apiKey},
					{"Provider", provider},
				})
			})
		},
	}
}

func newFixerSetCmd(app *App) *cobra.Command {
	var (
		key      string
		provider string
	)

	cmd := &cobra.Command{
		Use:   "set",
		Short: "Set Fixer API key and provider",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			trimmedKey := strings.TrimSpace(key)
			if trimmedKey == "" {
				return UsageError("--key is required (use 'wallos fixer clear' to remove settings)")
			}
			providerID, err := ParseFixerProvider(provider)
			if err != nil {
				return err
			}
			resp, err := app.Client().SetFixer(cmdContext(cmd), trimmedKey, &providerID)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	cmd.Flags().StringVar(&key, "key", "", "Fixer.io or APILayer API key (required)")
	cmd.Flags().StringVar(&provider, "provider", "fixer", "Fixer provider: fixer|0 or apilayer|1")
	return cmd
}

func newFixerClearCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "clear",
		Short: "Clear Fixer API settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().ClearFixer(cmdContext(cmd))
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}
}
