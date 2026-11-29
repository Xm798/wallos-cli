package cli

import (
	"runtime"

	"github.com/spf13/cobra"
)

type versionInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Date      string `json:"date"`
	GoVersion string `json:"go_version"`
}

func newVersionCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print wallos CLI version information",
		Args:  cobra.NoArgs,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return app.initPrinterOnly()
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			info := versionInfo{
				Version:   Version,
				Commit:    Commit,
				Date:      Date,
				GoVersion: runtime.Version(),
			}
			printer := app.Printer()
			if printer.IsJSON() {
				return printer.PrintJSON(info)
			}
			return printer.PrintKV([][2]string{
				{"Version", info.Version},
				{"Commit", info.Commit},
				{"Date", info.Date},
				{"Go Version", info.GoVersion},
			})
		},
	}
}
