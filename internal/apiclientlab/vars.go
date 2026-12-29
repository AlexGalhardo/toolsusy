package apiclientlab

import (
	"slices"
	"strings"
)

const redactedPlaceholder = "***"

// EnvVarMap builds a lookup map from enabled environment variables.
// Later entries with the same key overwrite earlier ones.
func EnvVarMap(vars []EnvVar) map[string]string {
	out := make(map[string]string, len(vars))
	for _, v := range vars {
		if !v.Enabled || v.Key == "" {
			continue
		}

		out[v.Key] = v.Value
	}

	return out
}

// ResolveString performs a single-pass deterministic substitution of {{variable}}
// placeholders in input using vars. It returns the resolved string and a sorted,
// deduplicated list of unresolved variable names without exposing any values.
func ResolveString(input string, vars map[string]string) (string, []string) {
	if !strings.Contains(input, "{{") {
		return input, nil
	}

	var (
		b          strings.Builder
		unresolved []string
		seen       map[string]struct{}
	)

	b.Grow(len(input))

	i := 0
	for i < len(input) {
		relOpen := strings.Index(input[i:], "{{")
		if relOpen < 0 {
			b.WriteString(input[i:])
			break
		}

		openIdx := i + relOpen
		b.WriteString(input[i:openIdx])

		relClose := strings.Index(input[openIdx+2:], "}}")
		if relClose < 0 {
			b.WriteString(input[openIdx:])
			break
		}

		closeIdx := openIdx + 2 + relClose
		rawExpr := input[openIdx+2 : closeIdx]
		name := strings.TrimSpace(rawExpr)

		if !isValidVarName(name) {
			b.WriteString(input[openIdx : closeIdx+2])
			i = closeIdx + 2
			continue
		}

		if val, ok := vars[name]; ok {
			b.WriteString(val)
		} else {
			b.WriteString(input[openIdx : closeIdx+2])

			if seen == nil {
				seen = make(map[string]struct{})
			}

			if _, dup := seen[name]; !dup {
				seen[name] = struct{}{}
				unresolved = append(unresolved, name)
			}
		}

		i = closeIdx + 2
	}

	slices.Sort(unresolved)

	return b.String(), unresolved
}

// ResolveRequest returns a deep copy of req with all {{variable}} placeholders
// substituted from enabled entries in vars, along with a sorted deduplicated list
// of unresolved variable names. Secret variable values are never included in
// unresolved reports.
func ResolveRequest(req Request, vars []EnvVar) (Request, []string) {
	return ResolveRequestMap(req, EnvVarMap(vars))
}

// ResolveRequestMap returns a deep copy of req with all {{variable}} placeholders
// substituted from vars, along with a sorted deduplicated list of unresolved
// variable names.
func ResolveRequestMap(req Request, vars map[string]string) (Request, []string) {
	unresolvedSet := make(map[string]struct{})
	resolve := func(s string) string {
		out, missing := ResolveString(s, vars)
		for _, m := range missing {
			unresolvedSet[m] = struct{}{}
		}

		return out
	}

	out := cloneRequest(req)
	out.URL = resolve(out.URL)

	for i := range out.Headers {
		out.Headers[i].Key = resolve(out.Headers[i].Key)
		out.Headers[i].Value = resolve(out.Headers[i].Value)
	}

	for i := range out.QueryParams {
		out.QueryParams[i].Key = resolve(out.QueryParams[i].Key)
		out.QueryParams[i].Value = resolve(out.QueryParams[i].Value)
	}

	out.Auth.Token = resolve(out.Auth.Token)
	out.Auth.Username = resolve(out.Auth.Username)
	out.Auth.Password = resolve(out.Auth.Password)
	out.Auth.APIKeyName = resolve(out.Auth.APIKeyName)
	out.Auth.APIKeyValue = resolve(out.Auth.APIKeyValue)

	out.Body.Raw = resolve(out.Body.Raw)
	out.Body.ContentType = resolve(out.Body.ContentType)

	for i := range out.Body.Form {
		out.Body.Form[i].Key = resolve(out.Body.Form[i].Key)
		out.Body.Form[i].Value = resolve(out.Body.Form[i].Value)
	}

	for i := range out.Body.Multipart {
		out.Body.Multipart[i].Key = resolve(out.Body.Multipart[i].Key)
		out.Body.Multipart[i].Value = resolve(out.Body.Multipart[i].Value)
		out.Body.Multipart[i].FilePath = resolve(out.Body.Multipart[i].FilePath)
		out.Body.Multipart[i].FileName = resolve(out.Body.Multipart[i].FileName)
		out.Body.Multipart[i].ContentType = resolve(out.Body.Multipart[i].ContentType)
	}

	if out.GraphQL != nil {
		out.GraphQL.Query = resolve(out.GraphQL.Query)
		out.GraphQL.OperationName = resolve(out.GraphQL.OperationName)
		out.GraphQL.Variables = resolve(out.GraphQL.Variables)
	}

	if out.JSONRPC != nil {
		out.JSONRPC.Method = resolve(out.JSONRPC.Method)
		out.JSONRPC.Params = resolve(out.JSONRPC.Params)
		out.JSONRPC.ID = resolve(out.JSONRPC.ID)

		for i := range out.JSONRPC.Batch {
			out.JSONRPC.Batch[i].Method = resolve(out.JSONRPC.Batch[i].Method)
			out.JSONRPC.Batch[i].Params = resolve(out.JSONRPC.Batch[i].Params)
			out.JSONRPC.Batch[i].ID = resolve(out.JSONRPC.Batch[i].ID)
		}
	}

	if out.GRPC != nil {
		out.GRPC.Service = resolve(out.GRPC.Service)
		out.GRPC.Method = resolve(out.GRPC.Method)
		out.GRPC.Payload = resolve(out.GRPC.Payload)

		for i := range out.GRPC.Metadata {
			out.GRPC.Metadata[i].Key = resolve(out.GRPC.Metadata[i].Key)
			out.GRPC.Metadata[i].Value = resolve(out.GRPC.Metadata[i].Value)
		}
	}

	for i := range out.Subprotocols {
		out.Subprotocols[i] = resolve(out.Subprotocols[i])
	}

	if len(unresolvedSet) == 0 {
		return out, nil
	}

	unresolved := make([]string, 0, len(unresolvedSet))
	for k := range unresolvedSet {
		unresolved = append(unresolved, k)
	}

	slices.Sort(unresolved)

	return out, unresolved
}

// RedactRequest returns a deep copy of req with secret credentials, sensitive
// headers, and Secret-flagged parameters replaced with a placeholder string.
func RedactRequest(req Request) Request {
	return sanitizeRequest(req, redactedPlaceholder)
}

func blankRequestSecrets(req Request) Request {
	return sanitizeRequest(req, "")
}

func sanitizeRequest(req Request, replacement string) Request {
	out := cloneRequest(req)

	if out.Auth.Token != "" {
		out.Auth.Token = replacement
	}

	if out.Auth.Password != "" {
		out.Auth.Password = replacement
	}

	if out.Auth.APIKeyValue != "" {
		out.Auth.APIKeyValue = replacement
	}

	for i := range out.Headers {
		if out.Headers[i].Secret || isSensitiveHeaderName(out.Headers[i].Key) {
			if out.Headers[i].Value != "" {
				out.Headers[i].Value = replacement
			}
		}
	}

	for i := range out.QueryParams {
		if out.QueryParams[i].Secret && out.QueryParams[i].Value != "" {
			out.QueryParams[i].Value = replacement
		}
	}

	for i := range out.Body.Form {
		if out.Body.Form[i].Secret && out.Body.Form[i].Value != "" {
			out.Body.Form[i].Value = replacement
		}
	}

	if out.GRPC != nil {
		for i := range out.GRPC.Metadata {
			if out.GRPC.Metadata[i].Secret || isSensitiveHeaderName(out.GRPC.Metadata[i].Key) {
				if out.GRPC.Metadata[i].Value != "" {
					out.GRPC.Metadata[i].Value = replacement
				}
			}
		}
	}

	return out
}

func isSensitiveHeaderName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "authorization", "proxy-authorization", "x-api-key", "api-key", "cookie", "set-cookie":
		return true
	default:
		return false
	}
}

func isValidVarName(name string) bool {
	if name == "" {
		return false
	}

	for i := range len(name) {
		ch := name[i]
		valid := (ch >= 'a' && ch <= 'z') ||
			(ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') ||
			ch == '_' || ch == '-' || ch == '.'
		if !valid {
			return false
		}
	}

	return true
}

func cloneRequest(req Request) Request {
	out := req
	out.Headers = slices.Clone(req.Headers)
	out.QueryParams = slices.Clone(req.QueryParams)
	out.Body.Form = slices.Clone(req.Body.Form)

	if len(req.Body.Multipart) > 0 {
		out.Body.Multipart = make([]MultipartField, len(req.Body.Multipart))
		for i, f := range req.Body.Multipart {
			f.FileBytes = slices.Clone(f.FileBytes)
			out.Body.Multipart[i] = f
		}
	}

	if req.GraphQL != nil {
		cp := *req.GraphQL
		out.GraphQL = &cp
	}

	if req.JSONRPC != nil {
		cp := *req.JSONRPC
		cp.Batch = slices.Clone(req.JSONRPC.Batch)
		out.JSONRPC = &cp
	}

	if req.GRPC != nil {
		cp := *req.GRPC
		cp.Metadata = slices.Clone(req.GRPC.Metadata)
		cp.ProtoFiles = slices.Clone(req.GRPC.ProtoFiles)
		out.GRPC = &cp
	}

	out.Subprotocols = slices.Clone(req.Subprotocols)

	if req.FollowRedirects != nil {
		b := *req.FollowRedirects
		out.FollowRedirects = &b
	}

	return out
}
