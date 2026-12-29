package desktopui

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

type fieldKind int

const (
	fieldText fieldKind = iota
	fieldSecret
	fieldNumber
	fieldFlag
	fieldChoice
	// fieldMulti is any number of a set of values.
	fieldMulti
	// fieldList is one value per line.
	fieldList
	// fieldPairs is one name=value per line.
	fieldPairs
)

// optionField is one control of a generated form. Its bounds come from the
// validate tag the web API enforces, which the pipeline does not: the form has
// to hold them itself.
type optionField struct {
	key      string
	kind     fieldKind
	choices  []string
	integer  bool
	required bool
	// min and max bound a number's value, a text's length or a list's size.
	min, max       float64
	hasMin, hasMax bool
	// itemMax bounds each line of a list.
	itemMax int
}

// optionFields derives the form of a tool from its option type.
func optionFields(spec toolSpec) []optionField {
	return structFields(reflect.TypeOf(spec.options), "", spec.choices)
}

func structFields(t reflect.Type, prefix string, choices map[string][]string) []optionField {
	var out []optionField

	for sf := range t.Fields() {
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if !sf.IsExported() || name == "" || name == "-" {
			continue
		}

		key := prefix + name

		if sf.Type.Kind() == reflect.Struct {
			out = append(out, structFields(sf.Type, key+".", choices)...)
			continue
		}

		f := optionField{key: key, choices: choices[key]}
		f.applyRules(sf.Tag.Get("validate"))

		switch sf.Type.Kind() {
		case reflect.String:
			switch {
			case f.choices != nil:
				f.kind = fieldChoice
			case strings.HasSuffix(name, "password"):
				f.kind = fieldSecret
			default:
				f.kind = fieldText
			}
		case reflect.Int, reflect.Int64, reflect.Float64:
			f.integer = sf.Type.Kind() != reflect.Float64
			f.kind = fieldNumber
			if f.choices != nil {
				f.kind = fieldChoice
			}
		case reflect.Bool:
			f.kind = fieldFlag
		case reflect.Slice:
			switch {
			case sf.Type.Elem().Kind() == reflect.Struct:
				f.kind = fieldPairs
			case f.choices != nil:
				f.kind = fieldMulti
			default:
				f.kind = fieldList
			}
		default:
			// A type the form cannot draw fails the test that wants a label
			// for every field, rather than being dropped from the screen.
			f.kind = fieldText
		}

		out = append(out, f)
	}

	return out
}

func (f *optionField) applyRules(tag string) {
	dived := false

	for rule := range strings.SplitSeq(tag, ",") {
		name, value, _ := strings.Cut(rule, "=")
		n, err := strconv.ParseFloat(value, 64)

		switch {
		case name == "required":
			f.required = true
		case name == "dive":
			dived = true
		case err != nil:
		case name == "min" && !dived:
			f.min, f.hasMin = n, true
		case name == "max" && !dived:
			f.max, f.hasMax = n, true
		case name == "max":
			f.itemMax = int(n)
		}
	}
}

// optionForm is what a generated form holds.
type optionForm struct {
	fields []optionField
	text   map[string]*ui.Signal[string]
	// flags are the switches, and "<key>/<value>" for each of a multiple
	// choice.
	flags map[string]*ui.Signal[bool]
}

func newOptionForm(spec toolSpec) *optionForm {
	form := &optionForm{
		fields: optionFields(spec),
		text:   map[string]*ui.Signal[string]{},
		flags:  map[string]*ui.Signal[bool]{},
	}

	for _, f := range form.fields {
		switch f.kind {
		case fieldFlag:
			form.flags[f.key] = ui.NewSignal(false)
		case fieldMulti:
			chosen := strings.Split(spec.defaults[f.key], ",")
			for _, value := range f.choices {
				form.flags[f.key+"/"+value] = ui.NewSignal(slices.Contains(chosen, value))
			}
		default:
			form.text[f.key] = ui.NewSignal(spec.defaults[f.key])
		}
	}

	return form
}

// encode turns the form into the options the pipeline takes. An empty control
// is left out, so the tool applies its own default. complete is false for a
// form still being filled, where a required field may be empty.
func (form *optionForm) encode(loc Locale, tool string, complete bool) (json.RawMessage, error) {
	out := map[string]any{}

	for _, f := range form.fields {
		label, _ := lookupOption(loc, tool, f.key, "")

		value, err := form.value(loc, label, f)
		if err != nil {
			return nil, err
		}

		if value == nil {
			if complete && f.required {
				return nil, errors.New(Translate(loc, "tool.required", label))
			}

			continue
		}

		parent, key := out, f.key
		if group, name, nested := strings.Cut(f.key, "."); nested {
			child, ok := out[group].(map[string]any)
			if !ok {
				child = map[string]any{}
				out[group] = child
			}

			parent, key = child, name
		}

		parent[key] = value
	}

	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("desktopui: encode the options: %w", err)
	}

	return raw, nil
}

// value reads one control, nil when it was left empty.
func (form *optionForm) value(loc Locale, label string, f optionField) (any, error) {
	switch f.kind {
	case fieldFlag:
		if !form.flags[f.key].Peek() {
			return nil, nil
		}

		return true, nil
	case fieldMulti:
		var chosen []string

		for _, value := range f.choices {
			if form.flags[f.key+"/"+value].Peek() {
				chosen = append(chosen, value)
			}
		}

		if len(chosen) == 0 {
			return nil, nil
		}

		if f.hasMax && len(chosen) > int(f.max) {
			return nil, errors.New(Translate(loc, "tool.too_many_entries", label, int(f.max)))
		}

		return chosen, nil
	case fieldText, fieldSecret, fieldNumber, fieldChoice, fieldList, fieldPairs:
	}

	raw := form.text[f.key].Peek()

	// A password is exactly what was typed; everything else loses the spaces
	// around it.
	if f.kind != fieldSecret {
		raw = strings.TrimSpace(raw)
	}

	if raw == "" {
		return nil, nil
	}

	switch f.kind {
	case fieldNumber:
		return parseNumber(loc, label, f, raw)
	case fieldChoice:
		if f.integer {
			return parseNumber(loc, label, f, raw)
		}

		return raw, nil
	case fieldList, fieldPairs:
		return parseLines(loc, label, f, raw)
	default:
		if f.hasMax && len(raw) > int(f.max) {
			return nil, errors.New(Translate(loc, "tool.too_long", label))
		}

		return raw, nil
	}
}

func parseNumber(loc Locale, label string, f optionField, raw string) (any, error) {
	// A decimal comma is how two of the three languages write it.
	n, err := strconv.ParseFloat(strings.Replace(raw, ",", ".", 1), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return nil, errors.New(Translate(loc, "tool.not_a_number", label))
	}

	if f.integer && n != math.Trunc(n) {
		return nil, errors.New(Translate(loc, "tool.not_whole", label))
	}

	short := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

	switch {
	case f.hasMin && f.hasMax && (n < f.min || n > f.max):
		return nil, errors.New(Translate(loc, "tool.out_of_range", label, short(f.min), short(f.max)))
	case f.hasMin && n < f.min:
		return nil, errors.New(Translate(loc, "tool.too_small", label, short(f.min)))
	}

	if f.integer {
		return int(n), nil
	}

	return n, nil
}

type optionPair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func parseLines(loc Locale, label string, f optionField, raw string) (any, error) {
	var (
		lines []string
		pairs []optionPair
	)

	for line := range strings.Lines(raw) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if f.itemMax > 0 && len(line) > f.itemMax {
			return nil, errors.New(Translate(loc, "tool.too_long", label))
		}

		if f.kind == fieldPairs {
			name, value, ok := strings.Cut(line, "=")
			if !ok {
				return nil, errors.New(Translate(loc, "tool.bad_pair"))
			}

			pairs = append(pairs, optionPair{Name: strings.TrimSpace(name), Value: value})
		}

		lines = append(lines, line)
	}

	if f.hasMax && len(lines) > int(f.max) {
		return nil, errors.New(Translate(loc, "tool.too_many_entries", label, int(f.max)))
	}

	if len(lines) == 0 {
		return nil, nil
	}

	if f.kind == fieldPairs {
		return pairs, nil
	}

	return lines, nil
}

// lookup returns the first of the keys the English table has, translated.
func lookup(loc Locale, keys ...string) (string, bool) {
	for _, key := range keys {
		if _, ok := messagesEN[key]; ok {
			return Translate(loc, key), true
		}
	}

	return "", false
}

// lookupOption is an option's label, or its hint with suffix ".hint". A tool's
// own wording wins over the one shared by name.
func lookupOption(loc Locale, tool, key, suffix string) (string, bool) {
	return lookup(loc, "opt."+tool+"."+key+suffix, "opt."+key+suffix)
}

// choiceLabel is what a choice reads as; a format or a codec reads as itself.
func choiceLabel(loc Locale, key, value string) string {
	if value == "" {
		label, _ := lookup(loc, "choice."+key+".default", "choice.default")
		return label
	}

	if label, ok := lookup(loc, "choice."+key+"."+value, "choice."+value); ok {
		return label
	}

	return value
}
