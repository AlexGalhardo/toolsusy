package desktopui

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// DataFormat names one of the four structured text formats supported offline
// by the Developer data workbench (screens 41-42).
type DataFormat string

const (
	DataJSON DataFormat = "JSON"
	DataYAML DataFormat = "YAML"
	DataCSV  DataFormat = "CSV"
	DataXML  DataFormat = "XML"
)

// DataFormats lists the supported structured formats in UI order.
var DataFormats = []string{string(DataJSON), string(DataYAML), string(DataCSV), string(DataXML)}

// IndentMode controls pretty-printing vs minification.
type IndentMode int

const (
	Indent2Spaces IndentMode = iota
	Indent4Spaces
	IndentMinified
)

// DataTransformResult holds the formatted/converted output or structured error
// with exact 1-based line and column coordinates.
type DataTransformResult struct {
	Valid   bool
	Output  string
	Summary string
	Detail  string
	Line    int
	Column  int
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

// TransformData validates, formats, and converts structured text between JSON,
// YAML, CSV, and XML completely offline.
func TransformData(input string, from, to DataFormat, indent IndentMode, sortKeys bool) DataTransformResult {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return DataTransformResult{
			Valid:   true,
			Output:  "",
			Summary: "Empty input",
		}
	}

	val, err := parseData(input, from)
	if err != nil {
		line, col, detail := extractLineCol(input, err)
		summary := fmt.Sprintf("Invalid %s", from)
		if line > 0 {
			summary = fmt.Sprintf("Invalid %s: line %d, column %d", from, line, col)
		}
		return DataTransformResult{
			Valid:   false,
			Summary: summary,
			Detail:  detail,
			Line:    line,
			Column:  col,
		}
	}

	out, err := emitData(val, to, indent, sortKeys)
	if err != nil {
		return DataTransformResult{
			Valid:   false,
			Summary: fmt.Sprintf("Cannot emit %s", to),
			Detail:  err.Error(),
		}
	}

	return DataTransformResult{
		Valid:   true,
		Output:  out,
		Summary: fmt.Sprintf("Valid %s", from),
	}
}

// orderedMap preserves key order unless SortKeys is requested.
type orderedMap struct {
	keys   []string
	values map[string]any
}

func newOrderedMap() *orderedMap {
	return &orderedMap{values: make(map[string]any)}
}

func (m *orderedMap) set(k string, v any) {
	if _, exists := m.values[k]; !exists {
		m.keys = append(m.keys, k)
	}
	m.values[k] = v
}

func (m *orderedMap) orderedKeys(sortKeys bool) []string {
	ks := slices.Clone(m.keys)
	if sortKeys {
		sort.Strings(ks)
	}
	return ks
}

func parseData(input string, format DataFormat) (any, error) {
	switch format {
	case DataJSON:
		return parseJSON(input)
	case DataYAML:
		return parseYAML(input)
	case DataCSV:
		return parseCSV(input)
	case DataXML:
		return parseXML(input)
	default:
		return nil, fmt.Errorf("unsupported input format %q", format)
	}
}

func emitData(val any, format DataFormat, indent IndentMode, sortKeys bool) (string, error) {
	switch format {
	case DataJSON:
		return emitJSON(val, indent, sortKeys)
	case DataYAML:
		return emitYAML(val, indent, sortKeys), nil
	case DataCSV:
		return emitCSV(val, sortKeys)
	case DataXML:
		return emitXML(val, indent, sortKeys)
	default:
		return "", fmt.Errorf("unsupported output format %q", format)
	}
}

type positionedError struct {
	line int
	col  int
	msg  string
}

func (e *positionedError) Error() string { return e.msg }

// --- JSON (exact key order + exact number preservation + line/column errors) ---

func parseJSON(input string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(input))
	dec.UseNumber()

	val, err := decodeJSONValue(dec)
	if err != nil {
		return nil, err
	}

	// Refuse trailing tokens after the root value.
	if tok, err := dec.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		line, col := offsetToLineCol(input, dec.InputOffset())
		return nil, &positionedError{
			line: line,
			col:  col,
			msg:  fmt.Sprintf("Unexpected trailing token %v after top-level value.", tok),
		}
	}

	return val, nil
}

func decodeJSONValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}

	return decodeJSONToken(dec, tok)
}

func decodeJSONToken(dec *json.Decoder, tok json.Token) (any, error) {
	switch d := tok.(type) {
	case json.Delim:
		switch d {
		case '{':
			obj := newOrderedMap()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := kt.(string)
				if !ok {
					return nil, fmt.Errorf("expected object key string, got %v", kt)
				}
				v, err := decodeJSONValue(dec)
				if err != nil {
					return nil, err
				}
				obj.set(key, v)
			}
			// Consume closing '}'.
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return obj, nil
		case '[':
			var arr []any
			for dec.More() {
				v, err := decodeJSONValue(dec)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			// Consume closing ']'.
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			if arr == nil {
				arr = []any{}
			}
			return arr, nil
		default:
			return nil, fmt.Errorf("unexpected delimiter %q", d)
		}
	default:
		return tok, nil
	}
}

func emitJSON(val any, indent IndentMode, sortKeys bool) (string, error) {
	var buf bytes.Buffer
	indStr := "  "
	switch indent {
	case Indent4Spaces:
		indStr = "    "
	case IndentMinified:
		indStr = ""
	}

	if err := writeJSON(&buf, val, indStr, 0, sortKeys); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func writeJSON(buf *bytes.Buffer, val any, indent string, depth int, sortKeys bool) error {
	switch v := val.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if v {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case json.Number:
		buf.WriteString(v.String())
	case float64:
		buf.WriteString(strconv.FormatFloat(v, 'f', -1, 64))
	case int:
		buf.WriteString(strconv.Itoa(v))
	case int64:
		buf.WriteString(strconv.FormatInt(v, 10))
	case string:
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		buf.Write(b)
	case []any:
		if len(v) == 0 {
			buf.WriteString("[]")
			return nil
		}
		buf.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			if indent != "" {
				buf.WriteByte('\n')
				buf.WriteString(strings.Repeat(indent, depth+1))
			}
			if err := writeJSON(buf, item, indent, depth+1, sortKeys); err != nil {
				return err
			}
		}
		if indent != "" {
			buf.WriteByte('\n')
			buf.WriteString(strings.Repeat(indent, depth))
		}
		buf.WriteByte(']')
	case *orderedMap:
		keys := v.orderedKeys(sortKeys)
		if len(keys) == 0 {
			buf.WriteString("{}")
			return nil
		}
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			if indent != "" {
				buf.WriteByte('\n')
				buf.WriteString(strings.Repeat(indent, depth+1))
			}
			kb, err := json.Marshal(k)
			if err != nil {
				return err
			}
			buf.Write(kb)
			if indent != "" {
				buf.WriteString(": ")
			} else {
				buf.WriteByte(':')
			}
			if err := writeJSON(buf, v.values[k], indent, depth+1, sortKeys); err != nil {
				return err
			}
		}
		if indent != "" {
			buf.WriteByte('\n')
			buf.WriteString(strings.Repeat(indent, depth))
		}
		buf.WriteByte('}')
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		buf.Write(b)
	}

	return nil
}

// --- YAML (clean block & flow YAML subset covering standard config & data files) ---

type yamlLine struct {
	num    int
	indent int
	text   string
}

func parseYAML(input string) (any, error) {
	rawLines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")
	var lines []yamlLine

	for i, raw := range rawLines {
		if strings.ContainsRune(raw[:len(raw)-len(strings.TrimLeft(raw, " \t"))], '\t') {
			return nil, &positionedError{
				line: i + 1,
				col:  1,
				msg:  "Tabs are not allowed for YAML indentation; use spaces.",
			}
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || trimmed == "---" || trimmed == "..." {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		lines = append(lines, yamlLine{num: i + 1, indent: indent, text: stripYAMLComment(trimmed)})
	}

	if len(lines) == 0 {
		return nil, nil
	}

	val, next, err := parseYAMLBlock(lines, 0, lines[0].indent)
	if err != nil {
		return nil, err
	}
	if next < len(lines) {
		return nil, &positionedError{
			line: lines[next].num,
			col:  lines[next].indent + 1,
			msg:  "Unexpected YAML line at top level.",
		}
	}

	return val, nil
}

func parseYAMLBlock(lines []yamlLine, idx, baseIndent int) (any, int, error) {
	if idx >= len(lines) {
		return nil, idx, nil
	}

	line := lines[idx]
	if strings.HasPrefix(line.text, "- ") || line.text == "-" {
		return parseYAMLSeq(lines, idx, line.indent)
	}

	if _, _, ok := splitYAMLKeyValue(line.text); ok {
		return parseYAMLMap(lines, idx, line.indent)
	}

	val, err := parseYAMLScalar(line.text, line.num)
	return val, idx + 1, err
}

func parseYAMLSeq(lines []yamlLine, idx, baseIndent int) ([]any, int, error) {
	var out []any
	for idx < len(lines) {
		l := lines[idx]
		if l.indent < baseIndent {
			break
		}
		if l.indent > baseIndent {
			return nil, idx, &positionedError{line: l.num, col: l.indent + 1, msg: "Unexpected indentation inside YAML sequence."}
		}
		if !strings.HasPrefix(l.text, "- ") && l.text != "-" {
			break
		}

		rest := strings.TrimSpace(strings.TrimPrefix(l.text, "-"))
		idx++

		if rest == "" {
			if idx < len(lines) && lines[idx].indent > baseIndent {
				child, next, err := parseYAMLBlock(lines, idx, lines[idx].indent)
				if err != nil {
					return nil, next, err
				}
				out = append(out, child)
				idx = next
			} else {
				out = append(out, nil)
			}
			continue
		}

		if k, v, ok := splitYAMLKeyValue(rest); ok {
			m := newOrderedMap()
			if v == "" {
				if idx < len(lines) && lines[idx].indent > baseIndent+2 {
					child, next, err := parseYAMLBlock(lines, idx, lines[idx].indent)
					if err != nil {
						return nil, next, err
					}
					m.set(k, child)
					idx = next
				} else {
					m.set(k, nil)
				}
			} else {
				sv, err := parseYAMLScalar(v, l.num)
				if err != nil {
					return nil, idx, err
				}
				m.set(k, sv)
			}
			for idx < len(lines) && lines[idx].indent > baseIndent {
				sub := lines[idx]
				sk, svStr, ok := splitYAMLKeyValue(sub.text)
				if !ok {
					break
				}
				idx++
				if svStr == "" && idx < len(lines) && lines[idx].indent > sub.indent {
					child, next, err := parseYAMLBlock(lines, idx, lines[idx].indent)
					if err != nil {
						return nil, next, err
					}
					m.set(sk, child)
					idx = next
				} else {
					sv, err := parseYAMLScalar(svStr, sub.num)
					if err != nil {
						return nil, idx, err
					}
					m.set(sk, sv)
				}
			}
			out = append(out, m)
			continue
		}

		sv, err := parseYAMLScalar(rest, l.num)
		if err != nil {
			return nil, idx, err
		}
		out = append(out, sv)
	}

	return out, idx, nil
}

func parseYAMLMap(lines []yamlLine, idx, baseIndent int) (*orderedMap, int, error) {
	m := newOrderedMap()
	for idx < len(lines) {
		l := lines[idx]
		if l.indent < baseIndent {
			break
		}
		if l.indent > baseIndent {
			return nil, idx, &positionedError{line: l.num, col: l.indent + 1, msg: "Unexpected indentation inside YAML mapping."}
		}

		k, vStr, ok := splitYAMLKeyValue(l.text)
		if !ok {
			return nil, idx, &positionedError{line: l.num, col: l.indent + 1, msg: "Expected 'key: value' mapping entry."}
		}
		idx++

		if vStr == "" {
			if idx < len(lines) && (lines[idx].indent > baseIndent || (lines[idx].indent == baseIndent && strings.HasPrefix(lines[idx].text, "-"))) {
				child, next, err := parseYAMLBlock(lines, idx, lines[idx].indent)
				if err != nil {
					return nil, next, err
				}
				m.set(k, child)
				idx = next
			} else {
				m.set(k, nil)
			}
			continue
		}

		sv, err := parseYAMLScalar(vStr, l.num)
		if err != nil {
			return nil, idx, err
		}
		m.set(k, sv)
	}

	return m, idx, nil
}

func splitYAMLKeyValue(line string) (key, val string, ok bool) {
	inSingle, inDouble := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch c {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle && (i == 0 || line[i-1] != '\\') {
				inDouble = !inDouble
			}
		case ':':
			if !inSingle && !inDouble && (i+1 == len(line) || line[i+1] == ' ') {
				k := strings.TrimSpace(line[:i])
				k = unquoteYAML(k)
				return k, strings.TrimSpace(line[i+1:]), true
			}
		}
	}

	return "", "", false
}

func stripYAMLComment(s string) string {
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle && (i == 0 || s[i-1] != '\\') {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble && (i == 0 || s[i-1] == ' ') {
				return strings.TrimSpace(s[:i])
			}
		}
	}
	return s
}

func parseYAMLScalar(s string, lineNum int) (any, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" || s == "~" {
		return nil, nil
	}
	if s == "true" {
		return true, nil
	}
	if s == "false" {
		return false, nil
	}
	// Flow JSON-style array or object: [a, b] or {a: 1}
	if (strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]")) ||
		(strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) {
		if val, err := parseJSON(s); err == nil {
			return val, nil
		}
		if strings.HasPrefix(s, "[") {
			inner := strings.TrimSpace(s[1 : len(s)-1])
			if inner == "" {
				return []any{}, nil
			}
			parts := strings.Split(inner, ",")
			out := make([]any, 0, len(parts))
			for _, p := range parts {
				sv, err := parseYAMLScalar(p, lineNum)
				if err != nil {
					return nil, err
				}
				out = append(out, sv)
			}
			return out, nil
		}
	}
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) && len(s) >= 2 {
		u, err := strconv.Unquote(s)
		if err != nil {
			return nil, &positionedError{line: lineNum, col: 1, msg: "Invalid quoted string in YAML."}
		}
		return u, nil
	}
	if strings.HasPrefix(s, `'`) && strings.HasSuffix(s, `'`) && len(s) >= 2 {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'"), nil
	}
	if isJSONNumber(s) {
		return json.Number(s), nil
	}

	return s, nil
}

func unquoteYAML(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

func isJSONNumber(s string) bool {
	if _, err := strconv.ParseInt(s, 10, 64); err == nil {
		return true
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil && !strings.EqualFold(s, "nan") && !strings.EqualFold(s, "inf") {
		return true
	}
	return false
}

func emitYAML(val any, indent IndentMode, sortKeys bool) string {
	step := 2
	if indent == Indent4Spaces {
		step = 4
	}
	var sb strings.Builder
	writeYAML(&sb, val, 0, step, sortKeys)
	return strings.TrimRight(sb.String(), "\n")
}

func writeYAML(sb *strings.Builder, val any, depth, step int, sortKeys bool) {
	pad := strings.Repeat(" ", depth*step)
	switch v := val.(type) {
	case nil:
		sb.WriteString("null\n")
	case bool:
		if v {
			sb.WriteString("true\n")
		} else {
			sb.WriteString("false\n")
		}
	case json.Number:
		sb.WriteString(v.String() + "\n")
	case string:
		sb.WriteString(formatYAMLScalar(v) + "\n")
	case []any:
		if len(v) == 0 {
			sb.WriteString("[]\n")
			return
		}
		for _, item := range v {
			sb.WriteString(pad + "-")
			switch sub := item.(type) {
			case *orderedMap:
				if len(sub.keys) == 0 {
					sb.WriteString(" {}\n")
				} else {
					sb.WriteByte('\n')
					writeYAML(sb, sub, depth+1, step, sortKeys)
				}
			case []any:
				if len(sub) == 0 {
					sb.WriteString(" []\n")
				} else {
					sb.WriteByte('\n')
					writeYAML(sb, sub, depth+1, step, sortKeys)
				}
			default:
				sb.WriteByte(' ')
				writeYAML(sb, item, depth+1, step, sortKeys)
			}
		}
	case *orderedMap:
		keys := v.orderedKeys(sortKeys)
		if len(keys) == 0 {
			sb.WriteString("{}\n")
			return
		}
		for _, k := range keys {
			sb.WriteString(pad + formatYAMLKey(k) + ":")
			sub := v.values[k]
			switch s := sub.(type) {
			case *orderedMap:
				if len(s.keys) == 0 {
					sb.WriteString(" {}\n")
				} else {
					sb.WriteByte('\n')
					writeYAML(sb, s, depth+1, step, sortKeys)
				}
			case []any:
				if len(s) == 0 {
					sb.WriteString(" []\n")
				} else {
					sb.WriteByte('\n')
					writeYAML(sb, s, depth+1, step, sortKeys)
				}
			default:
				sb.WriteByte(' ')
				writeYAML(sb, sub, depth+1, step, sortKeys)
			}
		}
	default:
		sb.WriteString(fmt.Sprintf("%v\n", v))
	}
}

func formatYAMLKey(k string) string {
	if k == "" || strings.ContainsAny(k, ":#{}[]&*!|>'\"%@`,\n\t ") {
		return strconv.Quote(k)
	}
	return k
}

func formatYAMLScalar(s string) string {
	if s == "" || s == "true" || s == "false" || s == "null" || s == "~" ||
		isJSONNumber(s) || strings.ContainsAny(s, ":#{}[]&*!|>'\"%@`,\n\t") ||
		strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
		return strconv.Quote(s)
	}
	return s
}

// --- CSV ---

func parseCSV(input string) (any, error) {
	r := csv.NewReader(strings.NewReader(input))
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []any{}, nil
	}

	headers := rows[0]
	out := make([]any, 0, max(0, len(rows)-1))
	for _, row := range rows[1:] {
		m := newOrderedMap()
		for i, h := range headers {
			val := ""
			if i < len(row) {
				val = row[i]
			}
			m.set(h, val)
		}
		out = append(out, m)
	}

	return out, nil
}

func emitCSV(val any, sortKeys bool) (string, error) {
	var rows []*orderedMap
	switch v := val.(type) {
	case []any:
		for _, item := range v {
			m, ok := item.(*orderedMap)
			if !ok {
				return "", errors.New("CSV output requires an array of objects (or a single object).")
			}
			rows = append(rows, m)
		}
	case *orderedMap:
		rows = []*orderedMap{v}
	default:
		return "", errors.New("CSV output requires an object or an array of objects.")
	}

	if len(rows) == 0 {
		return "", nil
	}

	seen := make(map[string]bool)
	var headers []string
	for _, r := range rows {
		for _, k := range r.orderedKeys(sortKeys) {
			if !seen[k] {
				seen[k] = true
				headers = append(headers, k)
			}
		}
	}
	if sortKeys {
		sort.Strings(headers)
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(headers); err != nil {
		return "", err
	}
	for _, r := range rows {
		rec := make([]string, len(headers))
		for i, h := range headers {
			rec[i] = stringifyCell(r.values[h])
		}
		if err := w.Write(rec); err != nil {
			return "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}

	return strings.TrimRight(buf.String(), "\n"), nil
}

func stringifyCell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	default:
		s, err := emitJSON(x, IndentMinified, false)
		if err == nil {
			return s
		}
		return fmt.Sprintf("%v", x)
	}
}

// --- XML ---

func parseXML(input string) (any, error) {
	dec := xml.NewDecoder(strings.NewReader(input))
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.Directive:
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(string(t))), "DOCTYPE") {
				return nil, errors.New("XML DOCTYPE declarations are refused for security.")
			}
		case xml.StartElement:
			val, err := decodeXMLElement(dec, t)
			if err != nil {
				return nil, err
			}
			root := newOrderedMap()
			root.set(t.Name.Local, val)
			return root, nil
		}
	}
}

func decodeXMLElement(dec *xml.Decoder, start xml.StartElement) (any, error) {
	m := newOrderedMap()
	for _, attr := range start.Attr {
		m.set("@"+attr.Name.Local, attr.Value)
	}

	var textBuf strings.Builder
	hasChildren := false

	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			hasChildren = true
			childVal, err := decodeXMLElement(dec, t)
			if err != nil {
				return nil, err
			}
			k := t.Name.Local
			if existing, exists := m.values[k]; exists {
				if arr, ok := existing.([]any); ok {
					m.set(k, append(arr, childVal))
				} else {
					m.set(k, []any{existing, childVal})
				}
			} else {
				m.set(k, childVal)
			}
		case xml.CharData:
			textBuf.Write(t)
		case xml.EndElement:
			text := strings.TrimSpace(textBuf.String())
			if !hasChildren && len(m.keys) == 0 {
				return text, nil
			}
			if text != "" {
				m.set("#text", text)
			}
			return m, nil
		}
	}
}

func emitXML(val any, indent IndentMode, sortKeys bool) (string, error) {
	var buf bytes.Buffer
	ind := "  "
	switch indent {
	case Indent4Spaces:
		ind = "    "
	case IndentMinified:
		ind = ""
	}

	switch v := val.(type) {
	case *orderedMap:
		keys := v.orderedKeys(sortKeys)
		if len(keys) == 1 {
			writeXMLElement(&buf, sanitizeXMLName(keys[0]), v.values[keys[0]], ind, 0, sortKeys)
		} else {
			writeXMLElement(&buf, "root", v, ind, 0, sortKeys)
		}
	case []any:
		writeXMLElement(&buf, "root", v, ind, 0, sortKeys)
	default:
		writeXMLElement(&buf, "value", v, ind, 0, sortKeys)
	}

	return strings.TrimRight(buf.String(), "\n"), nil
}

func writeXMLElement(buf *bytes.Buffer, name string, val any, indent string, depth int, sortKeys bool) {
	pad := ""
	if indent != "" {
		pad = strings.Repeat(indent, depth)
	}

	switch v := val.(type) {
	case *orderedMap:
		keys := v.orderedKeys(sortKeys)
		buf.WriteString(pad + "<" + name)
		var childKeys []string
		for _, k := range keys {
			if strings.HasPrefix(k, "@") {
				buf.WriteString(" " + sanitizeXMLName(k[1:]) + `="`)
				_ = xml.EscapeText(buf, []byte(stringifyCell(v.values[k])))
				buf.WriteByte('"')
			} else {
				childKeys = append(childKeys, k)
			}
		}
		if len(childKeys) == 0 {
			buf.WriteString("/>")
			if indent != "" {
				buf.WriteByte('\n')
			}
			return
		}
		buf.WriteByte('>')
		if indent != "" {
			buf.WriteByte('\n')
		}
		for _, k := range childKeys {
			if k == "#text" {
				if indent != "" {
					buf.WriteString(strings.Repeat(indent, depth+1))
				}
				_ = xml.EscapeText(buf, []byte(stringifyCell(v.values[k])))
				if indent != "" {
					buf.WriteByte('\n')
				}
				continue
			}
			sub := v.values[k]
			if arr, ok := sub.([]any); ok {
				for _, item := range arr {
					writeXMLElement(buf, sanitizeXMLName(k), item, indent, depth+1, sortKeys)
				}
			} else {
				writeXMLElement(buf, sanitizeXMLName(k), sub, indent, depth+1, sortKeys)
			}
		}
		buf.WriteString(pad + "</" + name + ">")
		if indent != "" {
			buf.WriteByte('\n')
		}
	case []any:
		buf.WriteString(pad + "<" + name + ">")
		if indent != "" {
			buf.WriteByte('\n')
		}
		for _, item := range v {
			writeXMLElement(buf, "item", item, indent, depth+1, sortKeys)
		}
		buf.WriteString(pad + "</" + name + ">")
		if indent != "" {
			buf.WriteByte('\n')
		}
	default:
		buf.WriteString(pad + "<" + name + ">")
		_ = xml.EscapeText(buf, []byte(stringifyCell(v)))
		buf.WriteString("</" + name + ">")
		if indent != "" {
			buf.WriteByte('\n')
		}
	}
}

func sanitizeXMLName(name string) string {
	var sb strings.Builder
	for i, r := range name {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && ((r >= '0' && r <= '9') || r == '-' || r == '.'))
		if valid {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('_')
		}
	}
	if sb.Len() == 0 {
		return "item"
	}
	return sb.String()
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
	if ce, ok := errors.AsType[*csv.ParseError](err); ok {
		return ce.Line, ce.Column, fmt.Sprintf("%s (line %d, column %d).", ce.Err.Error(), ce.Line, ce.Column)
	}
	return 0, 0, err.Error()
}

func offsetToLineCol(input string, offset int64) (line, col int) {
	line, col = 1, 1
	limit := min(int(max(offset-1, 0)), len(input))
	for i := 0; i < limit; i++ {
		if input[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}
