package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testAPIKey = "wallos_test_secret_key_9876"

func boolPtr(v bool) *bool        { return &v }
func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }
func strPtr(v string) *string     { return &v }

type capturedRequest struct {
	Method      string
	Path        string
	Query       url.Values
	ContentType string
	Form        url.Values
	JSON        map[string]any
	Multipart   map[string]string
	Files       map[string][]byte
	Filenames   map[string]string
}

func captureHTTPRequest(t *testing.T, r *http.Request) capturedRequest {
	t.Helper()
	cr := capturedRequest{
		Method:      r.Method,
		Path:        r.URL.Path,
		Query:       r.URL.Query(),
		ContentType: r.Header.Get("Content-Type"),
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read request body: %v", err)
		return cr
	}

	mediaType, params, _ := mime.ParseMediaType(cr.ContentType)
	switch mediaType {
	case "application/x-www-form-urlencoded":
		vals, err := url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("parse form body: %v", err)
			return cr
		}
		cr.Form = vals
	case "application/json":
		var m map[string]any
		if err := json.Unmarshal(body, &m); err != nil {
			t.Errorf("unmarshal json body: %v", err)
			return cr
		}
		cr.JSON = m
	case "multipart/form-data":
		mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		cr.Multipart = make(map[string]string)
		cr.Files = make(map[string][]byte)
		cr.Filenames = make(map[string]string)
		for {
			part, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Errorf("read multipart part: %v", err)
				return cr
			}
			data, err := io.ReadAll(part)
			if err != nil {
				t.Errorf("read multipart part data: %v", err)
				return cr
			}
			if part.FileName() != "" {
				cr.Files[part.FormName()] = data
				cr.Filenames[part.FormName()] = part.FileName()
			} else {
				cr.Multipart[part.FormName()] = string(data)
			}
		}
	}
	return cr
}

func TestAll24WallosEndpoints(t *testing.T) {
	var mu sync.Mutex
	var last capturedRequest
	visited := make(map[string]bool)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cr := captureHTTPRequest(t, r)
		mu.Lock()
		last = cr
		visited[r.Method+" "+r.URL.Path] = true
		mu.Unlock()

		if r.URL.Path == "/api/subscriptions/get_ical_feed.php" {
			w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
			_, _ = w.Write([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, testAPIKey, 5*time.Second)
	ctx := context.Background()

	getLast := func() capturedRequest {
		mu.Lock()
		defer mu.Unlock()
		return last
	}

	assertGETAuth := func(t *testing.T, cr capturedRequest, wantPath string, camel bool) {
		t.Helper()
		if cr.Method != http.MethodGet {
			t.Errorf("method = %q, want GET", cr.Method)
		}
		if cr.Path != wantPath {
			t.Errorf("path = %q, want %q", cr.Path, wantPath)
		}
		if camel {
			if got := cr.Query.Get("apiKey"); got != testAPIKey {
				t.Errorf("query apiKey = %q, want %q", got, testAPIKey)
			}
			if cr.Query.Has("api_key") {
				t.Errorf("unexpected snake_case api_key on camelCase endpoint %s", wantPath)
			}
		} else {
			if got := cr.Query.Get("api_key"); got != testAPIKey {
				t.Errorf("query api_key = %q, want %q", got, testAPIKey)
			}
			if cr.Query.Has("apiKey") {
				t.Errorf("unexpected camelCase apiKey on snake_case endpoint %s", wantPath)
			}
		}
	}

	// Prepare temp files for multipart upload tests.
	tmpDir := t.TempDir()
	logoPath := filepath.Join(tmpDir, "sub-logo.png")
	logoBytes := []byte("\x89PNG\r\n\x1a\nfake-sub-logo")
	if err := os.WriteFile(logoPath, logoBytes, 0o600); err != nil {
		t.Fatalf("write logo file: %v", err)
	}
	iconPath := filepath.Join(tmpDir, "card-icon.png")
	iconBytes := []byte("\x89PNG\r\n\x1a\nfake-payment-icon")
	if err := os.WriteFile(iconPath, iconBytes, 0o600); err != nil {
		t.Fatalf("write icon file: %v", err)
	}

	// 1. GET /api/subscriptions/get_subscriptions.php (apiKey)
	t.Run("1_get_subscriptions", func(t *testing.T) {
		_, err := client.ListSubscriptions(ctx, ListSubscriptionsOptions{
			Member:           "1,2",
			Category:         3,
			PaymentMethod:    4,
			State:            "0",
			DisabledToBottom: boolPtr(true),
			Sort:             "price",
			ConvertCurrency:  boolPtr(false),
		})
		if err != nil {
			t.Fatalf("ListSubscriptions error: %v", err)
		}
		cr := getLast()
		assertGETAuth(t, cr, "/api/subscriptions/get_subscriptions.php", true)
		wantQuery := map[string]string{
			"member":             "1,2",
			"category":           "3",
			"payment_method":     "4",
			"state":              "0",
			"disabled_to_bottom": "true",
			"sort":               "price",
			"convert_currency":   "false",
		}
		for k, v := range wantQuery {
			if got := cr.Query.Get(k); got != v {
				t.Errorf("query %q = %q, want %q", k, got, v)
			}
		}
	})

	// 2. GET /api/subscriptions/get_subscription.php (api_key)
	t.Run("2_get_subscription", func(t *testing.T) {
		_, err := client.GetSubscription(ctx, 42, boolPtr(true))
		if err != nil {
			t.Fatalf("GetSubscription error: %v", err)
		}
		cr := getLast()
		assertGETAuth(t, cr, "/api/subscriptions/get_subscription.php", false)
		if cr.Query.Get("id") != "42" || cr.Query.Get("convert_currency") != "true" {
			t.Errorf("unexpected query: %v", cr.Query)
		}
	})

	// 3. POST /api/subscriptions/set_subscriptions.php (api_key, multipart/form-data + file upload)
	t.Run("3_set_subscriptions_add_edit_delete", func(t *testing.T) {
		_, err := client.AddSubscription(ctx, SetSubscriptionRequest{
			Name:                      strPtr("Netflix"),
			Price:                     floatPtr(15.99),
			CurrencyID:                intPtr(1),
			Frequency:                 intPtr(1),
			Cycle:                     intPtr(3),
			NextPayment:               strPtr("2026-12-01"),
			StartDate:                 strPtr("2026-01-01"),
			AutoRenew:                 boolPtr(true),
			PaymentMethodID:           intPtr(2),
			PayerUserID:               intPtr(3),
			CategoryID:                intPtr(4),
			Notes:                     strPtr("4K plan"),
			URL:                       strPtr("https://netflix.com"),
			LogoURL:                   strPtr("https://netflix.com/logo.png"),
			LogoFile:                  logoPath,
			Notify:                    boolPtr(true),
			NotifyDaysBefore:          intPtr(3),
			Inactive:                  boolPtr(false),
			CancellationDate:          strPtr("2027-01-01"),
			ReplacementSubscriptionID: intPtr(9),
		})
		if err != nil {
			t.Fatalf("AddSubscription error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/subscriptions/set_subscriptions.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if !strings.HasPrefix(cr.ContentType, "multipart/form-data;") {
			t.Errorf("Content-Type = %q, want multipart/form-data", cr.ContentType)
		}
		wantFields := map[string]string{
			"api_key":                     testAPIKey,
			"action":                      "add",
			"name":                        "Netflix",
			"price":                       "15.99",
			"currency_id":                 "1",
			"frequency":                   "1",
			"cycle":                       "3",
			"next_payment":                "2026-12-01",
			"start_date":                  "2026-01-01",
			"auto_renew":                  "1",
			"payment_method_id":           "2",
			"payer_user_id":               "3",
			"category_id":                 "4",
			"notes":                       "4K plan",
			"url":                         "https://netflix.com",
			"logo_url":                    "https://netflix.com/logo.png",
			"notify":                      "1",
			"notify_days_before":          "3",
			"inactive":                    "0",
			"cancellation_date":           "2027-01-01",
			"replacement_subscription_id": "9",
		}
		for k, v := range wantFields {
			if got := cr.Multipart[k]; got != v {
				t.Errorf("multipart field %q = %q, want %q", k, got, v)
			}
		}
		if cr.Filenames["logo"] != "sub-logo.png" {
			t.Errorf("uploaded logo filename = %q, want sub-logo.png", cr.Filenames["logo"])
		}
		if !bytes.Equal(cr.Files["logo"], logoBytes) {
			t.Errorf("uploaded logo content mismatch")
		}

		// Edit and Delete helpers
		if _, err := client.EditSubscription(ctx, 7, SetSubscriptionRequest{Name: strPtr("Netflix Ultra")}); err != nil {
			t.Fatalf("EditSubscription error: %v", err)
		}
		crEdit := getLast()
		if crEdit.Multipart["action"] != "edit" || crEdit.Multipart["id"] != "7" || crEdit.Multipart["name"] != "Netflix Ultra" {
			t.Errorf("unexpected EditSubscription fields: %v", crEdit.Multipart)
		}

		if _, err := client.DeleteSubscription(ctx, 7); err != nil {
			t.Fatalf("DeleteSubscription error: %v", err)
		}
		crDel := getLast()
		if crDel.Multipart["action"] != "delete" || crDel.Multipart["id"] != "7" {
			t.Errorf("unexpected DeleteSubscription fields: %v", crDel.Multipart)
		}
	})

	// 4. GET /api/subscriptions/get_monthly_cost.php (apiKey)
	t.Run("4_get_monthly_cost", func(t *testing.T) {
		_, err := client.GetMonthlyCost(ctx, 11, 2026)
		if err != nil {
			t.Fatalf("GetMonthlyCost error: %v", err)
		}
		cr := getLast()
		assertGETAuth(t, cr, "/api/subscriptions/get_monthly_cost.php", true)
		if cr.Query.Get("month") != "11" || cr.Query.Get("year") != "2026" {
			t.Errorf("unexpected query: %v", cr.Query)
		}
	})

	// 5. GET /api/subscriptions/get_ical_feed.php (api_key, binary)
	t.Run("5_get_ical_feed", func(t *testing.T) {
		resp, err := client.GetICalFeed(ctx, boolPtr(true))
		if err != nil {
			t.Fatalf("GetICalFeed error: %v", err)
		}
		cr := getLast()
		assertGETAuth(t, cr, "/api/subscriptions/get_ical_feed.php", false)
		if cr.Query.Get("convert_currency") != "true" {
			t.Errorf("convert_currency = %q, want true", cr.Query.Get("convert_currency"))
		}
		if !bytes.Contains(resp.Bytes, []byte("BEGIN:VCALENDAR")) {
			t.Errorf("unexpected iCal response: %q", string(resp.Bytes))
		}
	})

	// 6. GET /api/categories/get_categories.php (apiKey)
	t.Run("6_get_categories", func(t *testing.T) {
		if _, err := client.ListCategories(ctx); err != nil {
			t.Fatalf("ListCategories error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/categories/get_categories.php", true)
	})

	// 7. POST /api/categories/set_categories.php (api_key, application/json)
	t.Run("7_set_categories_json", func(t *testing.T) {
		if _, err := client.AddCategory(ctx, "Streaming"); err != nil {
			t.Fatalf("AddCategory error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/categories/set_categories.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if cr.ContentType != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", cr.ContentType)
		}
		if cr.JSON["api_key"] != testAPIKey || cr.JSON["action"] != "add" || cr.JSON["name"] != "Streaming" {
			t.Errorf("unexpected JSON payload: %#v", cr.JSON)
		}
		if _, hasID := cr.JSON["id"]; hasID {
			t.Errorf("expected no id on AddCategory, got %#v", cr.JSON)
		}

		if _, err := client.EditCategory(ctx, 5, "Media"); err != nil {
			t.Fatalf("EditCategory error: %v", err)
		}
		crEdit := getLast()
		if crEdit.JSON["action"] != "edit" || crEdit.JSON["id"] != float64(5) || crEdit.JSON["name"] != "Media" {
			t.Errorf("unexpected EditCategory JSON: %#v", crEdit.JSON)
		}

		if _, err := client.DeleteCategory(ctx, 5); err != nil {
			t.Fatalf("DeleteCategory error: %v", err)
		}
		crDel := getLast()
		if crDel.JSON["action"] != "delete" || crDel.JSON["id"] != float64(5) {
			t.Errorf("unexpected DeleteCategory JSON: %#v", crDel.JSON)
		}
	})

	// 8. GET /api/currencies/get_currencies.php (apiKey)
	t.Run("8_get_currencies", func(t *testing.T) {
		if _, err := client.ListCurrencies(ctx); err != nil {
			t.Fatalf("ListCurrencies error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/currencies/get_currencies.php", true)
	})

	// 9. POST /api/currencies/set_currencies.php (api_key, form)
	t.Run("9_set_currencies", func(t *testing.T) {
		if _, err := client.AddCurrency(ctx, "Euro", "€", "EUR", floatPtr(0.92)); err != nil {
			t.Fatalf("AddCurrency error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/currencies/set_currencies.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if cr.ContentType != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", cr.ContentType)
		}
		want := map[string]string{
			"api_key": testAPIKey,
			"action":  "add",
			"name":    "Euro",
			"symbol":  "€",
			"code":    "EUR",
			"rate":    "0.92",
		}
		for k, v := range want {
			if got := cr.Form.Get(k); got != v {
				t.Errorf("form %q = %q, want %q", k, got, v)
			}
		}

		if _, err := client.EditCurrency(ctx, 2, "Euro", "€", "EUR", floatPtr(0.95)); err != nil {
			t.Fatalf("EditCurrency error: %v", err)
		}
		if crEdit := getLast(); crEdit.Form.Get("action") != "edit" || crEdit.Form.Get("id") != "2" || crEdit.Form.Get("rate") != "0.95" {
			t.Errorf("unexpected EditCurrency form: %v", crEdit.Form)
		}

		if _, err := client.DeleteCurrency(ctx, 2); err != nil {
			t.Fatalf("DeleteCurrency error: %v", err)
		}
		if crDel := getLast(); crDel.Form.Get("action") != "delete" || crDel.Form.Get("id") != "2" {
			t.Errorf("unexpected DeleteCurrency form: %v", crDel.Form)
		}
	})

	// 10. GET /api/payment_methods/get_payment_methods.php (api_key)
	t.Run("10_get_payment_methods", func(t *testing.T) {
		if _, err := client.ListPaymentMethods(ctx); err != nil {
			t.Fatalf("ListPaymentMethods error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/payment_methods/get_payment_methods.php", false)
	})

	// 11. POST /api/payment_methods/set_payment_methods.php (api_key, multipart/form-data + file upload)
	t.Run("11_set_payment_methods", func(t *testing.T) {
		if _, err := client.AddPaymentMethod(ctx, PaymentMethodAddRequest{
			Name:     "Visa",
			Enabled:  boolPtr(true),
			IconURL:  "https://example.com/visa.png",
			IconFile: iconPath,
		}); err != nil {
			t.Fatalf("AddPaymentMethod error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/payment_methods/set_payment_methods.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if !strings.HasPrefix(cr.ContentType, "multipart/form-data;") {
			t.Errorf("Content-Type = %q, want multipart/form-data", cr.ContentType)
		}
		if cr.Multipart["api_key"] != testAPIKey || cr.Multipart["action"] != "add" || cr.Multipart["name"] != "Visa" || cr.Multipart["enabled"] != "1" || cr.Multipart["icon_url"] != "https://example.com/visa.png" {
			t.Errorf("unexpected multipart fields: %v", cr.Multipart)
		}
		if cr.Filenames["paymenticon"] != "card-icon.png" {
			t.Errorf("uploaded filename = %q, want card-icon.png", cr.Filenames["paymenticon"])
		}
		if !bytes.Equal(cr.Files["paymenticon"], iconBytes) {
			t.Errorf("uploaded paymenticon content mismatch")
		}

		if _, err := client.EditPaymentMethod(ctx, PaymentMethodEditRequest{
			ID:      3,
			Name:    strPtr("Visa Gold"),
			Enabled: boolPtr(false),
		}); err != nil {
			t.Fatalf("EditPaymentMethod error: %v", err)
		}
		if crEdit := getLast(); crEdit.Multipart["action"] != "edit" || crEdit.Multipart["id"] != "3" || crEdit.Multipart["name"] != "Visa Gold" || crEdit.Multipart["enabled"] != "0" {
			t.Errorf("unexpected EditPaymentMethod fields: %v", crEdit.Multipart)
		}

		if _, err := client.DeletePaymentMethod(ctx, 3); err != nil {
			t.Fatalf("DeletePaymentMethod error: %v", err)
		}
		if crDel := getLast(); crDel.Multipart["action"] != "delete" || crDel.Multipart["id"] != "3" {
			t.Errorf("unexpected DeletePaymentMethod fields: %v", crDel.Multipart)
		}
	})

	// 12. GET /api/household/get_household.php (apiKey)
	t.Run("12_get_household", func(t *testing.T) {
		if _, err := client.ListHousehold(ctx); err != nil {
			t.Fatalf("ListHousehold error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/household/get_household.php", true)
	})

	// 13. POST /api/household/set_household.php (api_key, form)
	t.Run("13_set_household", func(t *testing.T) {
		if _, err := client.AddHouseholdMember(ctx, HouseholdAddRequest{
			Name:  "Alice",
			Email: strPtr("alice@example.com"),
		}); err != nil {
			t.Fatalf("AddHouseholdMember error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/household/set_household.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if cr.ContentType != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", cr.ContentType)
		}
		if cr.Form.Get("api_key") != testAPIKey || cr.Form.Get("action") != "add" || cr.Form.Get("name") != "Alice" || cr.Form.Get("email") != "alice@example.com" {
			t.Errorf("unexpected form: %v", cr.Form)
		}

		if _, err := client.EditHouseholdMember(ctx, HouseholdEditRequest{ID: 4, Name: "Alice B", Email: strPtr("")}); err != nil {
			t.Fatalf("EditHouseholdMember error: %v", err)
		}
		if crEdit := getLast(); crEdit.Form.Get("action") != "edit" || crEdit.Form.Get("id") != "4" || crEdit.Form.Get("name") != "Alice B" || !crEdit.Form.Has("email") {
			t.Errorf("unexpected EditHouseholdMember form: %v", crEdit.Form)
		}

		if _, err := client.DeleteHouseholdMember(ctx, 4); err != nil {
			t.Fatalf("DeleteHouseholdMember error: %v", err)
		}
		if crDel := getLast(); crDel.Form.Get("action") != "delete" || crDel.Form.Get("id") != "4" {
			t.Errorf("unexpected DeleteHouseholdMember form: %v", crDel.Form)
		}
	})

	// 14. GET /api/settings/get_settings.php (api_key)
	t.Run("14_get_settings", func(t *testing.T) {
		if _, err := client.GetSettings(ctx); err != nil {
			t.Fatalf("GetSettings error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/settings/get_settings.php", false)
	})

	// 15. POST /api/settings/set_settings.php (api_key, form)
	t.Run("15_set_settings", func(t *testing.T) {
		if _, err := client.SetSettings(ctx, SettingsUpdateRequest{
			DarkTheme:                intPtr(2),
			ColorTheme:               strPtr("blue"),
			MonthlyPrice:             boolPtr(true),
			ConvertCurrency:          boolPtr(false),
			ShowOriginalPrice:        boolPtr(true),
			MobileNav:                boolPtr(false),
			ShowSubscriptionProgress: boolPtr(true),
			WeekStartsSunday:         boolPtr(false),
			DisabledToBottom:         boolPtr(true),
			HideDisabled:             boolPtr(false),
			RemoveBackground:         boolPtr(true),
			MainColor:                strPtr("#112233"),
			AccentColor:              strPtr("#445566"),
			HoverColor:               strPtr("#778899"),
			CSS:                      strPtr("body { margin: 0; }"),
		}); err != nil {
			t.Fatalf("SetSettings error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/settings/set_settings.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if cr.ContentType != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", cr.ContentType)
		}
		want := map[string]string{
			"api_key":                    testAPIKey,
			"dark_theme":                 "2",
			"color_theme":                "blue",
			"monthly_price":              "1",
			"convert_currency":           "0",
			"show_original_price":        "1",
			"mobile_nav":                 "0",
			"show_subscription_progress": "1",
			"week_starts_sunday":         "0",
			"disabled_to_bottom":         "1",
			"hide_disabled":              "0",
			"remove_background":          "1",
			"main_color":                 "#112233",
			"accent_color":               "#445566",
			"hover_color":                "#778899",
			"css":                        "body { margin: 0; }",
		}
		for k, v := range want {
			if got := cr.Form.Get(k); got != v {
				t.Errorf("form %q = %q, want %q", k, got, v)
			}
		}
	})

	// 16. GET /api/fixer/get_fixer.php (api_key)
	t.Run("16_get_fixer", func(t *testing.T) {
		if _, err := client.GetFixer(ctx); err != nil {
			t.Fatalf("GetFixer error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/fixer/get_fixer.php", false)
	})

	// 17. POST /api/fixer/set_fixer.php (api_key, form)
	t.Run("17_set_fixer", func(t *testing.T) {
		if _, err := client.SetFixer(ctx, "fixer_live_key_1234", intPtr(1)); err != nil {
			t.Fatalf("SetFixer error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/fixer/set_fixer.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if cr.ContentType != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", cr.ContentType)
		}
		if cr.Form.Get("api_key") != testAPIKey || cr.Form.Get("fixer_api_key") != "fixer_live_key_1234" || cr.Form.Get("provider") != "1" {
			t.Errorf("unexpected form: %v", cr.Form)
		}

		if _, err := client.ClearFixer(ctx); err != nil {
			t.Fatalf("ClearFixer error: %v", err)
		}
		crClear := getLast()
		if !crClear.Form.Has("fixer_api_key") || crClear.Form.Get("fixer_api_key") != "" || crClear.Form.Has("provider") {
			t.Errorf("unexpected ClearFixer form: %v", crClear.Form)
		}
	})

	// 18. GET /api/notifications/get_notification_settings.php (api_key)
	t.Run("18_get_notification_settings", func(t *testing.T) {
		if _, err := client.GetNotificationSettings(ctx); err != nil {
			t.Fatalf("GetNotificationSettings error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/notifications/get_notification_settings.php", false)
	})

	// 19. GET /api/users/get_user.php (api_key)
	t.Run("19_get_user", func(t *testing.T) {
		if _, err := client.GetUser(ctx); err != nil {
			t.Fatalf("GetUser error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/users/get_user.php", false)
	})

	// 20. GET /api/admin/get_admin_settings.php (apiKey)
	t.Run("20_get_admin_settings", func(t *testing.T) {
		if _, err := client.GetAdminSettings(ctx); err != nil {
			t.Fatalf("GetAdminSettings error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/admin/get_admin_settings.php", true)
	})

	// 21. POST /api/admin/set_admin_settings.php (api_key, form)
	t.Run("21_set_admin_settings", func(t *testing.T) {
		if _, err := client.SetAdminSettings(ctx, AdminSettingsUpdateRequest{
			RegistrationsOpen:                  boolPtr(true),
			MaxUsers:                           intPtr(25),
			RequireEmailVerification:           boolPtr(false),
			ServerURL:                          strPtr("https://wallos.example.com"),
			SMTPAddress:                        strPtr("smtp.example.com"),
			SMTPPort:                           intPtr(587),
			SMTPUsername:                       strPtr("mailer"),
			SMTPPassword:                       strPtr("smtp_secret_pass_99"),
			FromEmail:                          strPtr("noreply@example.com"),
			Encryption:                         strPtr("tls"),
			LoginDisabled:                      boolPtr(false),
			UpdateNotification:                 boolPtr(true),
			OIDCOAuthEnabled:                   boolPtr(true),
			LocalWebhookNotificationsAllowlist: strPtr("127.0.0.1,10.0.0.0/8"),
		}); err != nil {
			t.Fatalf("SetAdminSettings error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/admin/set_admin_settings.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if cr.ContentType != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", cr.ContentType)
		}
		want := map[string]string{
			"api_key":                               testAPIKey,
			"registrations_open":                    "1",
			"max_users":                             "25",
			"require_email_verification":            "0",
			"server_url":                            "https://wallos.example.com",
			"smtp_address":                          "smtp.example.com",
			"smtp_port":                             "587",
			"smtp_username":                         "mailer",
			"smtp_password":                         "smtp_secret_pass_99",
			"from_email":                            "noreply@example.com",
			"encryption":                            "tls",
			"login_disabled":                        "0",
			"update_notification":                   "1",
			"oidc_oauth_enabled":                    "1",
			"local_webhook_notifications_allowlist": "127.0.0.1,10.0.0.0/8",
		}
		for k, v := range want {
			if got := cr.Form.Get(k); got != v {
				t.Errorf("form %q = %q, want %q", k, got, v)
			}
		}
	})

	// 22. POST /api/admin/set_disable_password_login.php (api_key, form)
	t.Run("22_set_disable_password_login", func(t *testing.T) {
		if _, err := client.SetDisablePasswordLogin(ctx, true); err != nil {
			t.Fatalf("SetDisablePasswordLogin error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/admin/set_disable_password_login.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if cr.ContentType != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", cr.ContentType)
		}
		if cr.Form.Get("api_key") != testAPIKey || cr.Form.Get("disable") != "1" {
			t.Errorf("unexpected form: %v", cr.Form)
		}
	})

	// 23. GET /api/admin/get_oidc_settings.php (api_key)
	t.Run("23_get_oidc_settings", func(t *testing.T) {
		if _, err := client.GetOIDCSettings(ctx); err != nil {
			t.Fatalf("GetOIDCSettings error: %v", err)
		}
		assertGETAuth(t, getLast(), "/api/admin/get_oidc_settings.php", false)
	})

	// 24. POST /api/admin/set_oidc_settings.php (api_key, form)
	t.Run("24_set_oidc_settings", func(t *testing.T) {
		if _, err := client.SetOIDCSettings(ctx, OIDCSettingsUpdateRequest{
			OIDCEnabled:           boolPtr(true),
			Name:                  strPtr("Authelia"),
			ClientID:              strPtr("wallos-client"),
			ClientSecret:          strPtr("oidc_super_secret_5678"),
			AuthorizationURL:      strPtr("https://auth.example.com/authorize"),
			TokenURL:              strPtr("https://auth.example.com/token"),
			UserInfoURL:           strPtr("https://auth.example.com/userinfo"),
			RedirectURL:           strPtr("https://wallos.example.com/oidc"),
			LogoutURL:             strPtr("https://auth.example.com/logout"),
			UserIdentifierField:   strPtr("preferred_username"),
			Scopes:                strPtr("openid profile email"),
			AuthStyle:             strPtr("in_params"),
			AutoCreateUser:        boolPtr(true),
			PasswordLoginDisabled: boolPtr(false),
			RequireEmailVerified:  boolPtr(true),
		}); err != nil {
			t.Fatalf("SetOIDCSettings error: %v", err)
		}
		cr := getLast()
		if cr.Method != http.MethodPost || cr.Path != "/api/admin/set_oidc_settings.php" {
			t.Fatalf("unexpected method/path: %s %s", cr.Method, cr.Path)
		}
		if cr.ContentType != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", cr.ContentType)
		}
		want := map[string]string{
			"api_key":                 testAPIKey,
			"oidc_enabled":            "1",
			"name":                    "Authelia",
			"client_id":               "wallos-client",
			"client_secret":           "oidc_super_secret_5678",
			"authorization_url":       "https://auth.example.com/authorize",
			"token_url":               "https://auth.example.com/token",
			"user_info_url":           "https://auth.example.com/userinfo",
			"redirect_url":            "https://wallos.example.com/oidc",
			"logout_url":              "https://auth.example.com/logout",
			"user_identifier_field":   "preferred_username",
			"scopes":                  "openid profile email",
			"auth_style":              "in_params",
			"auto_create_user":        "1",
			"password_login_disabled": "0",
			"require_email_verified":  "1",
		}
		for k, v := range want {
			if got := cr.Form.Get(k); got != v {
				t.Errorf("form %q = %q, want %q", k, got, v)
			}
		}
	})

	mu.Lock()
	count := len(visited)
	mu.Unlock()
	if count != 24 {
		t.Errorf("visited %d distinct endpoints, want all 24; visited=%v", count, visited)
	}
}

func TestGetICalFeedBinaryAndErrors(t *testing.T) {
	t.Run("binary text/calendar success", func(t *testing.T) {
		const ics = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Wallos//EN\r\nEND:VCALENDAR\r\n"
		var mu sync.Mutex
		var gotAccept string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			gotAccept = r.Header.Get("Accept")
			mu.Unlock()
			w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
			_, _ = w.Write([]byte(ics))
		}))
		defer srv.Close()

		c := NewClient(srv.URL, testAPIKey, 5*time.Second)
		resp, err := c.GetICalFeed(context.Background(), nil)
		if err != nil {
			t.Fatalf("GetICalFeed error: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("StatusCode = %d, want 200", resp.StatusCode)
		}
		if !strings.HasPrefix(resp.ContentType, "text/calendar") {
			t.Errorf("ContentType = %q, want text/calendar", resp.ContentType)
		}
		if string(resp.Bytes) != ics {
			t.Errorf("Bytes = %q, want %q", string(resp.Bytes), ics)
		}
		mu.Lock()
		accept := gotAccept
		mu.Unlock()
		if accept == "application/json" {
			t.Errorf("ExpectBinary should not force Accept: application/json")
		}
	})

	t.Run("401 JSON error returns APIError", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"title":"Unauthorized","message":"Invalid API key"}`))
		}))
		defer srv.Close()

		c := NewClient(srv.URL, testAPIKey, 5*time.Second)
		_, err := c.GetICalFeed(context.Background(), nil)
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T (%v)", err, err)
		}
		if apiErr.StatusCode != http.StatusUnauthorized || apiErr.Title != "Unauthorized" || apiErr.Message != "Invalid API key" {
			t.Errorf("unexpected APIError: %+v", apiErr)
		}
	})

	t.Run("200 JSON error on binary endpoint returns APIError", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":false,"title":"Feed disabled","message":"Enable iCal in settings"}`))
		}))
		defer srv.Close()

		c := NewClient(srv.URL, testAPIKey, 5*time.Second)
		_, err := c.GetICalFeed(context.Background(), nil)
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T (%v)", err, err)
		}
		if apiErr.Title != "Feed disabled" {
			t.Errorf("Title = %q, want Feed disabled", apiErr.Title)
		}
	})

	t.Run("500 plain text on binary endpoint returns APIError", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("internal calendar crash"))
		}))
		defer srv.Close()

		c := NewClient(srv.URL, testAPIKey, 5*time.Second)
		_, err := c.GetICalFeed(context.Background(), nil)
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T (%v)", err, err)
		}
		if apiErr.StatusCode != http.StatusInternalServerError || !strings.Contains(apiErr.RawBody, "internal calendar crash") {
			t.Errorf("unexpected APIError: %+v", apiErr)
		}
	})
}

func TestErrorNormalization(t *testing.T) {
	t.Run("HTTP 200 with success=false returns structured APIError", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":false,"title":"Validation Failed","message":"Category already exists","notes":["duplicate name","use edit instead"]}`))
		}))
		defer srv.Close()

		c := NewClient(srv.URL, testAPIKey, 5*time.Second)
		_, err := c.AddCategory(context.Background(), "Streaming")
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T (%v)", err, err)
		}
		if apiErr.StatusCode != http.StatusOK {
			t.Errorf("StatusCode = %d, want 200", apiErr.StatusCode)
		}
		if apiErr.Title != "Validation Failed" || apiErr.Message != "Category already exists" {
			t.Errorf("unexpected title/message: %+v", apiErr)
		}
		wantNotes := []string{"duplicate name", "use edit instead"}
		if !reflect.DeepEqual(apiErr.Notes, wantNotes) {
			t.Errorf("Notes = %v, want %v", apiErr.Notes, wantNotes)
		}
		if gotErr := apiErr.Error(); gotErr != "Validation Failed - Category already exists - duplicate name; use edit instead" {
			t.Errorf("Error() = %q", gotErr)
		}

		payload := apiErr.ErrorPayload()
		if payload["success"] != false || payload["status"] != 200 || payload["title"] != "Validation Failed" || payload["message"] != "Category already exists" {
			t.Errorf("unexpected ErrorPayload(): %#v", payload)
		}
		if !reflect.DeepEqual(payload["notes"], wantNotes) {
			t.Errorf("ErrorPayload notes = %#v, want %#v", payload["notes"], wantNotes)
		}
	})

	t.Run("HTTP 401 JSON returns APIError with status prefix", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"title":"Unauthorized","message":"Bad key"}`))
		}))
		defer srv.Close()

		c := NewClient(srv.URL, testAPIKey, 5*time.Second)
		_, err := c.GetUser(context.Background())
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T (%v)", err, err)
		}
		if apiErr.StatusCode != 401 {
			t.Errorf("StatusCode = %d, want 401", apiErr.StatusCode)
		}
		if apiErr.Error() != "HTTP 401: Unauthorized - Bad key" {
			t.Errorf("Error() = %q", apiErr.Error())
		}
	})

	t.Run("HTTP 500 non-JSON returns APIError with raw body", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("Fatal PHP error on line 99"))
		}))
		defer srv.Close()

		c := NewClient(srv.URL, testAPIKey, 5*time.Second)
		_, err := c.GetSettings(context.Background())
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T (%v)", err, err)
		}
		if apiErr.StatusCode != 500 {
			t.Errorf("StatusCode = %d, want 500", apiErr.StatusCode)
		}
		if !strings.Contains(apiErr.Error(), "HTTP 500") || !strings.Contains(apiErr.Error(), "Fatal PHP error on line 99") {
			t.Errorf("Error() = %q", apiErr.Error())
		}
	})

	t.Run("missing config and raw_json auth injection and verbose masking", func(t *testing.T) {
		noURL := NewClient("", testAPIKey, time.Second)
		if _, err := noURL.GetUser(context.Background()); err == nil || !strings.Contains(err.Error(), "server URL") {
			t.Errorf("expected missing URL error, got %v", err)
		}

		noKey := NewClient("http://localhost:8282", "", time.Second)
		if _, err := noKey.GetUser(context.Background()); err == nil || !strings.Contains(err.Error(), "API key") {
			t.Errorf("expected missing API key error, got %v", err)
		}

		var rawMu sync.Mutex
		var gotRaw map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				var decoded map[string]any
				if err := json.NewDecoder(r.Body).Decode(&decoded); err != nil {
					t.Errorf("decode raw JSON body: %v", err)
				} else {
					rawMu.Lock()
					gotRaw = decoded
					rawMu.Unlock()
				}
			}
			_, _ = w.Write([]byte(`{"success":true}`))
		}))
		defer srv.Close()

		var logBuf bytes.Buffer
		c := NewClient(srv.URL, testAPIKey, 5*time.Second)
		c.Verbose = true
		c.LogWriter = &logBuf

		_, err := c.Do(context.Background(), RequestSpec{
			Method:    http.MethodPost,
			Path:      "/api/categories/set_categories.php",
			AuthParam: AuthAPIKey,
			Encoding:  EncodingRawJSON,
			RawBody:   []byte(`{"action":"add","name":"RawCat"}`),
		})
		if err != nil {
			t.Fatalf("EncodingRawJSON error: %v", err)
		}
		rawMu.Lock()
		rawSnap := gotRaw
		rawMu.Unlock()
		if rawSnap["api_key"] != testAPIKey || rawSnap["name"] != "RawCat" {
			t.Errorf("EncodingRawJSON decoded = %#v", rawSnap)
		}

		// Also verify verbose GET logs masked apiKey rather than raw secret.
		_, err = c.ListCategories(context.Background())
		if err != nil {
			t.Fatalf("ListCategories verbose error: %v", err)
		}
		if strings.Contains(logBuf.String(), testAPIKey) {
			t.Errorf("verbose log leaked raw API key: %s", logBuf.String())
		}
		if !strings.Contains(logBuf.String(), "apiKey=wall%2A%2A%2A%2A9876") {
			t.Errorf("verbose log should contain masked API key, got: %s", logBuf.String())
		}
	})
}

func TestDryRunZeroRequestsAndSecretMasking(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, testAPIKey, 5*time.Second)
	c.DryRun = true
	ctx := context.Background()

	const (
		smtpPass     = "smtp_secret_value_1111"
		clientSecret = "oidc_secret_value_2222"
		fixerKey     = "fixer_secret_value_3333"
	)
	const (
		maskedAPIKey       = "wall****9876"
		maskedSMTPPass     = "smtp****1111"
		maskedClientSecret = "oidc****2222"
		maskedFixerKey     = "fixe****3333"
	)

	assertNoLeakedSecrets := func(t *testing.T, resp *Response) {
		t.Helper()
		if resp.StatusCode != 0 {
			t.Errorf("DryRun StatusCode = %d, want 0", resp.StatusCode)
		}
		if resp.DryRun == nil || !resp.DryRun.DryRun {
			t.Fatalf("expected non-nil DryRunResult with DryRun=true")
		}
		rawStr := string(resp.Raw)
		for _, secret := range []string{testAPIKey, smtpPass, clientSecret, fixerKey} {
			if strings.Contains(rawStr, secret) {
				t.Errorf("dry-run JSON leaked unmasked secret %q:\n%s", secret, rawStr)
			}
		}
	}

	t.Run("query masking for apiKey and api_key and extra secret query params", func(t *testing.T) {
		respCamel, err := c.ListSubscriptions(ctx, ListSubscriptionsOptions{State: "0"})
		if err != nil {
			t.Fatalf("ListSubscriptions dry-run error: %v", err)
		}
		assertNoLeakedSecrets(t, respCamel)
		if respCamel.DryRun.Query["apiKey"] != maskedAPIKey {
			t.Errorf("query apiKey = %q, want %q", respCamel.DryRun.Query["apiKey"], maskedAPIKey)
		}
		if !strings.Contains(respCamel.DryRun.URL, "apiKey=wall") || strings.Contains(respCamel.DryRun.URL, testAPIKey) {
			t.Errorf("dry-run URL did not mask apiKey: %q", respCamel.DryRun.URL)
		}

		respSnake, err := c.Do(ctx, RequestSpec{
			Method:    http.MethodGet,
			Path:      "/api/users/get_user.php",
			AuthParam: AuthAPIKey,
			Query: url.Values{
				"smtp_password": {smtpPass},
				"client_secret": {clientSecret},
				"fixer_api_key": {fixerKey},
				"safe_param":    {"visible"},
			},
			Encoding: EncodingNone,
		})
		if err != nil {
			t.Fatalf("GET dry-run error: %v", err)
		}
		assertNoLeakedSecrets(t, respSnake)
		if respSnake.DryRun.Query["api_key"] != maskedAPIKey ||
			respSnake.DryRun.Query["smtp_password"] != maskedSMTPPass ||
			respSnake.DryRun.Query["client_secret"] != maskedClientSecret ||
			respSnake.DryRun.Query["fixer_api_key"] != maskedFixerKey ||
			respSnake.DryRun.Query["safe_param"] != "visible" {
			t.Errorf("unexpected masked query: %#v", respSnake.DryRun.Query)
		}
	})

	t.Run("form masking for api_key, smtp_password, client_secret, fixer_api_key", func(t *testing.T) {
		respAdmin, err := c.SetAdminSettings(ctx, AdminSettingsUpdateRequest{
			SMTPUsername: strPtr("admin"),
			SMTPPassword: strPtr(smtpPass),
		})
		if err != nil {
			t.Fatalf("SetAdminSettings dry-run error: %v", err)
		}
		assertNoLeakedSecrets(t, respAdmin)
		if respAdmin.DryRun.ContentType != "application/x-www-form-urlencoded" {
			t.Errorf("ContentType = %q", respAdmin.DryRun.ContentType)
		}
		adminBody := respAdmin.DryRun.Body.(map[string]string)
		if adminBody["api_key"] != maskedAPIKey || adminBody["smtp_password"] != maskedSMTPPass || adminBody["smtp_username"] != "admin" {
			t.Errorf("unexpected admin form dry-run body: %#v", adminBody)
		}

		respOIDC, err := c.SetOIDCSettings(ctx, OIDCSettingsUpdateRequest{
			ClientID:     strPtr("cid"),
			ClientSecret: strPtr(clientSecret),
		})
		if err != nil {
			t.Fatalf("SetOIDCSettings dry-run error: %v", err)
		}
		assertNoLeakedSecrets(t, respOIDC)
		oidcBody := respOIDC.DryRun.Body.(map[string]string)
		if oidcBody["api_key"] != maskedAPIKey || oidcBody["client_secret"] != maskedClientSecret || oidcBody["client_id"] != "cid" {
			t.Errorf("unexpected OIDC form dry-run body: %#v", oidcBody)
		}

		respFixer, err := c.SetFixer(ctx, fixerKey, intPtr(0))
		if err != nil {
			t.Fatalf("SetFixer dry-run error: %v", err)
		}
		assertNoLeakedSecrets(t, respFixer)
		fixerBody := respFixer.DryRun.Body.(map[string]string)
		if fixerBody["api_key"] != maskedAPIKey || fixerBody["fixer_api_key"] != maskedFixerKey || fixerBody["provider"] != "0" {
			t.Errorf("unexpected Fixer form dry-run body: %#v", fixerBody)
		}
	})

	t.Run("json masking", func(t *testing.T) {
		resp, err := c.Do(ctx, RequestSpec{
			Method:    http.MethodPost,
			Path:      "/api/categories/set_categories.php",
			AuthParam: AuthAPIKey,
			Encoding:  EncodingJSON,
			JSONBody: map[string]any{
				"action":        "add",
				"name":          "Cloud",
				"apiKey":        testAPIKey,
				"smtp_password": smtpPass,
				"client_secret": clientSecret,
				"fixer_api_key": fixerKey,
			},
		})
		if err != nil {
			t.Fatalf("JSON dry-run error: %v", err)
		}
		assertNoLeakedSecrets(t, resp)
		if resp.DryRun.ContentType != "application/json" {
			t.Errorf("ContentType = %q", resp.DryRun.ContentType)
		}
		body := resp.DryRun.Body.(map[string]any)
		if body["api_key"] != maskedAPIKey ||
			body["apiKey"] != maskedAPIKey ||
			body["smtp_password"] != maskedSMTPPass ||
			body["client_secret"] != maskedClientSecret ||
			body["fixer_api_key"] != maskedFixerKey ||
			body["name"] != "Cloud" {
			t.Errorf("unexpected JSON dry-run body: %#v", body)
		}
	})

	t.Run("raw_json masking", func(t *testing.T) {
		raw := []byte(`{"action":"edit","name":"Raw","smtp_password":"` + smtpPass + `","client_secret":"` + clientSecret + `","fixer_api_key":"` + fixerKey + `"}`)
		resp, err := c.Do(ctx, RequestSpec{
			Method:    http.MethodPost,
			Path:      "/api/categories/set_categories.php",
			AuthParam: AuthAPIKey,
			Encoding:  EncodingRawJSON,
			RawBody:   raw,
		})
		if err != nil {
			t.Fatalf("RawJSON dry-run error: %v", err)
		}
		assertNoLeakedSecrets(t, resp)
		body := resp.DryRun.Body.(map[string]any)
		if body["api_key"] != maskedAPIKey ||
			body["smtp_password"] != maskedSMTPPass ||
			body["client_secret"] != maskedClientSecret ||
			body["fixer_api_key"] != maskedFixerKey ||
			body["name"] != "Raw" {
			t.Errorf("unexpected RawJSON dry-run body: %#v", body)
		}
	})

	t.Run("multipart masking", func(t *testing.T) {
		resp, err := c.Do(ctx, RequestSpec{
			Method:    http.MethodPost,
			Path:      "/api/subscriptions/set_subscriptions.php",
			AuthParam: AuthAPIKey,
			Encoding:  EncodingMultipart,
			FormFields: map[string]string{
				"action":        "add",
				"name":          "GitHub",
				"smtp_password": smtpPass,
				"client_secret": clientSecret,
				"fixer_api_key": fixerKey,
			},
			Files: map[string]string{
				"logo": "/nonexistent/not-read-in-dry-run.png",
			},
		})
		if err != nil {
			t.Fatalf("Multipart dry-run error: %v", err)
		}
		assertNoLeakedSecrets(t, resp)
		if resp.DryRun.ContentType != "multipart/form-data" {
			t.Errorf("ContentType = %q", resp.DryRun.ContentType)
		}
		body := resp.DryRun.Body.(map[string]string)
		if body["api_key"] != maskedAPIKey ||
			body["smtp_password"] != maskedSMTPPass ||
			body["client_secret"] != maskedClientSecret ||
			body["fixer_api_key"] != maskedFixerKey ||
			body["name"] != "GitHub" {
			t.Errorf("unexpected Multipart dry-run body: %#v", body)
		}
		if resp.DryRun.Files["logo"] != "/nonexistent/not-read-in-dry-run.png" {
			t.Errorf("unexpected Multipart dry-run files: %#v", resp.DryRun.Files)
		}
	})

	if got := hits.Load(); got != 0 {
		t.Fatalf("DryRun sent %d HTTP requests, want 0", got)
	}
}

func TestFlexTypesAndSubscriptionHelpers(t *testing.T) {
	t.Run("FlexBool", func(t *testing.T) {
		cases := []struct {
			input   string
			want    bool
			wantErr bool
		}{
			{input: `true`, want: true},
			{input: `false`, want: false},
			{input: `1`, want: true},
			{input: `0`, want: false},
			{input: `2`, want: true},
			{input: `"1"`, want: true},
			{input: `"0"`, want: false},
			{input: `"true"`, want: true},
			{input: `"false"`, want: false},
			{input: `"yes"`, want: true},
			{input: `"no"`, want: false},
			{input: `""`, want: false},
			{input: `null`, want: false},
			{input: `"maybe"`, wantErr: true},
			{input: `{}`, wantErr: true},
		}
		for _, tc := range cases {
			var b FlexBool
			err := json.Unmarshal([]byte(tc.input), &b)
			if tc.wantErr {
				if err == nil {
					t.Errorf("FlexBool(%s) expected error, got %v", tc.input, b)
				}
				continue
			}
			if err != nil {
				t.Errorf("FlexBool(%s) unexpected error: %v", tc.input, err)
				continue
			}
			if bool(b) != tc.want {
				t.Errorf("FlexBool(%s) = %v, want %v", tc.input, b, tc.want)
			}
		}
	})

	t.Run("FlexFloat", func(t *testing.T) {
		cases := []struct {
			input   string
			want    float64
			wantErr bool
		}{
			{input: `12.5`, want: 12.5},
			{input: `0`, want: 0},
			{input: `"1.1000"`, want: 1.1},
			{input: `"  42.75  "`, want: 42.75},
			{input: `""`, want: 0},
			{input: `"   "`, want: 0},
			{input: `null`, want: 0},
			{input: `"abc"`, wantErr: true},
			{input: `{}`, wantErr: true},
		}
		for _, tc := range cases {
			var f FlexFloat
			err := json.Unmarshal([]byte(tc.input), &f)
			if tc.wantErr {
				if err == nil {
					t.Errorf("FlexFloat(%s) expected error, got %v", tc.input, f)
				}
				continue
			}
			if err != nil {
				t.Errorf("FlexFloat(%s) unexpected error: %v", tc.input, err)
				continue
			}
			if float64(f) != tc.want {
				t.Errorf("FlexFloat(%s) = %v, want %v", tc.input, f, tc.want)
			}
		}
	})

	t.Run("FlexInt", func(t *testing.T) {
		cases := []struct {
			input   string
			want    int
			wantErr bool
		}{
			{input: `42`, want: 42},
			{input: `-7`, want: -7},
			{input: `"15"`, want: 15},
			{input: `" 99 "`, want: 99},
			{input: `""`, want: 0},
			{input: `"   "`, want: 0},
			{input: `null`, want: 0},
			{input: `"1.5"`, wantErr: true},
			{input: `"abc"`, wantErr: true},
		}
		for _, tc := range cases {
			var n FlexInt
			err := json.Unmarshal([]byte(tc.input), &n)
			if tc.wantErr {
				if err == nil {
					t.Errorf("FlexInt(%s) expected error, got %v", tc.input, n)
				}
				continue
			}
			if err != nil {
				t.Errorf("FlexInt(%s) unexpected error: %v", tc.input, err)
				continue
			}
			if int(n) != tc.want {
				t.Errorf("FlexInt(%s) = %v, want %v", tc.input, n, tc.want)
			}
		}
	})

	t.Run("FlexObject handles PHP empty array, null, and valid object", func(t *testing.T) {
		var emptyArr FlexObject[CustomCSS]
		if err := json.Unmarshal([]byte(`[]`), &emptyArr); err != nil {
			t.Fatalf("FlexObject([]) error: %v", err)
		}
		if emptyArr.Value != nil {
			t.Errorf("FlexObject([]) Value = %+v, want nil", emptyArr.Value)
		}

		var nullObj FlexObject[CustomCSS]
		if err := json.Unmarshal([]byte(`null`), &nullObj); err != nil {
			t.Fatalf("FlexObject(null) error: %v", err)
		}
		if nullObj.Value != nil {
			t.Errorf("FlexObject(null) Value = %+v, want nil", nullObj.Value)
		}

		var populated FlexObject[CustomColors]
		if err := json.Unmarshal([]byte(`{"id":"3","main_color":"#111","accent_color":"#222","hover_color":"#333"}`), &populated); err != nil {
			t.Fatalf("FlexObject(object) error: %v", err)
		}
		if populated.Value == nil || populated.Value.ID != 3 || populated.Value.MainColor != "#111" {
			t.Errorf("unexpected populated FlexObject: %+v", populated.Value)
		}

		var invalid FlexObject[CustomCSS]
		if err := json.Unmarshal([]byte(`"not-an-object"`), &invalid); err == nil {
			t.Errorf("expected error unmarshaling string into FlexObject")
		}

		// Integration check with realistic Wallos SettingsResponse payload where PHP returns [] for empty objects.
		rawSettings := `{
			"success": true,
			"settings": {
				"dark_theme": "1",
				"monthly_price": "1",
				"convert_currency": 0,
				"custom_css": [],
				"custom_colors": {"id": 2, "main_color": "#000", "accent_color": "#fff", "hover_color": "#ccc"}
			}
		}`
		var sr SettingsResponse
		if err := json.Unmarshal([]byte(rawSettings), &sr); err != nil {
			t.Fatalf("unmarshal SettingsResponse: %v", err)
		}
		if sr.Settings.DarkTheme != 1 || !bool(sr.Settings.MonthlyPrice) || bool(sr.Settings.ConvertCurrency) {
			t.Errorf("unexpected SettingsResponse values: %+v", sr.Settings)
		}
		if sr.Settings.CustomCSS.Value != nil {
			t.Errorf("expected nil CustomCSS for PHP [], got %+v", sr.Settings.CustomCSS.Value)
		}
		if sr.Settings.CustomColors.Value == nil || sr.Settings.CustomColors.Value.MainColor != "#000" {
			t.Errorf("expected populated CustomColors, got %+v", sr.Settings.CustomColors.Value)
		}
	})

	t.Run("Subscription EffectiveCancellationDate", func(t *testing.T) {
		sBoth := Subscription{
			CancelationDate:  "2026-10-01",
			CancellationDate: "2026-11-01",
		}
		if got := sBoth.EffectiveCancellationDate(); got != "2026-11-01" {
			t.Errorf("EffectiveCancellationDate() = %q, want 2026-11-01", got)
		}

		sLegacy := Subscription{CancelationDate: "2026-10-01"}
		if got := sLegacy.EffectiveCancellationDate(); got != "2026-10-01" {
			t.Errorf("EffectiveCancellationDate() = %q, want 2026-10-01", got)
		}

		sEmpty := Subscription{}
		if got := sEmpty.EffectiveCancellationDate(); got != "" {
			t.Errorf("EffectiveCancellationDate() = %q, want empty", got)
		}
	})

	t.Run("Subscription CycleLabel and CycleName", func(t *testing.T) {
		cases := []struct {
			cycle int
			freq  int
			want  string
		}{
			{cycle: 1, freq: 1, want: "Every day"},
			{cycle: 2, freq: 1, want: "Every week"},
			{cycle: 3, freq: 1, want: "Every month"},
			{cycle: 4, freq: 1, want: "Every year"},
			{cycle: 1, freq: 14, want: "Every 14 days"},
			{cycle: 2, freq: 2, want: "Every 2 weeks"},
			{cycle: 3, freq: 6, want: "Every 6 months"},
			{cycle: 4, freq: 3, want: "Every 3 years"},
			{cycle: 3, freq: 0, want: "months"},
			{cycle: 3, freq: -1, want: "months"},
			{cycle: 9, freq: 1, want: "Every cycle(9)"},
			{cycle: 9, freq: 2, want: "Every 2 cycle(9)"},
		}
		for _, tc := range cases {
			s := Subscription{Cycle: FlexInt(tc.cycle), Frequency: FlexInt(tc.freq)}
			if got := s.CycleLabel(); got != tc.want {
				t.Errorf("CycleLabel(cycle=%d, freq=%d) = %q, want %q", tc.cycle, tc.freq, got, tc.want)
			}
		}
	})
}

func TestDefaultAuthParam(t *testing.T) {
	camelGETs := []string{
		"/api/admin/get_admin_settings.php",
		"/api/categories/get_categories.php",
		"/api/currencies/get_currencies.php",
		"/api/household/get_household.php",
		"/api/subscriptions/get_monthly_cost.php",
		"/api/subscriptions/get_subscriptions.php",
	}
	for _, p := range camelGETs {
		if got := DefaultAuthParam("GET", p); got != AuthCamelAPIKey {
			t.Errorf("DefaultAuthParam(GET, %q) = %q, want %q", p, got, AuthCamelAPIKey)
		}
		if got := DefaultAuthParam(" get ", strings.TrimPrefix(p, "/")); got != AuthCamelAPIKey {
			t.Errorf("DefaultAuthParam(get, %q) = %q, want %q", strings.TrimPrefix(p, "/"), got, AuthCamelAPIKey)
		}
		// POST to even a camelCase GET path must still use api_key.
		if got := DefaultAuthParam("POST", p); got != AuthAPIKey {
			t.Errorf("DefaultAuthParam(POST, %q) = %q, want %q", p, got, AuthAPIKey)
		}
	}

	snakeGETs := []string{
		"/api/subscriptions/get_subscription.php",
		"/api/subscriptions/get_ical_feed.php",
		"/api/payment_methods/get_payment_methods.php",
		"/api/settings/get_settings.php",
		"/api/fixer/get_fixer.php",
		"/api/notifications/get_notification_settings.php",
		"/api/users/get_user.php",
		"/api/admin/get_oidc_settings.php",
	}
	for _, p := range snakeGETs {
		if got := DefaultAuthParam("GET", p); got != AuthAPIKey {
			t.Errorf("DefaultAuthParam(GET, %q) = %q, want %q", p, got, AuthAPIKey)
		}
	}

	posts := []string{
		"/api/subscriptions/set_subscriptions.php",
		"/api/categories/set_categories.php",
		"/api/currencies/set_currencies.php",
		"/api/payment_methods/set_payment_methods.php",
		"/api/household/set_household.php",
		"/api/settings/set_settings.php",
		"/api/fixer/set_fixer.php",
		"/api/admin/set_admin_settings.php",
		"/api/admin/set_disable_password_login.php",
		"/api/admin/set_oidc_settings.php",
	}
	for _, p := range posts {
		if got := DefaultAuthParam("POST", p); got != AuthAPIKey {
			t.Errorf("DefaultAuthParam(POST, %q) = %q, want %q", p, got, AuthAPIKey)
		}
	}
}
