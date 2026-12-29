package devtools

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The limits of one validation.
const (
	// MaxIssues is the most failures reported.
	MaxIssues = 200
	// maxSchemaDepth bounds the walk of one branch, as the web validator does,
	// and maxSchemaNesting the walk through every anyOf, oneOf and not.
	maxSchemaDepth   = 50
	maxSchemaNesting = 500
	// maxSchemaSteps stops a schema whose branches multiply.
	maxSchemaSteps = 2_000_000
)

// Issue is one way a document breaks its schema.
type Issue struct {
	Path string
	Msg  Message
}

type validator struct {
	root     any
	steps    int
	patterns map[string]*regexp.Regexp
}

// Validate checks an instance against the JSON Schema keywords that matter for
// data and tool definitions: type, enum, const, properties, required,
// additionalProperties, items, length and range limits, pattern, format-free
// string checks, allOf, anyOf, oneOf, not and local $ref. It returns at most
// MaxIssues.
//
// Unlike the web validator, a $ref always resolves against the document's root,
// also inside anyOf, oneOf and not.
func Validate(schema, instance any) ([]Issue, error) {
	v := &validator{root: schema, patterns: map[string]*regexp.Regexp{}}

	var issues []Issue

	if _, ok := schema.(*Object); !ok {
		return nil, nil
	}

	if err := v.walk(schema, instance, "$", 0, 0, &issues); err != nil {
		return nil, err
	}

	return issues, nil
}

func typeOf(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case []any:
		return "array"
	case json.Number:
		if f := float(v); !math.IsInf(f, 0) && f == math.Trunc(f) {
			return "integer"
		}

		return "number"
	case string:
		return "string"
	case bool:
		return "boolean"
	}

	return "object"
}

// canonical is the text two equal values share, key order included.
func canonical(value any) string { return Stringify(doubles(value, false), 0) }

func (v *validator) resolve(ref string) (any, error) {
	if !strings.HasPrefix(ref, "#") {
		return nil, refuse("schema_ref_remote", ref)
	}

	current := v.root

	for seg := range strings.SplitSeq(ref[1:], "/") {
		if seg == "" {
			continue
		}

		seg = strings.ReplaceAll(strings.ReplaceAll(seg, "~1", "/"), "~0", "~")

		var found bool

		switch c := current.(type) {
		case *Object:
			current, found = c.Get(seg)
		case []any:
			if i, err := strconv.Atoi(seg); err == nil && i >= 0 && i < len(c) {
				current, found = c[i], true
			}
		}

		if !found {
			return nil, refuse("schema_ref_missing", ref)
		}
	}

	return current, nil
}

var unicodeEscape = regexp.MustCompile(`\\\\|\\u([0-9a-fA-F]{4})`)

// pattern compiles a schema's pattern, nil when RE2 cannot.
func (v *validator) pattern(source string) *regexp.Regexp {
	re, seen := v.patterns[source]
	if !seen {
		// RE2 spells \uXXXX as \x{XXXX}.
		translated := unicodeEscape.ReplaceAllStringFunc(source, func(m string) string {
			if m == `\\` {
				return m
			}

			return `\x{` + m[2:] + `}`
		})

		compiled, err := regexp.Compile(translated)
		if err == nil {
			re = compiled
		}

		v.patterns[source] = re
	}

	return re
}

func number(o *Object, key string) (float64, bool) {
	n, ok := o.value(key).(json.Number)
	if !ok {
		return 0, false
	}

	return float(n), true
}

// matches reports whether value passes a sub-schema on its own.
func (v *validator) matches(sub, value any, path string, nesting int) (bool, error) {
	var issues []Issue
	if err := v.walk(sub, value, path, 0, nesting+1, &issues); err != nil {
		return false, err
	}

	return len(issues) == 0, nil
}

// isMultiple divides instead of taking a remainder, because 0.3 % 0.1 is
// 0.09999999999999998 in a double and a decimal step is the common case.
func isMultiple(value, step float64) bool {
	if step == 0 {
		return false
	}

	q := value / step

	return math.Abs(q-math.Round(q)) <= 1e-9*math.Max(1, math.Abs(q))
}

func (v *validator) walk(schema, value any, path string, depth, nesting int, issues *[]Issue) error {
	if schema == true {
		return nil
	}

	fail := func(at, key string, args ...string) {
		if len(*issues) < MaxIssues {
			*issues = append(*issues, Issue{Path: at, Msg: message(key, args...)})
		}
	}

	if schema == false {
		fail(path, "schema_nothing")

		return nil
	}

	s, ok := schema.(*Object)
	if !ok {
		return nil
	}

	v.steps++

	if depth > maxSchemaDepth || nesting > maxSchemaNesting || v.steps > maxSchemaSteps {
		return refuse("schema_loop")
	}

	if ref, ok := s.value("$ref").(string); ok {
		target, err := v.resolve(ref)
		if err != nil {
			return err
		}

		if err := v.walk(target, value, path, depth+1, nesting+1, issues); err != nil {
			return err
		}
	}

	if declared, ok := s.Get("type"); ok {
		types, list := declared.([]any)
		if !list {
			types = []any{declared}
		}

		actual := typeOf(value)
		names := make([]string, len(types))
		matched := false

		for i, t := range types {
			str, isStr := t.(string)
			if isStr {
				names[i] = str
				matched = matched || str == actual || (str == "number" && actual == "integer")
			} else {
				names[i] = canonical(t)
			}
		}

		if !matched {
			fail(path, "schema_type", strings.Join(names, " or "), actual)
		}
	}

	if enum, ok := s.value("enum").([]any); ok {
		v.steps += len(enum)
		text := canonical(value)

		if !slices.ContainsFunc(enum, func(e any) bool { return canonical(e) == text }) {
			fail(path, "schema_enum", canonical(enum))
		}
	}

	if want, ok := s.Get("const"); ok && canonical(want) != canonical(value) {
		fail(path, "schema_const", canonical(want))
	}

	switch x := value.(type) {
	case string:
		length := float64(utf8.RuneCountInString(x))

		if n, ok := number(s, "minLength"); ok && length < n {
			fail(path, "schema_min_length", jsNumber(n))
		}

		if n, ok := number(s, "maxLength"); ok && length > n {
			fail(path, "schema_max_length", jsNumber(n))
		}

		if source, ok := s.value("pattern").(string); ok {
			switch re := v.pattern(source); {
			case re == nil:
				fail(path, "schema_pattern_bad", source)
			case !re.MatchString(x):
				fail(path, "schema_pattern", source)
			}
		}
	case json.Number:
		f := float(x)

		for _, limit := range []struct {
			keyword, key string
			broken       func(limit float64) bool
		}{
			{"minimum", "schema_minimum", func(n float64) bool { return f < n }},
			{"maximum", "schema_maximum", func(n float64) bool { return f > n }},
			{"exclusiveMinimum", "schema_exclusive_min", func(n float64) bool { return f <= n }},
			{"exclusiveMaximum", "schema_exclusive_max", func(n float64) bool { return f >= n }},
			{"multipleOf", "schema_multiple", func(n float64) bool { return !isMultiple(f, n) }},
		} {
			if n, ok := number(s, limit.keyword); ok && limit.broken(n) {
				fail(path, limit.key, jsNumber(n))
			}
		}
	case []any:
		if n, ok := number(s, "minItems"); ok && float64(len(x)) < n {
			fail(path, "schema_min_items", jsNumber(n))
		}

		if n, ok := number(s, "maxItems"); ok && float64(len(x)) > n {
			fail(path, "schema_max_items", jsNumber(n))
		}

		if s.value("uniqueItems") == true {
			seen := make(map[string]bool, len(x))
			for _, item := range x {
				seen[canonical(item)] = true
			}

			if len(seen) != len(x) {
				fail(path, "schema_unique")
			}
		}

		if items, ok := s.Get("items"); ok {
			for i, item := range x {
				if err := v.walk(items, item, path+"["+strconv.Itoa(i)+"]", depth+1, nesting+1, issues); err != nil {
					return err
				}
			}
		}
	case *Object:
		properties, _ := s.value("properties").(*Object)

		if required, ok := s.value("required").([]any); ok {
			for _, r := range required {
				name, ok := r.(string)
				if !ok {
					name = canonical(r)
				}

				if _, present := x.Get(name); !present {
					fail(path+"."+name, "schema_required")
				}
			}
		}

		extra, declared := s.Get("additionalProperties")

		for _, k := range x.keys {
			child, at := x.values[k], path+"."+k

			if property, ok := properties.Get(k); ok {
				if err := v.walk(property, child, at, depth+1, nesting+1, issues); err != nil {
					return err
				}

				continue
			}

			if declared && extra == false {
				fail(at, "schema_not_allowed")

				continue
			}

			if sub, ok := extra.(*Object); ok {
				if err := v.walk(sub, child, at, depth+1, nesting+1, issues); err != nil {
					return err
				}
			}
		}
	}

	if all, ok := s.value("allOf").([]any); ok {
		for _, sub := range all {
			if err := v.walk(sub, value, path, depth+1, nesting+1, issues); err != nil {
				return err
			}
		}
	}

	if options, ok := s.value("anyOf").([]any); ok {
		matched := false

		for _, sub := range options {
			ok, err := v.matches(sub, value, path, nesting)
			if err != nil {
				return err
			}

			if ok {
				matched = true

				break
			}
		}

		if !matched {
			fail(path, "schema_any_of")
		}
	}

	if options, ok := s.value("oneOf").([]any); ok {
		n := 0

		for _, sub := range options {
			ok, err := v.matches(sub, value, path, nesting)
			if err != nil {
				return err
			}

			if ok {
				n++
			}
		}

		if n != 1 {
			fail(path, "schema_one_of", strconv.Itoa(n))
		}
	}

	if not, ok := s.Get("not"); ok {
		matched, err := v.matches(not, value, path, nesting)
		if err != nil {
			return err
		}

		if matched {
			fail(path, "schema_not")
		}
	}

	return nil
}

var (
	uncheckedKeywords = []string{
		"format", "if", "then", "else", "dependentRequired", "dependentSchemas", "dependencies",
		"patternProperties", "propertyNames", "minProperties", "maxProperties", "contains", "minContains",
		"maxContains", "prefixItems", "additionalItems", "unevaluatedProperties", "unevaluatedItems",
	}
	schemaMaps = []string{"properties", "patternProperties", "dependentSchemas", "$defs", "definitions"}
)

// UnsupportedKeywords lists, sorted, the keywords of a schema that Validate
// does not enforce, so a screen can say what it did not check instead of
// calling a document valid.
func UnsupportedKeywords(schema any) []string {
	found := map[string]bool{}

	var visit func(s any)

	visit = func(s any) {
		if list, ok := s.([]any); ok {
			for _, item := range list {
				visit(item)
			}

			return
		}

		o, ok := s.(*Object)
		if !ok {
			return
		}

		for _, k := range o.keys {
			if slices.Contains(uncheckedKeywords, k) {
				found[k] = true
			}

			if m, ok := o.values[k].(*Object); ok && slices.Contains(schemaMaps, k) {
				for _, name := range m.keys {
					visit(m.values[name])
				}
			} else if k != "enum" && k != "const" {
				visit(o.values[k])
			}
		}
	}

	visit(schema)

	out := make([]string, 0, len(found))
	for k := range found {
		out = append(out, k)
	}

	slices.Sort(out)

	return out
}
