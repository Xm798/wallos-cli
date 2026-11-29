package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

type subscriptionFlagValues struct {
	name                      string
	price                     float64
	currencyID                int
	frequency                 int
	cycle                     string
	nextPayment               string
	startDate                 string
	autoRenew                 bool
	paymentMethodID           int
	payerUserID               int
	categoryID                int
	notes                     string
	url                       string
	logoURL                   string
	logoFile                  string
	notify                    bool
	notifyDaysBefore          int
	inactive                  bool
	cancellationDate          string
	replacementSubscriptionID int
}

func newSubscriptionsCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "subscriptions",
		Aliases: []string{"sub", "subs"},
		Short:   "Manage subscriptions, monthly cost, and iCal feed",
	}

	cmd.AddCommand(
		newSubscriptionsListCmd(app),
		newSubscriptionsGetCmd(app),
		newSubscriptionsAddCmd(app),
		newSubscriptionsEditCmd(app),
		newDeleteByIDCmd(app, "subscription", "Delete a subscription by ID", func(ctx context.Context, id int) (*api.Response, error) {
			return app.Client().DeleteSubscription(ctx, id)
		}),
		newSubscriptionsCostCmd(app),
		newSubscriptionsICalCmd(app),
	)
	return cmd
}

func newSubscriptionsListCmd(app *App) *cobra.Command {
	var (
		member           string
		category         int
		paymentMethod    int
		state            string
		disabledToBottom bool
		sortBy           string
		convertCurrency  bool
	)

	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List subscriptions with optional filters",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			trimmedSort := strings.TrimSpace(sortBy)
			if trimmedSort != "" {
				switch trimmedSort {
				case "name", "id", "next_payment", "price", "payer_user_id", "category_id", "payment_method_id", "inactive", "alphanumeric":
				default:
					return UsageError("invalid --sort %q: must be one of name, id, next_payment, price, payer_user_id, category_id, payment_method_id, inactive, alphanumeric", sortBy)
				}
			}
			opts := api.ListSubscriptionsOptions{
				Member: strings.TrimSpace(member),
				Sort:   trimmedSort,
			}
			if cmd.Flags().Changed("category") {
				if category <= 0 {
					return UsageError("--category must be a positive integer")
				}
				opts.Category = category
			}
			if cmd.Flags().Changed("payment-method") {
				if paymentMethod <= 0 {
					return UsageError("--payment-method must be a positive integer")
				}
				opts.PaymentMethod = paymentMethod
			}
			if strings.TrimSpace(state) != "" {
				parsed, err := ParseState(state)
				if err != nil {
					return err
				}
				opts.State = parsed
			}
			if cmd.Flags().Changed("disabled-to-bottom") {
				opts.DisabledToBottom = &disabledToBottom
			}
			if cmd.Flags().Changed("convert-currency") {
				opts.ConvertCurrency = &convertCurrency
			}

			resp, err := app.Client().ListSubscriptions(cmdContext(cmd), opts)
			if err != nil {
				return err
			}

			return renderJSONResponse(app, resp, func(p *output.Printer, data api.SubscriptionsResponse) error {
				rows := make([][]string, 0, len(data.Subscriptions))
				for _, s := range data.Subscriptions {
					st := "active"
					if s.Inactive {
						st = "inactive"
					}
					cat := s.CategoryName
					if cat == "" && s.CategoryID > 0 {
						cat = strconv.Itoa(int(s.CategoryID))
					}
					pm := s.PaymentMethodName
					if pm == "" && s.PaymentMethodID > 0 {
						pm = strconv.Itoa(int(s.PaymentMethodID))
					}
					payer := s.PayerUserName
					if payer == "" && s.PayerUserID > 0 {
						payer = strconv.Itoa(int(s.PayerUserID))
					}
					rows = append(rows, []string{
						strconv.Itoa(int(s.ID)),
						s.Name,
						fmt.Sprintf("%.2f", float64(s.Price)),
						s.CycleLabel(),
						s.NextPayment,
						cat,
						pm,
						payer,
						st,
					})
				}
				return p.PrintTable(
					[]string{"ID", "NAME", "PRICE", "CYCLE", "NEXT PAYMENT", "CATEGORY", "PAYMENT METHOD", "PAYER", "STATE"},
					rows,
				)
			})
		},
	}

	f := cmd.Flags()
	f.StringVar(&member, "member", "", "Comma-separated member IDs to filter")
	f.IntVar(&category, "category", 0, "Filter by category ID")
	f.IntVar(&paymentMethod, "payment-method", 0, "Filter by payment method ID")
	f.StringVar(&state, "state", "", "Filter by state: active|inactive (or 0|1)")
	f.BoolVar(&disabledToBottom, "disabled-to-bottom", false, "Sort inactive subscriptions to the bottom")
	f.StringVar(&sortBy, "sort", "", "Sort order (name, id, next_payment, price, payer_user_id, category_id, payment_method_id, inactive, alphanumeric)")
	f.BoolVar(&convertCurrency, "convert-currency", false, "Convert prices to main currency")
	return cmd
}

func newSubscriptionsGetCmd(app *App) *cobra.Command {
	var convertCurrency bool

	cmd := &cobra.Command{
		Use:   "get <id>",
		Short: "Get details for a single subscription",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := ParseIDArg(args[0], "subscription")
			if err != nil {
				return err
			}
			var convertPtr *bool
			if cmd.Flags().Changed("convert-currency") {
				convertPtr = &convertCurrency
			}

			resp, err := app.Client().GetSubscription(cmdContext(cmd), id, convertPtr)
			if err != nil {
				return err
			}

			return renderJSONResponse(app, resp, func(p *output.Printer, data api.SubscriptionResponse) error {
				s := data.Subscription
				st := "active"
				if s.Inactive {
					st = "inactive"
				}
				pairs := [][2]string{
					{"ID", strconv.Itoa(int(s.ID))},
					{"Name", s.Name},
					{"Price", fmt.Sprintf("%.2f", float64(s.Price))},
					{"Currency ID", strconv.Itoa(int(s.CurrencyID))},
					{"Cycle", s.CycleLabel()},
					{"Next Payment", s.NextPayment},
				}
				if s.StartDate != "" {
					pairs = append(pairs, [2]string{"Start Date", s.StartDate})
				}
				pairs = append(pairs,
					[2]string{"Auto Renew", YesNo(s.AutoRenew)},
					[2]string{"State", st},
					[2]string{"Category", formatSubNamedID(s.CategoryName, int(s.CategoryID))},
					[2]string{"Payment Method", formatSubNamedID(s.PaymentMethodName, int(s.PaymentMethodID))},
					[2]string{"Payer", formatSubNamedID(s.PayerUserName, int(s.PayerUserID))},
					[2]string{"Notify", YesNo(s.Notify)},
				)
				if s.Notify || s.NotifyDaysBefore > 0 {
					pairs = append(pairs, [2]string{"Notify Days Before", strconv.Itoa(int(s.NotifyDaysBefore))})
				}
				if s.URL != "" {
					pairs = append(pairs, [2]string{"URL", s.URL})
				}
				if s.Logo != "" {
					pairs = append(pairs, [2]string{"Logo", s.Logo})
				}
				if cancelDate := s.EffectiveCancellationDate(); cancelDate != "" {
					pairs = append(pairs, [2]string{"Cancellation Date", cancelDate})
				}
				if s.Notes != "" {
					pairs = append(pairs, [2]string{"Notes", s.Notes})
				}
				return p.PrintKV(pairs)
			})
		},
	}

	cmd.Flags().BoolVar(&convertCurrency, "convert-currency", false, "Convert price to main currency")
	return cmd
}

func newSubscriptionsAddCmd(app *App) *cobra.Command {
	vals := &subscriptionFlagValues{frequency: 1}

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a new subscription",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var req api.SetSubscriptionRequest
			if _, err := applySubscriptionWriteFlags(cmd, vals, &req); err != nil {
				return err
			}
			if req.Name == nil {
				return UsageError("--name is required")
			}
			if req.Price == nil {
				return UsageError("--price is required")
			}
			if req.CurrencyID == nil {
				return UsageError("--currency-id must be a positive integer")
			}
			if req.Frequency == nil {
				defaultFreq := 1
				req.Frequency = &defaultFreq
			}
			if req.Cycle == nil {
				return UsageError("--cycle is required")
			}
			if req.NextPayment == nil {
				return UsageError("--next-payment is required (YYYY-MM-DD)")
			}

			resp, err := app.Client().AddSubscription(cmdContext(cmd), req)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	bindSubscriptionWriteFlags(cmd, vals, 1)
	return cmd
}

func newSubscriptionsEditCmd(app *App) *cobra.Command {
	vals := &subscriptionFlagValues{}

	cmd := &cobra.Command{
		Use:   "edit <id>",
		Short: "Edit an existing subscription (only specified flags are sent)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := ParseIDArg(args[0], "subscription")
			if err != nil {
				return err
			}

			var req api.SetSubscriptionRequest
			changed, err := applySubscriptionWriteFlags(cmd, vals, &req)
			if err != nil {
				return err
			}
			if changed == 0 {
				return UsageError("at least one field flag must be specified to edit a subscription")
			}

			resp, err := app.Client().EditSubscription(cmdContext(cmd), id, req)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	bindSubscriptionWriteFlags(cmd, vals, 0)
	return cmd
}

func newSubscriptionsCostCmd(app *App) *cobra.Command {
	var (
		month int
		year  int
	)

	cmd := &cobra.Command{
		Use:   "cost",
		Short: "Get total monthly subscription cost for a month and year",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			m, y := month, year
			if !cmd.Flags().Changed("month") || !cmd.Flags().Changed("year") {
				now := time.Now()
				if !cmd.Flags().Changed("month") {
					m = int(now.Month())
				}
				if !cmd.Flags().Changed("year") {
					y = now.Year()
				}
			}
			if m < 1 || m > 12 {
				return UsageError("--month must be between 1 and 12")
			}
			if y <= 0 {
				return UsageError("--year must be a positive integer")
			}

			resp, err := app.Client().GetMonthlyCost(cmdContext(cmd), m, y)
			if err != nil {
				return err
			}

			return renderJSONResponse(app, resp, func(p *output.Printer, data api.MonthlyCostResponse) error {
				period := data.Title
				if period == "" {
					period = fmt.Sprintf("%04d-%02d", y, m)
				}
				pairs := [][2]string{
					{"Period", period},
					{"Monthly Cost", fmt.Sprintf("%.2f", float64(data.MonthlyCost))},
				}
				if data.LocalizedMonthlyCost != "" {
					pairs = append(pairs, [2]string{"Localized Cost", data.LocalizedMonthlyCost})
				}
				if data.CurrencyCode != "" || data.CurrencySymbol != "" {
					curr := strings.TrimSpace(fmt.Sprintf("%s %s", data.CurrencyCode, data.CurrencySymbol))
					pairs = append(pairs, [2]string{"Currency", curr})
				}
				if len(data.Notes) > 0 {
					pairs = append(pairs, [2]string{"Notes", strings.Join(data.Notes, "; ")})
				}
				return p.PrintKV(pairs)
			})
		},
	}

	cmd.Flags().IntVar(&month, "month", 0, "Month number 1..12 (default: current month)")
	cmd.Flags().IntVar(&year, "year", 0, "Year (default: current year)")
	return cmd
}

func newSubscriptionsICalCmd(app *App) *cobra.Command {
	var (
		convertCurrency bool
		outputPath      string
	)

	cmd := &cobra.Command{
		Use:   "ical",
		Short: "Download the iCal (.ics) feed for active subscriptions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var convertPtr *bool
			if cmd.Flags().Changed("convert-currency") {
				convertPtr = &convertCurrency
			}

			resp, err := app.Client().GetICalFeed(cmdContext(cmd), convertPtr)
			if err != nil {
				return err
			}
			return app.writeBinaryResponse(outputPath, resp)
		},
	}

	cmd.Flags().BoolVar(&convertCurrency, "convert-currency", false, "Convert prices to main currency in event descriptions")
	cmd.Flags().StringVarP(&outputPath, "output", "o", "", "Write .ics feed to a file instead of stdout")
	return cmd
}

func bindSubscriptionWriteFlags(cmd *cobra.Command, v *subscriptionFlagValues, defaultFreq int) {
	f := cmd.Flags()
	f.StringVar(&v.name, "name", "", "Subscription name")
	f.Float64Var(&v.price, "price", 0, "Subscription price")
	f.IntVar(&v.currencyID, "currency-id", 0, "Currency ID")
	f.IntVar(&v.frequency, "frequency", defaultFreq, "Billing frequency (e.g. 1)")
	f.StringVar(&v.cycle, "cycle", "", "Billing cycle: days|weeks|months|years (or daily|weekly|monthly|yearly or 1..4)")
	f.StringVar(&v.nextPayment, "next-payment", "", "Next payment date (YYYY-MM-DD)")
	f.StringVar(&v.startDate, "start-date", "", "Start date (YYYY-MM-DD)")
	f.BoolVar(&v.autoRenew, "auto-renew", true, "Enable auto-renew")
	f.IntVar(&v.paymentMethodID, "payment-method-id", 0, "Payment method ID")
	f.IntVar(&v.payerUserID, "payer-user-id", 0, "Household member ID of the payer")
	f.IntVar(&v.categoryID, "category-id", 0, "Category ID")
	f.StringVar(&v.notes, "notes", "", "Custom notes")
	f.StringVar(&v.url, "site-url", "", "Subscription service URL")
	f.StringVar(&v.logoURL, "logo-url", "", "Image URL to download as the logo")
	f.StringVar(&v.logoFile, "logo-file", "", "Path to a local image file to upload as the logo")
	f.BoolVar(&v.notify, "notify", false, "Enable payment notifications")
	f.IntVar(&v.notifyDaysBefore, "notify-days-before", 0, "Days before next payment to notify")
	f.BoolVar(&v.inactive, "inactive", false, "Mark subscription as inactive/canceled")
	f.StringVar(&v.cancellationDate, "cancellation-date", "", "Cancellation date (YYYY-MM-DD)")
	f.IntVar(&v.replacementSubscriptionID, "replacement-subscription-id", 0, "Replacement subscription ID")
}

func applySubscriptionWriteFlags(cmd *cobra.Command, v *subscriptionFlagValues, req *api.SetSubscriptionRequest) (int, error) {
	flags := cmd.Flags()
	changed := 0

	if flags.Changed("name") {
		name := strings.TrimSpace(v.name)
		if name == "" {
			return 0, UsageError("--name cannot be empty")
		}
		req.Name = &name
		changed++
	}
	if flags.Changed("price") {
		if v.price < 0 {
			return 0, UsageError("--price must be non-negative")
		}
		req.Price = &v.price
		changed++
	}
	if flags.Changed("currency-id") {
		if v.currencyID <= 0 {
			return 0, UsageError("--currency-id must be a positive integer")
		}
		req.CurrencyID = &v.currencyID
		changed++
	}
	if flags.Changed("frequency") {
		if v.frequency <= 0 {
			return 0, UsageError("--frequency must be a positive integer")
		}
		req.Frequency = &v.frequency
		changed++
	}
	if flags.Changed("cycle") {
		cycleInt, err := ParseCycle(v.cycle)
		if err != nil {
			return 0, err
		}
		req.Cycle = &cycleInt
		changed++
	}
	if flags.Changed("next-payment") {
		np := strings.TrimSpace(v.nextPayment)
		if np == "" {
			return 0, UsageError("--next-payment cannot be empty")
		}
		req.NextPayment = &np
		changed++
	}
	if flags.Changed("start-date") {
		sd := strings.TrimSpace(v.startDate)
		req.StartDate = &sd
		changed++
	}
	if flags.Changed("auto-renew") {
		req.AutoRenew = &v.autoRenew
		changed++
	}
	if flags.Changed("payment-method-id") {
		if v.paymentMethodID <= 0 {
			return 0, UsageError("--payment-method-id must be a positive integer")
		}
		req.PaymentMethodID = &v.paymentMethodID
		changed++
	}
	if flags.Changed("payer-user-id") {
		if v.payerUserID <= 0 {
			return 0, UsageError("--payer-user-id must be a positive integer")
		}
		req.PayerUserID = &v.payerUserID
		changed++
	}
	if flags.Changed("category-id") {
		if v.categoryID <= 0 {
			return 0, UsageError("--category-id must be a positive integer")
		}
		req.CategoryID = &v.categoryID
		changed++
	}
	if flags.Changed("notes") {
		req.Notes = &v.notes
		changed++
	}
	if flags.Changed("site-url") {
		u := strings.TrimSpace(v.url)
		req.URL = &u
		changed++
	}
	if flags.Changed("logo-url") && flags.Changed("logo-file") {
		return 0, UsageError("cannot specify both --logo-url and --logo-file")
	}
	if flags.Changed("logo-url") {
		lu := strings.TrimSpace(v.logoURL)
		req.LogoURL = &lu
		changed++
	}
	if flags.Changed("logo-file") {
		lf := strings.TrimSpace(v.logoFile)
		if lf == "" {
			return 0, UsageError("--logo-file cannot be empty")
		}
		req.LogoFile = lf
		changed++
	}
	if flags.Changed("notify") {
		req.Notify = &v.notify
		changed++
	}
	if flags.Changed("notify-days-before") {
		if v.notifyDaysBefore < 0 {
			return 0, UsageError("--notify-days-before must be non-negative")
		}
		req.NotifyDaysBefore = &v.notifyDaysBefore
		changed++
	}
	if flags.Changed("inactive") {
		req.Inactive = &v.inactive
		changed++
	}
	if flags.Changed("cancellation-date") {
		cd := strings.TrimSpace(v.cancellationDate)
		req.CancellationDate = &cd
		changed++
	}
	if flags.Changed("replacement-subscription-id") {
		if v.replacementSubscriptionID < 0 {
			return 0, UsageError("--replacement-subscription-id must be non-negative")
		}
		req.ReplacementSubscriptionID = &v.replacementSubscriptionID
		changed++
	}

	return changed, nil
}

func formatSubNamedID(name string, id int) string {
	if name != "" && id > 0 {
		return fmt.Sprintf("%s (#%d)", name, id)
	}
	if name != "" {
		return name
	}
	if id > 0 {
		return fmt.Sprintf("#%d", id)
	}
	return "-"
}
