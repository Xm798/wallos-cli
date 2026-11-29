package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/config"
	"github.com/cyrus/wallos-cli/internal/output"
)

// Build metadata injected via ldflags.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// ExitError wraps an error with an explicit CLI exit code.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

// App holds shared runtime flags, IO streams, and lazy helpers for all CLI subcommands.
type App struct {
	Out io.Writer
	Err io.Writer

	ConfigPath string
	Profile    string
	URL        string
	APIKey     string
	Format     string
	JSONFlag   bool
	Timeout    string
	DryRun     bool
	Verbose    bool

	resolved      *config.Resolved
	printer       *output.Printer
	preRunReached bool
}

// NewApp creates an App wired to the given stdout and stderr writers.
func NewApp(out, errOut io.Writer) *App {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}
	return &App{
		Out: out,
		Err: errOut,
	}
}

// Execute constructs the root command, runs it, and returns the process exit code.
func Execute(args []string, out, errOut io.Writer) int {
	app := NewApp(out, errOut)
	cmd := NewRootCmd(app)
	cmd.SetArgs(args)
	cmd.SetOut(app.Out)
	cmd.SetErr(app.Err)

	err := cmd.Execute()
	if err == nil {
		return 0
	}

	p := app.Printer()
	p.PrintError(err)

	var exitErr *ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	if errors.Is(err, api.ErrConfig) || !app.preRunReached {
		return 2
	}
	return 1
}

// NewRootCmd builds the root Cobra command with all persistent flags and subcommands.
func NewRootCmd(app *App) *cobra.Command {
	root := &cobra.Command{
		Use:   "wallos",
		Short: "AI-friendly CLI for the Wallos subscription tracker API",
		Long: `wallos wraps all 24 endpoints of the Wallos v2 API with consistent auth,
encoding, structured errors, multi-profile config, dry-run previews, and
auto-adaptive output (JSON for pipes/AI agents, aligned tables for terminals).`,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return app.initRuntime()
		},
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &ExitError{Code: 2, Err: err}
	})

	pf := root.PersistentFlags()
	pf.StringVar(&app.ConfigPath, "config", "", "Path to config file (default ~/.config/wallos/config.yaml)")
	pf.StringVarP(&app.Profile, "profile", "p", "", "Config profile name (env: WALLOS_PROFILE)")
	pf.StringVar(&app.URL, "url", "", "Wallos server base URL (env: WALLOS_URL)")
	pf.StringVar(&app.APIKey, "api-key", "", "Wallos API key (env: WALLOS_API_KEY)")
	pf.StringVarP(&app.Format, "format", "f", "", "Output format: auto, json, table (env: WALLOS_FORMAT)")
	pf.BoolVar(&app.JSONFlag, "json", false, "Shorthand for --format json")
	pf.StringVar(&app.Timeout, "timeout", "", "HTTP request timeout, e.g. 30s (env: WALLOS_TIMEOUT)")
	pf.BoolVar(&app.DryRun, "dry-run", false, "Preview request details without sending it")
	pf.BoolVarP(&app.Verbose, "verbose", "v", false, "Log HTTP request/response summary to stderr")

	registerSubcommands(root, app)
	return root
}

func (a *App) configFilePath() (string, error) {
	if strings.TrimSpace(a.ConfigPath) != "" {
		return a.ConfigPath, nil
	}
	return config.DefaultPath()
}

func (a *App) initPrinterOnly() error {
	a.preRunReached = true
	reqFormat := a.Format
	if a.JSONFlag {
		reqFormat = string(output.FormatJSON)
	}
	fmtMode, err := output.ResolveFormat(reqFormat, a.Out)
	if err != nil {
		return &ExitError{Code: 2, Err: err}
	}
	a.printer = output.New(a.Out, a.Err, fmtMode)
	return nil
}

func (a *App) resolveConfig(cfg *config.File) (config.Resolved, error) {
	reqFormat := a.Format
	if a.JSONFlag {
		reqFormat = string(output.FormatJSON)
	}
	res, err := config.Resolve(cfg, config.ResolveOptions{
		Profile: a.Profile,
		URL:     a.URL,
		APIKey:  a.APIKey,
		Format:  reqFormat,
		Timeout: a.Timeout,
	})
	if err != nil {
		return config.Resolved{}, &ExitError{Code: 2, Err: err}
	}
	return res, nil
}

func (a *App) initRuntime() error {
	a.preRunReached = true
	cfgPath, err := a.configFilePath()
	if err != nil {
		return &ExitError{Code: 2, Err: err}
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return &ExitError{Code: 2, Err: err}
	}
	res, err := a.resolveConfig(cfg)
	if err != nil {
		return err
	}

	fmtMode, err := output.ResolveFormat(res.Format, a.Out)
	if err != nil {
		return &ExitError{Code: 2, Err: err}
	}

	a.resolved = &res
	a.printer = output.New(a.Out, a.Err, fmtMode)
	return nil
}

// Printer returns the initialized Printer (falling back to auto-detected format if called early).
func (a *App) Printer() *output.Printer {
	if a.printer != nil {
		return a.printer
	}
	f := output.FormatAuto
	if a.JSONFlag || strings.EqualFold(a.Format, "json") {
		f = output.FormatJSON
	} else if strings.EqualFold(a.Format, "table") {
		f = output.FormatTable
	}
	return output.New(a.Out, a.Err, f)
}

// Resolved returns the effective resolved configuration.
func (a *App) Resolved() config.Resolved {
	if a.resolved != nil {
		return *a.resolved
	}
	return config.Resolved{
		URL:     strings.TrimRight(a.URL, "/"),
		APIKey:  a.APIKey,
		Format:  "auto",
		Timeout: config.DefaultTimeout,
	}
}

// Client constructs an API client using the resolved runtime config and global flags.
func (a *App) Client() *api.Client {
	r := a.Resolved()
	c := api.NewClient(r.URL, r.APIKey, r.Timeout)
	c.DryRun = a.DryRun
	c.Verbose = a.Verbose
	c.LogWriter = a.Err
	c.UserAgent = "wallos-cli/" + Version
	return c
}

// Context returns a command context or context.Background().
func cmdContext(cmd *cobra.Command) context.Context {
	if cmd != nil && cmd.Context() != nil {
		return cmd.Context()
	}
	return context.Background()
}

// RenderResponse renders either a dry-run preview, lossless JSON, or calls renderTable in table mode.
func (a *App) RenderResponse(resp *api.Response, renderTable func(p *output.Printer) error) error {
	p := a.Printer()
	if resp.DryRun != nil {
		if p.IsJSON() {
			return p.PrintJSON(resp.DryRun)
		}
		pairs := [][2]string{
			{"Dry Run", "true"},
			{"Method", resp.DryRun.Method},
			{"URL", resp.DryRun.URL},
		}
		if resp.DryRun.ContentType != "" {
			pairs = append(pairs, [2]string{"Content-Type", resp.DryRun.ContentType})
		}
		if resp.DryRun.Body != nil {
			b, _ := json.Marshal(resp.DryRun.Body)
			pairs = append(pairs, [2]string{"Body", string(b)})
		}
		if len(resp.DryRun.Files) > 0 {
			b, _ := json.Marshal(resp.DryRun.Files)
			pairs = append(pairs, [2]string{"Files", string(b)})
		}
		return p.PrintKV(pairs)
	}
	if p.IsJSON() || renderTable == nil {
		return p.PrintRawJSON(resp.Raw)
	}
	return renderTable(p)
}

// renderJSONResponse decodes resp.Raw into T for table rendering, falling back to lossless JSON.
func renderJSONResponse[T any](app *App, resp *api.Response, renderTable func(p *output.Printer, data T) error) error {
	return app.RenderResponse(resp, func(p *output.Printer) error {
		var data T
		if err := json.Unmarshal(resp.Raw, &data); err != nil {
			return p.PrintRawJSON(resp.Raw)
		}
		return renderTable(p, data)
	})
}

// writeBinaryResponse writes a binary response to outputPath (printing a summary) or directly to stdout.
func (a *App) writeBinaryResponse(outputPath string, resp *api.Response) error {
	if resp.DryRun != nil {
		return a.RenderResponse(resp, nil)
	}
	trimmed := strings.TrimSpace(outputPath)
	if trimmed != "" {
		if err := os.WriteFile(trimmed, resp.Bytes, 0o644); err != nil {
			return fmt.Errorf("write output file %q: %w", trimmed, err)
		}
		p := a.Printer()
		if p.IsJSON() {
			return p.PrintJSON(map[string]any{
				"success": true,
				"output":  trimmed,
				"bytes":   len(resp.Bytes),
			})
		}
		return p.PrintKV([][2]string{
			{"Output", trimmed},
			{"Bytes", strconv.Itoa(len(resp.Bytes))},
		})
	}
	_, err := a.Out.Write(resp.Bytes)
	return err
}

func newDeleteByIDCmd(app *App, resource, short string, deleteFn func(context.Context, int) (*api.Response, error)) *cobra.Command {
	return &cobra.Command{
		Use:     "delete <id>",
		Aliases: []string{"rm"},
		Short:   short,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := ParseIDArg(args[0], resource)
			if err != nil {
				return err
			}
			resp, err := deleteFn(cmdContext(cmd), id)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}
}

// RenderMutation renders a standard Wallos mutation response (success/title/message/id).
func (a *App) RenderMutation(resp *api.Response) error {
	return renderJSONResponse(a, resp, func(p *output.Printer, m api.MutationResponse) error {
		pairs := [][2]string{
			{"Success", strconv.FormatBool(m.Success)},
		}
		if m.Title != "" {
			pairs = append(pairs, [2]string{"Title", m.Title})
		}
		if m.Message != "" {
			pairs = append(pairs, [2]string{"Message", m.Message})
		}
		if m.SubscriptionID > 0 {
			pairs = append(pairs, [2]string{"Subscription ID", strconv.Itoa(int(m.SubscriptionID))})
		}
		if m.CategoryID > 0 {
			pairs = append(pairs, [2]string{"Category ID", strconv.Itoa(int(m.CategoryID))})
		}
		if m.CurrencyID > 0 {
			pairs = append(pairs, [2]string{"Currency ID", strconv.Itoa(int(m.CurrencyID))})
		}
		if m.PaymentID > 0 {
			pairs = append(pairs, [2]string{"Payment ID", strconv.Itoa(int(m.PaymentID))})
		}
		if m.MemberID > 0 {
			pairs = append(pairs, [2]string{"Member ID", strconv.Itoa(int(m.MemberID))})
		}
		if len(m.Notes) > 0 {
			pairs = append(pairs, [2]string{"Notes", strings.Join(m.Notes, "; ")})
		}
		return p.PrintKV(pairs)
	})
}

// UsageError wraps a validation/argument error with exit code 2.
func UsageError(format string, args ...any) error {
	return &ExitError{Code: 2, Err: fmt.Errorf(format, args...)}
}

// ParseIDArg parses a positive integer resource ID from positional argument 0.
func ParseIDArg(arg string, resource string) (int, error) {
	id, err := strconv.Atoi(strings.TrimSpace(arg))
	if err != nil || id <= 0 {
		return 0, UsageError("invalid %s ID %q: must be a positive integer", resource, arg)
	}
	return id, nil
}

// ParseCycle maps human-friendly cycle aliases (days|daily|1, weeks|weekly|2, months|monthly|3, years|yearly|4) to Wallos cycle integers (1..4).
func ParseCycle(v string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "day", "days", "daily":
		return 1, nil
	case "2", "week", "weeks", "weekly":
		return 2, nil
	case "3", "month", "months", "monthly":
		return 3, nil
	case "4", "year", "years", "yearly", "annual", "annually":
		return 4, nil
	default:
		return 0, UsageError("invalid cycle %q: use days|weeks|months|years (or daily|weekly|monthly|yearly or 1..4)", v)
	}
}

// ParseState maps subscription state filters (active|0, inactive|1) to Wallos state query values ("0" or "1").
func ParseState(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "0", "active", "enabled":
		return "0", nil
	case "1", "inactive", "disabled", "canceled", "cancelled":
		return "1", nil
	default:
		return "", UsageError("invalid state %q: use active|inactive (or 0|1)", v)
	}
}

// ParseDarkTheme maps theme aliases (light|0, dark|1, auto|2) to Wallos integer values.
func ParseDarkTheme(v string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "0", "light":
		return 0, nil
	case "1", "dark":
		return 1, nil
	case "2", "auto", "system":
		return 2, nil
	default:
		return 0, UsageError("invalid dark-theme %q: use light|dark|auto (or 0|1|2)", v)
	}
}

// ParseFixerProvider maps Fixer provider names (fixer|0, apilayer|1) to Wallos integer values.
func ParseFixerProvider(v string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "0", "fixer", "fixer.io":
		return 0, nil
	case "1", "apilayer", "apilayer.com":
		return 1, nil
	default:
		return 0, UsageError("invalid provider %q: use fixer|apilayer (or 0|1)", v)
	}
}

// YesNo formats a FlexBool for human-readable tables.
func YesNo(b api.FlexBool) string {
	if b {
		return "yes"
	}
	return "no"
}
