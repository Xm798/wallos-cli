package cli

import (
	"context"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

func newCategoriesCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "categories",
		Aliases: []string{"cat", "cats"},
		Short:   "Manage subscription categories",
	}

	cmd.AddCommand(
		newCategoriesListCmd(app),
		newCategoriesAddCmd(app),
		newCategoriesEditCmd(app),
		newDeleteByIDCmd(app, "category", "Delete a category by ID", func(ctx context.Context, id int) (*api.Response, error) {
			return app.Client().DeleteCategory(ctx, id)
		}),
	)
	return cmd
}

func newCategoriesListCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List all categories",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().ListCategories(cmdContext(cmd))
			if err != nil {
				return err
			}
			return renderJSONResponse(app, resp, func(p *output.Printer, data api.CategoriesResponse) error {
				rows := make([][]string, 0, len(data.Categories))
				for _, c := range data.Categories {
					rows = append(rows, []string{
						strconv.Itoa(int(c.ID)),
						c.Name,
						strconv.Itoa(int(c.Order)),
						YesNo(c.InUse),
					})
				}
				return p.PrintTable([]string{"ID", "NAME", "ORDER", "IN USE"}, rows)
			})
		},
	}
}

func resolveCategoryName(cmd *cobra.Command, flagName string, positional []string) (string, error) {
	if cmd.Flags().Changed("name") && len(positional) > 0 {
		return "", UsageError("specify category name via --name or positional argument, not both")
	}
	name := flagName
	if !cmd.Flags().Changed("name") && len(positional) > 0 {
		name = positional[0]
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", UsageError("--name is required")
	}
	return name, nil
}

func newCategoriesAddCmd(app *App) *cobra.Command {
	var name string

	cmd := &cobra.Command{
		Use:   "add [name]",
		Short: "Add a new category",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolved, err := resolveCategoryName(cmd, name, args)
			if err != nil {
				return err
			}

			resp, err := app.Client().AddCategory(cmdContext(cmd), resolved)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "Category name")
	return cmd
}

func newCategoriesEditCmd(app *App) *cobra.Command {
	var name string

	cmd := &cobra.Command{
		Use:   "edit <id> [name]",
		Short: "Rename an existing category",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := ParseIDArg(args[0], "category")
			if err != nil {
				return err
			}
			resolved, err := resolveCategoryName(cmd, name, args[1:])
			if err != nil {
				return err
			}

			resp, err := app.Client().EditCategory(cmdContext(cmd), id, resolved)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "New category name")
	return cmd
}
