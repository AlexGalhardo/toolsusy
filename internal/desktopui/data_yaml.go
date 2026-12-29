package desktopui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Aliases repeat what they name, so a few lines can stand for billions of
// values. maxYAMLExpanded bounds the document with every alias written out,
// counted as one unit per value plus the bytes of its keys and scalars.
const maxYAMLExpanded = maxDataOutput

const (
	yamlCommentsLost    = "YAML comments are not kept."
	yamlAliasesExpanded = "YAML aliases are written out in full."
)

var (
	yamlDecimal  = regexp.MustCompile(`^[-+]?(\d+(\.\d*)?|\.\d+)([eE][-+]?\d+)?$`)
	yamlRadix    = regexp.MustCompile(`^[-+]?0(x[0-9a-fA-F]+|o[0-7]+|b[01]+)$`)
	jsonNumber   = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?([eE][-+]?\d+)?$`)
	yamlTooDeep  = fmt.Sprintf("Nested more than %d levels deep.", maxDataDepth)
	yamlTooLarge = fmt.Sprintf("Its aliases repeat it past %d MB.", maxYAMLExpanded>>20)
)

// yamlValue is a converted node with what it costs to write out.
type yamlValue struct {
	value any
	// size counts towards maxYAMLExpanded and height is how deep it nests.
	size, height int
}

type yamlReader struct {
	out *limited
	// anchored holds what an anchor was converted to; a nil entry is one still
	// being read, so an alias to it refers to itself.
	anchored map[*yaml.Node]*yamlValue
}

func yamlAt(n *yaml.Node, format string, args ...any) error {
	return &positionedError{line: n.Line, col: n.Column, msg: fmt.Sprintf(format, args...)}
}

var yamlErrorLine = regexp.MustCompile(`^yaml: line (\d+): `)

// yamlSyntax places the library's error.
func yamlSyntax(err error) error {
	msg := err.Error()
	if strings.Contains(msg, "exceeded max depth") {
		return screenError(yamlTooDeep)
	}

	if m := yamlErrorLine.FindStringSubmatch(msg); m != nil {
		line, lineErr := strconv.Atoi(m[1])
		if lineErr == nil {
			return &positionedError{line: line, col: 1, msg: strings.TrimPrefix(msg, m[0]) + "."}
		}
	}

	return screenError(strings.TrimPrefix(msg, "yaml: ") + ".")
}

// parseYAML reads one YAML 1.2 document into the values the writers take. It
// refuses what JSON cannot hold as written: merge keys, tags, more than one
// document, infinities, and spellings whose meaning readers disagree on.
func parseYAML(input string, out *limited) (any, error) {
	dec := yaml.NewDecoder(strings.NewReader(input))

	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}

		return nil, yamlSyntax(err)
	}

	for {
		var next yaml.Node

		err := dec.Decode(&next)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, yamlSyntax(err)
		}

		// A closing "---" leaves an empty null document behind; an explicit
		// empty string (e.g. `""`) is a second document and is refused.
		if len(next.Content) != 1 || next.Content[0].Kind != yaml.ScalarNode ||
			next.Content[0].Value != "" || next.Content[0].Style != 0 || next.Content[0].Tag != "!!null" {
			return nil, yamlAt(&next, "Only one document can be converted.")
		}
	}

	r := &yamlReader{out: out, anchored: map[*yaml.Node]*yamlValue{}}

	got, err := r.node(&doc, 0)
	if err != nil {
		return nil, err
	}

	return got.value, nil
}

func (r *yamlReader) node(n *yaml.Node, depth int) (yamlValue, error) {
	if n.HeadComment != "" || n.LineComment != "" || n.FootComment != "" {
		r.out.warn(yamlCommentsLost)
	}

	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) != 1 {
			return yamlValue{size: 1}, nil
		}

		return r.node(n.Content[0], depth)
	case yaml.AliasNode:
		return r.alias(n, depth)
	case yaml.ScalarNode, yaml.MappingNode, yaml.SequenceNode:
	}

	if n.Style&yaml.TaggedStyle != 0 {
		return yamlValue{}, yamlAt(n, "The tag %s is not read; remove it.", n.Tag)
	}

	if n.Anchor != "" {
		r.anchored[n] = nil
	}

	var (
		got yamlValue
		err error
	)

	switch n.Kind {
	case yaml.ScalarNode:
		got, err = yamlScalar(n)
	case yaml.SequenceNode:
		got, err = r.sequence(n, depth)
	case yaml.MappingNode:
		got, err = r.mapping(n, depth)
	case yaml.DocumentNode, yaml.AliasNode:
	}

	if err != nil {
		return yamlValue{}, err
	}

	if n.Anchor != "" {
		r.anchored[n] = &got
	}

	return got, nil
}

func (r *yamlReader) alias(n *yaml.Node, depth int) (yamlValue, error) {
	got, seen := r.anchored[n.Alias]
	if !seen || got == nil {
		return yamlValue{}, yamlAt(n, "The alias *%s refers to itself.", n.Value)
	}

	if depth+got.height > maxDataDepth {
		return yamlValue{}, yamlAt(n, "%s", yamlTooDeep)
	}

	r.out.warn(yamlAliasesExpanded)

	return *got, nil
}

// add counts a child into its parent.
func (v *yamlValue) add(n *yaml.Node, child yamlValue, keyBytes int) error {
	v.size += child.size + keyBytes
	v.height = max(v.height, child.height+1)

	if v.size > maxYAMLExpanded {
		return yamlAt(n, "%s", yamlTooLarge)
	}

	return nil
}

func (r *yamlReader) sequence(n *yaml.Node, depth int) (yamlValue, error) {
	if depth >= maxDataDepth {
		return yamlValue{}, yamlAt(n, "%s", yamlTooDeep)
	}

	got := yamlValue{size: 1, height: 1}
	items := make([]any, 0, len(n.Content))

	for _, c := range n.Content {
		child, err := r.node(c, depth+1)
		if err != nil {
			return yamlValue{}, err
		}

		if err := got.add(c, child, 0); err != nil {
			return yamlValue{}, err
		}

		items = append(items, child.value)
	}

	got.value = items

	return got, nil
}

func (r *yamlReader) mapping(n *yaml.Node, depth int) (yamlValue, error) {
	if depth >= maxDataDepth {
		return yamlValue{}, yamlAt(n, "%s", yamlTooDeep)
	}

	got := yamlValue{size: 1, height: 1}
	m := newOrderedMap()

	for i := 0; i+1 < len(n.Content); i += 2 {
		keyNode := n.Content[i]

		key, err := r.key(keyNode, depth)
		if err != nil {
			return yamlValue{}, err
		}

		if _, repeated := m.values[key]; repeated {
			return yamlValue{}, yamlAt(keyNode, "The key %q appears twice; one value would be lost.", key)
		}

		child, err := r.node(n.Content[i+1], depth+1)
		if err != nil {
			return yamlValue{}, err
		}

		if err := got.add(keyNode, child, len(key)); err != nil {
			return yamlValue{}, err
		}

		m.set(key, child.value)
	}

	got.value = m

	return got, nil
}

// key is a mapping's key as JSON has it, a string: a number or a boolean keeps
// the text it was written with.
func (r *yamlReader) key(n *yaml.Node, depth int) (string, error) {
	source := n
	if n.Kind == yaml.AliasNode {
		source = n.Alias
	}

	if source.Tag == "!!merge" {
		return "", yamlAt(n, "A merge key (<<) is not read; write the keys out.")
	}

	if source.Kind != yaml.ScalarNode || source.Tag == "!!null" {
		return "", yamlAt(n, "A key must be a single value.")
	}

	if _, err := r.node(n, depth+1); err != nil {
		return "", err
	}

	return source.Value, nil
}

func yamlScalar(n *yaml.Node) (yamlValue, error) {
	got := yamlValue{size: 1 + len(n.Value)}

	switch n.Tag {
	case "!!str", "!!timestamp":
		got.value = n.Value
	case "!!merge":
		got.value = n.Value
	case "!!null":
	case "!!bool":
		got.value = strings.EqualFold(n.Value, "true")
	case "!!int", "!!float":
		number, err := yamlNumber(n)
		if err != nil {
			return yamlValue{}, err
		}

		got.value = number
	default:
		return yamlValue{}, yamlAt(n, "The tag %s is not read; remove it.", n.Tag)
	}

	return got, nil
}

// yamlNumber keeps a number as written when JSON writes it the same way, and
// otherwise spells the same value in JSON.
func yamlNumber(n *yaml.Node) (json.Number, error) {
	s := n.Value

	if jsonNumber.MatchString(s) {
		return json.Number(s), nil
	}

	if yamlRadix.MatchString(s) {
		if v, ok := new(big.Int).SetString(s, 0); ok {
			return json.Number(v.String()), nil
		}
	}

	if !yamlDecimal.MatchString(s) {
		if strings.Contains(s, "_") {
			return "", yamlAt(n, "Readers disagree on %s; quote it if it is text.", s)
		}

		return "", yamlAt(n, "JSON cannot hold %s.", s)
	}

	sign, rest := "", strings.TrimPrefix(s, "+")
	if strings.HasPrefix(rest, "-") {
		sign, rest = "-", rest[1:]
	}

	// YAML 1.1 reads 007 as octal and 1.2 as seven.
	if len(rest) > 1 && rest[0] == '0' && rest[1] >= '0' && rest[1] <= '9' {
		return "", yamlAt(n, "%s has a leading zero; quote it if it is text, or remove the zero.", s)
	}

	if strings.HasPrefix(rest, ".") {
		rest = "0" + rest
	}

	// "5." and "5.e2" are 5 and 5e2.
	if whole, exponent, found := strings.Cut(rest, "."); found && (exponent == "" || exponent[0] == 'e' ||
		exponent[0] == 'E') {
		rest = whole + exponent
	}

	return json.Number(sign + rest), nil
}
