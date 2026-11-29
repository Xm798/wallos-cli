package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type ListSubscriptionsOptions struct {
	Member           string
	Category         int
	PaymentMethod    int
	State            string
	DisabledToBottom *bool
	Sort             string
	ConvertCurrency  *bool
}

type SetSubscriptionRequest struct {
	Action                    string
	ID                        int
	Name                      *string
	Price                     *float64
	CurrencyID                *int
	Frequency                 *int
	Cycle                     *int
	NextPayment               *string
	StartDate                 *string
	AutoRenew                 *bool
	PaymentMethodID           *int
	PayerUserID               *int
	CategoryID                *int
	Notes                     *string
	URL                       *string
	LogoURL                   *string
	LogoFile                  string
	Notify                    *bool
	NotifyDaysBefore          *int
	Inactive                  *bool
	CancellationDate          *string
	ReplacementSubscriptionID *int
}

func (c *Client) ListSubscriptions(ctx context.Context, opts ListSubscriptionsOptions) (*Response, error) {
	q := url.Values{}
	if m := strings.TrimSpace(opts.Member); m != "" {
		q.Set("member", m)
	}
	if opts.Category > 0 {
		q.Set("category", strconv.Itoa(opts.Category))
	}
	if opts.PaymentMethod > 0 {
		q.Set("payment_method", strconv.Itoa(opts.PaymentMethod))
	}
	if s := strings.TrimSpace(opts.State); s != "" {
		q.Set("state", s)
	}
	if opts.DisabledToBottom != nil {
		q.Set("disabled_to_bottom", strconv.FormatBool(*opts.DisabledToBottom))
	}
	if sortBy := strings.TrimSpace(opts.Sort); sortBy != "" {
		q.Set("sort", sortBy)
	}
	if opts.ConvertCurrency != nil {
		q.Set("convert_currency", strconv.FormatBool(*opts.ConvertCurrency))
	}

	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/subscriptions/get_subscriptions.php",
		AuthParam: AuthCamelAPIKey,
		Query:     q,
		Encoding:  EncodingNone,
	})
}

func (c *Client) GetSubscription(ctx context.Context, id int, convertCurrency *bool) (*Response, error) {
	q := url.Values{}
	q.Set("id", strconv.Itoa(id))
	if convertCurrency != nil {
		q.Set("convert_currency", strconv.FormatBool(*convertCurrency))
	}

	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/subscriptions/get_subscription.php",
		AuthParam: AuthAPIKey,
		Query:     q,
		Encoding:  EncodingNone,
	})
}

func (c *Client) SetSubscription(ctx context.Context, req SetSubscriptionRequest) (*Response, error) {
	fields := map[string]string{
		"action": req.Action,
	}
	if req.ID > 0 {
		fields["id"] = strconv.Itoa(req.ID)
	}
	if req.Name != nil {
		fields["name"] = *req.Name
	}
	if req.Price != nil {
		fields["price"] = strconv.FormatFloat(*req.Price, 'f', -1, 64)
	}
	if req.CurrencyID != nil {
		fields["currency_id"] = strconv.Itoa(*req.CurrencyID)
	}
	if req.Frequency != nil {
		fields["frequency"] = strconv.Itoa(*req.Frequency)
	}
	if req.Cycle != nil {
		fields["cycle"] = strconv.Itoa(*req.Cycle)
	}
	if req.NextPayment != nil {
		fields["next_payment"] = *req.NextPayment
	}
	if req.StartDate != nil {
		fields["start_date"] = *req.StartDate
	}
	if req.AutoRenew != nil {
		fields["auto_renew"] = bool01(*req.AutoRenew)
	}
	if req.PaymentMethodID != nil {
		fields["payment_method_id"] = strconv.Itoa(*req.PaymentMethodID)
	}
	if req.PayerUserID != nil {
		fields["payer_user_id"] = strconv.Itoa(*req.PayerUserID)
	}
	if req.CategoryID != nil {
		fields["category_id"] = strconv.Itoa(*req.CategoryID)
	}
	if req.Notes != nil {
		fields["notes"] = *req.Notes
	}
	if req.URL != nil {
		fields["url"] = *req.URL
	}
	if req.LogoURL != nil {
		fields["logo_url"] = *req.LogoURL
	}
	if req.Notify != nil {
		fields["notify"] = bool01(*req.Notify)
	}
	if req.NotifyDaysBefore != nil {
		fields["notify_days_before"] = strconv.Itoa(*req.NotifyDaysBefore)
	}
	if req.Inactive != nil {
		fields["inactive"] = bool01(*req.Inactive)
	}
	if req.CancellationDate != nil {
		fields["cancellation_date"] = *req.CancellationDate
	}
	if req.ReplacementSubscriptionID != nil {
		fields["replacement_subscription_id"] = strconv.Itoa(*req.ReplacementSubscriptionID)
	}

	var files map[string]string
	if req.LogoFile != "" {
		files = map[string]string{"logo": req.LogoFile}
	}

	return c.Do(ctx, RequestSpec{
		Method:     http.MethodPost,
		Path:       "/api/subscriptions/set_subscriptions.php",
		AuthParam:  AuthAPIKey,
		Encoding:   EncodingMultipart,
		FormFields: fields,
		Files:      files,
	})
}

func (c *Client) AddSubscription(ctx context.Context, req SetSubscriptionRequest) (*Response, error) {
	req.Action = "add"
	req.ID = 0
	return c.SetSubscription(ctx, req)
}

func (c *Client) EditSubscription(ctx context.Context, id int, req SetSubscriptionRequest) (*Response, error) {
	req.Action = "edit"
	req.ID = id
	return c.SetSubscription(ctx, req)
}

func (c *Client) DeleteSubscription(ctx context.Context, id int) (*Response, error) {
	return c.SetSubscription(ctx, SetSubscriptionRequest{
		Action: "delete",
		ID:     id,
	})
}

func (c *Client) GetMonthlyCost(ctx context.Context, month, year int) (*Response, error) {
	q := url.Values{}
	q.Set("month", strconv.Itoa(month))
	q.Set("year", strconv.Itoa(year))

	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/subscriptions/get_monthly_cost.php",
		AuthParam: AuthCamelAPIKey,
		Query:     q,
		Encoding:  EncodingNone,
	})
}

func (c *Client) GetICalFeed(ctx context.Context, convertCurrency *bool) (*Response, error) {
	q := url.Values{}
	if convertCurrency != nil {
		q.Set("convert_currency", strconv.FormatBool(*convertCurrency))
	}

	return c.Do(ctx, RequestSpec{
		Method:       http.MethodGet,
		Path:         "/api/subscriptions/get_ical_feed.php",
		AuthParam:    AuthAPIKey,
		Query:        q,
		Encoding:     EncodingNone,
		ExpectBinary: true,
	})
}
