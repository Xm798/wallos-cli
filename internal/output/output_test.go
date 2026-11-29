package output_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cyrus/wallos-cli/internal/api"
	"github.com/cyrus/wallos-cli/internal/output"
)

type mockStructuredError struct {
	msg     string
	payload map[string]any
}

func (m *mockStructuredError) Error() string { return m.msg }
func (m *mockStructuredError) ErrorPayload() map[string]any {
	return m.payload
}

func TestResolveFormat(t *testing.T) {
	var buf bytes.Buffer

	cases := []struct {
		name      string
		requested string
		want      output.Format
		wantErr   bool
	}{
		{name: "auto on buffer resolves to json", requested: "auto", want: output.FormatJSON},
		{name: "empty on buffer resolves to json", requested: "", want: output.FormatJSON},
		{name: "auto uppercase with spaces", requested: "  AUTO  ", want: output.FormatJSON},
		{name: "explicit json lowercase", requested: "json", want: output.FormatJSON},
		{name: "explicit json mixed case", requested: "  JsOn ", want: output.FormatJSON},
		{name: "explicit table lowercase", requested: "table", want: output.FormatTable},
		{name: "explicit table uppercase", requested: "TABLE", want: output.FormatTable},
		{name: "invalid yaml", requested: "yaml", wantErr: true},
		{name: "invalid xml", requested: "xml", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := output.ResolveFormat(tc.requested, &buf)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ResolveFormat(%q) expected error, got %q", tc.requested, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveFormat(%q) unexpected error: %v", tc.requested, err)
			}
			if got != tc.want {
				t.Errorf("ResolveFormat(%q) = %q, want %q", tc.requested, got, tc.want)
			}
		})
	}
}

func TestIsTTYAndNewPrinter(t *testing.T) {
	var buf bytes.Buffer
	if output.IsTTY(&buf) {
		t.Error("expected bytes.Buffer not to be TTY")
	}

	tmpFile, err := os.Create(filepath.Join(t.TempDir(), "out.txt"))
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer tmpFile.Close()
	if output.IsTTY(tmpFile) {
		t.Error("expected regular file not to be TTY")
	}

	pAuto := output.New(&buf, &buf, output.FormatAuto)
	if !pAuto.IsJSON() || pAuto.Format != output.FormatJSON {
		t.Errorf("expected auto printer on buffer to use FormatJSON, got %q", pAuto.Format)
	}

	pTable := output.New(&buf, &buf, output.FormatTable)
	if pTable.IsJSON() || pTable.Format != output.FormatTable {
		t.Errorf("expected table printer, got %q", pTable.Format)
	}
}

func TestPrintJSONNoHTMLEscaping(t *testing.T) {
	var out bytes.Buffer
	p := output.New(&out, &bytes.Buffer{}, output.FormatJSON)

	payload := map[string]any{
		"url":  "https://wallos.example.com/api?a=1&b=2",
		"html": "<b>bold</b>",
	}
	if err := p.PrintJSON(payload); err != nil {
		t.Fatalf("PrintJSON error: %v", err)
	}

	got := out.String()
	if strings.Contains(got, `\u0026`) || strings.Contains(got, `\u003c`) || strings.Contains(got, `\u003e`) {
		t.Errorf("PrintJSON HTML-escaped output unexpectedly:\n%s", got)
	}
	if !strings.Contains(got, `"url": "https://wallos.example.com/api?a=1&b=2"`) {
		t.Errorf("PrintJSON missing unescaped URL:\n%s", got)
	}
	if !strings.Contains(got, `"html": "<b>bold</b>"`) {
		t.Errorf("PrintJSON missing unescaped HTML:\n%s", got)
	}
	if !strings.HasPrefix(got, "{\n  ") {
		t.Errorf("expected 2-space indented JSON, got:\n%s", got)
	}
}

func TestPrintRawJSON(t *testing.T) {
	t.Run("preserves unknown fields losslessly with pretty indent", func(t *testing.T) {
		var out bytes.Buffer
		p := output.New(&out, &bytes.Buffer{}, output.FormatJSON)

		raw := json.RawMessage(`{"success":true,"unknown_nested":{"z":1,"extra_flag":"keep&me"},"big_num":12345678901234567890}`)
		if err := p.PrintRawJSON(raw); err != nil {
			t.Fatalf("PrintRawJSON error: %v", err)
		}

		got := out.String()
		if !strings.Contains(got, `"unknown_nested": {`) {
			t.Errorf("expected indented unknown_nested field, got:\n%s", got)
		}
		if !strings.Contains(got, `"extra_flag": "keep&me"`) {
			t.Errorf("expected lossless unknown field value, got:\n%s", got)
		}
		if !strings.Contains(got, `"big_num": 12345678901234567890`) {
			t.Errorf("expected lossless numeric precision, got:\n%s", got)
		}
		if !strings.HasSuffix(got, "\n") {
			t.Errorf("expected trailing newline, got %q", got)
		}
	})

	t.Run("empty or whitespace raw input prints empty JSON object", func(t *testing.T) {
		for _, raw := range []json.RawMessage{nil, {}, []byte("   \n\t  ")} {
			var out bytes.Buffer
			p := output.New(&out, &bytes.Buffer{}, output.FormatJSON)
			if err := p.PrintRawJSON(raw); err != nil {
				t.Fatalf("PrintRawJSON(%q) error: %v", string(raw), err)
			}
			if got := out.String(); got != "{}\n" {
				t.Errorf("PrintRawJSON(%q) = %q, want %q", string(raw), got, "{}\n")
			}
		}
	})

	t.Run("non-JSON falls back to writing raw bytes with newline", func(t *testing.T) {
		var out bytes.Buffer
		p := output.New(&out, &bytes.Buffer{}, output.FormatJSON)

		raw := json.RawMessage("  not valid json payload  ")
		if err := p.PrintRawJSON(raw); err != nil {
			t.Fatalf("PrintRawJSON fallback error: %v", err)
		}
		if got := out.String(); got != "not valid json payload\n" {
			t.Errorf("PrintRawJSON fallback = %q, want %q", got, "not valid json payload\n")
		}
	})
}

func TestPrintTable(t *testing.T) {
	var out bytes.Buffer
	p := output.New(&out, &bytes.Buffer{}, output.FormatTable)

	headers := []string{"id", "service name", "notes"}
	rows := [][]string{
		{"1", "Netflix", "line1\nline2\twith\ttab"},
		{"2", "Spotify", "  windows\r\nnewline  "},
		{"20", "Sam&#039;s Club", "Food &amp; &quot;Drinks&quot;&#10;next"},
	}

	if err := p.PrintTable(headers, rows); err != nil {
		t.Fatalf("PrintTable error: %v", err)
	}

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d:\n%s", len(lines), out.String())
	}

	if !strings.HasPrefix(lines[0], "ID") || !strings.Contains(lines[0], "SERVICE NAME") || !strings.Contains(lines[0], "NOTES") {
		t.Errorf("expected uppercased headers, got %q", lines[0])
	}
	if strings.Contains(lines[1], "\t") || !strings.Contains(lines[1], "line1 line2 with tab") {
		t.Errorf("row 1 not sanitized as expected: %q", lines[1])
	}
	if !strings.Contains(lines[2], "windows newline") {
		t.Errorf("row 2 CRLF not sanitized as expected: %q", lines[2])
	}
	if !strings.Contains(lines[3], "Sam's Club") || !strings.Contains(lines[3], `Food & "Drinks" next`) {
		t.Errorf("row 3 HTML entities not unescaped as expected: %q", lines[3])
	}
}

func TestPrintKV(t *testing.T) {
	var out bytes.Buffer
	p := output.New(&out, &bytes.Buffer{}, output.FormatTable)

	pairs := [][2]string{
		{"Profile", "prod"},
		{"Server URL", "https://wallos.example.com"},
		{"Notes", "  first\nsecond\tthird  "},
		{"Name", "Sam&#039;s Club &amp; More"},
	}
	if err := p.PrintKV(pairs); err != nil {
		t.Fatalf("PrintKV error: %v", err)
	}

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d:\n%s", len(lines), out.String())
	}
	if !strings.HasPrefix(lines[0], "Profile:") || !strings.HasSuffix(lines[0], "prod") {
		t.Errorf("unexpected line 0: %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "Server URL:") || !strings.HasSuffix(lines[1], "https://wallos.example.com") {
		t.Errorf("unexpected line 1: %q", lines[1])
	}
	if !strings.HasPrefix(lines[2], "Notes:") || !strings.HasSuffix(lines[2], "first second third") {
		t.Errorf("unexpected sanitized line 2: %q", lines[2])
	}
	if !strings.HasPrefix(lines[3], "Name:") || !strings.HasSuffix(lines[3], "Sam's Club & More") {
		t.Errorf("unexpected unescaped line 3: %q", lines[3])
	}
}

func TestPrintError(t *testing.T) {
	t.Run("nil error writes nothing", func(t *testing.T) {
		var errOut bytes.Buffer
		p := output.New(&bytes.Buffer{}, &errOut, output.FormatJSON)
		p.PrintError(nil)
		if errOut.Len() != 0 {
			t.Errorf("expected no output for nil error, got %q", errOut.String())
		}
	})

	t.Run("JSON mode with *api.APIError", func(t *testing.T) {
		var errOut bytes.Buffer
		p := output.New(&bytes.Buffer{}, &errOut, output.FormatJSON)

		apiErr := &api.APIError{
			StatusCode: 401,
			Title:      "Unauthorized",
			Message:    "Invalid API key",
			Notes:      []string{"Check X-API-Key"},
		}
		p.PrintError(apiErr)

		var decoded map[string]any
		if err := json.Unmarshal(errOut.Bytes(), &decoded); err != nil {
			t.Fatalf("unmarshal error JSON: %v\nraw: %s", err, errOut.String())
		}
		if decoded["success"] != false {
			t.Errorf("success = %v, want false", decoded["success"])
		}
		if decoded["status"] != float64(401) {
			t.Errorf("status = %v, want 401", decoded["status"])
		}
		if decoded["title"] != "Unauthorized" {
			t.Errorf("title = %v, want Unauthorized", decoded["title"])
		}
		if decoded["message"] != "Invalid API key" {
			t.Errorf("message = %v, want Invalid API key", decoded["message"])
		}
		wantNotes := []any{"Check X-API-Key"}
		if !reflect.DeepEqual(decoded["notes"], wantNotes) {
			t.Errorf("notes = %#v, want %#v", decoded["notes"], wantNotes)
		}
	})

	t.Run("JSON mode with wrapped mock StructuredError", func(t *testing.T) {
		var errOut bytes.Buffer
		p := output.New(&bytes.Buffer{}, &errOut, output.FormatJSON)

		mockErr := &mockStructuredError{
			msg: "custom failure",
			payload: map[string]any{
				"success": false,
				"code":    "E_CUSTOM",
				"detail":  "something went wrong",
			},
		}
		p.PrintError(fmt.Errorf("outer context: %w", mockErr))

		var decoded map[string]any
		if err := json.Unmarshal(errOut.Bytes(), &decoded); err != nil {
			t.Fatalf("unmarshal wrapped error JSON: %v", err)
		}
		if decoded["code"] != "E_CUSTOM" || decoded["detail"] != "something went wrong" || decoded["success"] != false {
			t.Errorf("unexpected decoded payload: %#v", decoded)
		}
	})

	t.Run("JSON mode with generic error", func(t *testing.T) {
		var errOut bytes.Buffer
		p := output.New(&bytes.Buffer{}, &errOut, output.FormatJSON)

		p.PrintError(errors.New("disk full & cannot write"))

		var decoded map[string]any
		if err := json.Unmarshal(errOut.Bytes(), &decoded); err != nil {
			t.Fatalf("unmarshal generic error JSON: %v", err)
		}
		if decoded["success"] != false {
			t.Errorf("success = %v, want false", decoded["success"])
		}
		if decoded["error"] != "disk full & cannot write" {
			t.Errorf("error = %v, want %q", decoded["error"], "disk full & cannot write")
		}
		if strings.Contains(errOut.String(), `\u0026`) {
			t.Errorf("expected no HTML escaping in JSON error output:\n%s", errOut.String())
		}
	})

	t.Run("table mode writes readable error line", func(t *testing.T) {
		var errOut bytes.Buffer
		p := output.New(&bytes.Buffer{}, &errOut, output.FormatTable)

		p.PrintError(errors.New("connection refused"))
		if got := errOut.String(); got != "Error: connection refused\n" {
			t.Errorf("table error output = %q, want %q", got, "Error: connection refused\n")
		}

		errOut.Reset()
		p.PrintError(&api.APIError{StatusCode: 403, Title: "Forbidden", Message: "Admin required"})
		if got := errOut.String(); got != "Error: HTTP 403: Forbidden - Admin required\n" {
			t.Errorf("table APIError output = %q, want %q", got, "Error: HTTP 403: Forbidden - Admin required\n")
		}
	})
}
