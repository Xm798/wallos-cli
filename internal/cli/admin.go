package cli

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

func newAdminCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "admin",
		Short: "Manage global Wallos admin and OIDC settings",
	}

	cmd.AddCommand(
		newAdminGetCmd(app),
		newAdminSetCmd(app),
		newAdminDisablePasswordLoginCmd(app),
		newAdminOIDCCmd(app),
	)
	return cmd
}

func newAdminGetCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Get global admin settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().GetAdminSettings(cmdContext(cmd))
			if err != nil {
				return err
			}
			return renderJSONResponse(app, resp, func(p *output.Printer, res api.AdminSettingsResponse) error {
				s := res.AdminSettings
				return p.PrintKV([][2]string{
					{"Registrations Open", YesNo(s.RegistrationsOpen)},
					{"Max Users", strconv.Itoa(int(s.MaxUsers))},
					{"Require Email Verification", YesNo(s.RequireEmailVerification)},
					{"Server URL", s.ServerURL},
					{"SMTP Address", s.SMTPAddress},
					{"SMTP Port", strconv.Itoa(int(s.SMTPPort))},
					{"SMTP Username", s.SMTPUsername},
					{"SMTP Password", s.SMTPPassword},
					{"From Email", s.FromEmail},
					{"Encryption", s.Encryption},
					{"Login Disabled", YesNo(s.LoginDisabled)},
					{"Latest Version", s.LatestVersion},
					{"Update Notification", YesNo(s.UpdateNotification)},
					{"OIDC OAuth Enabled", YesNo(s.OIDCOAuthEnabled)},
					{"Local Webhook Allowlist", s.LocalWebhookNotificationsAllowlist},
				})
			})
		},
	}
}

func newAdminSetCmd(app *App) *cobra.Command {
	var (
		registrationsOpen        bool
		maxUsers                 int
		requireEmailVerification bool
		serverURL                string
		smtpAddress              string
		smtpPort                 int
		smtpUsername             string
		smtpPassword             string
		fromEmail                string
		encryption               string
		loginDisabled            bool
		updateNotification       bool
		oidcOAuthEnabled         bool
		localWebhookAllowlist    string
	)

	cmd := &cobra.Command{
		Use:   "set",
		Short: "Update global admin settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			var req api.AdminSettingsUpdateRequest
			changed := bindChangedFlags(cmd, []flagTarget[bool]{
				{"registrations-open", &registrationsOpen, &req.RegistrationsOpen},
				{"require-email-verification", &requireEmailVerification, &req.RequireEmailVerification},
				{"login-disabled", &loginDisabled, &req.LoginDisabled},
				{"update-notification", &updateNotification, &req.UpdateNotification},
				{"oidc-oauth-enabled", &oidcOAuthEnabled, &req.OIDCOAuthEnabled},
			})
			if bindChangedFlags(cmd, []flagTarget[string]{
				{"server-url", &serverURL, &req.ServerURL},
				{"smtp-address", &smtpAddress, &req.SMTPAddress},
				{"smtp-username", &smtpUsername, &req.SMTPUsername},
				{"smtp-password", &smtpPassword, &req.SMTPPassword},
				{"from-email", &fromEmail, &req.FromEmail},
				{"local-webhook-allowlist", &localWebhookAllowlist, &req.LocalWebhookNotificationsAllowlist},
			}) {
				changed = true
			}

			if f.Changed("max-users") {
				if maxUsers < 0 {
					return UsageError("invalid --max-users %d: must be non-negative", maxUsers)
				}
				req.MaxUsers = &maxUsers
				changed = true
			}
			if f.Changed("smtp-port") {
				if smtpPort < 0 || smtpPort > 65535 {
					return UsageError("invalid --smtp-port %d: must be between 0 and 65535", smtpPort)
				}
				req.SMTPPort = &smtpPort
				changed = true
			}
			if f.Changed("encryption") {
				enc := strings.ToLower(strings.TrimSpace(encryption))
				switch enc {
				case "tls", "ssl", "none":
					req.Encryption = &enc
					changed = true
				default:
					return UsageError("invalid --encryption %q: must be one of tls, ssl, none", encryption)
				}
			}

			if !changed {
				return UsageError("at least one admin setting flag must be provided")
			}

			resp, err := app.Client().SetAdminSettings(cmdContext(cmd), req)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	fl := cmd.Flags()
	fl.BoolVar(&registrationsOpen, "registrations-open", false, "Allow new user registrations")
	fl.IntVar(&maxUsers, "max-users", 0, "Maximum allowed users")
	fl.BoolVar(&requireEmailVerification, "require-email-verification", false, "Require email verification")
	fl.StringVar(&serverURL, "server-url", "", "Base URL of the Wallos instance")
	fl.StringVar(&smtpAddress, "smtp-address", "", "SMTP server hostname")
	fl.IntVar(&smtpPort, "smtp-port", 0, "SMTP server port (e.g. 587, 465)")
	fl.StringVar(&smtpUsername, "smtp-username", "", "SMTP username")
	fl.StringVar(&smtpPassword, "smtp-password", "", "SMTP password")
	fl.StringVar(&fromEmail, "from-email", "", "Sender email address")
	fl.StringVar(&encryption, "encryption", "", "SMTP encryption: tls, ssl, or none")
	fl.BoolVar(&loginDisabled, "login-disabled", false, "Disable password login")
	fl.BoolVar(&updateNotification, "update-notification", false, "Enable application update notifications")
	fl.BoolVar(&oidcOAuthEnabled, "oidc-oauth-enabled", false, "Enable OIDC OAuth 2.0 logins")
	fl.StringVar(&localWebhookAllowlist, "local-webhook-allowlist", "", "Comma-separated hostnames/IPs allowed for local webhooks")
	return cmd
}

func newAdminDisablePasswordLoginCmd(app *App) *cobra.Command {
	var disable bool

	cmd := &cobra.Command{
		Use:   "disable-password-login",
		Short: "Disable or enable standard password login",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("disable") {
				return UsageError("--disable is required (use --disable=true or --disable=false)")
			}
			resp, err := app.Client().SetDisablePasswordLogin(cmdContext(cmd), disable)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	cmd.Flags().BoolVar(&disable, "disable", false, "Set true to disable password login, false to enable it")
	return cmd
}

func newAdminOIDCCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "oidc",
		Short: "Manage global OIDC authentication settings",
	}

	cmd.AddCommand(
		newAdminOIDCGetCmd(app),
		newAdminOIDCSetCmd(app),
	)
	return cmd
}

func newAdminOIDCGetCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Get OIDC settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := app.Client().GetOIDCSettings(cmdContext(cmd))
			if err != nil {
				return err
			}
			return renderJSONResponse(app, resp, func(p *output.Printer, res api.OIDCSettingsResponse) error {
				pairs := [][2]string{
					{"OIDC Enabled", YesNo(res.OIDCEnabled)},
				}
				if s := res.OIDCSettings.Value; s != nil {
					pairs = append(pairs,
						[2]string{"Name", s.Name},
						[2]string{"Client ID", s.ClientID},
						[2]string{"Client Secret", s.ClientSecret},
						[2]string{"Authorization URL", s.AuthorizationURL},
						[2]string{"Token URL", s.TokenURL},
						[2]string{"User Info URL", s.UserInfoURL},
						[2]string{"Redirect URL", s.RedirectURL},
						[2]string{"Logout URL", s.LogoutURL},
						[2]string{"User Identifier Field", s.UserIdentifierField},
						[2]string{"Scopes", s.Scopes},
						[2]string{"Auth Style", s.AuthStyle},
						[2]string{"Auto Create User", YesNo(s.AutoCreateUser)},
						[2]string{"Password Login Disabled", YesNo(s.PasswordLoginDisabled)},
					)
					if s.CreatedAt != "" {
						pairs = append(pairs, [2]string{"Created At", s.CreatedAt})
					}
					if s.UpdatedAt != "" {
						pairs = append(pairs, [2]string{"Updated At", s.UpdatedAt})
					}
				}
				if len(res.ManagedFields) > 0 {
					pairs = append(pairs, [2]string{"Managed Fields", strings.Join(res.ManagedFields, ", ")})
				}
				return p.PrintKV(pairs)
			})
		},
	}
}

func newAdminOIDCSetCmd(app *App) *cobra.Command {
	var (
		oidcEnabled           bool
		name                  string
		clientID              string
		clientSecret          string
		authorizationURL      string
		tokenURL              string
		userInfoURL           string
		redirectURL           string
		logoutURL             string
		userIdentifierField   string
		scopes                string
		authStyle             string
		autoCreateUser        bool
		passwordLoginDisabled bool
		requireEmailVerified  bool
	)

	cmd := &cobra.Command{
		Use:   "set",
		Short: "Update OIDC settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var req api.OIDCSettingsUpdateRequest
			changed := bindChangedFlags(cmd, []flagTarget[bool]{
				{"oidc-enabled", &oidcEnabled, &req.OIDCEnabled},
				{"auto-create-user", &autoCreateUser, &req.AutoCreateUser},
				{"password-login-disabled", &passwordLoginDisabled, &req.PasswordLoginDisabled},
				{"require-email-verified", &requireEmailVerified, &req.RequireEmailVerified},
			})
			if bindChangedFlags(cmd, []flagTarget[string]{
				{"name", &name, &req.Name},
				{"client-id", &clientID, &req.ClientID},
				{"client-secret", &clientSecret, &req.ClientSecret},
				{"authorization-url", &authorizationURL, &req.AuthorizationURL},
				{"token-url", &tokenURL, &req.TokenURL},
				{"user-info-url", &userInfoURL, &req.UserInfoURL},
				{"redirect-url", &redirectURL, &req.RedirectURL},
				{"logout-url", &logoutURL, &req.LogoutURL},
				{"user-identifier-field", &userIdentifierField, &req.UserIdentifierField},
				{"scopes", &scopes, &req.Scopes},
			}) {
				changed = true
			}

			if cmd.Flags().Changed("auth-style") {
				style := strings.ToLower(strings.TrimSpace(authStyle))
				switch style {
				case "auto", "header", "params":
					req.AuthStyle = &style
					changed = true
				default:
					return UsageError("invalid --auth-style %q: must be one of auto, header, params", authStyle)
				}
			}

			if !changed {
				return UsageError("at least one OIDC setting flag must be provided")
			}

			resp, err := app.Client().SetOIDCSettings(cmdContext(cmd), req)
			if err != nil {
				return err
			}
			return app.RenderMutation(resp)
		},
	}

	fl := cmd.Flags()
	fl.BoolVar(&oidcEnabled, "oidc-enabled", false, "Enable OIDC OAuth 2.0 logins")
	fl.StringVar(&name, "name", "", "OIDC provider name (e.g. Authentik, Keycloak)")
	fl.StringVar(&clientID, "client-id", "", "OIDC client ID")
	fl.StringVar(&clientSecret, "client-secret", "", "OIDC client secret")
	fl.StringVar(&authorizationURL, "authorization-url", "", "OIDC authorization URL")
	fl.StringVar(&tokenURL, "token-url", "", "OIDC token exchange URL")
	fl.StringVar(&userInfoURL, "user-info-url", "", "OIDC user info URL")
	fl.StringVar(&redirectURL, "redirect-url", "", "OIDC redirect callback URL")
	fl.StringVar(&logoutURL, "logout-url", "", "OIDC provider logout URL")
	fl.StringVar(&userIdentifierField, "user-identifier-field", "", "Claim field for unique user identifier (e.g. sub, email)")
	fl.StringVar(&scopes, "scopes", "", "Requested OIDC scopes (e.g. 'openid email profile')")
	fl.StringVar(&authStyle, "auth-style", "", "Client auth style: auto, header, or params")
	fl.BoolVar(&autoCreateUser, "auto-create-user", false, "Automatically create accounts for new OIDC users")
	fl.BoolVar(&passwordLoginDisabled, "password-login-disabled", false, "Enforce OIDC login and disable local password login")
	fl.BoolVar(&requireEmailVerified, "require-email-verified", false, "Require OIDC provider email_verified claim")
	return cmd
}
