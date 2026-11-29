package api

import (
	"context"
	"net/http"
	"strconv"
)

type SetCurrencyRequest struct {
	Action string
	ID     int
	Name   string
	Symbol string
	Code   string
	Rate   *float64
}

func (c *Client) ListCurrencies(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/currencies/get_currencies.php",
		AuthParam: AuthCamelAPIKey,
		Encoding:  EncodingNone,
	})
}

func (c *Client) SetCurrency(ctx context.Context, req SetCurrencyRequest) (*Response, error) {
	fields := map[string]string{
		"action": req.Action,
	}
	if req.ID > 0 {
		fields["id"] = strconv.Itoa(req.ID)
	}
	if req.Name != "" {
		fields["name"] = req.Name
	}
	if req.Symbol != "" {
		fields["symbol"] = req.Symbol
	}
	if req.Code != "" {
		fields["code"] = req.Code
	}
	if req.Rate != nil {
		fields["rate"] = strconv.FormatFloat(*req.Rate, 'f', -1, 64)
	}

	return c.Do(ctx, RequestSpec{
		Method:     http.MethodPost,
		Path:       "/api/currencies/set_currencies.php",
		AuthParam:  AuthAPIKey,
		Encoding:   EncodingForm,
		FormFields: fields,
	})
}

func (c *Client) AddCurrency(ctx context.Context, name, symbol, code string, rate *float64) (*Response, error) {
	return c.SetCurrency(ctx, SetCurrencyRequest{
		Action: "add",
		Name:   name,
		Symbol: symbol,
		Code:   code,
		Rate:   rate,
	})
}

func (c *Client) EditCurrency(ctx context.Context, id int, name, symbol, code string, rate *float64) (*Response, error) {
	return c.SetCurrency(ctx, SetCurrencyRequest{
		Action: "edit",
		ID:     id,
		Name:   name,
		Symbol: symbol,
		Code:   code,
		Rate:   rate,
	})
}

func (c *Client) DeleteCurrency(ctx context.Context, id int) (*Response, error) {
	return c.SetCurrency(ctx, SetCurrencyRequest{
		Action: "delete",
		ID:     id,
	})
}
