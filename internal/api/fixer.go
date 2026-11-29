package api

import (
	"context"
	"net/http"
	"strconv"
)

func (c *Client) GetFixer(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/fixer/get_fixer.php",
		AuthParam: AuthAPIKey,
		Encoding:  EncodingNone,
	})
}

func (c *Client) SetFixer(ctx context.Context, fixerAPIKey string, provider *int) (*Response, error) {
	fields := map[string]string{
		"fixer_api_key": fixerAPIKey,
	}
	if provider != nil {
		fields["provider"] = strconv.Itoa(*provider)
	}
	return c.Do(ctx, RequestSpec{
		Method:     http.MethodPost,
		Path:       "/api/fixer/set_fixer.php",
		AuthParam:  AuthAPIKey,
		Encoding:   EncodingForm,
		FormFields: fields,
	})
}

func (c *Client) ClearFixer(ctx context.Context) (*Response, error) {
	return c.SetFixer(ctx, "", nil)
}
