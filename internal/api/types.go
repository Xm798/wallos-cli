package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Envelope captures common Wallos response metadata.
type Envelope struct {
	Success *bool    `json:"success"`
	Title   string   `json:"title"`
	Message string   `json:"message"`
	Notes   []string `json:"notes"`
}

// FlexBool unmarshals PHP/SQLite booleans represented as true/false, 0/1, or "0"/"1"/"true"/"false".
type FlexBool bool

func (b *FlexBool) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*b = false
		return nil
	}
	switch s {
	case "true", "1", `"1"`, `"true"`, `"yes"`:
		*b = true
		return nil
	case "false", "0", `"0"`, `"false"`, `"no"`, `""`:
		*b = false
		return nil
	}
	var n int
	if err := json.Unmarshal(data, &n); err == nil {
		*b = n != 0
		return nil
	}
	return fmt.Errorf("cannot unmarshal %s into FlexBool", s)
}

// FlexFloat unmarshals numbers sent either as JSON numbers or numeric strings (e.g. "1.1000").
type FlexFloat float64

func (f *FlexFloat) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" || s == `""` {
		*f = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		if strings.TrimSpace(unquoted) == "" {
			*f = 0
			return nil
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(unquoted), 64)
		if err != nil {
			return err
		}
		*f = FlexFloat(v)
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*f = FlexFloat(v)
	return nil
}

// FlexInt unmarshals integers sent either as JSON numbers or numeric strings.
type FlexInt int

func (i *FlexInt) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" || s == `""` {
		*i = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		if strings.TrimSpace(unquoted) == "" {
			*i = 0
			return nil
		}
		v, err := strconv.Atoi(strings.TrimSpace(unquoted))
		if err != nil {
			return err
		}
		*i = FlexInt(v)
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*i = FlexInt(v)
	return nil
}

// FlexObject handles PHP APIs that return [] instead of {} for empty objects.
type FlexObject[T any] struct {
	Value *T
}

func (o *FlexObject[T]) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("[]")) {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// MutationResponse is returned by set_* endpoints.
type MutationResponse struct {
	Success        bool     `json:"success"`
	Title          string   `json:"title"`
	Message        string   `json:"message"`
	Notes          []string `json:"notes,omitempty"`
	SubscriptionID FlexInt  `json:"subscriptionId,omitempty"`
	CategoryID     FlexInt  `json:"categoryId,omitempty"`
	CurrencyID     FlexInt  `json:"currencyId,omitempty"`
	PaymentID      FlexInt  `json:"paymentId,omitempty"`
	MemberID       FlexInt  `json:"memberId,omitempty"`
}

// Subscription represents a Wallos subscription entry.
type Subscription struct {
	ID                FlexInt   `json:"id"`
	Name              string    `json:"name"`
	Logo              string    `json:"logo"`
	Price             FlexFloat `json:"price"`
	CurrencyID        FlexInt   `json:"currency_id"`
	StartDate         string    `json:"start_date"`
	NextPayment       string    `json:"next_payment"`
	Cycle             FlexInt   `json:"cycle"`
	Frequency         FlexInt   `json:"frequency"`
	AutoRenew         FlexBool  `json:"auto_renew"`
	Notes             string    `json:"notes"`
	PaymentMethodID   FlexInt   `json:"payment_method_id"`
	PayerUserID       FlexInt   `json:"payer_user_id"`
	CategoryID        FlexInt   `json:"category_id"`
	Notify            FlexBool  `json:"notify"`
	URL               string    `json:"url"`
	Inactive          FlexBool  `json:"inactive"`
	NotifyDaysBefore  FlexInt   `json:"notify_days_before"`
	CancelationDate   string    `json:"cancelation_date"`
	CancellationDate  string    `json:"cancellation_date"`
	UserID            FlexInt   `json:"user_id"`
	CategoryName      string    `json:"category_name"`
	PayerUserName     string    `json:"payer_user_name"`
	PaymentMethodName string    `json:"payment_method_name"`
}

// EffectiveCancellationDate returns whichever cancellation date field Wallos populated.
func (s Subscription) EffectiveCancellationDate() string {
	if s.CancellationDate != "" {
		return s.CancellationDate
	}
	return s.CancelationDate
}

// CycleLabel returns a human-readable billing cadence (e.g., "Every 1 month").
func (s Subscription) CycleLabel() string {
	unit := CycleName(int(s.Cycle))
	freq := int(s.Frequency)
	if freq <= 0 {
		return unit
	}
	if freq == 1 {
		return fmt.Sprintf("Every %s", strings.TrimSuffix(unit, "s"))
	}
	return fmt.Sprintf("Every %d %s", freq, unit)
}

// CycleName converts Wallos cycle codes (1..4) into readable names.
func CycleName(cycle int) string {
	switch cycle {
	case 1:
		return "days"
	case 2:
		return "weeks"
	case 3:
		return "months"
	case 4:
		return "years"
	default:
		return fmt.Sprintf("cycle(%d)", cycle)
	}
}

type SubscriptionsResponse struct {
	Envelope
	Subscriptions []Subscription `json:"subscriptions"`
}

type SubscriptionResponse struct {
	Envelope
	Subscription Subscription `json:"subscription"`
}

type MonthlyCostResponse struct {
	Envelope
	MonthlyCost          FlexFloat `json:"monthly_cost"`
	LocalizedMonthlyCost string    `json:"localized_monthly_cost"`
	CurrencyCode         string    `json:"currency_code"`
	CurrencySymbol       string    `json:"currency_symbol"`
}

type Category struct {
	ID    FlexInt  `json:"id"`
	Name  string   `json:"name"`
	Order FlexInt  `json:"order"`
	InUse FlexBool `json:"in_use"`
}

type CategoriesResponse struct {
	Envelope
	Categories []Category `json:"categories"`
}

type Currency struct {
	ID     FlexInt   `json:"id"`
	Name   string    `json:"name"`
	Symbol string    `json:"symbol"`
	Code   string    `json:"code"`
	Rate   FlexFloat `json:"rate"`
	InUse  FlexBool  `json:"in_use"`
}

type CurrenciesResponse struct {
	Envelope
	MainCurrency FlexInt    `json:"main_currency"`
	Currencies   []Currency `json:"currencies"`
}

type PaymentMethod struct {
	ID      FlexInt  `json:"id"`
	Name    string   `json:"name"`
	Icon    string   `json:"icon"`
	Enabled FlexBool `json:"enabled"`
	Order   FlexInt  `json:"order"`
	InUse   FlexBool `json:"in_use"`
}

type PaymentMethodsResponse struct {
	Envelope
	PaymentMethods []PaymentMethod `json:"payment_methods"`
}

type HouseholdMember struct {
	ID    FlexInt  `json:"id"`
	Name  string   `json:"name"`
	Email string   `json:"email"`
	InUse FlexBool `json:"in_use"`
}

type HouseholdResponse struct {
	Envelope
	Household []HouseholdMember `json:"household"`
}

type CustomCSS struct {
	CSS string `json:"css"`
}

type CustomColors struct {
	ID          FlexInt `json:"id"`
	MainColor   string  `json:"main_color"`
	AccentColor string  `json:"accent_color"`
	HoverColor  string  `json:"hover_color"`
}

type UserSettings struct {
	DarkTheme                FlexInt                  `json:"dark_theme"`
	MonthlyPrice             FlexBool                 `json:"monthly_price"`
	ConvertCurrency          FlexBool                 `json:"convert_currency"`
	RemoveBackground         FlexBool                 `json:"remove_background"`
	ColorTheme               string                   `json:"color_theme"`
	HideDisabled             FlexBool                 `json:"hide_disabled"`
	DisabledToBottom         FlexBool                 `json:"disabled_to_bottom"`
	ShowOriginalPrice        FlexBool                 `json:"show_original_price"`
	MobileNav                FlexBool                 `json:"mobile_nav"`
	CustomCSS                FlexObject[CustomCSS]    `json:"custom_css"`
	ShowSubscriptionProgress FlexBool                 `json:"show_subscription_progress"`
	WeekStartsSunday         FlexBool                 `json:"week_starts_sunday"`
	CustomColors             FlexObject[CustomColors] `json:"custom_colors"`
}

type SettingsResponse struct {
	Envelope
	Settings UserSettings `json:"settings"`
}

type FixerSettings struct {
	APIKey       string  `json:"api_key"`
	Provider     FlexInt `json:"provider"`
	ProviderName string  `json:"provider_name"`
}

type FixerResponse struct {
	Envelope
	Fixer FixerSettings `json:"fixer"`
}

type NotificationChannel struct {
	Enabled FlexBool `json:"enabled"`
}

type NotificationSettings struct {
	ID         FlexInt                         `json:"id"`
	Days       FlexInt                         `json:"days"`
	Email      FlexObject[NotificationChannel] `json:"email_notifications"`
	Discord    FlexObject[NotificationChannel] `json:"discord_notifications"`
	Gotify     FlexObject[NotificationChannel] `json:"gotify_notifications"`
	Ntfy       FlexObject[NotificationChannel] `json:"ntfy_notifications"`
	Pushover   FlexObject[NotificationChannel] `json:"pushover_notifications"`
	Telegram   FlexObject[NotificationChannel] `json:"telegram_notifications"`
	Webhook    FlexObject[NotificationChannel] `json:"webhook_notifications"`
	Serverchan FlexObject[NotificationChannel] `json:"serverchan_notifications"`
}

type NotificationsResponse struct {
	Envelope
	NotificationSettings NotificationSettings `json:"notification_settings"`
}

type User struct {
	ID           FlexInt   `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	MainCurrency FlexInt   `json:"main_currency"`
	Avatar       string    `json:"avatar"`
	Language     string    `json:"language"`
	Budget       FlexFloat `json:"budget"`
	TOTPEnabled  FlexBool  `json:"totp_enabled"`
	Firstname    string    `json:"firstname"`
	Lastname     string    `json:"lastname"`
}

type UserResponse struct {
	Envelope
	User User `json:"user"`
}

type AdminSettings struct {
	RegistrationsOpen                  FlexBool `json:"registrations_open"`
	MaxUsers                           FlexInt  `json:"max_users"`
	RequireEmailVerification           FlexBool `json:"require_email_verification"`
	ServerURL                          string   `json:"server_url"`
	SMTPAddress                        string   `json:"smtp_address"`
	SMTPPort                           FlexInt  `json:"smtp_port"`
	SMTPUsername                       string   `json:"smtp_username"`
	SMTPPassword                       string   `json:"smtp_password"`
	FromEmail                          string   `json:"from_email"`
	Encryption                         string   `json:"encryption"`
	LoginDisabled                      FlexBool `json:"login_disabled"`
	LatestVersion                      string   `json:"latest_version"`
	UpdateNotification                 FlexBool `json:"update_notification"`
	OIDCOAuthEnabled                   FlexBool `json:"oidc_oauth_enabled"`
	LocalWebhookNotificationsAllowlist string   `json:"local_webhook_notifications_allowlist"`
}

type AdminSettingsResponse struct {
	Envelope
	AdminSettings AdminSettings `json:"admin_settings"`
}

type OIDCSettings struct {
	Name                  string   `json:"name"`
	ClientID              string   `json:"client_id"`
	ClientSecret          string   `json:"client_secret"`
	AuthorizationURL      string   `json:"authorization_url"`
	TokenURL              string   `json:"token_url"`
	UserInfoURL           string   `json:"user_info_url"`
	RedirectURL           string   `json:"redirect_url"`
	LogoutURL             string   `json:"logout_url"`
	UserIdentifierField   string   `json:"user_identifier_field"`
	Scopes                string   `json:"scopes"`
	AuthStyle             string   `json:"auth_style"`
	CreatedAt             string   `json:"created_at"`
	UpdatedAt             string   `json:"updated_at"`
	AutoCreateUser        FlexBool `json:"auto_create_user"`
	PasswordLoginDisabled FlexBool `json:"password_login_disabled"`
}

type OIDCSettingsResponse struct {
	Envelope
	OIDCSettings  FlexObject[OIDCSettings] `json:"oidc_settings"`
	OIDCEnabled   FlexBool                 `json:"oidc_enabled"`
	ManagedFields []string                 `json:"managed_fields"`
}
