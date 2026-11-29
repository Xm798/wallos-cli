package api

import (
	"context"
	"net/http"
	"strconv"
)

type PaymentMethodAddRequest struct {
	Name     string
	Enabled  *bool
	IconURL  string
	IconFile string
}

type PaymentMethodEditRequest struct {
	ID       int
	Name     *string
	Enabled  *bool
	IconURL  *string
	IconFile string
}

type setPaymentMethodRequest struct {
	action   string
	id       int
	name     *string
	enabled  *bool
	iconURL  *string
	iconFile string
}

func (c *Client) ListPaymentMethods(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/payment_methods/get_payment_methods.php",
		AuthParam: AuthAPIKey,
		Encoding:  EncodingNone,
	})
}

func (c *Client) setPaymentMethod(ctx context.Context, req setPaymentMethodRequest) (*Response, error) {
	fields := map[string]string{
		"action": req.action,
	}
	if req.id > 0 {
		fields["id"] = strconv.Itoa(req.id)
	}
	if req.name != nil {
		fields["name"] = *req.name
	}
	if req.enabled != nil {
		fields["enabled"] = bool01(*req.enabled)
	}
	if req.iconURL != nil {
		fields["icon_url"] = *req.iconURL
	}
	var files map[string]string
	if req.iconFile != "" {
		files = map[string]string{"paymenticon": req.iconFile}
	}
	return c.Do(ctx, RequestSpec{
		Method:     http.MethodPost,
		Path:       "/api/payment_methods/set_payment_methods.php",
		AuthParam:  AuthAPIKey,
		Encoding:   EncodingMultipart,
		FormFields: fields,
		Files:      files,
	})
}

func (c *Client) AddPaymentMethod(ctx context.Context, req PaymentMethodAddRequest) (*Response, error) {
	var iconURL *string
	if req.IconURL != "" {
		iconURL = &req.IconURL
	}
	return c.setPaymentMethod(ctx, setPaymentMethodRequest{
		action:   "add",
		name:     &req.Name,
		enabled:  req.Enabled,
		iconURL:  iconURL,
		iconFile: req.IconFile,
	})
}

func (c *Client) EditPaymentMethod(ctx context.Context, req PaymentMethodEditRequest) (*Response, error) {
	return c.setPaymentMethod(ctx, setPaymentMethodRequest{
		action:   "edit",
		id:       req.ID,
		name:     req.Name,
		enabled:  req.Enabled,
		iconURL:  req.IconURL,
		iconFile: req.IconFile,
	})
}

func (c *Client) DeletePaymentMethod(ctx context.Context, id int) (*Response, error) {
	return c.setPaymentMethod(ctx, setPaymentMethodRequest{
		action: "delete",
		id:     id,
	})
}
