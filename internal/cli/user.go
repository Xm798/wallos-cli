package cli

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

func newUserCmd(app *App) *cobra.Command {
	runGet := func(cmd *cobra.Command, args []string) error {
		resp, err := app.Client().GetUser(cmdContext(cmd))
		if err != nil {
			return err
		}
		return renderJSONResponse(app, resp, func(p *output.Printer, res api.UserResponse) error {
			u := res.User
			pairs := [][2]string{
				{"ID", strconv.Itoa(int(u.ID))},
				{"Username", u.Username},
			}
			if fullName := strings.TrimSpace(u.Firstname + " " + u.Lastname); fullName != "" {
				pairs = append(pairs, [2]string{"Name", fullName})
			}
			pairs = append(pairs,
				[2]string{"Email", u.Email},
				[2]string{"Main Currency ID", strconv.Itoa(int(u.MainCurrency))},
				[2]string{"Language", u.Language},
				[2]string{"Budget", strconv.FormatFloat(float64(u.Budget), 'f', -1, 64)},
				[2]string{"TOTP Enabled", YesNo(u.TOTPEnabled)},
			)
			if u.Avatar != "" {
				pairs = append(pairs, [2]string{"Avatar", u.Avatar})
			}
			return p.PrintKV(pairs)
		})
	}

	cmd := &cobra.Command{
		Use:     "user",
		Aliases: []string{"me"},
		Short:   "Inspect authenticated user profile",
		Args:    cobra.NoArgs,
		RunE:    runGet,
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "get",
		Short: "Get authenticated user profile",
		Args:  cobra.NoArgs,
		RunE:  runGet,
	})

	return cmd
}
