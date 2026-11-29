package api

import (
	"context"
	"net/http"
	"strconv"
)

type SettingsUpdateRequest struct {
	DarkTheme                *int
	ColorTheme               *string
	MonthlyPrice             *bool
	ConvertCurrency          *bool
	ShowOriginalPrice        *bool
	MobileNav                *bool
	ShowSubscriptionProgress *bool
	WeekStartsSunday         *bool
	DisabledToBottom         *bool
	HideDisabled             *bool
	RemoveBackground         *bool
	MainColor                *string
	AccentColor              *string
	HoverColor               *string
	CSS                      *string
}

func (c *Client) GetSettings(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/settings/get_settings.php",
		AuthParam: AuthAPIKey,
		Encoding:  EncodingNone,
	})
}

func (c *Client) SetSettings(ctx context.Context, req SettingsUpdateRequest) (*Response, error) {
	fields := make(map[string]string)
	if req.DarkTheme != nil {
		fields["dark_theme"] = strconv.Itoa(*req.DarkTheme)
	}
	for _, b := range []struct {
		key string
		val *bool
	}{
		{"monthly_price", req.MonthlyPrice},
		{"convert_currency", req.ConvertCurrency},
		{"show_original_price", req.ShowOriginalPrice},
		{"mobile_nav", req.MobileNav},
		{"show_subscription_progress", req.ShowSubscriptionProgress},
		{"week_starts_sunday", req.WeekStartsSunday},
		{"disabled_to_bottom", req.DisabledToBottom},
		{"hide_disabled", req.HideDisabled},
		{"remove_background", req.RemoveBackground},
	} {
		if b.val != nil {
			fields[b.key] = bool01(*b.val)
		}
	}
	for _, s := range []struct {
		key string
		val *string
	}{
		{"color_theme", req.ColorTheme},
		{"main_color", req.MainColor},
		{"accent_color", req.AccentColor},
		{"hover_color", req.HoverColor},
		{"css", req.CSS},
	} {
		if s.val != nil {
			fields[s.key] = *s.val
		}
	}

	return c.Do(ctx, RequestSpec{
		Method:     http.MethodPost,
		Path:       "/api/settings/set_settings.php",
		AuthParam:  AuthAPIKey,
		Encoding:   EncodingForm,
		FormFields: fields,
	})
}
