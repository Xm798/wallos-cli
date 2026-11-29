package cli

import (
	"strconv"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

func newNotificationsCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "notifications",
		Aliases: []string{"notif", "notify"},
		Short:   "Inspect notification settings",
	}

	cmd.AddCommand(newNotificationsGetCmd(app))
	return cmd
}

func newNotificationsGetCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Get notification settings and channel status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().GetNotificationSettings(cmdContext(cmd))
			if err != nil {
				return err
			}
			return renderJSONResponse(app, resp, func(p *output.Printer, res api.NotificationsResponse) error {
				ns := res.NotificationSettings
				return p.PrintKV([][2]string{
					{"ID", strconv.Itoa(int(ns.ID))},
					{"Days Before", strconv.Itoa(int(ns.Days))},
					{"Email", formatNotificationChannel(ns.Email)},
					{"Discord", formatNotificationChannel(ns.Discord)},
					{"Gotify", formatNotificationChannel(ns.Gotify)},
					{"Ntfy", formatNotificationChannel(ns.Ntfy)},
					{"Pushover", formatNotificationChannel(ns.Pushover)},
					{"Telegram", formatNotificationChannel(ns.Telegram)},
					{"Webhook", formatNotificationChannel(ns.Webhook)},
					{"Serverchan", formatNotificationChannel(ns.Serverchan)},
				})
			})
		},
	}
}

func formatNotificationChannel(ch api.FlexObject[api.NotificationChannel]) string {
	if ch.Value == nil {
		return "not configured"
	}
	if ch.Value.Enabled {
		return "enabled"
	}
	return "disabled"
}
