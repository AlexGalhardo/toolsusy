// Package errorreport implements privacy-safe error capture, sanitization,
// deduplication, local persistence, and GitHub issue reporting.
package errorreport

import (
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	maskGeneric            = "<redacted>"
	maskAPI                = "<redacted-api-key>"
	maskGH                 = "<redacted-github-token>"
	maskAWS                = "<redacted-aws-key>"
	maskJWT                = "<redacted-jwt>"
	maskEmail              = "<redacted-email>"
	maskIP                 = "<redacted-ip>"
	maskUserDir            = "<user-dir>"
	maskUserFilePrefix     = "<user-file>"
	maxFileExtensionLength = 10
)

var (
	reSensitiveHeader = regexp.MustCompile(
		`(?i)\b(authorization|proxy-authorization|cookie|set-cookie|x-api-key)\s*:\s*[^\r\n]+`,
	)
	reAuthScheme  = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]+`)
	reGHPrefix    = regexp.MustCompile(`\b(?:github_pat_[A-Za-z0-9_]+|gh[pousr]_[A-Za-z0-9_]+)\b`)
	reVukemPrefix = regexp.MustCompile(`\bvk_[A-Za-z0-9._-]+\b`)
	reSKPrefix    = regexp.MustCompile(`\bsk-[A-Za-z0-9][A-Za-z0-9._-]{2,}\b`)
	reAWSPrefix   = regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)
	reJWTPattern  = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{4,}\.eyJ[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]*\b`)
	reJSONField   = regexp.MustCompile(
		`(?i)"(password|passwd|pass|pwd|passphrase|psk|wifi_password|key_content|secret|token|api_key|apikey|access_token|refresh_token|client_secret|private_key)"\s*:\s*"[^"]*"`,
	)
	reKVQuoted = regexp.MustCompile(
		`(?i)\b(password|passwd|pwd|passphrase|psk|wifi_password|key_content|secret|token|api_key|apikey|access_token|refresh_token|client_secret|private_key)\s*([=:])\s*(?:"[^"]*"|'[^']*')`,
	)
	reKVUnquoted = regexp.MustCompile(
		`(?i)\b(password|passwd|pwd|passphrase|psk|wifi_password|key_content|secret|token|api_key|apikey|access_token|refresh_token|client_secret|private_key)\s*([=:])\s*[^\s"'` + "`" + `&;,\]\)}<>]+`,
	)
	reWiFiQRPass = regexp.MustCompile(`(?i)(WIFI:[^;\r\n]*;[^;\r\n]*;P:)([^;\r\n]+)`)
	reURLFull    = regexp.MustCompile(
		`(?i)\b((?:https?|ftp|wss?|postgres(?:ql)?|mysql|redis|amqps?|mongodb(?:\+srv)?)://)([^\s"'` + "`" + `<>)\]}]+)`,
	)
	reRelativeQuery = regexp.MustCompile(`(/[A-Za-z0-9._~/%-]+)\?[^\s"'` + "`" + `<>)\]}]+`)
	reEmail         = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	reIPv4          = regexp.MustCompile(
		`\b(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\b`,
	)
	reIPv6Candidate = regexp.MustCompile(
		`(?i)(?:\[[0-9a-f:.]+(?:%[a-z0-9._-]+)?\]|[0-9a-f:]{2,}(?:\.[0-9]{1,3}){0,3}(?:%[a-z0-9._-]+)?)`,
	)

	repoRoots = []string{
		"internal/",
		"app/",
		"cmd/",
		"bootstrap/",
		"routes/",
		"database/",
		"clients/",
		"resources/",
		"tests/",
	}

	sourceExts = []string{".go", ".ts", ".tsx", ".js", ".jsx"}

	sensitiveMapKeySubstrings = []string{
		"password",
		"passwd",
		"pwd",
		"passphrase",
		"psk",
		"key_content",
		"secret",
		"token",
		"authorization",
		"cookie",
		"api_key",
		"apikey",
		"credential",
		"private_key",
	}
)

// Sanitize removes secrets, credentials, PII, IP addresses, URL credentials/queries,
// user home directory paths, and caller-supplied private strings from input.
func Sanitize(input string, private ...string) string {
	if input == "" {
		return ""
	}

	out := redactPrivateStrings(input, private)
	out = reSensitiveHeader.ReplaceAllString(out, "${1}: "+maskGeneric)
	out = redactURLs(out)
	out = reRelativeQuery.ReplaceAllString(out, "${1}?"+maskGeneric)
	out = reGHPrefix.ReplaceAllString(out, maskGH)
	out = reVukemPrefix.ReplaceAllString(out, maskAPI)
	out = reSKPrefix.ReplaceAllString(out, maskAPI)
	out = reAWSPrefix.ReplaceAllString(out, maskAWS)
	out = reJWTPattern.ReplaceAllString(out, maskJWT)
	out = reAuthScheme.ReplaceAllString(out, "${1} "+maskGeneric)
	out = reJSONField.ReplaceAllString(out, `"${1}":"`+maskGeneric+`"`)
	out = reKVQuoted.ReplaceAllString(out, `${1}${2}"`+maskGeneric+`"`)
	out = reKVUnquoted.ReplaceAllString(out, `${1}${2}`+maskGeneric)
	out = reWiFiQRPass.ReplaceAllString(out, `${1}`+maskGeneric)
	out = redactHomePaths(out)
	out = reEmail.ReplaceAllString(out, maskEmail)
	out = redactIPv6(out)
	out = reIPv4.ReplaceAllString(out, maskIP)

	return out
}

// SanitizeLines sanitizes every line in lines using Sanitize.
func SanitizeLines(lines []string, private ...string) []string {
	if len(lines) == 0 {
		return nil
	}
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = Sanitize(line, private...)
	}
	return out
}

// SanitizeMap returns a sanitized copy of m, unconditionally redacting values
// whose keys indicate sensitive credentials.
func SanitizeMap(m map[string]string, private ...string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		cleanKey := Sanitize(k, private...)
		if isSensitiveKey(cleanKey) {
			out[cleanKey] = maskGeneric
			continue
		}
		out[cleanKey] = Sanitize(v, private...)
	}
	return out
}

func isSensitiveKey(k string) bool {
	lower := strings.ToLower(strings.TrimSpace(k))
	for _, needle := range sensitiveMapKeySubstrings {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	for tok := range strings.FieldsFuncSeq(lower, func(r rune) bool {
		return r == '_' || r == '-' || r == '.' || r == ' '
	}) {
		if tok == "pat" {
			return true
		}
	}
	return false
}

func redactPrivateStrings(input string, private []string) string {
	if len(private) == 0 {
		return input
	}

	filtered := make([]string, 0, len(private))
	for _, p := range private {
		if p != "" {
			filtered = append(filtered, p)
		}
	}
	if len(filtered) == 0 {
		return input
	}

	// Replace longest secrets first so shorter substrings do not break larger matches.
	slices.SortFunc(filtered, func(a, b string) int {
		if len(b) != len(a) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})

	out := input
	for _, p := range filtered {
		out = strings.ReplaceAll(out, p, maskGeneric)
	}
	return out
}

func redactURLs(input string) string {
	return reURLFull.ReplaceAllStringFunc(input, func(raw string) string {
		schemeIdx := strings.Index(raw, "://")
		if schemeIdx < 0 {
			return raw
		}
		scheme := raw[:schemeIdx+3]
		rest := raw[schemeIdx+3:]

		// Preserve trailing sentence punctuation that is not part of the URL.
		var trailing string
		for rest != "" {
			last := rest[len(rest)-1]
			if last == '.' || last == ',' || last == ';' || last == ':' {
				trailing = string(last) + trailing
				rest = rest[:len(rest)-1]
				continue
			}
			break
		}

		// Strip fragment and query string.
		if qIdx := strings.IndexByte(rest, '?'); qIdx >= 0 {
			rest = rest[:qIdx] + "?" + maskGeneric
		} else if hashIdx := strings.IndexByte(rest, '#'); hashIdx >= 0 {
			rest = rest[:hashIdx]
		}

		// Split authority from path/query to inspect userinfo safely.
		authEnd := strings.IndexAny(rest, "/?")
		var authority, suffix string
		if authEnd >= 0 {
			authority = rest[:authEnd]
			suffix = rest[authEnd:]
		} else {
			authority = rest
		}

		if atIdx := strings.LastIndexByte(authority, '@'); atIdx >= 0 {
			authority = maskGeneric + "@" + authority[atIdx+1:]
		}

		return scheme + authority + suffix + trailing
	})
}

func redactIPv6(input string) string {
	return reIPv6Candidate.ReplaceAllStringFunc(input, func(cand string) string {
		if !strings.Contains(cand, ":") {
			return cand
		}

		if strings.HasPrefix(cand, "[") && strings.HasSuffix(cand, "]") {
			inner := cand[1 : len(cand)-1]
			if isValidIPv6(inner) {
				return "[" + maskIP + "]"
			}
			return cand
		}

		if isValidIPv6(cand) {
			return maskIP
		}

		// Handle trailing colon separator in log messages like "2001:db8::1: refused".
		if strings.HasSuffix(cand, ":") && !strings.HasSuffix(cand, "::") {
			trimmed := cand[:len(cand)-1]
			if isValidIPv6(trimmed) {
				return maskIP + ":"
			}
		}

		return cand
	})
}

func isValidIPv6(s string) bool {
	if !strings.Contains(s, ":") {
		return false
	}
	addr, err := netip.ParseAddr(s)
	return err == nil && addr.Is6()
}

// redactHomePaths finds Windows (C:\Users\..., C:/Users/...), macOS (/Users/...),
// and Linux (/home/...) paths, stripping usernames and personal folder names while
// preserving file extensions or repo-relative source paths.
func redactHomePaths(input string) string {
	var b strings.Builder
	b.Grow(len(input))

	i := 0
	for i < len(input) {
		if start, quote, ok := matchHomePathStart(input, i); ok {
			b.WriteString(input[i:start])
			end, trailing := scanHomePathEnd(input, start, quote)
			rawPath := input[start:end]
			b.WriteString(formatRedactedHomePath(rawPath))
			b.WriteString(trailing)
			i = end + len(trailing)
			continue
		}
		b.WriteByte(input[i])
		i++
	}
	return b.String()
}

func matchHomePathStart(s string, i int) (int, byte, bool) {
	var quote byte
	if i > 0 && (s[i-1] == '"' || s[i-1] == '\'' || s[i-1] == '`') {
		quote = s[i-1]
	}

	// Windows drive path: C:\Users\<name> or C:/Users/<name>.
	if i+9 < len(s) && isASCIIAlpha(s[i]) && s[i+1] == ':' && (s[i+2] == '\\' || s[i+2] == '/') {
		if i == 0 || isPathBoundaryBefore(s[i-1]) {
			sep := s[i+2]
			rest := s[i+3:]
			if len(rest) >= 7 && strings.EqualFold(rest[:5], "Users") && rest[5] == sep && isHomeNameChar(rest[6]) {
				return i, quote, true
			}
		}
	}

	// macOS /Users/<name> or Linux /home/<name>.
	if s[i] == '/' && (i == 0 || isPathBoundaryBefore(s[i-1])) {
		rest := s[i:]
		if len(rest) > 7 && strings.HasPrefix(rest, "/Users/") && isHomeNameChar(rest[7]) {
			return i, quote, true
		}
		if len(rest) > 6 && strings.HasPrefix(rest, "/home/") && isHomeNameChar(rest[6]) {
			return i, quote, true
		}
	}

	return 0, 0, false
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func isPathBoundaryBefore(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '"', '\'', '`', '(', '[', '{', '<', '=', ':', ',', ';':
		return true
	default:
		return false
	}
}

func isHomeNameChar(c byte) bool {
	return c != '/' && c != '\\' && c != ' ' && c != '\t' && c != '\n' && c != '\r' &&
		c != '"' && c != '\'' && c != '`' && c != '<' && c != '>' && c != ':' && c != ';'
}

func scanHomePathEnd(s string, start int, quote byte) (int, string) {
	if quote != 0 {
		end := start
		for end < len(s) && s[end] != quote && s[end] != '\r' && s[end] != '\n' {
			end++
		}
		return end, ""
	}

	end := start
	for end < len(s) {
		c := s[end]
		if c == '\r' || c == '\n' || c == '\t' || c == '"' || c == '\'' || c == '`' ||
			c == '<' || c == '>' || c == ';' || c == ',' || c == ')' || c == ']' || c == '}' {
			break
		}
		if c == ' ' {
			// Allow spaces inside a path only when followed by another path separator
			// before any newline or hard delimiter (e.g., "C:\Users\John Doe\doc.pdf").
			if !spaceContinuesPath(s[end+1:]) {
				break
			}
		}
		// Stop at ": " which introduces an error message after a file path.
		if c == ':' && end > start+1 && end+1 < len(s) && s[end+1] == ' ' {
			break
		}
		end++
	}

	// Preserve trailing sentence punctuation if not part of :line.
	var trailing string
	for end > start {
		last := s[end-1]
		if last == '.' || last == ':' {
			trailing = string(last) + trailing
			end--
			continue
		}
		break
	}
	return end, trailing
}

func spaceContinuesPath(rem string) bool {
	for i := range len(rem) {
		c := rem[i]
		if c == '\\' || c == '/' {
			return i > 0
		}
		if c == '\r' || c == '\n' || c == '\t' || c == '"' || c == '\'' ||
			c == ';' || c == ',' || c == ')' || c == ']' || c == '}' || c == ':' {
			return false
		}
		if c == ' ' {
			return false
		}
	}
	return false
}

func formatRedactedHomePath(rawPath string) string {
	normalized := strings.ReplaceAll(rawPath, "\\", "/")

	// Preserve relative repository source paths in stack traces (e.g., internal/jobs/worker.go:42).
	if rel, ok := extractRepoSourcePath(normalized); ok {
		return rel
	}

	// Strip optional :line or :line:col before checking for a file extension.
	cleanPath, _ := splitLineSuffix(normalized)
	cleanPath = strings.TrimRight(cleanPath, "/")

	// If this is only the home root itself (e.g., C:/Users/alice, /Users/alice, /home/alice),
	// return <user-dir>.
	if isOnlyHomeRoot(cleanPath) {
		return maskUserDir
	}

	base := path.Base(cleanPath)
	if ext := extractSafeExtension(base); ext != "" {
		return maskUserFilePrefix + ext
	}
	return maskUserDir
}

func isOnlyHomeRoot(normalized string) bool {
	trimmed := strings.TrimPrefix(normalized, "/")
	parts := strings.Split(trimmed, "/")
	// /Users/<name> or /home/<name> => 2 parts.
	if len(parts) == 2 && (strings.EqualFold(parts[0], "Users") || parts[0] == "home") {
		return true
	}
	// C:/Users/<name> => 3 parts.
	if len(parts) == 3 && len(parts[0]) == 2 && parts[0][1] == ':' && strings.EqualFold(parts[1], "Users") {
		return true
	}
	return false
}

func extractRepoSourcePath(normalized string) (string, bool) {
	filePart, lineSuffix := splitLineSuffix(normalized)
	hasSourceExt := false
	for _, ext := range sourceExts {
		if strings.HasSuffix(strings.ToLower(filePart), ext) {
			hasSourceExt = true
			break
		}
	}
	if !hasSourceExt {
		return "", false
	}

	bestIdx := -1
	for _, root := range repoRoots {
		marker := "/" + root
		if idx := strings.LastIndex(filePart, marker); idx >= 0 {
			candidate := idx + 1
			if candidate > bestIdx {
				bestIdx = candidate
			}
		}
	}
	if bestIdx < 0 {
		return "", false
	}
	return filePart[bestIdx:] + lineSuffix, true
}

func splitLineSuffix(p string) (string, string) {
	idx := len(p)
	for range 2 {
		colon := strings.LastIndexByte(p[:idx], ':')
		if colon < 0 || colon == idx-1 {
			break
		}
		if !allDigits(p[colon+1 : idx]) {
			break
		}
		idx = colon
	}
	return p[:idx], p[idx:]
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func extractSafeExtension(base string) string {
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 || dot == len(base)-1 {
		return ""
	}
	ext := base[dot:]
	if len(ext)-1 > maxFileExtensionLength {
		return ""
	}
	for _, r := range ext[1:] {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return ""
		}
	}
	return ext
}
