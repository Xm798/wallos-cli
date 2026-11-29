package api

import (
	"context"
	"net/http"
	"strconv"
)

type AdminSettingsUpdateRequest struct {
	RegistrationsOpen                  *bool
	MaxUsers                           *int
	RequireEmailVerification           *bool
	ServerURL                          *string
	SMTPAddress                        *string
	SMTPPort                           *int
	SMTPUsername                       *string
	SMTPPassword                       *string
	FromEmail                          *string
	Encryption                         *string
	LoginDisabled                      *bool
	UpdateNotification                 *bool
	OIDCOAuthEnabled                   *bool
	LocalWebhookNotificationsAllowlist *string
}

type OIDCSettingsUpdateRequest struct {
	OIDCEnabled           *bool
	Name                  *string
	ClientID              *string
	ClientSecret          *string
	AuthorizationURL      *string
	TokenURL              *string
	UserInfoURL           *string
	RedirectURL           *string
	LogoutURL             *string
	UserIdentifierField   *string
	Scopes                *string
	AuthStyle             *string
	AutoCreateUser        *bool
	PasswordLoginDisabled *bool
	RequireEmailVerified  *bool
}

func (c *Client) GetAdminSettings(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/admin/get_admin_settings.php",
		AuthParam: AuthCamelAPIKey,
		Encoding:  EncodingNone,
	})
}

func (c *Client) SetAdminSettings(ctx context.Context, req AdminSettingsUpdateRequest) (*Response, error) {
	fields := make(map[string]string)
	for _, b := range []struct {
		key string
		val *bool
	}{
		{"registrations_open", req.RegistrationsOpen},
		{"require_email_verification", req.RequireEmailVerification},
		{"login_disabled", req.LoginDisabled},
		{"update_notification", req.UpdateNotification},
		{"oidc_oauth_enabled", req.OIDCOAuthEnabled},
	} {
		if b.val != nil {
			fields[b.key] = bool01(*b.val)
		}
	}
	for _, n := range []struct {
		key string
		val *int
	}{
		{"max_users", req.MaxUsers},
		{"smtp_port", req.SMTPPort},
	} {
		if n.val != nil {
			fields[n.key] = strconv.Itoa(*n.val)
		}
	}
	for _, s := range []struct {
		key string
		val *string
	}{
		{"server_url", req.ServerURL},
		{"smtp_address", req.SMTPAddress},
		{"smtp_username", req.SMTPUsername},
		{"smtp_password", req.SMTPPassword},
		{"from_email", req.FromEmail},
		{"encryption", req.Encryption},
		{"local_webhook_notifications_allowlist", req.LocalWebhookNotificationsAllowlist},
	} {
		if s.val != nil {
			fields[s.key] = *s.val
		}
	}

	return c.Do(ctx, RequestSpec{
		Method:     http.MethodPost,
		Path:       "/api/admin/set_admin_settings.php",
		AuthParam:  AuthAPIKey,
		Encoding:   EncodingForm,
		FormFields: fields,
	})
}

func (c *Client) SetDisablePasswordLogin(ctx context.Context, disable bool) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:     http.MethodPost,
		Path:       "/api/admin/set_disable_password_login.php",
		AuthParam:  AuthAPIKey,
		Encoding:   EncodingForm,
		FormFields: map[string]string{"disable": bool01(disable)},
	})
}

func (c *Client) GetOIDCSettings(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/admin/get_oidc_settings.php",
		AuthParam: AuthAPIKey,
		Encoding:  EncodingNone,
	})
}

func (c *Client) SetOIDCSettings(ctx context.Context, req OIDCSettingsUpdateRequest) (*Response, error) {
	fields := make(map[string]string)
	for _, b := range []struct {
		key string
		val *bool
	}{
		{"oidc_enabled", req.OIDCEnabled},
		{"auto_create_user", req.AutoCreateUser},
		{"password_login_disabled", req.PasswordLoginDisabled},
		{"require_email_verified", req.RequireEmailVerified},
	} {
		if b.val != nil {
			fields[b.key] = bool01(*b.val)
		}
	}
	for _, s := range []struct {
		key string
		val *string
	}{
		{"name", req.Name},
		{"client_id", req.ClientID},
		{"client_secret", req.ClientSecret},
		{"authorization_url", req.AuthorizationURL},
		{"token_url", req.TokenURL},
		{"user_info_url", req.UserInfoURL},
		{"redirect_url", req.RedirectURL},
		{"logout_url", req.LogoutURL},
		{"user_identifier_field", req.UserIdentifierField},
		{"scopes", req.Scopes},
		{"auth_style", req.AuthStyle},
	} {
		if s.val != nil {
			fields[s.key] = *s.val
		}
	}

	return c.Do(ctx, RequestSpec{
		Method:     http.MethodPost,
		Path:       "/api/admin/set_oidc_settings.php",
		AuthParam:  AuthAPIKey,
		Encoding:   EncodingForm,
		FormFields: fields,
	})
}
