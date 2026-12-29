package desktopui

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DataFormat names one of the structured text formats of the data tool.
type DataFormat string

// The formats the data tool knows.
const (
	DataJSON DataFormat = "JSON"
	DataYAML DataFormat = "YAML"
	DataCSV  DataFormat = "CSV"
	DataXML  DataFormat = "XML"
)

// DataFormats lists the formats in UI order.
var DataFormats = []string{string(DataJSON), string(DataYAML), string(DataCSV), string(DataXML)}

// IndentMode controls pretty-printing vs minification.
type IndentMode int

// The indentations the data tool offers.
const (
	Indent2Spaces IndentMode = iota
	Indent4Spaces
	IndentMinified
)

func (m IndentMode) spaces() string {
	switch m {
	case Indent4Spaces:
		return "    "
	case IndentMinified:
		return ""
	case Indent2Spaces:
		return "  "
	}

	return "  "
}

// The limits of one conversion: it runs in the app's own process.
const (
	maxDataInput  = 2 << 20
	maxDataDepth  = 100
	maxDataOutput = 8 << 20
	maxDataCells  = 1_000_000
)

// DataTransformResult is the converted output, or the error with its 1-based
// line and column where one is known.
type DataTransformResult struct {
	Valid   bool
	Output  string
	Summary string
	Detail  string
	Line    int
	Column  int
	// Warnings say what the output format could not keep.
	Warnings []string
	// Formulas counts CSV cells a spreadsheet would run.
	Formulas int
}

// DefaultSampleJSON is the sample JSON matching design/v1/screens_pages.py.
const DefaultSampleJSON = `{
  "tool": "image-convert",
  "files": ["harbor-sunrise.png"],
  "options": {
    "to": "webp",
    "quality": 82,
    "keep_metadata": false
  },
  "parallel": 6
}`

// TransformData validates, formats and converts structured text. It refuses
// what it cannot convert faithfully.
func TransformData(input string, from, to DataFormat, indent IndentMode, sortKeys bool) DataTransformResult {
	return transform(input, from, to, dataOptions{indent: indent, sortKeys: sortKeys})
}

type dataOptions struct {
	indent   IndentMode
	sortKeys bool
	// safeCSV prefixes formula-like cells with an apostrophe.
	safeCSV bool
}

func transform(input string, from, to DataFormat, o dataOptions) DataTransformResult {
	if strings.TrimSpace(input) == "" {
		return DataTransformResult{Valid: true, Summary: "Empty input"}
	}

	out := &limited{}
	err := convertData(input, from, to, o, out)

	if err == nil && out.full {
		err = errOutputTooLarge
	}

	if err != nil {
		line, col, detail := extractLineCol(input, err)

		summary := fmt.Sprintf("Invalid %s", from)
		if line > 0 {
			summary = fmt.Sprintf("Invalid %s: line %d, column %d", from, line, col)
		}

		if errors.As(err, new(*emitError)) {
			summary = fmt.Sprintf("Cannot write %s", to)
		}

		return DataTransformResult{Summary: summary, Detail: detail, Line: line, Column: col}
	}

	return DataTransformResult{
		Valid: true, Output: out.String(), Summary: fmt.Sprintf("Valid %s", from),
		Warnings: out.warnings, Formulas: out.formulas,
	}
}

// limited collects the output and stops growing past maxDataOutput.
type limited struct {
	bytes.Buffer
	full     bool
	warnings []string
	formulas int
}

func (w *limited) put(parts ...string) {
	for _, p := range parts {
		if w.full || w.Len()+len(p) > maxDataOutput {
			w.full = true

			return
		}

		// A bytes.Buffer only fails by panicking.
		_, _ = w.WriteString(p)
	}
}

func (w *limited) warn(text string) {
	if !slices.Contains(w.warnings, text) {
		w.warnings = append(w.warnings, text)
	}
}

var errOutputTooLarge = &emitError{fmt.Sprintf("The result would be over %d MB.", maxDataOutput>>20)}

// emitError is a value the output format cannot hold.
type emitError struct{ msg string }

func (e *emitError) Error() string { return e.msg }

func cannotWrite(format string, args ...any) error { return &emitError{fmt.Sprintf(format, args...)} }

type positionedError struct {
	line int
	col  int
	msg  string
}

func (e *positionedError) Error() string { return e.msg }

// orderedMap keeps key order.
type orderedMap struct {
	keys   []string
	values map[string]any
}

func newOrderedMap() *orderedMap { return &orderedMap{values: make(map[string]any)} }

func (m *orderedMap) set(k string, v any) {
	if _, exists := m.values[k]; !exists {
		m.keys = append(m.keys, k)
	}

	m.values[k] = v
}

func (m *orderedMap) orderedKeys(sortKeys bool) []string {
	ks := slices.Clone(m.keys)
	if sortKeys {
		slices.Sort(ks)
	}

	return ks
}

func convertData(input string, from, to DataFormat, o dataOptions, out *limited) error {
	if len(input) > maxDataInput {
		return screenError(fmt.Sprintf("The input is over %d MB.", maxDataInput>>20))
	}

	if !utf8.ValidString(input) {
		return screenError("The input is not valid UTF-8 text.")
	}

	var (
		val any
		err error
	)

	switch from {
	case DataJSON:
		// Formatting JSON copies every token as written, so nothing can change:
		// big numbers, escapes and even repeated keys stay.
		formatting := to == DataJSON && !o.sortKeys

		var parsed jsonDocument

		parsed, err = parseJSON(input, formatting)
		if err != nil {
			return err
		}

		if formatting {
			return formatJSON(input, o.indent, parsed, out)
		}

		val = parsed.value
	case DataCSV:
		val, err = parseCSV(input)
	case DataXML:
		val, err = parseXML(input, out)
	case DataYAML:
		val, err = parseYAML(input, out)
	default:
		err = fmt.Errorf("unsupported input format %q", from)
	}

	if err != nil {
		return err
	}

	switch to {
	case DataJSON:
		writeJSON(out, val, o, 0)
	case DataYAML:
		err = writeYAML(out, val, o, 0)
		// The last line needs no break.
		if n := out.Len(); err == nil && n > 0 && out.Bytes()[n-1] == '\n' {
			out.Truncate(n - 1)
		}
	case DataCSV:
		err = writeCSV(out, val, o)
	case DataXML:
		err = writeXML(out, val, o)
	default:
		err = fmt.Errorf("unsupported output format %q", to)
	}

	return err
}

// --- JSON ---

type jsonDocument struct {
	value any
	// indented is how many indentation levels the pretty form writes in all.
	indented int
}

type jsonParser struct {
	input   string
	dec     *json.Decoder
	doc     jsonDocument
	repeats bool
}

func (p *jsonParser) at(msg string) error {
	line, col := offsetToLineCol(p.input, p.dec.InputOffset())

	return &positionedError{line: line, col: col, msg: msg}
}

// parseJSON reads one document. allowRepeats lets an object hold a key twice,
// which only formatting can keep.
func parseJSON(input string, allowRepeats bool) (jsonDocument, error) {
	p := &jsonParser{input: input, dec: json.NewDecoder(strings.NewReader(input)), repeats: allowRepeats}
	p.dec.UseNumber()

	value, err := p.value(0)
	if err != nil {
		return jsonDocument{}, err
	}

	if tok, err := p.dec.Token(); !errors.Is(err, io.EOF) {
		if err != nil {
			return jsonDocument{}, err
		}

		return jsonDocument{}, p.at(fmt.Sprintf("Unexpected trailing token %v after top-level value.", tok))
	}

	// The decoder would replace half a surrogate pair with U+FFFD in silence.
	if offset, found := loneSurrogate(input); found && !allowRepeats {
		line, col := offsetToLineCol(input, int64(offset+1))

		return jsonDocument{}, &positionedError{
			line: line,
			col:  col,
			msg:  "Half of a surrogate pair is not a character.",
		}
	}

	p.doc.value = value

	return p.doc, nil
}

func loneSurrogate(input string) (int, bool) {
	code := func(i int) (int64, bool) {
		if i+6 > len(input) || input[i] != '\\' || input[i+1] != 'u' {
			return 0, false
		}

		n, err := strconv.ParseInt(input[i+2:i+6], 16, 32)

		return n, err == nil
	}

	for i := 0; i+1 < len(input); i++ {
		if input[i] != '\\' {
			continue
		}

		n, ok := code(i)
		switch {
		case !ok:
			i++ // another escape, which may be an escaped backslash
		case n >= 0xD800 && n < 0xDC00:
			if low, ok := code(i + 6); !ok || low < 0xDC00 || low > 0xDFFF {
				return i, true
			}

			i += 11
		case n >= 0xDC00 && n <= 0xDFFF:
			return i, true
		default:
			i += 5
		}
	}

	return 0, false
}

func (p *jsonParser) value(depth int) (any, error) {
	tok, err := p.dec.Token()
	if err != nil {
		return nil, err
	}

	delim, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}

	if depth >= maxDataDepth {
		return nil, p.at(fmt.Sprintf("Nested more than %d levels deep.", maxDataDepth))
	}

	var result any

	switch delim {
	case '{':
		obj := newOrderedMap()

		for p.dec.More() {
			kt, err := p.dec.Token()
			if err != nil {
				return nil, err
			}

			key, ok := kt.(string)
			if !ok {
				return nil, p.at("Expected an object key.")
			}

			if _, repeated := obj.values[key]; repeated && !p.repeats {
				return nil, p.at(fmt.Sprintf("The key %q appears twice; one value would be lost.", key))
			}

			v, err := p.value(depth + 1)
			if err != nil {
				return nil, err
			}

			p.doc.indented += depth + 1
			obj.set(key, v)
		}

		result = obj
	case '[':
		arr := []any{}

		for p.dec.More() {
			v, err := p.value(depth + 1)
			if err != nil {
				return nil, err
			}

			p.doc.indented += depth + 1
			arr = append(arr, v)
		}

		result = arr
	default:
		return nil, p.at(fmt.Sprintf("Unexpected %q.", delim))
	}

	if _, err := p.dec.Token(); err != nil {
		return nil, err
	}

	return result, nil
}

func formatJSON(input string, indent IndentMode, doc jsonDocument, out *limited) error {
	src := []byte(strings.TrimSpace(input))
	unit := indent.spaces()

	var err error

	switch {
	case unit == "":
		err = json.Compact(&out.Buffer, src)
	case len(src)+doc.indented*len(unit) > maxDataOutput:
		return errOutputTooLarge
	default:
		err = json.Indent(&out.Buffer, src, "", unit)
	}

	return err
}

func jsonString(s string) string {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	// A string always encodes.
	if err := enc.Encode(s); err != nil {
		return strconv.Quote(s)
	}

	return strings.TrimSuffix(buf.String(), "\n")
}

func writeJSON(out *limited, val any, o dataOptions, depth int) {
	unit := o.indent.spaces()
	newline := func(level int) {
		if unit != "" {
			out.put("\n", strings.Repeat(unit, level))
		}
	}

	switch v := val.(type) {
	case nil:
		out.put("null")
	case bool:
		out.put(strconv.FormatBool(v))
	case json.Number:
		out.put(v.String())
	case string:
		out.put(jsonString(v))
	case []any:
		out.put("[")

		for i, item := range v {
			if out.full {
				return
			}

			if i > 0 {
				out.put(",")
			}

			newline(depth + 1)
			writeJSON(out, item, o, depth+1)
		}

		if len(v) > 0 {
			newline(depth)
		}

		out.put("]")
	case *orderedMap:
		out.put("{")

		for i, k := range v.orderedKeys(o.sortKeys) {
			if out.full {
				return
			}

			if i > 0 {
				out.put(",")
			}

			newline(depth + 1)
			out.put(jsonString(k), ":")

			if unit != "" {
				out.put(" ")
			}

			writeJSON(out, v.values[k], o, depth+1)
		}

		if len(v.keys) > 0 {
			newline(depth)
		}

		out.put("}")
	}
}

// --- YAML (read in data_yaml.go) ---

var yamlPlain = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_./-]*$`)

// yamlText writes a string so that YAML 1.1 and 1.2 readers both read a string.
func yamlText(s string) string {
	switch strings.ToLower(s) {
	case "true", "false", "null", "yes", "no", "on", "off", "y", "n":
	default:
		if yamlPlain.MatchString(s) {
			return s
		}
	}

	var b strings.Builder

	b.WriteByte('"')

	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || (r >= 0x7F && r <= 0x9F) || r == 0x2028 || r == 0x2029 || r == 0xFEFF || r == 0xFFFE || r == 0xFFFF:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}

	b.WriteByte('"')

	return b.String()
}

// yamlInline is a value that fits after "key:" or "-".
func yamlInline(val any) (string, bool) {
	switch v := val.(type) {
	case nil:
		return "null", true
	case bool:
		return strconv.FormatBool(v), true
	case json.Number:
		return v.String(), true
	case string:
		return yamlText(v), true
	case []any:
		return "[]", len(v) == 0
	case *orderedMap:
		return "{}", len(v.keys) == 0
	}

	return "", false
}

// maxYAMLKey keeps a key within what a YAML reader accepts on one line.
const maxYAMLKey = 1000

func writeYAML(out *limited, val any, o dataOptions, depth int) error {
	if text, ok := yamlInline(val); ok {
		out.put(text, "\n")

		return nil
	}

	unit := "  "
	if o.indent == Indent4Spaces {
		unit = "    "
	}

	pad := strings.Repeat(unit, depth)
	entry := func(head string, child any) error {
		out.put(pad, head)

		if text, ok := yamlInline(child); ok {
			out.put(" ", text, "\n")

			return nil
		}

		out.put("\n")

		return writeYAML(out, child, o, depth+1)
	}

	switch v := val.(type) {
	case []any:
		for _, item := range v {
			if out.full {
				break
			}

			if err := entry("-", item); err != nil {
				return err
			}
		}
	case *orderedMap:
		for _, k := range v.orderedKeys(o.sortKeys) {
			if out.full {
				break
			}

			key := yamlText(k)
			if len(key) > maxYAMLKey {
				return cannotWrite("A key is too long for YAML.")
			}

			// Some readers merge under "<<" even when it is quoted.
			if k == "<<" {
				switch v.values[k].(type) {
				case []any, *orderedMap:
					return cannotWrite(`A "<<" key holding a list or an object would be read as a merge key.`)
				}
			}

			if err := entry(key+":", v.values[k]); err != nil {
				return err
			}
		}
	}

	return nil
}

// --- CSV (RFC 4180) ---

type csvRecord struct {
	line   int
	fields []string
}

func readCSV(input string) ([]csvRecord, error) {
	src := strings.TrimPrefix(input, "\uFEFF")

	var (
		records []csvRecord
		fields  []string
		field   strings.Builder
		line    = 1
		column  = 1
		start   = 1
	)

	fail := func(msg string) error { return &positionedError{line: line, col: column, msg: msg} }
	endField := func() {
		fields = append(fields, field.String())
		field.Reset()
	}
	endRecord := func() {
		endField()
		records = append(records, csvRecord{line: start, fields: fields})
		fields = nil
	}

	quoted, closed, pending := false, false, false

	for i := 0; i < len(src); i++ {
		c := src[i]
		column++

		if quoted {
			switch {
			case c == '"' && i+1 < len(src) && src[i+1] == '"':
				field.WriteByte('"')
				i++
				column++
			case c == '"':
				quoted, closed = false, true
			default:
				if c == '\n' {
					line, column = line+1, 1
				}

				field.WriteByte(c)
			}

			continue
		}

		switch {
		case c == ',':
			endField()
			closed, pending = false, true
		case c == '\n' || c == '\r':
			if c == '\r' && i+1 < len(src) && src[i+1] == '\n' {
				i++
			}

			endRecord()
			line, column = line+1, 1
			start = line
			closed, pending = false, false
		case closed:
			return nil, fail("Text after a closing quote.")
		case c == '"' && field.Len() == 0:
			quoted, pending = true, true
		case c == '"':
			return nil, fail("A quote inside a field that does not start with one.")
		default:
			field.WriteByte(c)
			pending = true
		}
	}

	if quoted {
		return nil, fail("A quoted field is never closed.")
	}

	if pending {
		endRecord()
	}

	return records, nil
}

func parseCSV(input string) (any, error) {
	records, err := readCSV(input)
	if err != nil {
		return nil, err
	}

	if len(records) == 0 {
		return []any{}, nil
	}

	headers := records[0].fields
	seen := map[string]bool{}

	for _, h := range headers {
		if seen[h] {
			return nil, &positionedError{line: 1, col: 1, msg: fmt.Sprintf("The column %q appears twice.", h)}
		}

		seen[h] = true
	}

	rows := records[1:]
	// Blank lines at the end of a table of several columns are not rows.
	for len(headers) > 1 && len(rows) > 0 && slices.Equal(rows[len(rows)-1].fields, []string{""}) {
		rows = rows[:len(rows)-1]
	}

	if len(rows) == 0 {
		return nil, screenError("The CSV has a header line and no rows.")
	}

	if len(rows)*len(headers) > maxDataCells {
		return nil, screenError("The CSV has too many cells.")
	}

	out := make([]any, 0, len(rows))

	for _, row := range rows {
		if len(row.fields) != len(headers) {
			return nil, &positionedError{line: row.line, col: 1, msg: fmt.Sprintf(
				"This row has %d values and the header has %d.", len(row.fields), len(headers))}
		}

		m := newOrderedMap()
		for i, h := range headers {
			m.set(h, row.fields[i])
		}

		out = append(out, m)
	}

	return out, nil
}

var plainNumber = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)

// spreadsheetFormula reports a cell that Excel or LibreOffice would run.
func spreadsheetFormula(cell string) bool {
	return cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) && !plainNumber.MatchString(cell)
}

func writeCSV(out *limited, val any, o dataOptions) error {
	var rows []*orderedMap

	switch v := val.(type) {
	case []any:
		for _, item := range v {
			m, ok := item.(*orderedMap)
			if !ok {
				return cannotWrite("CSV needs a list of objects, or one object.")
			}

			rows = append(rows, m)
		}
	case *orderedMap:
		rows = []*orderedMap{v}
	default:
		return cannotWrite("CSV needs a list of objects, or one object.")
	}

	seen := map[string]bool{}

	var headers []string

	for _, r := range rows {
		for _, k := range r.keys {
			if !seen[k] {
				seen[k] = true
				headers = append(headers, k)
			}
		}
	}

	if len(headers) == 0 {
		return cannotWrite("There is nothing to write as a table.")
	}

	if len(rows)*len(headers) > maxDataCells {
		return cannotWrite("The table would have too many cells.")
	}

	if o.sortKeys {
		slices.Sort(headers)
	}

	cell := func(s string) {
		if spreadsheetFormula(s) {
			out.formulas++

			if o.safeCSV {
				s = "'" + s
			}
		}

		// An empty cell alone on its line would read as a blank line.
		quote := strings.ContainsAny(s, ",\"\r\n") || s != strings.TrimSpace(s) ||
			(s == "" && len(headers) == 1) || strings.HasPrefix(s, "\uFEFF")
		if quote {
			s = `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
		}

		out.put(s)
	}

	for i, h := range headers {
		if i > 0 {
			out.put(",")
		}

		cell(h)
	}

	for _, r := range rows {
		if out.full {
			break
		}

		out.put("\n")

		for i, h := range headers {
			if i > 0 {
				out.put(",")
			}

			value, present := r.values[h]

			switch v := value.(type) {
			case string:
				cell(v)
			case json.Number:
				cell(v.String())
			case bool:
				cell(strconv.FormatBool(v))
			case nil:
				if present {
					out.warn("null is written as an empty cell.")
				} else {
					out.warn("A missing key is written as an empty cell.")
				}

				cell("")
			default:
				nested := &limited{}
				writeJSON(nested, v, dataOptions{indent: IndentMinified}, 0)
				out.full = out.full || nested.full
				out.warn("Nested values are written as JSON text.")
				cell(nested.String())
			}
		}
	}

	return nil
}

// --- XML ---

type xmlFrame struct {
	name      string
	node      *orderedMap
	text      strings.Builder
	lastChild string
}

func xmlName(n xml.Name) string {
	if n.Space == "" {
		return n.Local
	}

	return n.Space + ":" + n.Local
}

// parseXML reads one element tree. Attributes become "@name" keys, an element's
// own text "#text" and repeated elements a list. The raw tokens keep the
// namespace prefixes as written.
func parseXML(input string, out *limited) (any, error) {
	dec := xml.NewDecoder(strings.NewReader(input))
	root := newOrderedMap()
	stack := []*xmlFrame{}

	fail := func(msg string) error {
		line, col := dec.InputPos()

		return &positionedError{line: line, col: col, msg: msg}
	}

	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, err
		}

		switch t := tok.(type) {
		case xml.Directive:
			return nil, fail("DOCTYPE and other declarations are refused for security.")
		case xml.Comment:
			out.warn("XML comments are not kept.")
		case xml.ProcInst:
			if t.Target != "xml" {
				return nil, fail("Processing instructions cannot be kept.")
			}
		case xml.StartElement:
			if len(stack) == 0 && len(root.keys) > 0 {
				return nil, fail("A document has one root element.")
			}

			if len(stack) >= maxDataDepth {
				return nil, fail(fmt.Sprintf("Nested more than %d levels deep.", maxDataDepth))
			}

			frame := &xmlFrame{name: xmlName(t.Name), node: newOrderedMap()}

			for _, attr := range t.Attr {
				key := "@" + xmlName(attr.Name)
				if _, repeated := frame.node.values[key]; repeated {
					return nil, fail(fmt.Sprintf("The attribute %q appears twice.", key[1:]))
				}

				frame.node.set(key, attr.Value)
			}

			stack = append(stack, frame)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			} else if strings.TrimSpace(strings.TrimPrefix(string(t), "\uFEFF")) != "" {
				return nil, fail("Text outside the root element.")
			}
		case xml.EndElement:
			if len(stack) == 0 || stack[len(stack)-1].name != xmlName(t.Name) {
				return nil, fail(fmt.Sprintf("</%s> closes no open element.", xmlName(t.Name)))
			}

			frame := stack[len(stack)-1]
			stack = stack[:len(stack)-1]

			value, err := frame.value()
			if err != nil {
				return nil, fail(err.Error())
			}

			if len(stack) == 0 {
				root.set(frame.name, value)

				continue
			}

			if err := stack[len(stack)-1].add(frame.name, value); err != nil {
				return nil, fail(err.Error())
			}
		}
	}

	if len(stack) > 0 {
		return nil, fail(fmt.Sprintf("<%s> is never closed.", stack[len(stack)-1].name))
	}

	if len(root.keys) == 0 {
		return nil, fail("There is no root element.")
	}

	return root, nil
}

func (f *xmlFrame) value() (any, error) {
	text := f.text.String()

	if f.lastChild != "" {
		if strings.TrimSpace(text) != "" {
			return nil, screenError(fmt.Sprintf("<%s> mixes text and elements, which has no faithful form.", f.name))
		}

		return f.node, nil
	}

	if len(f.node.keys) == 0 {
		return text, nil
	}

	if text != "" {
		f.node.set("#text", text)
	}

	return f.node, nil
}

func (f *xmlFrame) add(name string, value any) error {
	existing, repeated := f.node.values[name]
	if repeated && f.lastChild != name {
		return screenError(fmt.Sprintf("The <%s> elements are not together; their order would be lost.", name))
	}

	f.lastChild = name

	switch list, isList := existing.([]any); {
	case !repeated:
		f.node.set(name, value)
	case isList:
		f.node.set(name, append(list, value))
	default:
		f.node.set(name, []any{existing, value})
	}

	return nil
}

var validXMLName = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_.-]*(:[\p{L}_][\p{L}\p{N}_.-]*)?$`)

func xmlText(s string, attribute bool) (string, error) {
	for _, r := range s {
		legal := r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r <= 0xD7FF) ||
			(r >= 0xE000 && r <= 0xFFFD) || r >= 0x10000
		if !legal {
			return "", cannotWrite("XML cannot hold the character U+%04X.", r)
		}
	}

	pairs := []string{"&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "&#xD;"}
	if attribute {
		pairs = append(pairs, `"`, "&quot;", "\n", "&#xA;", "\t", "&#x9;")
	}

	return strings.NewReplacer(pairs...).Replace(s), nil
}

// xmlScalar is the text of a value that is not a list or an object.
func xmlScalar(out *limited, val any) (string, bool) {
	switch v := val.(type) {
	case nil:
		out.warn(xmlHasNoTypes)

		return "", true
	case string:
		return v, true
	case json.Number:
		out.warn(xmlHasNoTypes)

		return v.String(), true
	case bool:
		out.warn(xmlHasNoTypes)

		return strconv.FormatBool(v), true
	}

	return "", false
}

const xmlHasNoTypes = "XML has no numbers, booleans, null or lists: reading it back gives text."

func writeXML(out *limited, val any, o dataOptions) error {
	name := "root"

	switch v := val.(type) {
	case *orderedMap:
		if len(v.keys) == 1 && !strings.HasPrefix(v.keys[0], "@") && v.keys[0] != "#text" {
			if _, list := v.values[v.keys[0]].([]any); !list {
				name, val = v.keys[0], v.values[v.keys[0]]
			}
		}
	case []any:
		items := newOrderedMap()
		items.set("item", v)
		val = items

		out.warn(xmlHasNoTypes)
	}

	if err := writeElement(out, name, val, o, 0); err != nil {
		return err
	}

	if n := out.Len(); o.indent != IndentMinified && n > 0 && out.Bytes()[n-1] == '\n' {
		out.Truncate(n - 1)
	}

	return nil
}

func writeElement(out *limited, name string, val any, o dataOptions, depth int) error {
	if !validXMLName.MatchString(name) {
		return cannotWrite("%q cannot be an XML element name.", name)
	}

	unit := o.indent.spaces()
	pad := strings.Repeat(unit, depth)
	newline := ""

	if unit != "" {
		newline = "\n"
	}

	node, isNode := val.(*orderedMap)
	if !isNode {
		text, ok := xmlScalar(out, val)
		if !ok {
			return cannotWrite("XML cannot hold a list inside a list.")
		}

		node = newOrderedMap()
		if text != "" {
			node.set("#text", text)
		}
	}

	out.put(pad, "<", name)

	var (
		children []string
		text     string
	)

	for _, k := range node.orderedKeys(o.sortKeys) {
		switch {
		case strings.HasPrefix(k, "@"), k == "#text":
			raw, ok := xmlScalar(out, node.values[k])
			if !ok {
				return cannotWrite("%q must be a single value to be written in XML.", k)
			}

			escaped, err := xmlText(raw, k != "#text")
			if err != nil {
				return err
			}

			if k == "#text" {
				text = escaped

				continue
			}

			if !validXMLName.MatchString(k[1:]) {
				return cannotWrite("%q cannot be an XML attribute name.", k[1:])
			}

			out.put(" ", k[1:], `="`, escaped, `"`)
		default:
			children = append(children, k)
		}
	}

	switch {
	case len(children) == 0 && text == "":
		out.put("/>", newline)
	case len(children) == 0:
		out.put(">", text, "</", name, ">", newline)
	case text != "":
		return cannotWrite("<%s> has both text and elements, which has no faithful form.", name)
	default:
		out.put(">", newline)

		for _, k := range children {
			items, list := node.values[k].([]any)
			if !list {
				items = []any{node.values[k]}
			} else {
				out.warn(xmlHasNoTypes)
			}

			// An empty list keeps its name, as an empty element.
			if len(items) == 0 {
				items = []any{""}
			}

			for _, item := range items {
				if out.full {
					return nil
				}

				if err := writeElement(out, k, item, o, depth+1); err != nil {
					return err
				}
			}
		}

		out.put(pad, "</", name, ">", newline)
	}

	return nil
}

func extractLineCol(input string, err error) (line, col int, detail string) {
	if pe, ok := errors.AsType[*positionedError](err); ok {
		return pe.line, pe.col, pe.msg
	}

	if se, ok := errors.AsType[*json.SyntaxError](err); ok {
		l, c := offsetToLineCol(input, se.Offset)

		return l, c, fmt.Sprintf("%s (line %d, column %d).", se.Error(), l, c)
	}

	if xe, ok := errors.AsType[*xml.SyntaxError](err); ok {
		return xe.Line, 1, fmt.Sprintf("%s (line %d).", xe.Msg, xe.Line)
	}

	return 0, 0, err.Error()
}

func offsetToLineCol(input string, offset int64) (line, col int) {
	line, col = 1, 1
	limit := min(int(max(offset-1, 0)), len(input))

	for i := range limit {
		if input[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}

	return line, col
}
