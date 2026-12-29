package devtools

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// spaceClass is what JavaScript's \s matches, for use inside a class.
const spaceClass = `\t\n\x0b\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var tokenPattern = regexp.MustCompile(
	`[\p{Han}\p{Hiragana}\p{Katakana}]|\p{L}+|\p{N}+|\n|[^` + spaceClass + `\p{L}\p{N}]`)

// EstimateTokens approximates a BPE tokenizer without shipping one: a Latin word
// costs about one token per four characters, a digit run one per three, a CJK
// character one, and each symbol or line break one.
func EstimateTokens(text string) int {
	n := 0

	for at := 0; at < len(text); {
		loc := tokenPattern.FindStringIndex(text[at:])
		if loc == nil {
			break
		}

		token := text[at+loc[0] : at+loc[1]]
		at += loc[1]

		first, size := utf8.DecodeRuneInString(token)

		switch {
		case size == len(token) && unicode.In(first, unicode.Han, unicode.Hiragana, unicode.Katakana):
			n++
		case unicode.IsNumber(first):
			n += (utf16Len(token) + 2) / 3
		case unicode.IsLetter(first):
			n += max(1, (utf16Len(token)+3)/4)
		default:
			n++
		}
	}

	return n
}

// TextStats is what the token counter shows.
type TextStats struct {
	Tokens     int
	UpperBound int
	Characters int
	Words      int
}

// Stats counts a text. The upper bound allows for tokenizers that produce up
// to 30% more tokens.
func Stats(text string) TextStats {
	tokens := EstimateTokens(text)

	return TextStats{
		Tokens:     tokens,
		UpperBound: int(math.Ceil(float64(tokens) * 1.3)),
		Characters: utf8.RuneCountInString(text),
		Words:      len(strings.FieldsFunc(text, jsSpace)),
	}
}

// Price is a model's list price in USD per million tokens.
type Price struct {
	Model  string
	Input  float64
	Output float64
}

// PricesDate is when DefaultPrices were read.
const PricesDate = "2026-10-24"

// DefaultPrices are the standard-rate list prices read from each provider's
// pricing page on PricesDate. Prices change; the screen lets the person edit
// them.
func DefaultPrices() []Price {
	return []Price{
		{"Claude Fable 5.1", 10, 50},
		{"Claude Opus 5.5", 4, 20},
		{"Claude Sonnet 5.5", 2, 10},
		{"Claude Haiku 5.5 (up to 100k tokens)", 0.1, 0.5},
		{"GPT-6 Astra", 10, 50},
		{"GPT-6.1 Sol", 2, 10},
		{"GPT-6 Luna", 0.1, 0.5},
		{"Gemini 3.5 Flash-Lite", 0.3, 2.5},
	}
}

// PriceSources are the pages the default prices come from.
var PriceSources = []string{
	"https://platform.claude.com/docs/en/about-claude/pricing",
	"https://developers.openai.com/api/docs/pricing",
	"https://ai.google.dev/gemini-api/docs/pricing",
}

// Cost is the price in USD of a call, times the number of calls.
func Cost(p Price, inputTokens, outputTokens, calls float64) float64 {
	return (inputTokens*p.Input + outputTokens*p.Output) / 1_000_000 * calls
}

// FormatUSD writes dollars with two to four decimals and thousands separators.
func FormatUSD(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "$0.00"
	}

	s := strconv.FormatFloat(math.Abs(v), 'f', 4, 64)
	whole, frac, _ := strings.Cut(s, ".")

	for len(frac) > 2 && strings.HasSuffix(frac, "0") {
		frac = frac[:len(frac)-1]
	}

	sign := ""
	if v < 0 && (whole != "0" || strings.Trim(frac, "0") != "") {
		sign = "-"
	}

	return sign + "$" + GroupDigits(whole) + "." + frac
}

// GroupDigits puts a comma every three digits of a whole number.
func GroupDigits(s string) string {
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}

	return s
}

// Extracted is one JSON object or array found in a model's reply.
type Extracted struct {
	Value    any
	Text     string
	Repaired bool
}

// maxBracketScan bounds the text read looking for closing brackets: each one
// that is never closed reads to the end.
const maxBracketScan = 64 << 20

// balancedAt returns the end of the value that starts at i, or -1, and how far
// it read. It counts brackets outside strings.
func balancedAt(s string, i int) (end, read int) {
	open, closing := s[i], byte(']')
	if open == '{' {
		closing = '}'
	}

	depth, inString := 0, false

	for j := i; j < len(s); j++ {
		c := s[j]

		switch {
		case inString:
			switch c {
			case '\\':
				j++
			case '"':
				inString = false
			}
		case c == '"':
			inString = true
		case c == open:
			depth++
		case c == closing:
			depth--
			if depth == 0 {
				return j + 1, j - i
			}
		}
	}

	return -1, len(s) - i
}

// withoutTrailingCommas drops a comma that only precedes a closing bracket,
// skipping string contents so "a, }" inside a value is left alone.
func withoutTrailingCommas(s string) string {
	var out strings.Builder

	inString := false

	for i := 0; i < len(s); i++ {
		c := s[i]

		switch {
		case inString:
			out.WriteByte(c)

			if c == '\\' && i+1 < len(s) {
				i++
				out.WriteByte(s[i])
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true

			out.WriteByte(c)
		case c == ',':
			rest := strings.TrimLeftFunc(s[i+1:], jsSpace)
			if !strings.HasPrefix(rest, "}") && !strings.HasPrefix(rest, "]") {
				out.WriteByte(c)
			}
		default:
			out.WriteByte(c)
		}
	}

	return out.String()
}

var fencedBlock = regexp.MustCompile("(?s)```[\\w-]*\n(.*?)```")

// ExtractJSON finds every JSON object or array in a model's reply, fenced or
// not, and returns those that parse, largest first. A trailing comma, the
// mistake models make most, is repaired.
func ExtractJSON(reply string) ([]Extracted, error) {
	if err := CheckSize(reply); err != nil {
		return nil, err
	}

	var found []Extracted

	seen := map[string]bool{}
	add := func(candidate string) {
		t := jsTrim(candidate)
		if (!strings.HasPrefix(t, "{") && !strings.HasPrefix(t, "[")) || seen[t] {
			return
		}

		value, err := parseDocument(t)
		repaired := false

		if err != nil {
			value, err = parseDocument(withoutTrailingCommas(t))
			repaired = true
		}

		if err == nil {
			seen[t] = true
			found = append(found, Extracted{Value: value, Text: t, Repaired: repaired})
		}
	}

	for _, m := range fencedBlock.FindAllStringSubmatch(reply, -1) {
		add(m[1])
	}

	scanned := 0

	for i := 0; i < len(reply); i++ {
		if reply[i] != '{' && reply[i] != '[' {
			continue
		}

		end, read := balancedAt(reply, i)

		scanned += read
		if scanned > maxBracketScan {
			return nil, refuse("brackets")
		}

		if end > 0 {
			add(reply[i:end])
			i = end - 1
		}
	}

	slices.SortStableFunc(found, func(a, b Extracted) int { return utf16Len(b.Text) - utf16Len(a.Text) })

	return found, nil
}

var (
	outerFence = regexp.MustCompile("^(?:[^\n`]*:\n[" + spaceClass + "]*)?```[\\w-]*\n((?s:.*?))\n```[" +
		spaceClass + "]*(?:\n[^\n]*)?$")
	leadIn = regexp.MustCompile(`(?i)^(sure|certainly|of course|here(?:'s| is| are)[^\n]*?)[!:.]?[` +
		spaceClass + `]*\n+`)
	signOff    = regexp.MustCompile(`(?i)\n+(let me know[^\n]*|i hope this helps[^\n]*|feel free to[^\n]*)$`)
	blankLines = regexp.MustCompile(`\n{3,}`)
)

// CleanMarkdown removes what a chat reply wraps around its payload: a lead-in
// sentence ending in a colon, an outer code fence, a sign-off, and runs of
// blank lines.
func CleanMarkdown(reply string) string {
	s := jsTrim(strings.ReplaceAll(reply, "\r\n", "\n"))

	if m := outerFence.FindStringSubmatch(s); len(m) > 1 && !strings.Contains(m[1], "```") {
		s = m[1]
	}

	s = leadIn.ReplaceAllString(s, "")
	s = signOff.ReplaceAllString(s, "")
	s = blankLines.ReplaceAllString(s, "\n\n")

	return jsTrim(s)
}
