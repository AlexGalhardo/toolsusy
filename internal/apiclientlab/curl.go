package apiclientlab

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

// CURLShell selects the shell quoting syntax produced by FormatCURL.
type CURLShell string

// Supported shell targets for FormatCURL.
const (
	// CURLShellPOSIX formats commands using POSIX sh single-quoting and backslash continuations.
	CURLShellPOSIX CURLShell = "posix"
	// CURLShellPowerShell formats commands using PowerShell quoting, curl.exe, and backtick continuations.
	CURLShellPowerShell CURLShell = "powershell"
)

// CURLFormatOptions configures FormatCURL output formatting and secret handling.
type CURLFormatOptions struct {
	Shell       CURLShell
	MaskSecrets bool
	Multiline   bool
}

// ParseCURL parses a cURL command line into a normalized Request.
func ParseCURL(command string) (Request, error) {
	tokens, err := tokenizeCURL(command)
	if err != nil {
		return Request{}, fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}

	if len(tokens) == 0 {
		return Request{}, fmt.Errorf("%w: empty cURL command", ErrInvalidRequest)
	}

	idx := 0
	firstLower := strings.ToLower(tokens[0])
	if firstLower == "curl" || firstLower == "curl.exe" {
		idx = 1
	}

	var (
		req            = Request{Protocol: ProtocolREST}
		explicitMethod string
		rawURL         string
		dataParts      []string
		dataURLEncode  []string
		formFields     []MultipartField
		forceGet       bool
		followRedir    bool
		hasFollowFlag  bool
	)

	nextVal := func(flag string) (string, error) {
		if idx+1 >= len(tokens) {
			return "", fmt.Errorf("%w: flag %s requires a value", ErrInvalidRequest, flag)
		}

		idx++

		return tokens[idx], nil
	}

	for ; idx < len(tokens); idx++ {
		tok := tokens[idx]

		if tok == "--" {
			if idx+1 < len(tokens) && rawURL == "" {
				rawURL = tokens[idx+1]
			}

			break
		}

		// Handle --flag=value form.
		var (
			flag   = tok
			inline string
			hasEq  bool
		)
		if strings.HasPrefix(tok, "--") {
			if k, v, ok := strings.Cut(tok, "="); ok {
				flag = k
				inline = v
				hasEq = true
			}
		}

		getVal := func() (string, error) {
			if hasEq {
				return inline, nil
			}

			return nextVal(flag)
		}

		switch flag {
		case "-X", "--request":
			val, err := getVal()
			if err != nil {
				return Request{}, err
			}

			explicitMethod = strings.ToUpper(strings.TrimSpace(val))
		case "-H", "--header":
			val, err := getVal()
			if err != nil {
				return Request{}, err
			}

			applyParsedCURLHeader(&req, val)
		case "-d", "--data", "--data-raw", "--data-binary", "--data-ascii":
			val, err := getVal()
			if err != nil {
				return Request{}, err
			}

			dataParts = append(dataParts, val)
		case "--data-urlencode":
			val, err := getVal()
			if err != nil {
				return Request{}, err
			}

			dataURLEncode = append(dataURLEncode, val)
		case "-F", "--form", "--form-string":
			val, err := getVal()
			if err != nil {
				return Request{}, err
			}

			formFields = append(formFields, parseCURLFormField(val, flag == "--form-string"))
		case "-u", "--user":
			val, err := getVal()
			if err != nil {
				return Request{}, err
			}

			user, pass, _ := strings.Cut(val, ":")
			req.Auth = AuthConfig{
				Type:     AuthBasic,
				Username: user,
				Password: pass,
			}
		case "-A", "--user-agent":
			val, err := getVal()
			if err != nil {
				return Request{}, err
			}

			req.Headers = append(req.Headers, KeyValue{Key: "User-Agent", Value: val, Enabled: true})
		case "-b", "--cookie":
			val, err := getVal()
			if err != nil {
				return Request{}, err
			}

			req.Headers = append(req.Headers, KeyValue{Key: "Cookie", Value: val, Enabled: true, Secret: true})
		case "--url":
			val, err := getVal()
			if err != nil {
				return Request{}, err
			}

			rawURL = val
		case "-G", "--get":
			forceGet = true
		case "-I", "--head":
			explicitMethod = http.MethodHead
		case "-L", "--location":
			followRedir = true
			hasFollowFlag = true
		case "-k", "--insecure":
			req.TLSInsecure = true
		case "-s", "--silent", "-S", "--show-error", "-v", "--verbose", "--compressed", "-i", "--include":
			// Ignored display or transfer flags.
		default:
			if strings.HasPrefix(tok, "-") && len(tok) > 2 && !strings.HasPrefix(tok, "--") {
				// Compact short flag such as -XPOST or -Lk.
				if handleCompactCURLShortFlag(
					tok,
					&explicitMethod,
					&req,
					&followRedir,
					&hasFollowFlag,
				) {
					continue
				}
			}

			if !strings.HasPrefix(tok, "-") && rawURL == "" {
				rawURL = tok
			}
		}
	}

	if strings.TrimSpace(rawURL) == "" {
		return Request{}, fmt.Errorf("%w: no URL found in cURL command", ErrInvalidURL)
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		// Allow scheme-less host like example.com/path as http://.
		if !strings.Contains(rawURL, "://") {
			parsed, err = url.Parse("http://" + rawURL)
		}

		if err != nil || parsed.Host == "" {
			return Request{}, fmt.Errorf("%w: invalid URL %q", ErrInvalidURL, rawURL)
		}
	}

	if parsed.RawQuery != "" {
		if qv, err := url.ParseQuery(parsed.RawQuery); err == nil {
			for k, vals := range qv {
				for _, v := range vals {
					req.QueryParams = append(req.QueryParams, KeyValue{Key: k, Value: v, Enabled: true})
				}
			}
		}

		parsed.RawQuery = ""
	}

	req.URL = parsed.String()

	if hasFollowFlag {
		req.FollowRedirects = &followRedir
	}

	allData := make([]string, 0, len(dataParts)+len(dataURLEncode))
	allData = append(allData, dataParts...)
	allData = append(allData, dataURLEncode...)
	if forceGet {
		req.Method = http.MethodGet
		for _, part := range allData {
			k, v, hasSep := strings.Cut(part, "=")
			if hasSep {
				req.QueryParams = append(req.QueryParams, KeyValue{Key: k, Value: v, Enabled: true})
			} else if k != "" {
				req.QueryParams = append(req.QueryParams, KeyValue{Key: k, Value: "", Enabled: true})
			}
		}
	} else {
		switch {
		case len(formFields) > 0:
			req.Body = BodyConfig{
				Mode:      BodyMultipart,
				Multipart: formFields,
			}
		case len(allData) > 0:
			req.Body = buildBodyFromCURLData(allData, headerContentType(req.Headers))
		default:
			req.Body = BodyConfig{Mode: BodyNone}
		}
	}

	switch {
	case explicitMethod != "":
		req.Method = explicitMethod
	case forceGet:
		req.Method = http.MethodGet
	case req.Body.Mode != "" && req.Body.Mode != BodyNone:
		req.Method = http.MethodPost
	default:
		req.Method = http.MethodGet
	}

	return req, nil
}

func handleCompactCURLShortFlag(
	tok string,
	explicitMethod *string,
	req *Request,
	followRedir *bool,
	hasFollowFlag *bool,
) bool {
	if strings.HasPrefix(tok, "-X") && len(tok) > 2 {
		*explicitMethod = strings.ToUpper(strings.TrimSpace(tok[2:]))
		return true
	}

	// Combined boolean flags like -Lk, -sS, -kL.
	for i := 1; i < len(tok); i++ {
		switch tok[i] {
		case 'L':
			*followRedir = true
			*hasFollowFlag = true
		case 'k':
			req.TLSInsecure = true
		case 's', 'S', 'v', 'i':
		default:
			return false
		}
	}

	return true
}

func applyParsedCURLHeader(req *Request, raw string) {
	k, v, ok := strings.Cut(raw, ":")
	if !ok {
		return
	}

	key := strings.TrimSpace(k)
	val := strings.TrimSpace(v)
	if key == "" {
		return
	}

	if strings.EqualFold(key, "Authorization") {
		if token, ok := cutFoldPrefix(val, "Bearer "); ok && req.Auth.Type == "" {
			req.Auth = AuthConfig{
				Type:  AuthBearer,
				Token: strings.TrimSpace(token),
			}

			return
		}
	}

	req.Headers = append(req.Headers, KeyValue{
		Key:     key,
		Value:   val,
		Enabled: true,
		Secret:  isSensitiveHeaderName(key),
	})
}

func cutFoldPrefix(s, prefix string) (string, bool) {
	if len(s) < len(prefix) {
		return "", false
	}

	if strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}

	return "", false
}

func parseCURLFormField(raw string, forceText bool) MultipartField {
	k, v, _ := strings.Cut(raw, "=")
	field := MultipartField{
		Key:     strings.TrimSpace(k),
		Enabled: true,
	}

	if !forceText && strings.HasPrefix(v, "@") {
		pathAndOpts := strings.TrimPrefix(v, "@")
		pathPart, rest, hasType := strings.Cut(pathAndOpts, ";type=")
		field.IsFile = true
		field.FilePath = strings.Trim(pathPart, `"`)

		if hasType {
			field.ContentType = strings.TrimSpace(rest)
		}

		return field
	}

	field.Value = v

	return field
}

func headerContentType(headers []KeyValue) string {
	for _, h := range headers {
		if h.Enabled && strings.EqualFold(h.Key, "Content-Type") {
			return strings.ToLower(h.Value)
		}
	}

	return ""
}

func buildBodyFromCURLData(parts []string, contentType string) BodyConfig {
	joined := strings.Join(parts, "&")
	trimmed := strings.TrimSpace(joined)

	if strings.Contains(contentType, "application/x-www-form-urlencoded") {
		return parseFormBody(joined)
	}

	if strings.Contains(contentType, "json") ||
		((strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) && json.Valid([]byte(trimmed))) {
		return BodyConfig{
			Mode:        BodyJSON,
			Raw:         joined,
			ContentType: "application/json",
		}
	}

	if len(parts) > 1 && strings.Contains(joined, "=") {
		return parseFormBody(joined)
	}

	if strings.Contains(contentType, "text/plain") {
		return BodyConfig{
			Mode:        BodyText,
			Raw:         joined,
			ContentType: "text/plain",
		}
	}

	if contentType != "" {
		return BodyConfig{
			Mode:        BodyRaw,
			Raw:         joined,
			ContentType: contentType,
		}
	}

	return BodyConfig{
		Mode: BodyRaw,
		Raw:  joined,
	}
}

func parseFormBody(encoded string) BodyConfig {
	var fields []KeyValue

	for pair := range strings.SplitSeq(encoded, "&") {
		if pair == "" {
			continue
		}

		k, v, _ := strings.Cut(pair, "=")
		dk, err := url.QueryUnescape(k)
		if err != nil {
			dk = k
		}

		dv, err := url.QueryUnescape(v)
		if err != nil {
			dv = v
		}

		fields = append(fields, KeyValue{Key: dk, Value: dv, Enabled: true})
	}

	return BodyConfig{
		Mode: BodyForm,
		Form: fields,
	}
}

// FormatCURL generates a POSIX or PowerShell cURL command for req.
// When opts.MaskSecrets is true, auth tokens, passwords, API keys, and
// sensitive header values are replaced with "***".
func FormatCURL(req Request, opts CURLFormatOptions) (string, error) {
	working := cloneRequest(req)

	switch working.Protocol {
	case ProtocolGraphQL:
		var err error
		working, err = BuildGraphQLRequest(working)
		if err != nil {
			return "", err
		}
	case ProtocolJSONRPC:
		var err error
		working, err = BuildJSONRPCRequest(working)
		if err != nil {
			return "", err
		}
	case "", ProtocolREST, ProtocolSSE, ProtocolWebSocket:
	case ProtocolGRPC:
		return "", fmt.Errorf("%w: cURL export is not supported for gRPC", ErrUnsupportedProtocol)
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedProtocol, working.Protocol)
	}

	if opts.MaskSecrets {
		working = RedactRequest(working)
	}

	parsedURL, err := buildRequestURL(working.URL, working.QueryParams, working.Auth)
	if err != nil {
		return "", err
	}

	shell := opts.Shell
	if shell == "" {
		shell = CURLShellPOSIX
	}

	quote := quotePOSIX
	cmdName := "curl"
	cont := " \\\n  "

	if shell == CURLShellPowerShell {
		quote = quotePowerShell
		cmdName = "curl.exe"
		cont = " `\n  "
	}

	parts := []string{cmdName}

	method := strings.ToUpper(strings.TrimSpace(working.Method))
	if method == "" {
		method = http.MethodGet
	}

	if method != http.MethodGet {
		parts = append(parts, "-X "+method)
	}

	if working.FollowRedirects != nil && *working.FollowRedirects {
		parts = append(parts, "-L")
	}

	if working.TLSInsecure {
		parts = append(parts, "-k")
	}

	switch working.Auth.Type {
	case "", AuthNone:
	case AuthBearer:
		if working.Auth.Token != "" {
			parts = append(parts, "-H "+quote("Authorization: Bearer "+working.Auth.Token))
		}
	case AuthBasic:
		if working.Auth.Username != "" || working.Auth.Password != "" {
			parts = append(parts, "-u "+quote(working.Auth.Username+":"+working.Auth.Password))
		}
	case AuthAPIKey:
		if (working.Auth.APIKeyIn == "" || working.Auth.APIKeyIn == APIKeyInHeader) && working.Auth.APIKeyValue != "" {
			name := working.Auth.APIKeyName
			if name == "" {
				name = "X-API-Key"
			}

			parts = append(parts, "-H "+quote(name+": "+working.Auth.APIKeyValue))
		}
	}

	hasContentType := false

	for _, h := range working.Headers {
		if !h.Enabled || strings.TrimSpace(h.Key) == "" {
			continue
		}

		if strings.EqualFold(h.Key, "Content-Type") {
			hasContentType = true
		}

		parts = append(parts, "-H "+quote(h.Key+": "+h.Value))
	}

	switch working.Body.Mode {
	case "", BodyNone:
	case BodyJSON:
		if !hasContentType {
			ct := working.Body.ContentType
			if ct == "" {
				ct = "application/json"
			}

			parts = append(parts, "-H "+quote("Content-Type: "+ct))
		}

		parts = append(parts, "--data-raw "+quote(working.Body.Raw))
	case BodyText:
		if !hasContentType {
			ct := working.Body.ContentType
			if ct == "" {
				ct = "text/plain"
			}

			parts = append(parts, "-H "+quote("Content-Type: "+ct))
		}

		parts = append(parts, "--data-raw "+quote(working.Body.Raw))
	case BodyRaw:
		if !hasContentType && working.Body.ContentType != "" {
			parts = append(parts, "-H "+quote("Content-Type: "+working.Body.ContentType))
		}

		parts = append(parts, "--data-raw "+quote(working.Body.Raw))
	case BodyForm:
		if !hasContentType {
			parts = append(parts, "-H "+quote("Content-Type: application/x-www-form-urlencoded"))
		}

		for _, f := range working.Body.Form {
			if !f.Enabled || f.Key == "" {
				continue
			}

			parts = append(parts, "--data-urlencode "+quote(f.Key+"="+f.Value))
		}
	case BodyMultipart:
		for _, f := range working.Body.Multipart {
			if !f.Enabled || f.Key == "" {
				continue
			}

			if f.IsFile || f.FilePath != "" {
				spec := f.Key + "=@" + f.FilePath
				if f.ContentType != "" {
					spec += ";type=" + f.ContentType
				}

				parts = append(parts, "-F "+quote(spec))
			} else {
				parts = append(parts, "-F "+quote(f.Key+"="+f.Value))
			}
		}
	}

	parts = append(parts, quote(parsedURL.String()))

	if opts.Multiline {
		return strings.Join(parts, cont), nil
	}

	return strings.Join(parts, " "), nil
}

func quotePOSIX(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func quotePowerShell(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func tokenizeCURL(input string) ([]string, error) {
	// Normalize line continuations for POSIX (\ + newline) and PowerShell (` + newline).
	s := strings.ReplaceAll(input, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\\\n", " ")
	s = strings.ReplaceAll(s, "`\n", " ")

	var (
		tokens []string
		cur    strings.Builder
		inTok  bool
		quote  rune
	)

	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]

		if quote != 0 {
			if quote == '\'' {
				if r == '\'' {
					quote = 0
				} else {
					cur.WriteRune(r)
				}

				continue
			}

			// Double quotes: handle backslash escapes.
			if r == '\\' && i+1 < len(runes) {
				next := runes[i+1]
				switch next {
				case '"', '\\', '$', '`':
					cur.WriteRune(next)
					i++
				case 'n':
					cur.WriteRune('\n')
					i++
				case 't':
					cur.WriteRune('\t')
					i++
				default:
					cur.WriteRune(r)
				}

				continue
			}

			if r == '"' {
				quote = 0
				continue
			}

			cur.WriteRune(r)

			continue
		}

		if unicode.IsSpace(r) {
			if inTok {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inTok = false
			}

			continue
		}

		// ANSI-C quoting $'...'
		if r == '$' && i+1 < len(runes) && runes[i+1] == '\'' {
			inTok = true
			i += 2

			closed := false
			for ; i < len(runes); i++ {
				if runes[i] == '\'' {
					closed = true
					break
				}

				if runes[i] == '\\' && i+1 < len(runes) {
					i++
					switch runes[i] {
					case 'n':
						cur.WriteRune('\n')
					case 'r':
						cur.WriteRune('\r')
					case 't':
						cur.WriteRune('\t')
					case '\'', '"', '\\':
						cur.WriteRune(runes[i])
					default:
						cur.WriteRune('\\')
						cur.WriteRune(runes[i])
					}

					continue
				}

				cur.WriteRune(runes[i])
			}

			if !closed {
				return nil, errors.New("unterminated ANSI-C quote")
			}

			continue
		}

		if r == '\'' || r == '"' {
			quote = r
			inTok = true
			continue
		}

		if r == '\\' && i+1 < len(runes) {
			i++
			cur.WriteRune(runes[i])
			inTok = true
			continue
		}

		cur.WriteRune(r)
		inTok = true
	}

	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote %q", quote)
	}

	if inTok {
		tokens = append(tokens, cur.String())
	}

	return tokens, nil
}
