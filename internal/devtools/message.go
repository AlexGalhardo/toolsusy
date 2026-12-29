// Package devtools is the logic of the developer, Brazil and LLM tools of the
// desktop app, ported from resources/js/lib/dev so both give the same results.
// It has no UI. Every function that reads text refuses more than MaxInput, and
// what a tool finds or refuses is a Message a screen can translate.
package devtools

import (
	"fmt"
)

// MaxInput is the most text one tool reads: it runs in the app's own process.
const MaxInput = 2 << 20

// Message is a finding or a refusal. Key names it, and a screen translates it;
// Args fill the %s of its text.
type Message struct {
	Key  string
	Args []string
}

// MessageError is a Message that stops a tool.
type MessageError struct{ Message Message }

// Error returns the English text of the message.
func (e *MessageError) Error() string { return e.Message.String() }

// String returns the English text, the one the web app shows.
func (m Message) String() string {
	text, ok := English[m.Key]
	if !ok {
		return m.Key
	}

	args := make([]any, len(m.Args))
	for i, a := range m.Args {
		args[i] = a
	}

	return fmt.Sprintf(text, args...)
}

func message(key string, args ...string) Message { return Message{Key: key, Args: args} }

func refuse(key string, args ...string) error { return &MessageError{Message: message(key, args...)} }

// English is the text of every Message, keyed by Message.Key.
var English = map[string]string{
	"too_large": "The input is over %s MB.",
	"not_utf8":  "The input is not valid UTF-8 text.",

	"json_end":                    "Unexpected end of JSON input",
	"json_token":                  "Unexpected token '%s'",
	"json_deep":                   "Nested too deeply",
	"json_control":                "Bad control character '%s'",
	"json_unicode_escape":         "Bad Unicode escape at '%s'",
	"json_escape":                 "Bad escaped character '%s'",
	"json_unterminated":           "Unterminated string in JSON",
	"json_expected_comma_bracket": "Expected ',' or ']' but found '%s'",
	"json_expected_comma_brace":   "Expected ',' or '}' but found '%s'",
	"json_expected_name":          "Expected a property name but found '%s'",
	"json_expected_colon":         "Expected ':' but found '%s'",
	"json_surrogate":              "Half of a surrogate pair is not a character.",

	"schema_nothing":       "no value is allowed here",
	"schema_type":          "expected %s, got %s",
	"schema_enum":          "must be one of %s",
	"schema_const":         "must equal %s",
	"schema_min_length":    "shorter than %s characters",
	"schema_max_length":    "longer than %s characters",
	"schema_pattern":       "does not match %s",
	"schema_pattern_bad":   "the pattern %s cannot be checked here",
	"schema_minimum":       "below the minimum %s",
	"schema_maximum":       "above the maximum %s",
	"schema_exclusive_min": "must be above %s",
	"schema_exclusive_max": "must be below %s",
	"schema_multiple":      "not a multiple of %s",
	"schema_min_items":     "fewer than %s items",
	"schema_max_items":     "more than %s items",
	"schema_unique":        "items are not unique",
	"schema_required":      "is required",
	"schema_not_allowed":   "is not allowed",
	"schema_any_of":        "matches none of the anyOf options",
	"schema_one_of":        "matches %s of the oneOf options, not exactly one",
	"schema_not":           "matches a schema it must not match",
	"schema_loop":          "the schema nests too deeply or refers to itself",
	"schema_ref_remote":    "only local $ref values are supported, got %s",
	"schema_ref_missing":   "$ref %s does not resolve",

	"tool_not_object":     "a tool definition is a JSON object",
	"tool_name":           "name must be 1-64 characters of letters, digits, _ or -",
	"tool_no_description": "no description: the model chooses tools by reading it",
	"tool_short":          "the description is very short; say when to use the tool and when not to",
	"tool_no_parameters":  `no parameters schema; use {"type":"object","properties":{}} for a tool with no arguments`,
	"tool_root_type":      `the parameters schema must have "type": "object" at its root`,
	"tool_undeclared":     `"%s" is required but not declared in properties`,
	"tool_property":       `property "%s" is not a schema object`,
	"tool_untyped":        `property "%s" has no type`,
	"tool_undescribed":    `property "%s" has no description`,
	"tool_strict":         `set "additionalProperties": false (required for OpenAI strict mode)`,

	"base64": "That is not valid Base64, or it does not decode to UTF-8 text.",

	"password_classes": "choose at least one character type",
	"password_short":   "the length is shorter than the character types chosen",
	"password_long":    "the length is over %s",

	"jwt_parts": "a JWT has three dot-separated parts",
	"jwt_part":  "the header or payload is not Base64URL-encoded JSON",

	"brackets": "Too many brackets are never closed to look for JSON in this text.",

	"chat_messages":  "expected an array of messages, or an object with a messages array",
	"chat_object":    "expected an object with a messages array",
	"chat_role":      "every message needs a role",
	"chat_arguments": "the arguments of tool call %s are not valid JSON",

	"data_csv_null":        "null is written as an empty cell.",
	"data_csv_missing_key": "A missing key is written as an empty cell.",
	"data_csv_nested":      "Nested values are written as JSON text.",
	"data_xml_comments":    "XML comments are not kept.",
	"data_xml_no_types":    "XML has no numbers, booleans, null or lists: reading it back gives text.",
	"data_yaml_comments":   "YAML comments are not kept.",
	"data_yaml_aliases":    "YAML aliases are written out in full.",
}
