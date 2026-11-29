package cli

import (
	"context"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

type currencyFlagValues struct {
	name   string
	symbol string
	code   string
	rate   float64
}

func (v *currencyFlagValues) bind(cmd *cobra.Command, rateUsage string) {
	f := cmd.Flags()
	f.StringVar(&v.name, "name", "", "Currency name (e.g. US Dollar)")
	f.StringVar(&v.symbol, "symbol", "", "Currency symbol (e.g. $)")
	f.StringVar(&v.code, "code", "", "3-letter currency code (e.g. USD)")
	f.Float64Var(&v.rate, "rate", 0, rateUsage)
}

func (v *currencyFlagValues) validate(cmd *cobra.Command) (name, symbol, code string, rate *float64, err error) {
	name = strings.TrimSpace(v.name)
	symbol = strings.TrimSpace(v.symbol)
	code = strings.TrimSpace(v.code)
	if name == "" {
		return "", "", "", nil, UsageError("--name is required")
	}
	if symbol == "" {
		return "", "", "", nil, UsageError("--symbol is required")
	}
	if code == "" {
		return "", "", "", nil, UsageError("--code is required")
	}
	if cmd.Flags().Changed("rate") {
		if v.rate <= 0 {
			return "", "", "", nil, UsageError("--rate must be positive")
		}
		rate = &v.rate
	}
	return name, symbol, code, rate, nil
}

func newCurrenciesCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "currencies",
		Aliases: []string{"cur", "currency"},
		Short:   "Manage currencies and exchange rates",
	}

	cmd.AddCommand(
		newCurrenciesListCmd(app),
		newCurrenciesAddCmd(app),
		newCurrenciesEditCmd(app),
		newDeleteByIDCmd(app, "currency", "Delete a currency by ID", func(ctx context.Context, id int) (*api.Response, error) {
			return app.Client().DeleteCurrency(ctx, id)
		}),
	)
	return cmd
}

func newCurrenciesListCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List all currencies",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().ListCurrencies(cmdContext(cmd))
			if err != nil {
				return err
			}
			return renderJSONResponse(app, resp, func(p *output.Printer, data api.CurrenciesResponse) error {
				rows := make([][]string, 0, len(data.Currencies))
				for _, c := range data.Currencies {
					rows = append(rows, []string{
						strconv.Itoa(int(c.ID)),
						c.Code,
						c.Symbol,
						c.Name,
						strconv.FormatFloat(float64(c.Rate), 'f', 4, 64),
						YesNo(api.FlexBool(c.ID == data.MainCurrency)),
						YesNo(c.InUse),
					})
				}
				return p.PrintTable([]string{"ID", "CODE", "SYMBOL", "NAME", "RATE", "MAIN", "IN USE"}, rows)
			})
		},
	}
}

func newCurrenciesAddCmd(app *App) *cobra.Command {
	vals := &currencyFlagValues{}

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a new currency",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			name, symbol, code, rate, err := vals.validate(cmd)
			if err != nil {
				return err
			}

			resp, err := app.Client().AddCurrency(cmdContext(cmd), name, symbol, code, rate)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	vals.bind(cmd, "Exchange rate (optional; defaults to 1.0 on server)")
	return cmd
}

func newCurrenciesEditCmd(app *App) *cobra.Command {
	vals := &currencyFlagValues{}

	cmd := &cobra.Command{
		Use:   "edit <id>",
		Short: "Edit an existing currency",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := ParseIDArg(args[0], "currency")
			if err != nil {
				return err
			}

			name, symbol, code, rate, err := vals.validate(cmd)
			if err != nil {
				return err
			}

			resp, err := app.Client().EditCurrency(cmdContext(cmd), id, name, symbol, code, rate)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	vals.bind(cmd, "Exchange rate (optional; only sent when explicitly provided)")
	return cmd
}
