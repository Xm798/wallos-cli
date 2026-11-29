package cli

import (
	"context"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

type householdFlagValues struct {
	name  string
	email string
}

func (v *householdFlagValues) bind(cmd *cobra.Command, emailUsage string) {
	f := cmd.Flags()
	f.StringVar(&v.name, "name", "", "Household member name (required)")
	f.StringVar(&v.email, "email", "", emailUsage)
}

func (v *householdFlagValues) validate(cmd *cobra.Command) (string, *string, error) {
	name := strings.TrimSpace(v.name)
	if name == "" {
		return "", nil, UsageError("--name is required")
	}
	var email *string
	if cmd.Flags().Changed("email") {
		e := strings.TrimSpace(v.email)
		email = &e
	}
	return name, email, nil
}

func newHouseholdCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "household",
		Aliases: []string{"members", "hh"},
		Short:   "Manage household members",
	}
	cmd.AddCommand(
		newHouseholdListCmd(app),
		newHouseholdAddCmd(app),
		newHouseholdEditCmd(app),
		newDeleteByIDCmd(app, "household member", "Delete a household member", func(ctx context.Context, id int) (*api.Response, error) {
			return app.Client().DeleteHouseholdMember(ctx, id)
		}),
	)
	return cmd
}

func newHouseholdListCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List household members",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().ListHousehold(cmdContext(cmd))
			if err != nil {
				return err
			}
			return renderJSONResponse(app, resp, func(p *output.Printer, out api.HouseholdResponse) error {
				rows := make([][]string, 0, len(out.Household))
				for _, m := range out.Household {
					rows = append(rows, []string{
						strconv.Itoa(int(m.ID)),
						m.Name,
						m.Email,
						YesNo(m.InUse),
					})
				}
				return p.PrintTable([]string{"ID", "Name", "Email", "In Use"}, rows)
			})
		},
	}
}

func newHouseholdAddCmd(app *App) *cobra.Command {
	vals := &householdFlagValues{}
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a household member",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			name, email, err := vals.validate(cmd)
			if err != nil {
				return err
			}
			resp, err := app.Client().AddHouseholdMember(cmdContext(cmd), api.HouseholdAddRequest{
				Name:  name,
				Email: email,
			})
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}
	vals.bind(cmd, "Household member email")
	return cmd
}

func newHouseholdEditCmd(app *App) *cobra.Command {
	vals := &householdFlagValues{}
	cmd := &cobra.Command{
		Use:   "edit <id>",
		Short: "Edit a household member",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := ParseIDArg(args[0], "household member")
			if err != nil {
				return err
			}
			name, email, err := vals.validate(cmd)
			if err != nil {
				return err
			}
			resp, err := app.Client().EditHouseholdMember(cmdContext(cmd), api.HouseholdEditRequest{
				ID:    id,
				Name:  name,
				Email: email,
			})
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}
	vals.bind(cmd, "Household member email (pass \"\" to clear)")
	return cmd
}
