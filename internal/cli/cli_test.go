package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cyrus/wallos-cli/internal/cli"
	"github.com/cyrus/wallos-cli/internal/config"
)

const testAPIKey = "sk_test_wallos_1234567890"

type uploadedFile struct {
	Filename string
	Content  []byte
}

type capturedRequest struct {
	Method         string
	Path           string
	RawQuery       string
	Query          url.Values
	ContentType    string
	Body           []byte
	Form           url.Values
	JSONBody       map[string]any
	MultipartVals  map[string][]string
	MultipartFiles map[string]uploadedFile
}

type mockWallos struct {
	server *httptest.Server

	mu       sync.Mutex
	requests []capturedRequest
	override func(w http.ResponseWriter, r *http.Request, cap capturedRequest) bool
}

func newMockWallos(t *testing.T) *mockWallos {
	t.Helper()
	m := &mockWallos{}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capReq := captureRequest(t, r)
		m.mu.Lock()
		m.requests = append(m.requests, capReq)
		override := m.override
		m.mu.Unlock()

		if override != nil && override(w, r, capReq) {
			return
		}
		m.defaultHandler(w, r, capReq)
	}))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockWallos) reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = nil
	m.override = nil
}

func (m *mockWallos) setOverride(fn func(w http.ResponseWriter, r *http.Request, cap capturedRequest) bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.override = fn
}

func (m *mockWallos) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.requests)
}

func (m *mockWallos) last(t *testing.T) capturedRequest {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.requests) == 0 {
		t.Fatalf("expected at least 1 recorded request, got 0")
	}
	return m.requests[len(m.requests)-1]
}

func captureRequest(t *testing.T, r *http.Request) capturedRequest {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read request body: %v", err)
	}
	ct := r.Header.Get("Content-Type")
	capReq := capturedRequest{
		Method:      r.Method,
		Path:        r.URL.Path,
		RawQuery:    r.URL.RawQuery,
		Query:       r.URL.Query(),
		ContentType: ct,
		Body:        body,
	}

	lowerCT := strings.ToLower(ct)
	switch {
	case strings.HasPrefix(lowerCT, "application/x-www-form-urlencoded"):
		vals, err := url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("parse form body: %v", err)
		}
		capReq.Form = vals
	case strings.HasPrefix(lowerCT, "application/json"):
		if len(bytes.TrimSpace(body)) > 0 {
			var obj map[string]any
			if err := json.Unmarshal(body, &obj); err != nil {
				t.Errorf("unmarshal json body: %v", err)
			} else {
				capReq.JSONBody = obj
			}
		}
	case strings.HasPrefix(lowerCT, "multipart/form-data"):
		r.Body = io.NopCloser(bytes.NewReader(body))
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			t.Errorf("parse multipart form: %v", err)
		} else if r.MultipartForm != nil {
			capReq.MultipartVals = make(map[string][]string, len(r.MultipartForm.Value))
			for k, v := range r.MultipartForm.Value {
				cp := make([]string, len(v))
				copy(cp, v)
				capReq.MultipartVals[k] = cp
			}
			capReq.MultipartFiles = make(map[string]uploadedFile, len(r.MultipartForm.File))
			for field, headers := range r.MultipartForm.File {
				if len(headers) == 0 {
					continue
				}
				f, err := headers[0].Open()
				if err != nil {
					t.Errorf("open multipart file %q: %v", field, err)
					continue
				}
				data, err := io.ReadAll(f)
				_ = f.Close()
				if err != nil {
					t.Errorf("read multipart file %q: %v", field, err)
					continue
				}
				capReq.MultipartFiles[field] = uploadedFile{
					Filename: headers[0].Filename,
					Content:  data,
				}
			}
		}
	}

	return capReq
}

func (m *mockWallos) defaultHandler(w http.ResponseWriter, r *http.Request, capReq capturedRequest) {
	writeJSON := func(payload string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, payload)
	}

	switch capReq.Path {
	case "/api/subscriptions/get_subscriptions.php":
		writeJSON(`{
			"success": true,
			"title": "subscriptions",
			"subscriptions": [
				{
					"id": 10,
					"name": "Netflix",
					"price": 15.99,
					"currency_id": 1,
					"next_payment": "2026-05-01",
					"cycle": 3,
					"frequency": 1,
					"auto_renew": 1,
					"payment_method_id": 2,
					"payer_user_id": 1,
					"category_id": 3,
					"inactive": 0,
					"category_name": "Streaming",
					"payment_method_name": "Visa",
					"payer_user_name": "Cyrus"
				}
			]
		}`)
	case "/api/subscriptions/get_subscription.php":
		writeJSON(`{
			"success": true,
			"title": "subscription",
			"subscription": {
				"id": 10,
				"name": "Netflix",
				"price": 15.99,
				"currency_id": 1,
				"start_date": "2024-01-01",
				"next_payment": "2026-05-01",
				"cycle": 3,
				"frequency": 1,
				"auto_renew": 1,
				"payment_method_id": 2,
				"payer_user_id": 1,
				"category_id": 3,
				"notify": 1,
				"notify_days_before": 3,
				"url": "https://netflix.com",
				"logo": "netflix.png",
				"inactive": 0,
				"notes": "4K plan",
				"category_name": "Streaming",
				"payment_method_name": "Visa",
				"payer_user_name": "Cyrus"
			}
		}`)
	case "/api/subscriptions/set_subscriptions.php":
		writeJSON(`{"success": true, "title": "Subscription", "message": "Saved", "subscriptionId": 42}`)
	case "/api/subscriptions/get_monthly_cost.php":
		writeJSON(`{
			"success": true,
			"title": "2026-04",
			"monthly_cost": 49.95,
			"localized_monthly_cost": "$49.95",
			"currency_code": "USD",
			"currency_symbol": "$"
		}`)
	case "/api/subscriptions/get_ical_feed.php":
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nSUMMARY:Netflix\r\nEND:VCALENDAR\r\n")
	case "/api/categories/get_categories.php":
		writeJSON(`{
			"success": true,
			"title": "categories",
			"categories": [
				{"id": 1, "name": "Streaming", "order": 1, "in_use": 1},
				{"id": 2, "name": "Utilities", "order": 2, "in_use": 0}
			]
		}`)
	case "/api/categories/set_categories.php":
		writeJSON(`{"success": true, "title": "Category", "message": "Category updated", "categoryId": 7}`)
	case "/api/currencies/get_currencies.php":
		writeJSON(`{
			"success": true,
			"title": "currencies",
			"main_currency": 1,
			"currencies": [
				{"id": 1, "name": "US Dollar", "symbol": "$", "code": "USD", "rate": 1.0, "in_use": 1},
				{"id": 2, "name": "Euro", "symbol": "€", "code": "EUR", "rate": "0.9200", "in_use": 0}
			]
		}`)
	case "/api/currencies/set_currencies.php":
		writeJSON(`{"success": true, "title": "Currency", "message": "Currency saved", "currencyId": 8}`)
	case "/api/payment_methods/get_payment_methods.php":
		writeJSON(`{
			"success": true,
			"title": "payment_methods",
			"payment_methods": [
				{"id": 2, "name": "Visa", "icon": "visa.png", "enabled": 1, "order": 1, "in_use": 1}
			]
		}`)
	case "/api/payment_methods/set_payment_methods.php":
		writeJSON(`{"success": true, "title": "Payment Method", "message": "Payment method saved", "paymentId": 5}`)
	case "/api/household/get_household.php":
		writeJSON(`{
			"success": true,
			"title": "household",
			"household": [
				{"id": 1, "name": "Cyrus", "email": "cyrus@example.com", "in_use": 1}
			]
		}`)
	case "/api/household/set_household.php":
		writeJSON(`{"success": true, "title": "Household", "message": "Member saved", "memberId": 3}`)
	case "/api/settings/get_settings.php":
		writeJSON(`{
			"success": true,
			"title": "settings",
			"settings": {
				"dark_theme": 1,
				"monthly_price": 1,
				"convert_currency": 0,
				"remove_background": 0,
				"color_theme": "purple",
				"hide_disabled": 0,
				"disabled_to_bottom": 1,
				"show_original_price": 1,
				"mobile_nav": 0,
				"custom_css": {"css": "body { color: #fff; }"},
				"show_subscription_progress": 1,
				"week_starts_sunday": 0,
				"custom_colors": {"id": 1, "main_color": "#111111", "accent_color": "#222222", "hover_color": "#333333"}
			}
		}`)
	case "/api/settings/set_settings.php":
		writeJSON(`{"success": true, "title": "Settings", "message": "Settings updated"}`)
	case "/api/fixer/get_fixer.php":
		writeJSON(`{
			"success": true,
			"title": "fixer",
			"fixer": {"api_key": "fx_live_9999", "provider": 1, "provider_name": "apilayer"}
		}`)
	case "/api/fixer/set_fixer.php":
		writeJSON(`{"success": true, "title": "Fixer", "message": "Fixer updated"}`)
	case "/api/notifications/get_notification_settings.php":
		writeJSON(`{
			"success": true,
			"title": "notifications",
			"notification_settings": {
				"id": 1,
				"days": 3,
				"email_notifications": {"enabled": 1},
				"discord_notifications": {"enabled": 0},
				"gotify_notifications": [],
				"ntfy_notifications": [],
				"pushover_notifications": [],
				"telegram_notifications": {"enabled": 1},
				"webhook_notifications": [],
				"serverchan_notifications": []
			}
		}`)
	case "/api/users/get_user.php":
		writeJSON(`{
			"success": true,
			"title": "user",
			"user": {
				"id": 1,
				"username": "cyrus",
				"email": "cyrus@example.com",
				"main_currency": 1,
				"avatar": "avatar.png",
				"language": "en",
				"budget": 250.5,
				"totp_enabled": 1,
				"firstname": "Cyrus",
				"lastname": "Dev"
			}
		}`)
	case "/api/admin/get_admin_settings.php":
		writeJSON(`{
			"success": true,
			"title": "admin_settings",
			"admin_settings": {
				"registrations_open": 1,
				"max_users": 25,
				"require_email_verification": 1,
				"server_url": "https://wallos.example.com",
				"smtp_address": "smtp.example.com",
				"smtp_port": 587,
				"smtp_username": "mailer",
				"smtp_password": "secret",
				"from_email": "noreply@example.com",
				"encryption": "tls",
				"login_disabled": 0,
				"latest_version": "2.40.0",
				"update_notification": 1,
				"oidc_oauth_enabled": 1,
				"local_webhook_notifications_allowlist": "127.0.0.1"
			}
		}`)
	case "/api/admin/set_admin_settings.php":
		writeJSON(`{"success": true, "title": "Admin", "message": "Admin settings updated"}`)
	case "/api/admin/set_disable_password_login.php":
		writeJSON(`{"success": true, "title": "Admin", "message": "Password login updated"}`)
	case "/api/admin/get_oidc_settings.php":
		writeJSON(`{
			"success": true,
			"title": "oidc_settings",
			"oidc_enabled": 1,
			"oidc_settings": {
				"name": "Authentik",
				"client_id": "wallos-client",
				"client_secret": "oidc-secret",
				"authorization_url": "https://auth.example.com/authorize",
				"token_url": "https://auth.example.com/token",
				"user_info_url": "https://auth.example.com/userinfo",
				"redirect_url": "https://wallos.example.com/callback",
				"logout_url": "https://auth.example.com/logout",
				"user_identifier_field": "sub",
				"scopes": "openid email profile",
				"auth_style": "header",
				"auto_create_user": 1,
				"password_login_disabled": 0,
				"created_at": "2026-01-01 00:00:00",
				"updated_at": "2026-04-01 00:00:00"
			},
			"managed_fields": ["client_id"]
		}`)
	case "/api/admin/set_oidc_settings.php":
		writeJSON(`{"success": true, "title": "OIDC", "message": "OIDC settings updated"}`)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"success": false, "title": "Not Found", "message": "Unknown endpoint"}`)
	}
}

func isolateEnv(t *testing.T) string {
	t.Helper()
	t.Setenv(config.EnvURL, "")
	t.Setenv(config.EnvAPIKey, "")
	t.Setenv(config.EnvProfile, "")
	t.Setenv(config.EnvFormat, "")
	t.Setenv(config.EnvTimeout, "")
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	return filepath.Join(tmp, "config.yaml")
}

func execCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := cli.Execute(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func execWithServer(srv *mockWallos, cfgPath string, args ...string) (int, string, string) {
	full := append([]string{"--config", cfgPath, "--url", srv.server.URL, "--api-key", testAPIKey}, args...)
	return execCLI(full...)
}

func assertValidJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("expected valid JSON object, got error %v; output:\n%s", err, raw)
	}
	return m
}

func assertKeysEqual(t *testing.T, gotKeys []string, wantKeys []string) {
	t.Helper()
	g := append([]string(nil), gotKeys...)
	w := append([]string(nil), wantKeys...)
	sort.Strings(g)
	sort.Strings(w)
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("keys mismatch:\n got:  %v\n want: %v", g, w)
	}
}

func mapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func writeTempFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatalf("write temp file %s: %v", name, err)
	}
	return p
}

// -----------------------------------------------------------------------------
// 1. Output format & auto-detection
// -----------------------------------------------------------------------------

func TestOutputFormatAndAutoDetection(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("non-TTY defaults to valid JSON", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "categories", "list")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr)
		}
		if stderr != "" {
			t.Fatalf("expected empty stderr, got %q", stderr)
		}
		obj := assertValidJSON(t, stdout)
		if obj["success"] != true {
			t.Fatalf("expected success=true, got %v", obj["success"])
		}
	})

	t.Run("--format table renders aligned table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "--format", "table", "categories", "list")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr)
		}
		if json.Valid([]byte(stdout)) {
			t.Fatalf("expected table output, got JSON: %s", stdout)
		}
		for _, want := range []string{"ID", "NAME", "ORDER", "IN USE", "Streaming", "Utilities"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("expected table output to contain %q; got:\n%s", want, stdout)
			}
		}
	})

	t.Run("--format table renders KV for single object", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "--format", "table", "user", "get")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr)
		}
		for _, want := range []string{"Username:", "cyrus", "Email:", "cyrus@example.com"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("expected KV output to contain %q; got:\n%s", want, stdout)
			}
		}
	})

	t.Run("--json forces JSON even when WALLOS_FORMAT=table", func(t *testing.T) {
		t.Setenv(config.EnvFormat, "table")
		code, stdout, stderr := execWithServer(srv, cfgPath, "--json", "categories", "list")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d; stderr=%s", code, stderr)
		}
		obj := assertValidJSON(t, stdout)
		if obj["success"] != true {
			t.Fatalf("expected success=true, got %v", obj["success"])
		}
	})

	t.Run("invalid --format returns exit code 2", func(t *testing.T) {
		code, _, stderr := execWithServer(srv, cfgPath, "--format", "xml", "categories", "list")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d; stderr=%s", code, stderr)
		}
		errObj := assertValidJSON(t, stderr)
		if !strings.Contains(errObj["error"].(string), "invalid format") {
			t.Fatalf("unexpected stderr error: %v", errObj)
		}
	})
}

// -----------------------------------------------------------------------------
// 2. Core resource commands (JSON + table modes)
// -----------------------------------------------------------------------------

func TestSubscriptionsCommands(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("list JSON & table with filters via aliases", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "sub", "list", "--state", "active", "--sort", "price", "--convert-currency")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Method != http.MethodGet || req.Path != "/api/subscriptions/get_subscriptions.php" {
			t.Fatalf("unexpected request: %s %s", req.Method, req.Path)
		}
		if req.Query.Get("apiKey") != testAPIKey {
			t.Errorf("expected apiKey=%q, got %q", testAPIKey, req.Query.Get("apiKey"))
		}
		if req.Query.Get("state") != "0" || req.Query.Get("sort") != "price" || req.Query.Get("convert_currency") != "true" {
			t.Errorf("unexpected query params: %v", req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "subs", "list", "--state", "active")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"ID", "NAME", "PRICE", "CYCLE", "NEXT PAYMENT", "Netflix", "15.99", "Every month", "Streaming", "Visa", "Cyrus", "active"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table output missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("list invalid --sort returns exit 2", func(t *testing.T) {
		code, _, stderr := execWithServer(srv, cfgPath, "subscriptions", "list", "--sort", "bogus")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d; stderr=%s", code, stderr)
		}
		assertValidJSON(t, stderr)
	})

	t.Run("get JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "sub", "get", "10", "--convert-currency")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/subscriptions/get_subscription.php" || req.Query.Get("api_key") != testAPIKey || req.Query.Get("id") != "10" || req.Query.Get("convert_currency") != "true" {
			t.Fatalf("unexpected get request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "subscriptions", "get", "10")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"Name:", "Netflix", "Price:", "15.99", "Cycle:", "Every month", "Category:", "Streaming (#3)", "Notes:", "4K plan"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table output missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("add with --cycle monthly, --site-url (does not shadow global --url), and --logo-file upload", func(t *testing.T) {
		logoBytes := []byte("PNG-FAKE-LOGO-BYTES")
		logoPath := writeTempFile(t, "netflix.png", logoBytes)

		code, stdout, stderr := execWithServer(srv, cfgPath,
			"subscriptions", "add",
			"--name", "Netflix",
			"--price", "15.99",
			"--currency-id", "1",
			"--cycle", "monthly",
			"--next-payment", "2026-05-01",
			"--site-url", "https://netflix.com/account",
			"--logo-file", logoPath,
		)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		obj := assertValidJSON(t, stdout)
		if obj["subscriptionId"] != float64(42) {
			t.Errorf("expected subscriptionId=42, got %v", obj["subscriptionId"])
		}

		req := srv.last(t)
		if req.Method != http.MethodPost || req.Path != "/api/subscriptions/set_subscriptions.php" {
			t.Fatalf("unexpected request: %s %s", req.Method, req.Path)
		}
		if !strings.HasPrefix(req.ContentType, "multipart/form-data") {
			t.Fatalf("expected multipart/form-data, got %q", req.ContentType)
		}
		wantVals := map[string]string{
			"api_key":      testAPIKey,
			"action":       "add",
			"name":         "Netflix",
			"price":        "15.99",
			"currency_id":  "1",
			"frequency":    "1",
			"cycle":        "3",
			"next_payment": "2026-05-01",
			"url":          "https://netflix.com/account",
		}
		for k, want := range wantVals {
			got := ""
			if vs := req.MultipartVals[k]; len(vs) > 0 {
				got = vs[0]
			}
			if got != want {
				t.Errorf("multipart field %q = %q, want %q", k, got, want)
			}
		}
		up, ok := req.MultipartFiles["logo"]
		if !ok {
			t.Fatalf("expected uploaded file under field 'logo', got %v", req.MultipartFiles)
		}
		if up.Filename != "netflix.png" || !bytes.Equal(up.Content, logoBytes) {
			t.Errorf("uploaded logo mismatch: filename=%q content=%q", up.Filename, up.Content)
		}

		// Table mode
		code, stdout, stderr = execWithServer(srv, cfgPath,
			"--format", "table", "sub", "add",
			"--name", "Netflix", "--price", "15.99", "--currency-id", "1", "--cycle", "monthly", "--next-payment", "2026-05-01",
		)
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Subscription ID:") || !strings.Contains(stdout, "42") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("add mutual exclusion --logo-url + --logo-file returns exit 2", func(t *testing.T) {
		logoPath := writeTempFile(t, "icon.png", []byte("x"))
		code, _, stderr := execWithServer(srv, cfgPath,
			"sub", "add",
			"--name", "Test", "--price", "5", "--currency-id", "1", "--cycle", "monthly", "--next-payment", "2026-05-01",
			"--logo-url", "https://example.com/logo.png",
			"--logo-file", logoPath,
		)
		if code != 2 {
			t.Fatalf("expected exit 2, got %d; stderr=%s", code, stderr)
		}
		assertValidJSON(t, stderr)
	})

	t.Run("edit sends ONLY changed flags in multipart form", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "sub", "edit", "10", "--price", "19.99", "--notes", "upgraded")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Method != http.MethodPost || req.Path != "/api/subscriptions/set_subscriptions.php" {
			t.Fatalf("unexpected request: %s %s", req.Method, req.Path)
		}
		if !strings.HasPrefix(req.ContentType, "multipart/form-data") {
			t.Fatalf("expected multipart/form-data, got %q", req.ContentType)
		}
		assertKeysEqual(t, mapKeys(req.MultipartVals), []string{"api_key", "action", "id", "price", "notes"})
		if req.MultipartVals["action"][0] != "edit" || req.MultipartVals["id"][0] != "10" || req.MultipartVals["price"][0] != "19.99" || req.MultipartVals["notes"][0] != "upgraded" {
			t.Errorf("unexpected multipart values: %v", req.MultipartVals)
		}

		// Table mode
		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "sub", "edit", "10", "--price", "19.99")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") || !strings.Contains(stdout, "true") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("delete JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "sub", "delete", "10")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		assertKeysEqual(t, mapKeys(req.MultipartVals), []string{"api_key", "action", "id"})
		if req.MultipartVals["action"][0] != "delete" || req.MultipartVals["id"][0] != "10" {
			t.Errorf("unexpected delete multipart: %v", req.MultipartVals)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "sub", "delete", "10")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("cost explicit month/year and default current date (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "sub", "cost", "--month", "4", "--year", "2026")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/subscriptions/get_monthly_cost.php" || req.Query.Get("apiKey") != testAPIKey || req.Query.Get("month") != "4" || req.Query.Get("year") != "2026" {
			t.Fatalf("unexpected cost request: %s %v", req.Path, req.Query)
		}

		before := time.Now()
		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "subscriptions", "cost")
		after := time.Now()
		if code != 0 {
			t.Fatalf("default cost exit %d: %s", code, stderr)
		}
		req = srv.last(t)
		gotM, _ := strconv.Atoi(req.Query.Get("month"))
		gotY, _ := strconv.Atoi(req.Query.Get("year"))
		matchBefore := gotM == int(before.Month()) && gotY == before.Year()
		matchAfter := gotM == int(after.Month()) && gotY == after.Year()
		if !matchBefore && !matchAfter {
			t.Errorf("default cost sent month=%d year=%d, expected current date %d-%02d", gotM, gotY, before.Year(), before.Month())
		}
		for _, want := range []string{"Period:", "2026-04", "Monthly Cost:", "49.95", "Localized Cost:", "$49.95", "Currency:", "USD $"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table cost missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("ical stdout and -o file (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "sub", "ical", "--convert-currency")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "BEGIN:VCALENDAR") || !strings.Contains(stdout, "END:VCALENDAR") {
			t.Fatalf("expected raw iCal on stdout, got: %q", stdout)
		}
		req := srv.last(t)
		if req.Path != "/api/subscriptions/get_ical_feed.php" || req.Query.Get("api_key") != testAPIKey || req.Query.Get("convert_currency") != "true" {
			t.Fatalf("unexpected ical request: %s %v", req.Path, req.Query)
		}

		outFile := filepath.Join(t.TempDir(), "wallos.ics")
		code, stdout, stderr = execWithServer(srv, cfgPath, "sub", "ical", "-o", outFile)
		if code != 0 {
			t.Fatalf("ical -o exit %d: %s", code, stderr)
		}
		obj := assertValidJSON(t, stdout)
		if obj["success"] != true || obj["output"] != outFile {
			t.Errorf("unexpected ical -o JSON: %v", obj)
		}
		fileData, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("read ical file: %v", err)
		}
		if !strings.Contains(string(fileData), "BEGIN:VCALENDAR") {
			t.Errorf("unexpected ical file content: %q", string(fileData))
		}

		outFile2 := filepath.Join(t.TempDir(), "wallos2.ics")
		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "sub", "ical", "-o", outFile2)
		if code != 0 {
			t.Fatalf("ical -o table exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Output:") || !strings.Contains(stdout, outFile2) || !strings.Contains(stdout, "Bytes:") {
			t.Errorf("unexpected ical -o table output:\n%s", stdout)
		}
	})

	t.Run("HTML entities unescaped in table mode and preserved in JSON mode", func(t *testing.T) {
		srv.setOverride(func(w http.ResponseWriter, r *http.Request, capReq capturedRequest) bool {
			if capReq.Path != "/api/subscriptions/get_subscriptions.php" {
				return false
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{
				"success": true,
				"subscriptions": [{
					"id": 20,
					"name": "Sam&#039;s Club",
					"price": 260,
					"currency_id": 1,
					"next_payment": "2026-12-01",
					"cycle": 4,
					"frequency": 1,
					"category_name": "Food &amp; Retail"
				}]
			}`)
			return true
		})
		defer srv.reset()

		code, stdout, stderr := execWithServer(srv, cfgPath, "--format", "table", "sub", "list")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Sam's Club") || !strings.Contains(stdout, "Food & Retail") {
			t.Errorf("expected unescaped HTML entities in table output:\n%s", stdout)
		}
		if strings.Contains(stdout, "&#039;") || strings.Contains(stdout, "&amp;") {
			t.Errorf("unexpected raw HTML entities in table output:\n%s", stdout)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--json", "sub", "list")
		if code != 0 {
			t.Fatalf("json exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, `"name": "Sam&#039;s Club"`) {
			t.Errorf("expected lossless raw JSON output, got:\n%s", stdout)
		}
	})
}

func TestCategoriesCommands(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("list JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "cat", "list")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Method != http.MethodGet || req.Path != "/api/categories/get_categories.php" || req.Query.Get("apiKey") != testAPIKey {
			t.Fatalf("unexpected list request: %s %s %v", req.Method, req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "categories", "list")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"ID", "NAME", "ORDER", "IN USE", "Streaming", "yes", "Utilities", "no"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("add flag and positional (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "categories", "add", "--name", "Cloud")
		if code != 0 {
			t.Fatalf("flag add exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.ContentType != "application/json" || req.JSONBody["action"] != "add" || req.JSONBody["name"] != "Cloud" || req.JSONBody["api_key"] != testAPIKey {
			t.Fatalf("unexpected flag add request: ct=%q body=%v", req.ContentType, req.JSONBody)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "cat", "add", "Gaming")
		if code != 0 {
			t.Fatalf("positional add exit %d: %s", code, stderr)
		}
		req = srv.last(t)
		if req.ContentType != "application/json" || req.JSONBody["action"] != "add" || req.JSONBody["name"] != "Gaming" {
			t.Fatalf("unexpected positional add request: ct=%q body=%v", req.ContentType, req.JSONBody)
		}
		if !strings.Contains(stdout, "Category ID:") || !strings.Contains(stdout, "7") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("edit JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "cat", "edit", "7", "--name", "Entertainment")
		if code != 0 {
			t.Fatalf("edit exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.ContentType != "application/json" || req.JSONBody["action"] != "edit" || req.JSONBody["id"] != float64(7) || req.JSONBody["name"] != "Entertainment" || req.JSONBody["api_key"] != testAPIKey {
			t.Fatalf("unexpected edit request: ct=%q body=%v", req.ContentType, req.JSONBody)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "cat", "edit", "7", "Media")
		if code != 0 {
			t.Fatalf("table edit exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("delete verifies application/json body (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "cat", "delete", "7")
		if code != 0 {
			t.Fatalf("delete exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Method != http.MethodPost || req.Path != "/api/categories/set_categories.php" {
			t.Fatalf("unexpected request: %s %s", req.Method, req.Path)
		}
		if req.ContentType != "application/json" {
			t.Fatalf("expected Content-Type application/json, got %q", req.ContentType)
		}
		if req.JSONBody["action"] != "delete" || req.JSONBody["id"] != float64(7) || req.JSONBody["api_key"] != testAPIKey {
			t.Fatalf("unexpected delete JSON body: %v", req.JSONBody)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "categories", "delete", "7")
		if code != 0 {
			t.Fatalf("table delete exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})
}

func TestCurrenciesCommands(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("list JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "cur", "list")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/currencies/get_currencies.php" || req.Query.Get("apiKey") != testAPIKey {
			t.Fatalf("unexpected request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "currencies", "list")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"CODE", "SYMBOL", "RATE", "MAIN", "USD", "$", "1.0000", "EUR", "0.9200"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("add JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "cur", "add", "--name", "British Pound", "--symbol", "£", "--code", "GBP", "--rate", "0.79")
		if code != 0 {
			t.Fatalf("add exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if !strings.HasPrefix(req.ContentType, "application/x-www-form-urlencoded") {
			t.Fatalf("expected form encoding, got %q", req.ContentType)
		}
		if req.Form.Get("action") != "add" || req.Form.Get("name") != "British Pound" || req.Form.Get("symbol") != "£" || req.Form.Get("code") != "GBP" || req.Form.Get("rate") != "0.79" || req.Form.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected form: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "currencies", "add", "--name", "Yen", "--symbol", "¥", "--code", "JPY")
		if code != 0 {
			t.Fatalf("table add exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Currency ID:") || !strings.Contains(stdout, "8") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("edit with and without --rate (JSON & table)", func(t *testing.T) {
		// With --rate
		code, stdout, stderr := execWithServer(srv, cfgPath, "cur", "edit", "2", "--name", "Euro", "--symbol", "€", "--code", "EUR", "--rate", "0.95")
		if code != 0 {
			t.Fatalf("edit with rate exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Form.Get("action") != "edit" || req.Form.Get("id") != "2" || req.Form.Get("rate") != "0.95" {
			t.Fatalf("unexpected edit-with-rate form: %v", req.Form)
		}

		// Without --rate: rate key must NOT be sent
		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "cur", "edit", "2", "--name", "Euro", "--symbol", "€", "--code", "EUR")
		if code != 0 {
			t.Fatalf("edit without rate exit %d: %s", code, stderr)
		}
		req = srv.last(t)
		if req.Form.Has("rate") {
			t.Fatalf("expected rate to be omitted when --rate not passed, got form: %v", req.Form)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("delete JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "cur", "delete", "2")
		if code != 0 {
			t.Fatalf("delete exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Form.Get("action") != "delete" || req.Form.Get("id") != "2" || req.Form.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected delete form: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "currencies", "delete", "2")
		if code != 0 {
			t.Fatalf("table delete exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})
}

func TestPaymentMethodsCommands(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("list JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "pm", "list")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/payment_methods/get_payment_methods.php" || req.Query.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "payment-methods", "list")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"ID", "NAME", "ENABLED", "IN USE", "ICON", "Visa", "visa.png"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("add with --icon-file (JSON & table)", func(t *testing.T) {
		iconBytes := []byte("ICON-BINARY-DATA")
		iconPath := writeTempFile(t, "amex.png", iconBytes)

		code, stdout, stderr := execWithServer(srv, cfgPath, "pm", "add", "--name", "Amex", "--enabled=true", "--icon-file", iconPath)
		if code != 0 {
			t.Fatalf("add exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/payment_methods/set_payment_methods.php" || !strings.HasPrefix(req.ContentType, "multipart/form-data") {
			t.Fatalf("unexpected request: %s ct=%q", req.Path, req.ContentType)
		}
		if req.MultipartVals["action"][0] != "add" || req.MultipartVals["name"][0] != "Amex" || req.MultipartVals["enabled"][0] != "1" || req.MultipartVals["api_key"][0] != testAPIKey {
			t.Fatalf("unexpected multipart fields: %v", req.MultipartVals)
		}
		up, ok := req.MultipartFiles["paymenticon"]
		if !ok || up.Filename != "amex.png" || !bytes.Equal(up.Content, iconBytes) {
			t.Fatalf("unexpected uploaded icon: ok=%v up=%+v", ok, up)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "payment-methods", "add", "--name", "Amex")
		if code != 0 {
			t.Fatalf("table add exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Payment ID:") || !strings.Contains(stdout, "5") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("edit JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "pm", "edit", "5", "--name", "Amex Gold", "--enabled=false")
		if code != 0 {
			t.Fatalf("edit exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		assertKeysEqual(t, mapKeys(req.MultipartVals), []string{"api_key", "action", "id", "name", "enabled"})
		if req.MultipartVals["enabled"][0] != "0" || req.MultipartVals["name"][0] != "Amex Gold" {
			t.Fatalf("unexpected edit fields: %v", req.MultipartVals)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "pm", "edit", "5", "--enabled=true")
		if code != 0 {
			t.Fatalf("table edit exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("delete JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "pm", "delete", "5")
		if code != 0 {
			t.Fatalf("delete exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.MultipartVals["action"][0] != "delete" || req.MultipartVals["id"][0] != "5" {
			t.Fatalf("unexpected delete fields: %v", req.MultipartVals)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "pm", "delete", "5")
		if code != 0 {
			t.Fatalf("table delete exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})
}

func TestHouseholdCommands(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("list JSON & table via aliases", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "hh", "list")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/household/get_household.php" || req.Query.Get("apiKey") != testAPIKey {
			t.Fatalf("unexpected request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "members", "list")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"ID", "NAME", "EMAIL", "IN USE", "Cyrus", "cyrus@example.com"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("add JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "household", "add", "--name", "Alice", "--email", "alice@example.com")
		if code != 0 {
			t.Fatalf("add exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/household/set_household.php" || req.Form.Get("action") != "add" || req.Form.Get("name") != "Alice" || req.Form.Get("email") != "alice@example.com" || req.Form.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected add form: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "hh", "add", "--name", "Bob")
		if code != 0 {
			t.Fatalf("table add exit %d: %s", code, stderr)
		}
		req = srv.last(t)
		if req.Form.Has("email") {
			t.Errorf("expected email omitted when flag not set, got %v", req.Form)
		}
		if !strings.Contains(stdout, "Member ID:") || !strings.Contains(stdout, "3") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("edit including clearing --email empty string (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "hh", "edit", "3", "--name", "Alice Updated", "--email", "")
		if code != 0 {
			t.Fatalf("edit clear email exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Form.Get("action") != "edit" || req.Form.Get("id") != "3" || req.Form.Get("name") != "Alice Updated" {
			t.Fatalf("unexpected edit form: %v", req.Form)
		}
		if !req.Form.Has("email") || req.Form.Get("email") != "" {
			t.Fatalf("expected explicit empty email field in form, got %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "members", "edit", "3", "--name", "Alice", "--email", "alice@new.com")
		if code != 0 {
			t.Fatalf("table edit exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("delete JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "hh", "delete", "3")
		if code != 0 {
			t.Fatalf("delete exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Form.Get("action") != "delete" || req.Form.Get("id") != "3" {
			t.Fatalf("unexpected delete form: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "household", "delete", "3")
		if code != 0 {
			t.Fatalf("table delete exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})
}

func TestSettingsCommands(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("get JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "settings", "get")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/settings/get_settings.php" || req.Query.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "settings", "get")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"Dark Theme:", "dark (1)", "Color Theme:", "purple", "Main Color:", "#111111", "Custom CSS:", "body { color: #fff; }"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("set with --dark-theme dark and --css-file (JSON & table)", func(t *testing.T) {
		cssContent := ".card { border-radius: 8px; }"
		cssPath := writeTempFile(t, "custom.css", []byte(cssContent))

		code, stdout, stderr := execWithServer(srv, cfgPath, "settings", "set", "--dark-theme", "dark", "--css-file", cssPath)
		if code != 0 {
			t.Fatalf("set exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/settings/set_settings.php" || !strings.HasPrefix(req.ContentType, "application/x-www-form-urlencoded") {
			t.Fatalf("unexpected request: %s ct=%q", req.Path, req.ContentType)
		}
		assertKeysEqual(t, mapKeys(req.Form), []string{"api_key", "dark_theme", "css"})
		if req.Form.Get("dark_theme") != "1" || req.Form.Get("css") != cssContent {
			t.Fatalf("unexpected form values: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "settings", "set", "--dark-theme", "auto")
		if code != 0 {
			t.Fatalf("table set exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("set mutual exclusion --css + --css-file returns exit 2", func(t *testing.T) {
		cssPath := writeTempFile(t, "c.css", []byte("a{}"))
		code, _, stderr := execWithServer(srv, cfgPath, "settings", "set", "--css", "b{}", "--css-file", cssPath)
		if code != 2 {
			t.Fatalf("expected exit 2, got %d; stderr=%s", code, stderr)
		}
		assertValidJSON(t, stderr)
	})

	t.Run("set with no flags returns exit 2", func(t *testing.T) {
		code, _, stderr := execWithServer(srv, cfgPath, "settings", "set")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d; stderr=%s", code, stderr)
		}
		assertValidJSON(t, stderr)
	})
}

func TestFixerCommands(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("get JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "fixer", "get")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/fixer/get_fixer.php" || req.Query.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "fixer", "get")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"API Key:", "fx_live_9999", "Provider:", "apilayer (1)"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("set --provider apilayer (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "fixer", "set", "--key", "new_fixer_key", "--provider", "apilayer")
		if code != 0 {
			t.Fatalf("set exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/fixer/set_fixer.php" || req.Form.Get("fixer_api_key") != "new_fixer_key" || req.Form.Get("provider") != "1" || req.Form.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected fixer set form: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "fixer", "set", "--key", "new_fixer_key", "--provider", "fixer")
		if code != 0 {
			t.Fatalf("table set exit %d: %s", code, stderr)
		}
		if srv.last(t).Form.Get("provider") != "0" {
			t.Errorf("expected provider=0, got %q", srv.last(t).Form.Get("provider"))
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("clear JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "fixer", "clear")
		if code != 0 {
			t.Fatalf("clear exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/fixer/set_fixer.php" || !req.Form.Has("fixer_api_key") || req.Form.Get("fixer_api_key") != "" || req.Form.Has("provider") {
			t.Fatalf("unexpected fixer clear form: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "fixer", "clear")
		if code != 0 {
			t.Fatalf("table clear exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})
}

func TestNotificationsAndUserCommands(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("notifications get via notif alias (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "notif", "get")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/notifications/get_notification_settings.php" || req.Query.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "notifications", "get")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"Days Before:", "3", "Email:", "enabled", "Discord:", "disabled", "Gotify:", "not configured", "Telegram:", "enabled"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("wallos me and wallos user get (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "me")
		if code != 0 {
			t.Fatalf("me exit %d: %s", code, stderr)
		}
		obj := assertValidJSON(t, stdout)
		if obj["success"] != true {
			t.Fatalf("unexpected me response: %v", obj)
		}
		req := srv.last(t)
		if req.Path != "/api/users/get_user.php" || req.Query.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected me request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "user", "get")
		if code != 0 {
			t.Fatalf("user get table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"Username:", "cyrus", "Name:", "Cyrus Dev", "Email:", "cyrus@example.com", "TOTP Enabled:", "yes"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})
}

func TestAdminCommands(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("admin get JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "admin", "get")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/admin/get_admin_settings.php" || req.Query.Get("apiKey") != testAPIKey {
			t.Fatalf("unexpected admin get request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "admin", "get")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"Registrations Open:", "yes", "Max Users:", "25", "SMTP Port:", "587", "Encryption:", "tls", "Latest Version:", "2.40.0"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("admin set typed fields + --encryption tls (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath,
			"admin", "set",
			"--registrations-open=false",
			"--max-users", "50",
			"--smtp-port", "587",
			"--smtp-address", "mail.example.com",
			"--encryption", "tls",
		)
		if code != 0 {
			t.Fatalf("admin set exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/admin/set_admin_settings.php" {
			t.Fatalf("unexpected path: %s", req.Path)
		}
		assertKeysEqual(t, mapKeys(req.Form), []string{"api_key", "registrations_open", "max_users", "smtp_port", "smtp_address", "encryption"})
		if req.Form.Get("registrations_open") != "0" || req.Form.Get("max_users") != "50" || req.Form.Get("smtp_port") != "587" || req.Form.Get("encryption") != "tls" {
			t.Fatalf("unexpected admin set form: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "admin", "set", "--encryption", "ssl")
		if code != 0 {
			t.Fatalf("table set exit %d: %s", code, stderr)
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("admin set invalid --encryption returns exit 2", func(t *testing.T) {
		code, _, stderr := execWithServer(srv, cfgPath, "admin", "set", "--encryption", "starttls")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d; stderr=%s", code, stderr)
		}
		assertValidJSON(t, stderr)
	})

	t.Run("admin disable-password-login --disable=true (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "admin", "disable-password-login", "--disable=true")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/admin/set_disable_password_login.php" || req.Form.Get("disable") != "1" || req.Form.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected disable-password-login form: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "admin", "disable-password-login", "--disable=false")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		if srv.last(t).Form.Get("disable") != "0" {
			t.Errorf("expected disable=0, got %q", srv.last(t).Form.Get("disable"))
		}
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})

	t.Run("admin oidc get JSON & table", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "admin", "oidc", "get")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/admin/get_oidc_settings.php" || req.Query.Get("api_key") != testAPIKey {
			t.Fatalf("unexpected oidc get request: %s %v", req.Path, req.Query)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "admin", "oidc", "get")
		if code != 0 {
			t.Fatalf("table exit %d: %s", code, stderr)
		}
		for _, want := range []string{"OIDC Enabled:", "yes", "Name:", "Authentik", "Auth Style:", "header", "Managed Fields:", "client_id"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("table missing %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("admin oidc set sends ONLY changed flags (JSON & table)", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "admin", "oidc", "set", "--oidc-enabled=true", "--name", "Keycloak", "--auth-style", "header")
		if code != 0 {
			t.Fatalf("oidc set exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Path != "/api/admin/set_oidc_settings.php" {
			t.Fatalf("unexpected path: %s", req.Path)
		}
		assertKeysEqual(t, mapKeys(req.Form), []string{"api_key", "oidc_enabled", "name", "auth_style"})
		if req.Form.Get("oidc_enabled") != "1" || req.Form.Get("name") != "Keycloak" || req.Form.Get("auth_style") != "header" {
			t.Fatalf("unexpected oidc set form: %v", req.Form)
		}

		code, stdout, stderr = execWithServer(srv, cfgPath, "--format", "table", "admin", "oidc", "set", "--scopes", "openid email")
		if code != 0 {
			t.Fatalf("table oidc set exit %d: %s", code, stderr)
		}
		assertKeysEqual(t, mapKeys(srv.last(t).Form), []string{"api_key", "scopes"})
		if !strings.Contains(stdout, "Success:") {
			t.Errorf("unexpected table output:\n%s", stdout)
		}
	})
}

// -----------------------------------------------------------------------------
// 3. Config lifecycle
// -----------------------------------------------------------------------------

func TestConfigLifecycle(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	// 1) config set prod with --format json: format MUST NOT be persisted to config.yaml
	code, stdout, stderr := execCLI(
		"--config", cfgPath,
		"--format", "json",
		"config", "set", "prod",
		"--url", srv.server.URL,
		"--api-key", testAPIKey,
	)
	if code != 0 {
		t.Fatalf("config set prod failed (exit %d): %s", code, stderr)
	}
	setObj := assertValidJSON(t, stdout)
	if setObj["profile"] != "prod" || setObj["current_profile"] != "prod" {
		t.Fatalf("unexpected config set prod output: %v", setObj)
	}
	if setObj["api_key"] != config.MaskSecret(testAPIKey) {
		t.Errorf("expected masked api_key in output, got %v", setObj["api_key"])
	}

	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if loaded.Profiles["prod"].Format != "" {
		t.Fatalf("expected prod.Format to NOT be persisted from --format json, got %q", loaded.Profiles["prod"].Format)
	}
	rawYAML, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read config.yaml: %v", err)
	}
	if strings.Contains(string(rawYAML), "format:") {
		t.Fatalf("expected config.yaml to not contain format field, got:\n%s", string(rawYAML))
	}

	// 2) config set staging with --default-format table: format IS persisted!
	code, stdout, stderr = execCLI(
		"--config", cfgPath,
		"config", "set", "staging",
		"--url", srv.server.URL,
		"--api-key", "sk_staging_9876543210",
		"--default-format", "table",
		"--default-timeout", "15s",
	)
	if code != 0 {
		t.Fatalf("config set staging failed (exit %d): %s", code, stderr)
	}
	assertValidJSON(t, stdout)

	loaded, err = config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load config after staging: %v", err)
	}
	if loaded.Profiles["staging"].Format != "table" || loaded.Profiles["staging"].Timeout != "15s" {
		t.Fatalf("expected staging format=table timeout=15s persisted, got %+v", loaded.Profiles["staging"])
	}

	// 3) config list (JSON & table)
	code, stdout, stderr = execCLI("--config", cfgPath, "config", "list")
	if code != 0 {
		t.Fatalf("config list failed (exit %d): %s", code, stderr)
	}
	listObj := assertValidJSON(t, stdout)
	if listObj["current_profile"] != "prod" {
		t.Errorf("expected current_profile=prod, got %v", listObj["current_profile"])
	}
	if strings.Contains(stdout, testAPIKey) {
		t.Errorf("config list leaked unmasked API key")
	}

	code, stdout, stderr = execCLI("--config", cfgPath, "--format", "table", "config", "list")
	if code != 0 {
		t.Fatalf("config list table failed (exit %d): %s", code, stderr)
	}
	for _, want := range []string{"ACTIVE", "NAME", "URL", "prod", "staging", "table", "*"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("config list table missing %q:\n%s", want, stdout)
		}
	}

	// 4) config use staging
	code, stdout, stderr = execCLI("--config", cfgPath, "config", "use", "staging")
	if code != 0 {
		t.Fatalf("config use failed (exit %d): %s", code, stderr)
	}
	useObj := assertValidJSON(t, stdout)
	if useObj["current_profile"] != "staging" {
		t.Errorf("expected current_profile=staging, got %v", useObj["current_profile"])
	}

	// Switch back to prod for show/test
	code, _, stderr = execCLI("--config", cfgPath, "config", "use", "prod")
	if code != 0 {
		t.Fatalf("config use prod failed (exit %d): %s", code, stderr)
	}

	// 5) config show (masked by default, plain with --reveal)
	code, stdout, stderr = execCLI("--config", cfgPath, "config", "show")
	if code != 0 {
		t.Fatalf("config show failed (exit %d): %s", code, stderr)
	}
	showObj := assertValidJSON(t, stdout)
	if showObj["api_key"] != config.MaskSecret(testAPIKey) {
		t.Errorf("expected masked key %q, got %v", config.MaskSecret(testAPIKey), showObj["api_key"])
	}
	if strings.Contains(stdout, testAPIKey) {
		t.Errorf("config show without --reveal leaked plain key")
	}

	code, stdout, stderr = execCLI("--config", cfgPath, "config", "show", "--reveal")
	if code != 0 {
		t.Fatalf("config show --reveal failed (exit %d): %s", code, stderr)
	}
	revealObj := assertValidJSON(t, stdout)
	if revealObj["api_key"] != testAPIKey {
		t.Errorf("expected plain key %q with --reveal, got %v", testAPIKey, revealObj["api_key"])
	}

	code, stdout, stderr = execCLI("--config", cfgPath, "--format", "table", "config", "show", "prod", "--reveal")
	if code != 0 {
		t.Fatalf("config show table failed (exit %d): %s", code, stderr)
	}
	if !strings.Contains(stdout, testAPIKey) {
		t.Errorf("expected plain key in table --reveal:\n%s", stdout)
	}

	// 6) config test (calls get_user.php using saved profile)
	code, stdout, stderr = execCLI("--config", cfgPath, "config", "test")
	if code != 0 {
		t.Fatalf("config test failed (exit %d): %s", code, stderr)
	}
	testObj := assertValidJSON(t, stdout)
	if testObj["success"] != true || testObj["profile"] != "prod" {
		t.Errorf("unexpected config test output: %v", testObj)
	}
	req := srv.last(t)
	if req.Method != http.MethodGet || req.Path != "/api/users/get_user.php" || req.Query.Get("api_key") != testAPIKey {
		t.Fatalf("config test sent unexpected request: %s %s %v", req.Method, req.Path, req.Query)
	}

	code, stdout, stderr = execCLI("--config", cfgPath, "--format", "table", "config", "test")
	if code != 0 {
		t.Fatalf("config test table failed (exit %d): %s", code, stderr)
	}
	for _, want := range []string{"Status:", "ok", "Username:", "cyrus"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("config test table missing %q:\n%s", want, stdout)
		}
	}

	// 7) config remove staging
	code, stdout, stderr = execCLI("--config", cfgPath, "config", "remove", "staging")
	if code != 0 {
		t.Fatalf("config remove failed (exit %d): %s", code, stderr)
	}
	rmObj := assertValidJSON(t, stdout)
	if rmObj["removed"] != "staging" || rmObj["current_profile"] != "prod" {
		t.Errorf("unexpected config remove output: %v", rmObj)
	}
	loaded, err = config.Load(cfgPath)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if _, exists := loaded.Profiles["staging"]; exists {
		t.Fatalf("expected staging to be deleted from config file")
	}
}

// -----------------------------------------------------------------------------
// 4. raw command
// -----------------------------------------------------------------------------

func TestRawCommand(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("GET /api/categories/get_categories.php auto-selects apiKey", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "raw", "GET", "/api/categories/get_categories.php")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Method != http.MethodGet || req.Path != "/api/categories/get_categories.php" {
			t.Fatalf("unexpected request: %s %s", req.Method, req.Path)
		}
		if req.Query.Get("apiKey") != testAPIKey || req.Query.Has("api_key") {
			t.Fatalf("expected camelCase apiKey in query, got %v", req.Query)
		}
	})

	t.Run("POST /api/users/get_user.php with no --field/--body sends api_key in form body", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "raw", "POST", "/api/users/get_user.php")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.Method != http.MethodPost || req.Path != "/api/users/get_user.php" {
			t.Fatalf("unexpected request: %s %s", req.Method, req.Path)
		}
		if !strings.HasPrefix(req.ContentType, "application/x-www-form-urlencoded") {
			t.Fatalf("expected application/x-www-form-urlencoded, got %q", req.ContentType)
		}
		if req.Form.Get("api_key") != testAPIKey {
			t.Fatalf("expected api_key in form body, got %v", req.Form)
		}
		if req.Query.Has("api_key") || req.Query.Has("apiKey") {
			t.Fatalf("expected no auth param in query string for POST form, got %v", req.Query)
		}
	})

	t.Run("POST with inline --body JSON and --body @file.json", func(t *testing.T) {
		code, stdout, stderr := execWithServer(srv, cfgPath, "raw", "POST", "/api/categories/set_categories.php", "--body", `{"action":"add","name":"InlineCat"}`)
		if code != 0 {
			t.Fatalf("inline body exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if req.ContentType != "application/json" || req.JSONBody["action"] != "add" || req.JSONBody["name"] != "InlineCat" || req.JSONBody["api_key"] != testAPIKey {
			t.Fatalf("unexpected inline JSON request: ct=%q body=%v", req.ContentType, req.JSONBody)
		}

		bodyFile := writeTempFile(t, "payload.json", []byte(`{"action":"add","name":"FileCat"}`))
		code, stdout, stderr = execWithServer(srv, cfgPath, "raw", "POST", "/api/categories/set_categories.php", "--body", "@"+bodyFile)
		if code != 0 {
			t.Fatalf("file body exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req = srv.last(t)
		if req.ContentType != "application/json" || req.JSONBody["name"] != "FileCat" || req.JSONBody["api_key"] != testAPIKey {
			t.Fatalf("unexpected @file JSON request: ct=%q body=%v", req.ContentType, req.JSONBody)
		}
	})

	t.Run("POST with --file multipart upload", func(t *testing.T) {
		imgData := []byte("RAW-MULTIPART-FILE")
		imgPath := writeTempFile(t, "raw.png", imgData)

		code, stdout, stderr := execWithServer(srv, cfgPath,
			"raw", "POST", "/api/payment_methods/set_payment_methods.php",
			"--field", "action=add",
			"--field", "name=RawCard",
			"--file", "paymenticon="+imgPath,
		)
		if code != 0 {
			t.Fatalf("multipart exit %d: %s", code, stderr)
		}
		assertValidJSON(t, stdout)
		req := srv.last(t)
		if !strings.HasPrefix(req.ContentType, "multipart/form-data") {
			t.Fatalf("expected multipart/form-data, got %q", req.ContentType)
		}
		if req.MultipartVals["action"][0] != "add" || req.MultipartVals["name"][0] != "RawCard" || req.MultipartVals["api_key"][0] != testAPIKey {
			t.Fatalf("unexpected multipart fields: %v", req.MultipartVals)
		}
		up, ok := req.MultipartFiles["paymenticon"]
		if !ok || up.Filename != "raw.png" || !bytes.Equal(up.Content, imgData) {
			t.Fatalf("unexpected uploaded file: ok=%v up=%+v", ok, up)
		}
	})

	t.Run("GET with --binary -o file", func(t *testing.T) {
		outFile := filepath.Join(t.TempDir(), "feed.ics")
		code, stdout, stderr := execWithServer(srv, cfgPath, "raw", "GET", "/api/subscriptions/get_ical_feed.php", "--binary", "-o", outFile)
		if code != 0 {
			t.Fatalf("binary exit %d: %s", code, stderr)
		}
		obj := assertValidJSON(t, stdout)
		if obj["success"] != true || obj["output"] != outFile {
			t.Fatalf("unexpected binary summary: %v", obj)
		}
		data, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("read binary output: %v", err)
		}
		if !strings.Contains(string(data), "BEGIN:VCALENDAR") {
			t.Errorf("unexpected binary output content: %q", string(data))
		}
	})

	t.Run("invalid --content-type fails cleanly before reading --body @nonexistent", func(t *testing.T) {
		srv.reset()
		missingFile := filepath.Join(t.TempDir(), "does-not-exist.json")
		code, _, stderr := execWithServer(srv, cfgPath,
			"raw", "POST", "/api/categories/set_categories.php",
			"--content-type", "xml",
			"--body", "@"+missingFile,
		)
		if code != 2 {
			t.Fatalf("expected exit 2, got %d; stderr=%s", code, stderr)
		}
		errObj := assertValidJSON(t, stderr)
		errMsg := errObj["error"].(string)
		if !strings.Contains(errMsg, "invalid --content-type") {
			t.Fatalf("expected invalid --content-type error before file read, got: %q", errMsg)
		}
		if srv.count() != 0 {
			t.Fatalf("expected 0 requests to server, got %d", srv.count())
		}
	})
}

// -----------------------------------------------------------------------------
// 5. --dry-run on write commands & raw
// -----------------------------------------------------------------------------

func TestDryRun(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)
	maskedKey := config.MaskSecret(testAPIKey)

	cases := []struct {
		name            string
		args            []string
		wantMethod      string
		wantPathSubstr  string
		wantContentType string
	}{
		{
			name: "subscriptions add",
			args: []string{
				"--dry-run", "subscriptions", "add",
				"--name", "DrySub", "--price", "9.99", "--currency-id", "1", "--cycle", "monthly", "--next-payment", "2026-06-01",
			},
			wantMethod:      http.MethodPost,
			wantPathSubstr:  "/api/subscriptions/set_subscriptions.php",
			wantContentType: "multipart/form-data",
		},
		{
			name:            "categories delete",
			args:            []string{"--dry-run", "categories", "delete", "7"},
			wantMethod:      http.MethodPost,
			wantPathSubstr:  "/api/categories/set_categories.php",
			wantContentType: "application/json",
		},
		{
			name:            "settings set",
			args:            []string{"--dry-run", "settings", "set", "--dark-theme", "dark"},
			wantMethod:      http.MethodPost,
			wantPathSubstr:  "/api/settings/set_settings.php",
			wantContentType: "application/x-www-form-urlencoded",
		},
		{
			name:            "admin set",
			args:            []string{"--dry-run", "admin", "set", "--smtp-password", "super_secret_smtp_pw", "--encryption", "tls"},
			wantMethod:      http.MethodPost,
			wantPathSubstr:  "/api/admin/set_admin_settings.php",
			wantContentType: "application/x-www-form-urlencoded",
		},
		{
			name:            "raw POST JSON",
			args:            []string{"--dry-run", "raw", "POST", "/api/categories/set_categories.php", "--body", `{"action":"add","name":"DryRaw"}`},
			wantMethod:      http.MethodPost,
			wantPathSubstr:  "/api/categories/set_categories.php",
			wantContentType: "application/json",
		},
		{
			name:           "raw GET query",
			args:           []string{"--dry-run", "raw", "GET", "/api/categories/get_categories.php"},
			wantMethod:     http.MethodGet,
			wantPathSubstr: "/api/categories/get_categories.php",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv.reset()
			code, stdout, stderr := execWithServer(srv, cfgPath, tc.args...)
			if code != 0 {
				t.Fatalf("dry-run exit %d: %s", code, stderr)
			}
			if srv.count() != 0 {
				t.Fatalf("expected 0 HTTP requests during --dry-run, got %d", srv.count())
			}
			obj := assertValidJSON(t, stdout)
			if obj["dry_run"] != true {
				t.Errorf("expected dry_run=true, got %v", obj["dry_run"])
			}
			if obj["method"] != tc.wantMethod {
				t.Errorf("expected method=%q, got %v", tc.wantMethod, obj["method"])
			}
			if !strings.Contains(obj["url"].(string), tc.wantPathSubstr) {
				t.Errorf("expected url containing %q, got %v", tc.wantPathSubstr, obj["url"])
			}
			if tc.wantContentType != "" && obj["content_type"] != tc.wantContentType {
				t.Errorf("expected content_type=%q, got %v", tc.wantContentType, obj["content_type"])
			}
			if strings.Contains(stdout, testAPIKey) {
				t.Errorf("dry-run output leaked raw API key:\n%s", stdout)
			}
			if !strings.Contains(stdout, maskedKey) {
				t.Errorf("expected dry-run output to contain masked API key %q:\n%s", maskedKey, stdout)
			}
			if strings.Contains(stdout, "super_secret_smtp_pw") {
				t.Errorf("dry-run output leaked raw smtp_password:\n%s", stdout)
			}
		})
	}

	t.Run("dry-run table mode renders KV without sending request", func(t *testing.T) {
		srv.reset()
		code, stdout, stderr := execWithServer(srv, cfgPath, "--dry-run", "--format", "table", "categories", "delete", "7")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		if srv.count() != 0 {
			t.Fatalf("expected 0 requests, got %d", srv.count())
		}
		if !strings.Contains(stdout, "Dry Run:") || !strings.Contains(stdout, "true") || strings.Contains(stdout, testAPIKey) {
			t.Errorf("unexpected table dry-run output:\n%s", stdout)
		}
	})
}

// -----------------------------------------------------------------------------
// 6. Error handling & exit codes
// -----------------------------------------------------------------------------

func TestErrorHandlingAndExitCodes(t *testing.T) {
	cfgPath := isolateEnv(t)
	srv := newMockWallos(t)

	t.Run("HTTP 200 with success=false returns exit 1 and JSON error on stderr", func(t *testing.T) {
		srv.setOverride(func(w http.ResponseWriter, r *http.Request, _ capturedRequest) bool {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"success": false, "title": "Error", "message": "Category is in use"}`)
			return true
		})
		defer srv.reset()

		code, stdout, stderr := execWithServer(srv, cfgPath, "categories", "delete", "1")
		if code != 1 {
			t.Fatalf("expected exit 1, got %d; stdout=%s stderr=%s", code, stdout, stderr)
		}
		if stdout != "" {
			t.Errorf("expected empty stdout on error, got %q", stdout)
		}
		errObj := assertValidJSON(t, stderr)
		if errObj["success"] != false || errObj["title"] != "Error" || errObj["message"] != "Category is in use" {
			t.Fatalf("unexpected structured JSON error on stderr: %v", errObj)
		}
	})

	t.Run("HTTP 401 returns exit 1 and JSON error on stderr", func(t *testing.T) {
		srv.setOverride(func(w http.ResponseWriter, r *http.Request, _ capturedRequest) bool {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"success": false, "title": "Unauthorized", "message": "Invalid API key"}`)
			return true
		})
		defer srv.reset()

		code, stdout, stderr := execWithServer(srv, cfgPath, "user", "get")
		if code != 1 {
			t.Fatalf("expected exit 1, got %d; stdout=%s stderr=%s", code, stdout, stderr)
		}
		if stdout != "" {
			t.Errorf("expected empty stdout on 401, got %q", stdout)
		}
		errObj := assertValidJSON(t, stderr)
		if errObj["success"] != false || errObj["status"] != float64(401) || errObj["message"] != "Invalid API key" {
			t.Fatalf("unexpected 401 JSON error: %v", errObj)
		}
	})

	t.Run("usage and config errors return exit code 2", func(t *testing.T) {
		usageCases := [][]string{
			{"--format", "yaml", "user", "get"},
			{"--unknown-flag", "user", "get"},
			{"sub", "get"},
			{"sub", "get", "not-a-number"},
			{"sub", "list", "--sort", "unknown"},
			{"settings", "set"},
			{"admin", "disable-password-login"},
			{"fixer", "set"},
		}
		for _, args := range usageCases {
			code, _, stderr := execWithServer(srv, cfgPath, args...)
			if code != 2 {
				t.Errorf("args %v: expected exit 2, got %d; stderr=%s", args, code, stderr)
			}
			assertValidJSON(t, stderr)
		}

		// Missing URL / API key returns exit code 2.
		code, _, stderr := execCLI("--config", cfgPath, "user", "get")
		if code != 2 {
			t.Errorf("missing URL: expected exit 2, got %d; stderr=%s", code, stderr)
		}
		assertValidJSON(t, stderr)
	})

	t.Run("wallos version works even when WALLOS_PROFILE=nonexistent", func(t *testing.T) {
		t.Setenv(config.EnvProfile, "nonexistent")

		code, stdout, stderr := execCLI("--config", cfgPath, "version")
		if code != 0 {
			t.Fatalf("version JSON failed with WALLOS_PROFILE=nonexistent (exit %d): %s", code, stderr)
		}
		obj := assertValidJSON(t, stdout)
		if obj["version"] == "" || obj["go_version"] == "" {
			t.Fatalf("unexpected version JSON: %v", obj)
		}

		code, stdout, stderr = execCLI("--config", cfgPath, "--format", "table", "version")
		if code != 0 {
			t.Fatalf("version table failed with WALLOS_PROFILE=nonexistent (exit %d): %s", code, stderr)
		}
		if !strings.Contains(stdout, "Version:") || !strings.Contains(stdout, "Go Version:") {
			t.Errorf("unexpected version table output:\n%s", stdout)
		}
	})
}
