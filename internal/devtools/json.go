package devtools

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// maxJSONDepth is how deep a document may nest.
const maxJSONDepth = 2000

// Object is a JSON object that keeps the order of its keys. A parsed value is
// nil, bool, string, json.Number, []any or *Object.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject returns an empty order-preserving JSON object.
func NewObject() *Object {
	return &Object{values: map[string]any{}}
}

// newObject builds an object from alternating keys and values.
func newObject(pairs ...any) *Object {
	o := NewObject()

	for i := 0; i+1 < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if ok {
			o.Set(key, pairs[i+1])
		}
	}

	return o
}

// Set stores value under key, preserving first-seen key order.
func (o *Object) Set(key string, value any) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}

	o.values[key] = value
}

func (o *Object) set(key string, value any) { o.Set(key, value) }

// Len returns the number of keys in the object.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}

	return len(o.keys)
}

// Get returns the value of a key and whether the object has it.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}

	v, ok := o.values[key]

	return v, ok
}

// Keys returns the keys in the order the document wrote them.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}

	return slices.Clone(o.keys)
}

func (o *Object) value(key string) any {
	v, _ := o.Get(key)

	return v
}

// SyntaxError is where a JSON document stops being one, counted from 1.
type SyntaxError struct {
	Msg    Message
	Line   int
	Column int
}

// Error returns the message with its place.
func (e *SyntaxError) Error() string {
	return fmt.Sprintf("Line %d, column %d: %s", e.Line, e.Column, e.Msg)
}

// CheckSize refuses inputs that are over MaxInput together.
func CheckSize(inputs ...string) error {
	total := 0
	for _, in := range inputs {
		total += len(in)
	}

	if total > MaxInput {
		return refuse("too_large", strconv.Itoa(MaxInput>>20))
	}

	for _, in := range inputs {
		if !utf8.ValidString(in) {
			return refuse("not_utf8")
		}
	}

	return nil
}

// ParseJSON reads one document, keeping every number as written and every
// object's keys in order.
func ParseJSON(text string) (any, error) {
	if err := CheckSize(text); err != nil {
		return nil, err
	}

	return parseDocument(text)
}

// parseDocument is ParseJSON for a text already within the limit.
func parseDocument(text string) (any, error) {
	p := &parser{text: text}
	p.space()

	value, err := p.value(0)
	if err != nil {
		return nil, err
	}

	p.space()

	if p.at < len(p.text) {
		return nil, p.fail("json_token")
	}

	return value, nil
}

type parser struct {
	text string
	at   int
}

func (p *parser) errorAt(offset int, msg Message) error {
	before := p.text[:offset]
	start := strings.LastIndexByte(before, '\n') + 1

	return &SyntaxError{Msg: msg, Line: strings.Count(before, "\n") + 1, Column: utf16Len(before[start:]) + 1}
}

// fail names the character the parser stopped at.
func (p *parser) fail(key string) error {
	if p.at >= len(p.text) {
		return p.errorAt(len(p.text), message("json_end"))
	}

	r, _ := utf8.DecodeRuneInString(p.text[p.at:])

	return p.errorAt(p.at, message(key, string(r)))
}

func (p *parser) peek() byte {
	if p.at < len(p.text) {
		return p.text[p.at]
	}

	return 0
}

func (p *parser) space() {
	for p.at < len(p.text) {
		switch p.text[p.at] {
		case ' ', '\t', '\n', '\r':
			p.at++
		default:
			return
		}
	}
}

func (p *parser) value(depth int) (any, error) {
	if depth > maxJSONDepth {
		return nil, p.errorAt(p.at, message("json_deep"))
	}

	switch p.peek() {
	case '{':
		return p.object(depth)
	case '[':
		return p.array(depth)
	case '"':
		return p.string()
	}

	for word, v := range map[string]any{"true": true, "false": false, "null": nil} {
		if strings.HasPrefix(p.text[p.at:], word) {
			p.at += len(word)

			return v, nil
		}
	}

	if n := numberLength(p.text[p.at:]); n > 0 {
		p.at += n

		return json.Number(p.text[p.at-n : p.at]), nil
	}

	return nil, p.fail("json_token")
}

func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}

	return n
}

// numberLength is the length of the JSON number at the start of s, or zero.
func numberLength(s string) int {
	i := 0
	if strings.HasPrefix(s, "-") {
		i++
	}

	switch {
	case i < len(s) && s[i] == '0':
		i++
	case digits(s[i:]) > 0:
		i += digits(s[i:])
	default:
		return 0
	}

	if i < len(s) && s[i] == '.' && digits(s[i+1:]) > 0 {
		i += 1 + digits(s[i+1:])
	}

	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}

		if n := digits(s[j:]); n > 0 {
			i = j + n
		}
	}

	return i
}

func (p *parser) string() (string, error) {
	start := p.at
	p.at++

	for p.at < len(p.text) {
		c := p.text[p.at]

		switch {
		case c == '"':
			p.at++

			return p.decode(start)
		case c < ' ':
			return "", p.fail("json_control")
		case c == '\\':
			p.at++

			switch p.peek() {
			case 'u':
				if _, err := strconv.ParseUint(p.text[p.at+1:min(p.at+5, len(p.text))], 16, 16); err != nil ||
					p.at+5 > len(p.text) {
					p.at++

					return "", p.fail("json_unicode_escape")
				}

				p.at += 4
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
			default:
				return "", p.fail("json_escape")
			}
		}

		p.at++
	}

	return "", p.errorAt(len(p.text), message("json_unterminated"))
}

// decode turns the literal that started at start into its text. A string here
// cannot hold half a surrogate pair, and replacing it would change the data.
func (p *parser) decode(start int) (string, error) {
	literal := p.text[start:p.at]
	if !strings.Contains(literal, `\`) {
		return literal[1 : len(literal)-1], nil
	}

	if hasLoneSurrogate(literal) {
		return "", p.errorAt(start, message("json_surrogate"))
	}

	var out string
	if err := json.Unmarshal([]byte(literal), &out); err != nil {
		return "", p.errorAt(start, message("json_token", `"`))
	}

	return out, nil
}

func hasLoneSurrogate(literal string) bool {
	_, found := LoneSurrogateOffset(literal)

	return found
}

// LoneSurrogateOffset reports the byte offset of the first unpaired UTF-16
// surrogate \uXXXX escape in s, if any.
func LoneSurrogateOffset(s string) (int, bool) {
	unit := func(i int) (rune, bool) {
		if i+6 > len(s) || s[i] != '\\' || s[i+1] != 'u' {
			return 0, false
		}

		n, err := strconv.ParseUint(s[i+2:i+6], 16, 16)

		return rune(n), err == nil
	}

	for i := 0; i+1 < len(s); i++ {
		if s[i] != '\\' {
			continue
		}

		r, ok := unit(i)
		if !ok {
			i++ // another escape, which may be an escaped backslash

			continue
		}

		if !utf16.IsSurrogate(r) {
			i += 5

			continue
		}

		low, ok := unit(i + 6)
		if !ok || utf16.DecodeRune(r, low) == utf8.RuneError {
			return i, true
		}

		i += 11
	}

	return 0, false
}

func (p *parser) array(depth int) (any, error) {
	p.at++
	items := []any{}

	p.space()

	if p.peek() == ']' {
		p.at++

		return items, nil
	}

	for {
		p.space()

		v, err := p.value(depth + 1)
		if err != nil {
			return nil, err
		}

		items = append(items, v)

		p.space()

		switch p.peek() {
		case ']':
			p.at++

			return items, nil
		case ',':
			p.at++
		default:
			return nil, p.fail("json_expected_comma_bracket")
		}
	}
}

func (p *parser) object(depth int) (any, error) {
	p.at++
	o := newObject()

	p.space()

	if p.peek() == '}' {
		p.at++

		return o, nil
	}

	for {
		p.space()

		if p.peek() != '"' {
			return nil, p.fail("json_expected_name")
		}

		key, err := p.string()
		if err != nil {
			return nil, err
		}

		p.space()

		if p.peek() != ':' {
			return nil, p.fail("json_expected_colon")
		}

		p.at++
		p.space()

		v, err := p.value(depth + 1)
		if err != nil {
			return nil, err
		}

		o.set(key, v)
		p.space()

		switch p.peek() {
		case '}':
			p.at++

			return o, nil
		case ',':
			p.at++
		default:
			return nil, p.fail("json_expected_comma_brace")
		}
	}
}

// utf16Len is the length JavaScript gives a string.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += max(utf16.RuneLen(r), 1)
	}

	return n
}

// quote writes a string as JSON.stringify does.
func quote(b *strings.Builder, s string) {
	b.WriteByte('"')

	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < ' ' {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}

	b.WriteByte('"')
}

// MaxOutput bounds what Stringify writes: indentation multiplies deep input.
const MaxOutput = 8 << 20

// Stringify writes a parsed value with the given indent (zero is compact),
// printing numbers as they were written. It stops growing past MaxOutput.
func Stringify(value any, indent int) string {
	var b strings.Builder

	w := writer{b: &b, indent: indent}
	w.write(value, 0)

	return b.String()
}

type writer struct {
	b      *strings.Builder
	indent int
}

func (w writer) newline(level int) {
	if w.indent > 0 {
		w.b.WriteByte('\n')
		w.b.WriteString(strings.Repeat(" ", w.indent*level))
	}
}

func (w writer) write(value any, level int) {
	if w.b.Len() > MaxOutput {
		return
	}

	switch v := value.(type) {
	case nil:
		w.b.WriteString("null")
	case bool:
		w.b.WriteString(strconv.FormatBool(v))
	case json.Number:
		w.b.WriteString(v.String())
	case string:
		quote(w.b, v)
	case []any:
		w.b.WriteByte('[')

		for i, item := range v {
			if w.b.Len() > MaxOutput {
				return
			}

			if i > 0 {
				w.b.WriteByte(',')
			}

			w.newline(level + 1)
			w.write(item, level+1)
		}

		if len(v) > 0 {
			w.newline(level)
		}

		w.b.WriteByte(']')
	case *Object:
		w.b.WriteByte('{')

		for i, key := range v.keys {
			if w.b.Len() > MaxOutput {
				return
			}

			if i > 0 {
				w.b.WriteByte(',')
			}

			w.newline(level + 1)
			quote(w.b, key)
			w.b.WriteByte(':')

			if w.indent > 0 {
				w.b.WriteByte(' ')
			}

			w.write(v.values[key], level+1)
		}

		if len(v.keys) > 0 {
			w.newline(level)
		}

		w.b.WriteByte('}')
	}
}
