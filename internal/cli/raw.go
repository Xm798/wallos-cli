package cli

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cyrus/wallos-cli/internal/api"
)

func newRawCmd(app *App) *cobra.Command {
	var (
		queries     []string
		fields      []string
		files       []string
		bodyArg     string
		contentType string
		authParam   string
		binary      bool
		outputPath  string
	)

	cmd := &cobra.Command{
		Use:   "raw <METHOD> <PATH>",
		Short: "Send a raw authenticated HTTP request to any Wallos API endpoint",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			method := strings.ToUpper(strings.TrimSpace(args[0]))
			if method == "" || strings.ContainsAny(method, " \t\r\n") {
				return UsageError("invalid HTTP method %q", args[0])
			}
			reqPath := strings.TrimSpace(args[1])
			if reqPath == "" {
				return UsageError("request path must not be empty")
			}

			q := url.Values{}
			for _, item := range queries {
				k, v, err := parseKVFlag(item, "--query", "key=value", false)
				if err != nil {
					return err
				}
				q.Add(k, v)
			}

			formFields := make(map[string]string, len(fields))
			for _, item := range fields {
				k, v, err := parseKVFlag(item, "--field", "key=value", false)
				if err != nil {
					return err
				}
				formFields[k] = v
			}

			fileMap := make(map[string]string, len(files))
			for _, item := range files {
				k, v, err := parseKVFlag(item, "--file", "field=/path/to/file", true)
				if err != nil {
					return err
				}
				fileMap[k] = v
			}

			resolvedAuth, err := resolveRawAuthParam(authParam, method, reqPath)
			if err != nil {
				return err
			}

			// Validate content-type and flag combinations before reading --body (which may block on stdin).
			hasBody := cmd.Flags().Changed("body")
			encoding, err := resolveRawEncoding(contentType, method, resolvedAuth, hasBody, len(formFields) > 0, len(fileMap) > 0)
			if err != nil {
				return err
			}

			spec := api.RequestSpec{
				Method:       method,
				Path:         reqPath,
				AuthParam:    resolvedAuth,
				Query:        q,
				Encoding:     encoding,
				ExpectBinary: binary,
			}

			switch encoding {
			case api.EncodingRawJSON:
				rawBody, err := loadRawBody(bodyArg, cmd.InOrStdin())
				if err != nil {
					return err
				}
				spec.RawBody = rawBody
			case api.EncodingForm:
				spec.FormFields = formFields
			case api.EncodingJSON:
				jsonBody := make(map[string]any, len(formFields))
				for k, v := range formFields {
					jsonBody[k] = v
				}
				spec.JSONBody = jsonBody
			case api.EncodingMultipart:
				spec.FormFields = formFields
				spec.Files = fileMap
			}

			resp, err := app.Client().Do(cmdContext(cmd), spec)
			if err != nil {
				return err
			}
			if binary || strings.TrimSpace(outputPath) != "" {
				return app.writeBinaryResponse(outputPath, resp)
			}
			return app.RenderResponse(resp, nil)
		},
	}

	cmd.Flags().StringArrayVarP(&queries, "query", "q", nil, "Query parameter in key=value format (repeatable)")
	cmd.Flags().StringArrayVarP(&fields, "field", "F", nil, "Request body field in key=value format (repeatable)")
	cmd.Flags().StringArrayVar(&files, "file", nil, "Multipart file upload in field=/path/to/file format (repeatable)")
	cmd.Flags().StringVarP(&bodyArg, "body", "d", "", "Raw JSON body string, @/path/to/file.json, or @- for stdin")
	cmd.Flags().StringVar(&contentType, "content-type", "auto", "Request body encoding: auto, form, json, multipart")
	cmd.Flags().StringVar(&authParam, "auth-param", "auto", "API key parameter name: auto, api_key, apiKey, none")
	cmd.Flags().BoolVar(&binary, "binary", false, "Write raw response bytes directly to stdout or --output")
	cmd.Flags().StringVarP(&outputPath, "output", "o", "", "Write response body to file path")

	return cmd
}

func parseKVFlag(item, flagName, expected string, requireValue bool) (string, string, error) {
	k, v, ok := strings.Cut(item, "=")
	if !ok || strings.TrimSpace(k) == "" || (requireValue && strings.TrimSpace(v) == "") {
		return "", "", UsageError("invalid %s %q: expected %s", flagName, item, expected)
	}
	return k, v, nil
}

func resolveRawEncoding(contentType, method string, resolvedAuth api.AuthParam, hasBody, hasFields, hasFiles bool) (api.BodyEncoding, error) {
	if hasBody && (hasFields || hasFiles) {
		return "", UsageError("cannot combine --body with --field or --file")
	}
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "", "auto":
		switch {
		case hasFiles:
			return api.EncodingMultipart, nil
		case hasBody:
			return api.EncodingRawJSON, nil
		case hasFields:
			return api.EncodingForm, nil
		case method != http.MethodGet && method != http.MethodHead && resolvedAuth != api.AuthNone:
			return api.EncodingForm, nil
		default:
			return api.EncodingNone, nil
		}
	case "form":
		if hasBody || hasFiles {
			return "", UsageError("--content-type form cannot be used with --body or --file")
		}
		return api.EncodingForm, nil
	case "json":
		if hasFiles {
			return "", UsageError("--content-type json cannot be used with --file")
		}
		if hasBody {
			return api.EncodingRawJSON, nil
		}
		return api.EncodingJSON, nil
	case "multipart":
		if hasBody {
			return "", UsageError("--content-type multipart cannot be used with --body")
		}
		return api.EncodingMultipart, nil
	default:
		return "", UsageError("invalid --content-type %q: must be one of auto, form, json, multipart", contentType)
	}
}

func resolveRawAuthParam(flagVal, method, reqPath string) (api.AuthParam, error) {
	switch strings.TrimSpace(flagVal) {
	case "", "auto":
		cleanPath, _, _ := strings.Cut(reqPath, "?")
		return api.DefaultAuthParam(method, cleanPath), nil
	case "api_key":
		return api.AuthAPIKey, nil
	case "apiKey":
		return api.AuthCamelAPIKey, nil
	case "none":
		return api.AuthNone, nil
	default:
		return "", UsageError("invalid --auth-param %q: must be one of auto, api_key, apiKey, none", flagVal)
	}
}

func loadRawBody(arg string, stdin io.Reader) ([]byte, error) {
	if arg == "@-" {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read --body from stdin: %w", err)
		}
		return data, nil
	}
	if strings.HasPrefix(arg, "@") {
		filePath := arg[1:]
		if filePath == "" {
			return nil, UsageError("invalid --body %q: missing file path after @", arg)
		}
		data, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("read --body file %s: %w", filePath, err)
		}
		return data, nil
	}
	return []byte(arg), nil
}
