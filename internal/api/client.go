package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cyrus/wallos-cli/internal/config"
)

// AuthParam specifies which parameter name a Wallos endpoint expects for the API key.
type AuthParam string

const (
	AuthNone        AuthParam = ""
	AuthAPIKey      AuthParam = "api_key"
	AuthCamelAPIKey AuthParam = "apiKey"
)

var camelCaseAuthEndpoints = map[string]struct{}{
	"/api/admin/get_admin_settings.php":        {},
	"/api/categories/get_categories.php":       {},
	"/api/currencies/get_currencies.php":       {},
	"/api/household/get_household.php":         {},
	"/api/subscriptions/get_monthly_cost.php":  {},
	"/api/subscriptions/get_subscriptions.php": {},
}

// DefaultAuthParam returns the expected Wallos API key parameter name for method and path.
func DefaultAuthParam(method, reqPath string) AuthParam {
	if strings.EqualFold(strings.TrimSpace(method), http.MethodGet) {
		normalized := reqPath
		if !strings.HasPrefix(normalized, "/") {
			normalized = "/" + normalized
		}
		if _, ok := camelCaseAuthEndpoints[normalized]; ok {
			return AuthCamelAPIKey
		}
	}
	return AuthAPIKey
}

func bool01(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// BodyEncoding specifies how a request payload is encoded.
type BodyEncoding string

const (
	EncodingNone      BodyEncoding = ""
	EncodingForm      BodyEncoding = "form"
	EncodingJSON      BodyEncoding = "json"
	EncodingMultipart BodyEncoding = "multipart"
	EncodingRawJSON   BodyEncoding = "raw_json"
)

// RequestSpec describes an outgoing Wallos API call.
type RequestSpec struct {
	Method       string
	Path         string
	AuthParam    AuthParam
	Query        url.Values
	Encoding     BodyEncoding
	FormFields   map[string]string
	JSONBody     map[string]any
	RawBody      []byte
	Files        map[string]string
	ExpectBinary bool
}

// DryRunResult represents a preview of an API request without executing it.
type DryRunResult struct {
	DryRun      bool              `json:"dry_run"`
	Method      string            `json:"method"`
	URL         string            `json:"url"`
	ContentType string            `json:"content_type,omitempty"`
	Query       map[string]string `json:"query,omitempty"`
	Body        any               `json:"body,omitempty"`
	Files       map[string]string `json:"files,omitempty"`
}

// Response wraps a completed (or dry-run) Wallos API response.
type Response struct {
	StatusCode  int
	ContentType string
	Raw         json.RawMessage
	Bytes       []byte
	DryRun      *DryRunResult
}

// APIError represents an HTTP error or a Wallos JSON response with success=false.
type APIError struct {
	StatusCode int
	Title      string
	Message    string
	Notes      []string
	RawBody    string
}

func (e *APIError) Error() string {
	parts := make([]string, 0, 3)
	if e.Title != "" {
		parts = append(parts, e.Title)
	}
	if e.Message != "" {
		parts = append(parts, e.Message)
	}
	if len(e.Notes) > 0 {
		parts = append(parts, strings.Join(e.Notes, "; "))
	}
	if len(parts) == 0 {
		if e.RawBody != "" {
			return fmt.Sprintf("wallos API error (HTTP %d): %s", e.StatusCode, truncate(e.RawBody, 300))
		}
		return fmt.Sprintf("wallos API error (HTTP %d)", e.StatusCode)
	}
	if e.StatusCode >= 400 {
		return fmt.Sprintf("HTTP %d: %s", e.StatusCode, strings.Join(parts, " - "))
	}
	return strings.Join(parts, " - ")
}

// ErrorPayload implements output.StructuredError for JSON error reporting.
func (e *APIError) ErrorPayload() map[string]any {
	payload := map[string]any{
		"success": false,
		"error":   e.Error(),
		"status":  e.StatusCode,
	}
	if e.Title != "" {
		payload["title"] = e.Title
	}
	if e.Message != "" {
		payload["message"] = e.Message
	}
	if len(e.Notes) > 0 {
		payload["notes"] = e.Notes
	}
	return payload
}

// Client communicates with a Wallos instance.
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
	DryRun     bool
	Verbose    bool
	LogWriter  io.Writer
	UserAgent  string
}

// NewClient constructs a Wallos API client.
func NewClient(baseURL, apiKey string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = config.DefaultTimeout
	}
	return &Client{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:  strings.TrimSpace(apiKey),
		HTTPClient: &http.Client{
			Timeout: timeout,
		},
		LogWriter: os.Stderr,
		UserAgent: "wallos-cli/1.0",
	}
}

// ErrConfig indicates missing or invalid client configuration (URL or API key).
var ErrConfig = errors.New("wallos configuration error")

// Do executes (or previews in DryRun mode) a Wallos API request.
func (c *Client) Do(ctx context.Context, spec RequestSpec) (*Response, error) {
	if c.BaseURL == "" {
		return nil, fmt.Errorf("%w: wallos server URL is not configured (set --url, WALLOS_URL, or run 'wallos config set')", ErrConfig)
	}
	if spec.AuthParam != AuthNone && c.APIKey == "" {
		return nil, fmt.Errorf("%w: wallos API key is not configured (set --api-key, WALLOS_API_KEY, or run 'wallos config set')", ErrConfig)
	}

	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	if method == "" {
		method = http.MethodGet
	}

	path := spec.Path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	parsedBase, err := url.Parse(c.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL %q: %w", c.BaseURL, err)
	}
	relURL, err := url.Parse(path)
	if err != nil {
		return nil, fmt.Errorf("invalid path %q: %w", path, err)
	}

	fullURL := parsedBase.ResolveReference(relURL)
	q := fullURL.Query()
	for k, vals := range spec.Query {
		for _, v := range vals {
			q.Add(k, v)
		}
	}

	encoding := spec.Encoding
	if method == http.MethodGet || encoding == EncodingNone {
		if spec.AuthParam != AuthNone && q.Get(string(spec.AuthParam)) == "" {
			q.Set(string(spec.AuthParam), c.APIKey)
		}
	}
	fullURL.RawQuery = q.Encode()

	if c.DryRun {
		return c.buildDryRun(method, fullURL, q, spec), nil
	}

	var bodyReader io.Reader
	var contentType string

	switch encoding {
	case EncodingNone:
		// No request body.
	case EncodingForm:
		form := url.Values{}
		if spec.AuthParam != AuthNone {
			form.Set(string(spec.AuthParam), c.APIKey)
		}
		for _, k := range sortedKeys(spec.FormFields) {
			form.Set(k, spec.FormFields[k])
		}
		encoded := form.Encode()
		bodyReader = strings.NewReader(encoded)
		contentType = "application/x-www-form-urlencoded"
	case EncodingJSON:
		payload := make(map[string]any, len(spec.JSONBody)+1)
		for k, v := range spec.JSONBody {
			payload[k] = v
		}
		if spec.AuthParam != AuthNone {
			if _, exists := payload[string(spec.AuthParam)]; !exists {
				payload[string(spec.AuthParam)] = c.APIKey
			}
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal JSON body: %w", err)
		}
		bodyReader = bytes.NewReader(b)
		contentType = "application/json"
	case EncodingRawJSON:
		raw := spec.RawBody
		if spec.AuthParam != AuthNone && len(bytes.TrimSpace(raw)) > 0 {
			var obj map[string]any
			if err := json.Unmarshal(raw, &obj); err == nil && obj != nil {
				if _, exists := obj[string(spec.AuthParam)]; !exists {
					obj[string(spec.AuthParam)] = c.APIKey
					if updated, err := json.Marshal(obj); err == nil {
						raw = updated
					}
				}
			}
		}
		bodyReader = bytes.NewReader(raw)
		contentType = "application/json"
	case EncodingMultipart:
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		if spec.AuthParam != AuthNone {
			if err := mw.WriteField(string(spec.AuthParam), c.APIKey); err != nil {
				return nil, fmt.Errorf("write multipart auth field: %w", err)
			}
		}
		for _, k := range sortedKeys(spec.FormFields) {
			if err := mw.WriteField(k, spec.FormFields[k]); err != nil {
				return nil, fmt.Errorf("write multipart field %q: %w", k, err)
			}
		}
		for _, field := range sortedKeys(spec.Files) {
			filePath := spec.Files[field]
			if err := attachMultipartFile(mw, field, filePath); err != nil {
				return nil, err
			}
		}
		if err := mw.Close(); err != nil {
			return nil, fmt.Errorf("finalize multipart body: %w", err)
		}
		bodyReader = &buf
		contentType = mw.FormDataContentType()
	default:
		return nil, fmt.Errorf("unsupported request encoding %q", encoding)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL.String(), bodyReader)
	if err != nil {
		return nil, fmt.Errorf("build HTTP request: %w", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if !spec.ExpectBinary {
		req.Header.Set("Accept", "application/json")
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}

	if c.Verbose && c.LogWriter != nil {
		_, _ = fmt.Fprintf(c.LogWriter, "--> %s %s\n", method, maskURLAuth(fullURL))
	}

	httpResp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute %s %s: %w", method, path, err)
	}
	defer httpResp.Body.Close()

	respBytes, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	respCT := httpResp.Header.Get("Content-Type")
	if c.Verbose && c.LogWriter != nil {
		_, _ = fmt.Fprintf(c.LogWriter, "<-- %d %s (%d bytes)\n", httpResp.StatusCode, respCT, len(respBytes))
	}

	if spec.ExpectBinary {
		if httpResp.StatusCode >= 400 || strings.Contains(strings.ToLower(respCT), "application/json") {
			if apiErr := parseAPIError(httpResp.StatusCode, respBytes); apiErr != nil {
				return nil, apiErr
			}
			if httpResp.StatusCode >= 400 {
				return nil, &APIError{StatusCode: httpResp.StatusCode, RawBody: string(respBytes)}
			}
		}
		return &Response{
			StatusCode:  httpResp.StatusCode,
			ContentType: respCT,
			Bytes:       respBytes,
		}, nil
	}

	if httpResp.StatusCode >= 400 {
		if apiErr := parseAPIError(httpResp.StatusCode, respBytes); apiErr != nil {
			return nil, apiErr
		}
		return nil, &APIError{StatusCode: httpResp.StatusCode, RawBody: string(respBytes)}
	}

	trimmed := bytes.TrimSpace(respBytes)
	var env Envelope
	if len(trimmed) > 0 && json.Unmarshal(trimmed, &env) == nil {
		if env.Success != nil && !*env.Success {
			return nil, &APIError{
				StatusCode: httpResp.StatusCode,
				Title:      env.Title,
				Message:    env.Message,
				Notes:      env.Notes,
				RawBody:    string(trimmed),
			}
		}
	}

	return &Response{
		StatusCode:  httpResp.StatusCode,
		ContentType: respCT,
		Raw:         json.RawMessage(trimmed),
		Bytes:       respBytes,
	}, nil
}

func (c *Client) buildDryRun(method string, fullURL *url.URL, q url.Values, spec RequestSpec) *Response {
	maskedQuery := make(map[string]string, len(q))
	for k, vals := range q {
		v := strings.Join(vals, ",")
		if isSecretKey(k) {
			v = config.MaskSecret(v)
		}
		maskedQuery[k] = v
	}

	dr := &DryRunResult{
		DryRun: true,
		Method: method,
		URL:    maskURLAuth(fullURL),
	}
	if len(maskedQuery) > 0 {
		dr.Query = maskedQuery
	}

	switch spec.Encoding {
	case EncodingForm:
		dr.ContentType = "application/x-www-form-urlencoded"
		fields := make(map[string]string, len(spec.FormFields)+1)
		if spec.AuthParam != AuthNone {
			fields[string(spec.AuthParam)] = config.MaskSecret(c.APIKey)
		}
		for k, v := range spec.FormFields {
			if isSecretKey(k) {
				fields[k] = config.MaskSecret(v)
			} else {
				fields[k] = v
			}
		}
		dr.Body = fields
	case EncodingJSON:
		dr.ContentType = "application/json"
		body := make(map[string]any, len(spec.JSONBody)+1)
		if spec.AuthParam != AuthNone {
			body[string(spec.AuthParam)] = config.MaskSecret(c.APIKey)
		}
		for k, v := range spec.JSONBody {
			if isSecretKey(k) {
				if s, ok := v.(string); ok {
					body[k] = config.MaskSecret(s)
					continue
				}
			}
			body[k] = v
		}
		dr.Body = body
	case EncodingRawJSON:
		dr.ContentType = "application/json"
		var parsed any
		if json.Unmarshal(spec.RawBody, &parsed) == nil {
			if obj, ok := parsed.(map[string]any); ok {
				if spec.AuthParam != AuthNone {
					if _, exists := obj[string(spec.AuthParam)]; !exists {
						obj[string(spec.AuthParam)] = config.MaskSecret(c.APIKey)
					}
				}
				for k, v := range obj {
					if isSecretKey(k) {
						if s, ok := v.(string); ok {
							obj[k] = config.MaskSecret(s)
						}
					}
				}
				dr.Body = obj
			} else {
				dr.Body = parsed
			}
		} else {
			dr.Body = string(spec.RawBody)
		}
	case EncodingMultipart:
		dr.ContentType = "multipart/form-data"
		fields := make(map[string]string, len(spec.FormFields)+1)
		if spec.AuthParam != AuthNone {
			fields[string(spec.AuthParam)] = config.MaskSecret(c.APIKey)
		}
		for k, v := range spec.FormFields {
			if isSecretKey(k) {
				fields[k] = config.MaskSecret(v)
			} else {
				fields[k] = v
			}
		}
		dr.Body = fields
		if len(spec.Files) > 0 {
			dr.Files = spec.Files
		}
	}

	raw, _ := json.Marshal(dr)
	return &Response{
		StatusCode: 0,
		Raw:        raw,
		DryRun:     dr,
	}
}

func attachMultipartFile(mw *multipart.Writer, fieldName, filePath string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open file %q for field %q: %w", filePath, fieldName, err)
	}
	defer f.Close()

	part, err := mw.CreateFormFile(fieldName, filepath.Base(filePath))
	if err != nil {
		return fmt.Errorf("create multipart file field %q: %w", fieldName, err)
	}
	if _, err := io.Copy(part, f); err != nil {
		return fmt.Errorf("copy file %q to multipart body: %w", filePath, err)
	}
	return nil
}

func parseAPIError(status int, body []byte) *APIError {
	var env Envelope
	if err := json.Unmarshal(bytes.TrimSpace(body), &env); err != nil {
		return nil
	}
	if env.Success != nil && *env.Success && status < 400 {
		return nil
	}
	if env.Title == "" && env.Message == "" && len(env.Notes) == 0 && env.Success == nil {
		return nil
	}
	return &APIError{
		StatusCode: status,
		Title:      env.Title,
		Message:    env.Message,
		Notes:      env.Notes,
		RawBody:    string(bytes.TrimSpace(body)),
	}
}

func maskURLAuth(u *url.URL) string {
	cloned := *u
	q := cloned.Query()
	for k := range q {
		if isSecretKey(k) {
			q.Set(k, config.MaskSecret(q.Get(k)))
		}
	}
	cloned.RawQuery = q.Encode()
	return cloned.String()
}

func isSecretKey(key string) bool {
	lower := strings.ToLower(key)
	return lower == "api_key" || lower == "apikey" || lower == "smtp_password" || lower == "client_secret" || lower == "fixer_api_key"
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
