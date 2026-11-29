package output

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"strings"
	"text/tabwriter"
)

// Format controls how CLI results are rendered.
type Format string

const (
	FormatAuto  Format = "auto"
	FormatJSON  Format = "json"
	FormatTable Format = "table"
)

// StructuredError is implemented by domain errors that expose structured metadata for JSON output.
type StructuredError interface {
	error
	ErrorPayload() map[string]any
}

// IsTTY reports whether w refers to an interactive terminal.
func IsTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// ResolveFormat turns a requested format ("auto", "json", "table") into a concrete format.
func ResolveFormat(requested string, out io.Writer) (Format, error) {
	switch Format(strings.ToLower(strings.TrimSpace(requested))) {
	case "", FormatAuto:
		if IsTTY(out) {
			return FormatTable, nil
		}
		return FormatJSON, nil
	case FormatJSON:
		return FormatJSON, nil
	case FormatTable:
		return FormatTable, nil
	default:
		return "", fmt.Errorf("invalid format %q: must be one of auto, json, table", requested)
	}
}

// Printer writes structured data and errors according to the active format.
type Printer struct {
	Out    io.Writer
	Err    io.Writer
	Format Format
}

// New creates a Printer with resolved formatting.
func New(out, errOut io.Writer, format Format) *Printer {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}
	if format == "" || format == FormatAuto {
		if IsTTY(out) {
			format = FormatTable
		} else {
			format = FormatJSON
		}
	}
	return &Printer{
		Out:    out,
		Err:    errOut,
		Format: format,
	}
}

// IsJSON reports whether the printer outputs JSON.
func (p *Printer) IsJSON() bool {
	return p.Format == FormatJSON
}

// PrintJSON marshals v as 2-space indented JSON without HTML escaping.
func (p *Printer) PrintJSON(v any) error {
	return writeJSON(p.Out, v)
}

// PrintRawJSON pretty-prints lossless raw JSON bytes.
func (p *Printer) PrintRawJSON(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		_, err := fmt.Fprintln(p.Out, "{}")
		return err
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, trimmed, "", "  "); err != nil {
		// Fall back to writing raw bytes if not valid JSON.
		_, werr := p.Out.Write(append(trimmed, '\n'))
		return werr
	}
	buf.WriteByte('\n')
	_, err := p.Out.Write(buf.Bytes())
	return err
}

// PrintTable writes an aligned table with headers and rows.
func (p *Printer) PrintTable(headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(p.Out, 0, 0, 2, ' ', 0)
	if len(headers) > 0 {
		upper := make([]string, len(headers))
		for i, h := range headers {
			upper[i] = strings.ToUpper(h)
		}
		if _, err := fmt.Fprintln(tw, strings.Join(upper, "\t")); err != nil {
			return err
		}
	}
	for _, row := range rows {
		cleaned := make([]string, len(row))
		for i, cell := range row {
			cleaned[i] = sanitizeCell(cell)
		}
		if _, err := fmt.Fprintln(tw, strings.Join(cleaned, "\t")); err != nil {
			return err
		}
	}
	return tw.Flush()
}

// PrintKV writes aligned key-value pairs for single-object inspection.
func (p *Printer) PrintKV(pairs [][2]string) error {
	tw := tabwriter.NewWriter(p.Out, 0, 0, 2, ' ', 0)
	for _, kv := range pairs {
		if _, err := fmt.Fprintf(tw, "%s:\t%s\n", kv[0], sanitizeCell(kv[1])); err != nil {
			return err
		}
	}
	return tw.Flush()
}

// PrintError renders an error to Err (as structured JSON in JSON mode, readable text in table mode).
func (p *Printer) PrintError(err error) {
	if err == nil {
		return
	}
	if p.IsJSON() {
		var se StructuredError
		if errors.As(err, &se) {
			_ = writeJSON(p.Err, se.ErrorPayload())
			return
		}
		_ = writeJSON(p.Err, map[string]any{
			"success": false,
			"error":   err.Error(),
		})
		return
	}
	_, _ = fmt.Fprintf(p.Err, "Error: %s\n", err.Error())
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func sanitizeCell(s string) string {
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}
