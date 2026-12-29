package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/AlexGalhardo/toolsusy/internal/apiclientlab"
	"github.com/AlexGalhardo/toolsusy/internal/toolkit"
)

// apiFlags holds shared flags for `http`, `graphql`, `jsonrpc`, and `grpc`.
type apiFlags struct {
	headers  listFlag
	bearer   string
	basic    string
	apiKey   string
	timeout  time.Duration
	insecure bool
}

func registerCommonAPIFlags(fs *flag.FlagSet, f *apiFlags) {
	fs.Var(&f.headers, "H", "request header or metadata as Key:Value (repeatable)")
	fs.Var(&f.headers, "header", "request header or metadata as Key:Value (repeatable)")
	fs.StringVar(&f.bearer, "bearer", "", "Bearer authentication token")
	fs.StringVar(&f.basic, "basic", "", "Basic auth credentials as user:password")
	fs.StringVar(&f.apiKey, "api-key", "", "API key header as Name:Value")
	fs.DurationVar(&f.timeout, "timeout", apiclientlab.DefaultTimeout, "request timeout")
	fs.BoolVar(&f.insecure, "insecure", false, "skip TLS certificate verification")
	fs.Bool("json", false, "print the result as JSON")
}

func (f *apiFlags) toHeadersAndAuth() ([]apiclientlab.KeyValue, apiclientlab.AuthConfig, error) {
	headers := make([]apiclientlab.KeyValue, 0, len(f.headers))
	for _, raw := range f.headers {
		k, v, ok := strings.Cut(raw, ":")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, apiclientlab.AuthConfig{}, fmt.Errorf("invalid header %q: expected Key:Value", raw)
		}

		headers = append(headers, apiclientlab.KeyValue{
			Key:     strings.TrimSpace(k),
			Value:   strings.TrimSpace(v),
			Enabled: true,
		})
	}

	var auth apiclientlab.AuthConfig

	switch {
	case strings.TrimSpace(f.bearer) != "":
		auth = apiclientlab.AuthConfig{Type: apiclientlab.AuthBearer, Token: strings.TrimSpace(f.bearer)}
	case strings.TrimSpace(f.basic) != "":
		u, p, ok := strings.Cut(f.basic, ":")
		if !ok {
			return nil, apiclientlab.AuthConfig{}, errors.New("--basic expects user:password")
		}

		auth = apiclientlab.AuthConfig{Type: apiclientlab.AuthBasic, Username: u, Password: p}
	case strings.TrimSpace(f.apiKey) != "":
		name, val, ok := strings.Cut(f.apiKey, ":")
		if !ok || strings.TrimSpace(name) == "" {
			return nil, apiclientlab.AuthConfig{}, errors.New("--api-key expects Name:Value")
		}

		auth = apiclientlab.AuthConfig{
			Type:        apiclientlab.AuthAPIKey,
			APIKeyName:  strings.TrimSpace(name),
			APIKeyValue: strings.TrimSpace(val),
			APIKeyIn:    apiclientlab.APIKeyInHeader,
		}
	default:
		auth = apiclientlab.AuthConfig{Type: apiclientlab.AuthNone}
	}

	return headers, auth, nil
}

// parseInterspersedFlags parses args allowing flags to appear either before or
// after positional arguments (curl-style ergonomics).
func parseInterspersedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string

	rest := args
	for len(rest) > 0 {
		if err := fs.Parse(rest); err != nil {
			return nil, err
		}

		remaining := fs.Args()
		if len(remaining) == 0 {
			break
		}

		if remaining[0] == "--" {
			pos = append(pos, remaining[1:]...)
			break
		}

		pos = append(pos, remaining[0])
		rest = remaining[1:]
	}

	return pos, nil
}

func readAtOrInline(raw string, treatExistingFile bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}

	if path, ok := strings.CutPrefix(trimmed, "@"); ok {
		b, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return "", fmt.Errorf("read %q: %w", path, err)
		}

		return string(b), nil
	}

	if treatExistingFile && !strings.ContainsAny(trimmed, "\r\n{}") {
		if info, err := os.Stat(trimmed); err == nil && !info.IsDir() {
			b, err := os.ReadFile(filepath.Clean(trimmed))
			if err != nil {
				return "", fmt.Errorf("read %q: %w", trimmed, err)
			}

			return string(b), nil
		}
	}

	return raw, nil
}

func (c *command) apiLimits(timeout time.Duration) apiclientlab.Limits {
	return apiclientlab.Limits{
		Timeout:    timeout,
		HTTPClient: c.opt.HTTP,
	}
}

func (c *command) runHTTP(args []string) int {
	fs := flag.NewFlagSet("http", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var common apiFlags

	registerCommonAPIFlags(fs, &common)

	data := fs.String("d", "", "request body (prefix with @file to read from disk)")
	dataLong := fs.String("data", "", "request body (alias for -d)")
	contentType := fs.String("content-type", "", "explicit Content-Type header for body")
	noRedirects := fs.Bool("no-redirects", false, "do not follow HTTP redirects")

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintln(
				c.stdout,
				"Usage: toolsusy http <METHOD> <URL> [-H k:v] [-d body] [--bearer T] [--json]",
			)
			fs.SetOutput(c.stdout)
			fs.PrintDefaults()

			return 0
		}

		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	if len(pos) < 2 {
		return c.fail(&toolkit.Error{
			Code:    toolkit.CodeInvalidInput,
			Message: "usage: toolsusy http <METHOD> <URL> [-H k:v] [-d body] [--bearer T] [--json]",
		}, 2)
	}

	headers, auth, err := common.toHeadersAndAuth()
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	rawBody := *data
	if rawBody == "" {
		rawBody = *dataLong
	}

	bodyText, err := readAtOrInline(rawBody, false)
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	bodyCfg := apiclientlab.BodyConfig{Mode: apiclientlab.BodyNone}
	if bodyText != "" {
		ct := strings.TrimSpace(*contentType)
		if ct == "" && json.Valid([]byte(bodyText)) {
			bodyCfg = apiclientlab.BodyConfig{Mode: apiclientlab.BodyJSON, Raw: bodyText}
		} else {
			bodyCfg = apiclientlab.BodyConfig{Mode: apiclientlab.BodyRaw, Raw: bodyText, ContentType: ct}
		}
	}

	follow := !*noRedirects
	req := apiclientlab.Request{
		Protocol:        apiclientlab.ProtocolREST,
		Method:          strings.ToUpper(strings.TrimSpace(pos[0])),
		URL:             pos[1],
		Headers:         headers,
		Auth:            auth,
		Body:            bodyCfg,
		FollowRedirects: &follow,
		TLSInsecure:     common.insecure,
		Timeout:         common.timeout,
	}

	resp, err := apiclientlab.ExecuteREST(c.ctx, req, c.apiLimits(common.timeout))
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()}, 1)
	}

	return c.writeHTTPResponse(resp)
}

func (c *command) runGraphQL(args []string) int {
	fs := flag.NewFlagSet("graphql", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var common apiFlags

	registerCommonAPIFlags(fs, &common)

	queryFlag := fs.String("query", "", "GraphQL query string or path to a .graphql file")
	varsFlag := fs.String("vars", "", "GraphQL variables as JSON (or @file)")
	opFlag := fs.String("operation", "", "GraphQL operation name")
	introspect := fs.Bool("introspect", false, "run __schema introspection against the endpoint")

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintln(c.stdout,
				"Usage: toolsusy graphql <URL> [--query <file|string>] [--vars <json>] [--introspect] [--json]")
			fs.SetOutput(c.stdout)
			fs.PrintDefaults()

			return 0
		}

		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	if len(pos) < 1 {
		return c.fail(&toolkit.Error{
			Code:    toolkit.CodeInvalidInput,
			Message: "usage: toolsusy graphql <URL> --query <file|string> [--vars <json>] [--introspect]",
		}, 2)
	}

	headers, auth, err := common.toHeadersAndAuth()
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	limits := c.apiLimits(common.timeout)

	if *introspect {
		schema, err := apiclientlab.Introspect(c.ctx, pos[0], headers, auth, limits)
		if err != nil {
			return c.fail(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()}, 1)
		}

		if c.json {
			if err := json.NewEncoder(c.stdout).Encode(schema); err != nil {
				return c.fail(toolkit.AsError(err), 1)
			}

			return 0
		}

		_, _ = fmt.Fprintf(c.stdout, "Queries (%d):\n", len(schema.Queries))
		for _, q := range schema.Queries {
			_, _ = fmt.Fprintf(c.stdout, "  %s: %s\n", q.Name, q.Type.String())
		}

		if len(schema.Mutations) > 0 {
			_, _ = fmt.Fprintf(c.stdout, "Mutations (%d):\n", len(schema.Mutations))
			for _, m := range schema.Mutations {
				_, _ = fmt.Fprintf(c.stdout, "  %s: %s\n", m.Name, m.Type.String())
			}
		}

		_, _ = fmt.Fprintf(c.stdout, "Types: %d\n", len(schema.Types))

		return 0
	}

	queryText, err := readAtOrInline(*queryFlag, true)
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	if strings.TrimSpace(queryText) == "" {
		return c.fail(&toolkit.Error{
			Code:    toolkit.CodeInvalidInput,
			Message: "--query or --introspect is required",
		}, 2)
	}

	varsText, err := readAtOrInline(*varsFlag, false)
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	req := apiclientlab.Request{
		Protocol:    apiclientlab.ProtocolGraphQL,
		Method:      http.MethodPost,
		URL:         pos[0],
		Headers:     headers,
		Auth:        auth,
		TLSInsecure: common.insecure,
		Timeout:     common.timeout,
		GraphQL: &apiclientlab.GraphQLConfig{
			Query:         queryText,
			OperationName: strings.TrimSpace(*opFlag),
			Variables:     strings.TrimSpace(varsText),
		},
	}

	resp, err := apiclientlab.ExecuteGraphQL(c.ctx, req, limits)
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()}, 1)
	}

	if c.json {
		if err := json.NewEncoder(c.stdout).Encode(resp); err != nil {
			return c.fail(toolkit.AsError(err), 1)
		}

		return 0
	}

	return c.writeHTTPResponse(resp.HTTP)
}

func (c *command) runJSONRPC(args []string) int {
	fs := flag.NewFlagSet("jsonrpc", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var common apiFlags

	registerCommonAPIFlags(fs, &common)

	paramsFlag := fs.String("params", "", "JSON-RPC params as JSON object/array (or @file)")
	idFlag := fs.String("id", "1", "JSON-RPC request id")
	notify := fs.Bool("notify", false, "send as JSON-RPC notification (no id)")

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintln(c.stdout,
				"Usage: toolsusy jsonrpc <URL> <method> [--params <json>] [--id <id>] [--json]")
			fs.SetOutput(c.stdout)
			fs.PrintDefaults()

			return 0
		}

		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	if len(pos) < 2 {
		return c.fail(&toolkit.Error{
			Code:    toolkit.CodeInvalidInput,
			Message: "usage: toolsusy jsonrpc <URL> <method> [--params <json>] [--id <id>]",
		}, 2)
	}

	headers, auth, err := common.toHeadersAndAuth()
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	paramsText, err := readAtOrInline(*paramsFlag, false)
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	req := apiclientlab.Request{
		Protocol:    apiclientlab.ProtocolJSONRPC,
		Method:      http.MethodPost,
		URL:         pos[0],
		Headers:     headers,
		Auth:        auth,
		TLSInsecure: common.insecure,
		Timeout:     common.timeout,
		JSONRPC: &apiclientlab.JSONRPCConfig{
			Version:      apiclientlab.JSONRPCVersion,
			Method:       pos[1],
			Params:       strings.TrimSpace(paramsText),
			ID:           strings.TrimSpace(*idFlag),
			Notification: *notify,
		},
	}

	resp, err := apiclientlab.ExecuteJSONRPC(c.ctx, req, c.apiLimits(common.timeout))
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()}, 1)
	}

	if c.json {
		if err := json.NewEncoder(c.stdout).Encode(resp); err != nil {
			return c.fail(toolkit.AsError(err), 1)
		}

		return 0
	}

	return c.writeHTTPResponse(resp.HTTP)
}

func (c *command) runGRPC(args []string) int {
	fs := flag.NewFlagSet("grpc", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var common apiFlags

	registerCommonAPIFlags(fs, &common)

	data := fs.String("d", "{}", "request message JSON (or @file)")
	dataLong := fs.String("data", "", "request message JSON (alias for -d)")
	var protoFiles listFlag
	fs.Var(&protoFiles, "proto", "path to a .proto source file (repeatable)")
	descriptor := fs.String("descriptor", "", "path to a compiled .pb FileDescriptorSet")
	plaintext := fs.Bool("plaintext", false, "connect without TLS")
	listServices := fs.Bool("list", false, "list available services and methods")

	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintln(c.stdout,
				"Usage: toolsusy grpc <HOST:PORT> <service/method> [-d <json>] [--proto <file>] [--plaintext] [--json]")
			fs.SetOutput(c.stdout)
			fs.PrintDefaults()

			return 0
		}

		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	if len(pos) < 1 {
		return c.fail(&toolkit.Error{
			Code:    toolkit.CodeInvalidInput,
			Message: "usage: toolsusy grpc <HOST:PORT> <service/method> [-d <json>] [--proto <file>] [--plaintext]",
		}, 2)
	}

	headers, auth, err := common.toHeadersAndAuth()
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	limits := c.apiLimits(common.timeout)

	var (
		services []apiclientlab.GRPCServiceInfo
		files    *protoregistry.Files
	)

	switch {
	case len(protoFiles) > 0:
		services, files, err = apiclientlab.LoadGRPCProtoFiles(protoFiles)
	case strings.TrimSpace(*descriptor) != "":
		services, files, err = apiclientlab.LoadGRPCDescriptorSetFile(*descriptor)
	}

	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	if *listServices {
		if len(services) == 0 {
			services, _, err = apiclientlab.DiscoverGRPCServices(
				c.ctx, pos[0], *plaintext, common.insecure, headers, limits,
			)
			if err != nil {
				return c.fail(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()}, 1)
			}
		}

		if c.json {
			if err := json.NewEncoder(c.stdout).Encode(map[string]any{"services": services}); err != nil {
				return c.fail(toolkit.AsError(err), 1)
			}

			return 0
		}

		for _, svc := range services {
			_, _ = fmt.Fprintln(c.stdout, svc.Name)
			for _, m := range svc.Methods {
				_, _ = fmt.Fprintf(c.stdout, "  /%s/%s (%s -> %s)\n", svc.Name, m.Name, m.InputType, m.OutputType)
			}
		}

		return 0
	}

	if len(pos) < 2 {
		return c.fail(&toolkit.Error{
			Code:    toolkit.CodeInvalidInput,
			Message: "missing <service/method>; pass --list to discover methods",
		}, 2)
	}

	rawPayload := *data
	if *dataLong != "" {
		rawPayload = *dataLong
	}

	payload, err := readAtOrInline(rawPayload, false)
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	svc, meth, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(pos[1]), "/"), "/")
	if !ok || strings.TrimSpace(svc) == "" || strings.TrimSpace(meth) == "" {
		return c.fail(&toolkit.Error{
			Code:    toolkit.CodeInvalidInput,
			Message: "expected <service/method> (for example, pkg.Service/Method)",
		}, 2)
	}

	resp, err := apiclientlab.InvokeGRPC(c.ctx, apiclientlab.GRPCInvokeRequest{
		Target:      pos[0],
		Service:     strings.TrimSpace(svc),
		Method:      strings.TrimSpace(meth),
		Payload:     payload,
		Metadata:    headers,
		Auth:        auth,
		Plaintext:   *plaintext,
		TLSInsecure: common.insecure,
		Timeout:     common.timeout,
	}, files, limits)
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()}, 1)
	}

	if c.json {
		if err := json.NewEncoder(c.stdout).Encode(resp); err != nil {
			return c.fail(toolkit.AsError(err), 1)
		}

		if resp.StatusCodeNum != 0 {
			return 1
		}

		return 0
	}

	_, _ = fmt.Fprintf(c.stderr, "gRPC %s (%d) · %.1f ms\n", resp.StatusCode, resp.StatusCodeNum, resp.ElapsedMS)
	if resp.StatusMessage != "" {
		_, _ = fmt.Fprintf(c.stderr, "message: %s\n", resp.StatusMessage)
	}

	for _, msg := range resp.Messages {
		_, _ = fmt.Fprintln(c.stdout, prettyJSONOrRaw([]byte(msg)))
	}

	if resp.StatusCodeNum != 0 {
		return 1
	}

	return 0
}

type collectionRunItemResult struct {
	Name       string  `json:"name"`
	Protocol   string  `json:"protocol"`
	Method     string  `json:"method,omitempty"`
	URL        string  `json:"url"`
	StatusCode int     `json:"status_code,omitempty"`
	Status     string  `json:"status,omitempty"`
	DurationMS float64 `json:"duration_ms"`
	Passed     bool    `json:"passed"`
	Error      string  `json:"error,omitempty"`
}

type collectionRunReport struct {
	Collection string                    `json:"collection"`
	Total      int                       `json:"total"`
	Passed     int                       `json:"passed"`
	Failed     int                       `json:"failed"`
	DurationMS float64                   `json:"duration_ms"`
	Results    []collectionRunItemResult `json:"results"`
}

func (c *command) runCollection(args []string) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, _ = fmt.Fprintln(c.stdout,
			"Usage: toolsusy collection run <collection.json> [--env <env.json>] [--bail] [--expect-status N] [--json]")

		return 0
	}

	if args[0] != "run" {
		return c.fail(&toolkit.Error{
			Code:    toolkit.CodeInvalidInput,
			Message: fmt.Sprintf("unknown collection subcommand %q; expected \"run\"", args[0]),
		}, 2)
	}

	fs := flag.NewFlagSet("collection run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	envPath := fs.String("env", "", "environment JSON file (Toolsusy, Postman, or key-value map)")
	bail := fs.Bool("bail", false, "stop on the first failed request")
	expectStatus := fs.Int("expect-status", 0, "require exact HTTP status code (default: any 2xx/3xx)")
	timeout := fs.Duration("timeout", apiclientlab.DefaultTimeout, "per-request timeout")
	insecure := fs.Bool("insecure", false, "skip TLS certificate verification")
	fs.Bool("json", false, "print the report as JSON")

	pos, err := parseInterspersedFlags(fs, args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintln(
				c.stdout,
				"Usage: toolsusy collection run <collection.json> [--env <env.json>] [--bail] [--expect-status N] [--json]",
			)
			fs.SetOutput(c.stdout)
			fs.PrintDefaults()

			return 0
		}

		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	if len(pos) < 1 {
		return c.fail(&toolkit.Error{
			Code:    toolkit.CodeInvalidInput,
			Message: "usage: toolsusy collection run <collection.json> [--env <env.json>] [--bail]",
		}, 2)
	}

	col, err := loadCollectionFile(pos[0])
	if err != nil {
		return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
	}

	vars := apiclientlab.EnvVarMap(col.Variables)
	if strings.TrimSpace(*envPath) != "" {
		envVars, err := loadEnvFile(*envPath)
		if err != nil {
			return c.fail(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: err.Error()}, 2)
		}

		maps.Copy(vars, envVars)
	}

	limits := c.apiLimits(*timeout)
	started := time.Now()
	report := collectionRunReport{
		Collection: col.Name,
		Total:      len(col.Items),
		Results:    make([]collectionRunItemResult, 0, len(col.Items)),
	}

	for i := range col.Items {
		item := &col.Items[i]
		resolved, _ := apiclientlab.ResolveRequestMap(item.Request, vars)
		if *insecure {
			resolved.TLSInsecure = true
		}

		if resolved.Timeout <= 0 {
			resolved.Timeout = *timeout
		}

		res := c.runCollectionItem(item.Name, resolved, *expectStatus, limits)
		report.Results = append(report.Results, res)

		if res.Passed {
			report.Passed++
		} else {
			report.Failed++
			if *bail {
				break
			}
		}
	}

	report.DurationMS = float64(time.Since(started).Microseconds()) / 1000.0

	if c.json {
		if err := json.NewEncoder(c.stdout).Encode(report); err != nil {
			return c.fail(toolkit.AsError(err), 1)
		}
	} else {
		_, _ = fmt.Fprintf(c.stdout, "Collection: %s (%d/%d passed, %.1f ms)\n",
			report.Collection, report.Passed, report.Total, report.DurationMS)
		for _, r := range report.Results {
			mark := "PASS"
			if !r.Passed {
				mark = "FAIL"
			}

			_, _ = fmt.Fprintf(c.stdout, "  [%s] %s (%s %s) -> %s (%.1f ms)\n",
				mark, r.Name, r.Method, r.URL, r.Status, r.DurationMS)
			if r.Error != "" {
				_, _ = fmt.Fprintf(c.stdout, "         %s\n", r.Error)
			}
		}
	}

	if report.Failed > 0 {
		return 1
	}

	return 0
}

func (c *command) runCollectionItem(
	name string,
	req apiclientlab.Request,
	expectStatus int,
	limits apiclientlab.Limits,
) collectionRunItemResult {
	proto := req.Protocol
	if proto == "" {
		proto = apiclientlab.ProtocolREST
	}

	res := collectionRunItemResult{
		Name:     name,
		Protocol: string(proto),
		Method:   req.Method,
		URL:      req.URL,
	}

	switch proto {
	case apiclientlab.ProtocolREST, apiclientlab.ProtocolGraphQL, apiclientlab.ProtocolJSONRPC:
		resp, err := apiclientlab.Execute(c.ctx, req, limits)
		if err != nil {
			res.Error = err.Error()
			return res
		}

		res.StatusCode = resp.StatusCode
		res.Status = resp.Status
		res.DurationMS = resp.Timing.TotalMS

		if expectStatus > 0 {
			if resp.StatusCode != expectStatus {
				res.Error = fmt.Sprintf("expected HTTP %d, got %d", expectStatus, resp.StatusCode)
				return res
			}
		} else if resp.StatusCode < 200 || resp.StatusCode >= 400 {
			res.Error = fmt.Sprintf("unexpected HTTP %d", resp.StatusCode)
			return res
		}

		res.Passed = true

		return res
	case apiclientlab.ProtocolGRPC:
		if req.GRPC == nil {
			res.Error = "missing grpc config"
			return res
		}

		var files *protoregistry.Files
		if len(req.GRPC.ProtoFiles) > 0 {
			var err error
			_, files, err = apiclientlab.LoadGRPCProtoFiles(req.GRPC.ProtoFiles)
			if err != nil {
				res.Error = err.Error()
				return res
			}
		}

		resp, err := apiclientlab.InvokeGRPC(c.ctx, apiclientlab.GRPCInvokeRequest{
			Target:      req.URL,
			Service:     req.GRPC.Service,
			Method:      req.GRPC.Method,
			Payload:     req.GRPC.Payload,
			Metadata:    req.GRPC.Metadata,
			Auth:        req.Auth,
			Plaintext:   req.GRPC.Plaintext,
			TLSInsecure: req.TLSInsecure,
			Timeout:     req.Timeout,
		}, files, limits)
		if err != nil {
			res.Error = err.Error()
			return res
		}

		res.StatusCode = resp.StatusCodeNum
		res.Status = resp.StatusCode
		res.DurationMS = resp.ElapsedMS

		if resp.StatusCodeNum != 0 {
			res.Error = fmt.Sprintf("gRPC %s: %s", resp.StatusCode, resp.StatusMessage)
			return res
		}

		res.Passed = true

		return res
	default:
		res.Error = fmt.Sprintf("protocol %q is not supported in batch collection runs", proto)
		return res
	}
}

func loadCollectionFile(path string) (*apiclientlab.Collection, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("read collection %q: %w", path, err)
	}

	if col, err := apiclientlab.ImportToolsusyCollection(data); err == nil {
		return col, nil
	}

	if col, err := apiclientlab.ImportPostmanCollection(data); err == nil {
		return col, nil
	}

	if col, err := apiclientlab.ImportOpenAPI(data); err == nil {
		return col, nil
	}

	return nil, fmt.Errorf(
		"unrecognized collection format in %q (expected Toolsusy, Postman v2.1, or OpenAPI 3.x)",
		path,
	)
}

func loadEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("read env %q: %w", path, err)
	}

	var toolsusyEnv struct {
		Variables []apiclientlab.EnvVar `json:"variables"`
	}
	if err := json.Unmarshal(data, &toolsusyEnv); err == nil && len(toolsusyEnv.Variables) > 0 {
		return apiclientlab.EnvVarMap(toolsusyEnv.Variables), nil
	}

	var postmanEnv struct {
		Values []struct {
			Key     string `json:"key"`
			Value   string `json:"value"`
			Enabled *bool  `json:"enabled"`
		} `json:"values"`
	}
	if err := json.Unmarshal(data, &postmanEnv); err == nil && len(postmanEnv.Values) > 0 {
		out := make(map[string]string, len(postmanEnv.Values))
		for _, v := range postmanEnv.Values {
			if v.Enabled != nil && !*v.Enabled {
				continue
			}

			if k := strings.TrimSpace(v.Key); k != "" {
				out[k] = v.Value
			}
		}

		return out, nil
	}

	var flat map[string]any
	if err := json.Unmarshal(data, &flat); err != nil {
		return nil, fmt.Errorf("parse env %q: %w", path, err)
	}

	out := make(map[string]string, len(flat))
	keys := make([]string, 0, len(flat))
	for k := range flat {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	for _, k := range keys {
		switch v := flat[k].(type) {
		case string:
			out[k] = v
		case float64:
			out[k] = strconv.FormatFloat(v, 'f', -1, 64)
		case bool:
			out[k] = strconv.FormatBool(v)
		}
	}

	return out, nil
}

func (c *command) writeHTTPResponse(resp *apiclientlab.Response) int {
	if c.json {
		payload := struct {
			StatusCode    int                 `json:"status_code"`
			Status        string              `json:"status"`
			Proto         string              `json:"proto"`
			Headers       map[string][]string `json:"headers"`
			ContentType   string              `json:"content_type"`
			SizeBytes     int64               `json:"size_bytes"`
			Truncated     bool                `json:"truncated"`
			FinalURL      string              `json:"final_url"`
			RedirectCount int                 `json:"redirect_count"`
			Timing        apiclientlab.Timing `json:"timing"`
			Body          string              `json:"body"`
		}{
			StatusCode:    resp.StatusCode,
			Status:        resp.Status,
			Proto:         resp.Proto,
			Headers:       resp.Headers,
			ContentType:   resp.ContentType,
			SizeBytes:     resp.SizeBytes,
			Truncated:     resp.Truncated,
			FinalURL:      resp.FinalURL,
			RedirectCount: resp.RedirectCount,
			Timing:        resp.Timing,
			Body:          string(resp.Body),
		}

		if err := json.NewEncoder(c.stdout).Encode(payload); err != nil {
			return c.fail(toolkit.AsError(err), 1)
		}

		return 0
	}

	_, _ = fmt.Fprintf(c.stderr, "%s · %.1f ms · %d bytes\n", resp.Status, resp.Timing.TotalMS, resp.SizeBytes)
	if len(resp.Body) > 0 {
		_, _ = fmt.Fprintln(c.stdout, prettyJSONOrRaw(resp.Body))
	}

	return 0
}

func prettyJSONOrRaw(body []byte) string {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return string(body)
	}

	var buf bytes.Buffer
	if err := json.Indent(&buf, trimmed, "", "  "); err != nil {
		return string(body)
	}

	return buf.String()
}
