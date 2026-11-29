package cli

import "github.com/spf13/cobra"

func registerSubcommands(root *cobra.Command, app *App) {
	root.AddCommand(
		newConfigCmd(app),
		newSubscriptionsCmd(app),
		newCategoriesCmd(app),
		newCurrenciesCmd(app),
		newPaymentMethodsCmd(app),
		newHouseholdCmd(app),
		newSettingsCmd(app),
		newFixerCmd(app),
		newNotificationsCmd(app),
		newUserCmd(app),
		newAdminCmd(app),
		newRawCmd(app),
		newVersionCmd(app),
	)
}
