package cli

import (
	"context"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

func newPaymentMethodsCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "payment-methods",
		Aliases: []string{"pm", "payments"},
		Short:   "Manage payment methods",
	}
	cmd.AddCommand(
		newPaymentMethodsListCmd(app),
		newPaymentMethodsAddCmd(app),
		newPaymentMethodsEditCmd(app),
		newDeleteByIDCmd(app, "payment method", "Delete a payment method", func(ctx context.Context, id int) (*api.Response, error) {
			return app.Client().DeletePaymentMethod(ctx, id)
		}),
	)
	return cmd
}

func newPaymentMethodsListCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List payment methods",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().ListPaymentMethods(cmdContext(cmd))
			if err != nil {
				return err
			}
			return renderJSONResponse(app, resp, func(p *output.Printer, out api.PaymentMethodsResponse) error {
				rows := make([][]string, 0, len(out.PaymentMethods))
				for _, pm := range out.PaymentMethods {
					rows = append(rows, []string{
						strconv.Itoa(int(pm.ID)),
						pm.Name,
						YesNo(pm.Enabled),
						YesNo(pm.InUse),
						strconv.Itoa(int(pm.Order)),
						pm.Icon,
					})
				}
				return p.PrintTable([]string{"ID", "Name", "Enabled", "In Use", "Order", "Icon"}, rows)
			})
		},
	}
}

func newPaymentMethodsAddCmd(app *App) *cobra.Command {
	var (
		name     string
		enabled  bool
		iconURL  string
		iconFile string
	)
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a payment method",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			trimmedName := strings.TrimSpace(name)
			if trimmedName == "" {
				return UsageError("--name is required")
			}
			trimmedIconURL := strings.TrimSpace(iconURL)
			trimmedIconFile := strings.TrimSpace(iconFile)
			if trimmedIconURL != "" && trimmedIconFile != "" {
				return UsageError("cannot specify both --icon-url and --icon-file")
			}
			req := api.PaymentMethodAddRequest{
				Name:     trimmedName,
				IconURL:  trimmedIconURL,
				IconFile: trimmedIconFile,
			}
			if cmd.Flags().Changed("enabled") {
				req.Enabled = &enabled
			}
			resp, err := app.Client().AddPaymentMethod(cmdContext(cmd), req)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "Payment method name (required)")
	f.BoolVar(&enabled, "enabled", true, "Enable payment method")
	f.StringVar(&iconURL, "icon-url", "", "Image URL to fetch as the icon")
	f.StringVar(&iconFile, "icon-file", "", "Local image file to upload as the icon")
	return cmd
}

func newPaymentMethodsEditCmd(app *App) *cobra.Command {
	var (
		name     string
		enabled  bool
		iconURL  string
		iconFile string
	)
	cmd := &cobra.Command{
		Use:   "edit <id>",
		Short: "Edit a payment method",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := ParseIDArg(args[0], "payment method")
			if err != nil {
				return err
			}
			flags := cmd.Flags()
			if flags.Changed("icon-url") && flags.Changed("icon-file") {
				return UsageError("cannot specify both --icon-url and --icon-file")
			}
			req := api.PaymentMethodEditRequest{ID: id}
			changed := false
			if flags.Changed("name") {
				trimmedName := strings.TrimSpace(name)
				if trimmedName == "" {
					return UsageError("--name cannot be empty")
				}
				req.Name = &trimmedName
				changed = true
			}
			if flags.Changed("enabled") {
				req.Enabled = &enabled
				changed = true
			}
			if flags.Changed("icon-url") {
				trimmedIconURL := strings.TrimSpace(iconURL)
				req.IconURL = &trimmedIconURL
				changed = true
			}
			if flags.Changed("icon-file") {
				trimmedIconFile := strings.TrimSpace(iconFile)
				if trimmedIconFile == "" {
					return UsageError("--icon-file cannot be empty")
				}
				req.IconFile = trimmedIconFile
				changed = true
			}
			if !changed {
				return UsageError("at least one field must be specified (--name, --enabled, --icon-url, or --icon-file)")
			}
			resp, err := app.Client().EditPaymentMethod(cmdContext(cmd), req)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "Payment method name")
	f.BoolVar(&enabled, "enabled", true, "Enable or disable payment method")
	f.StringVar(&iconURL, "icon-url", "", "Image URL to fetch as the icon")
	f.StringVar(&iconFile, "icon-file", "", "Local image file to upload as the icon")
	return cmd
}
