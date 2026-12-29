package toolkit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
	"github.com/AlexGalhardo/toolsusy/internal/devtools/dataconvert"
)

// LocalTool is a pure-Go offline tool that runs in-process without an HTTP
// server or API key.
type LocalTool struct {
	Name        string
	Description string
	InputSchema map[string]any
	Run         func(ctx context.Context, rawArgs json.RawMessage) (any, *Error)
}

// JSONFormatResult is the structured output of local json-format execution.
type JSONFormatResult struct {
	Tool    string `json:"tool"`
	Output  string `json:"output"`
	Summary string `json:"summary,omitempty"`
}

// DataConvertResult is the structured output of local data-convert execution.
type DataConvertResult struct {
	Tool     string   `json:"tool"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	Output   string   `json:"output"`
	Summary  string   `json:"summary,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Formulas int      `json:"formulas,omitempty"`
}

// TokenCountResult is the structured output of local token-count execution.
type TokenCountResult struct {
	Tool       string `json:"tool"`
	Tokens     int    `json:"tokens"`
	UpperBound int    `json:"upper_bound"`
	Characters int    `json:"characters"`
	Words      int    `json:"words"`
}

var localTools = []LocalTool{
	{
		Name:        "json-format",
		Description: "Format, minify, and validate a JSON document locally without a server or API key (2 MiB input cap).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"input": map[string]any{
					"type":        "string",
					"description": "UTF-8 JSON document to validate and format (max 2 MiB).",
				},
				"indent": map[string]any{
					"type":        "integer",
					"enum":        []any{0, 2, 4},
					"default":     2,
					"description": "Indentation spaces: 2 (default), 4, or 0 for minified output.",
				},
				"sort_keys": map[string]any{
					"type":        "boolean",
					"default":     false,
					"description": "Sort object keys alphabetically.",
				},
			},
			"required":             []any{"input"},
			"additionalProperties": false,
		},
		Run: runLocalJSONFormat,
	},
	{
		Name:        "data-convert",
		Description: "Convert structured text between JSON, YAML, CSV, and XML locally without a server or API key (2 MiB input cap).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"input": map[string]any{
					"type":        "string",
					"description": "UTF-8 structured text to convert (max 2 MiB).",
				},
				"from": map[string]any{
					"type":        "string",
					"enum":        []any{"json", "yaml", "csv", "xml"},
					"description": "Source format.",
				},
				"to": map[string]any{
					"type":        "string",
					"enum":        []any{"json", "yaml", "csv", "xml"},
					"description": "Target format.",
				},
				"indent": map[string]any{
					"type":        "integer",
					"enum":        []any{0, 2, 4},
					"default":     2,
					"description": "Indentation spaces for JSON/XML output: 2 (default), 4, or 0 for minified.",
				},
				"sort_keys": map[string]any{
					"type":        "boolean",
					"default":     false,
					"description": "Sort object keys alphabetically.",
				},
				"safe_csv": map[string]any{
					"type":        "boolean",
					"default":     false,
					"description": "Prefix spreadsheet formula cells with an apostrophe when emitting CSV.",
				},
			},
			"required":             []any{"input", "from", "to"},
			"additionalProperties": false,
		},
		Run: runLocalDataConvert,
	},
	{
		Name:        "token-count",
		Description: "Estimate LLM tokens, words, and characters locally without a server or API key (2 MiB input cap).",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"input": map[string]any{
					"type":        "string",
					"description": "UTF-8 text to measure (max 2 MiB).",
				},
			},
			"required":             []any{"input"},
			"additionalProperties": false,
		},
		Run: runLocalTokenCount,
	},
}

// LocalTools returns a copy of the registered pure-Go offline tools.
func LocalTools() []LocalTool { return slices.Clone(localTools) }

// FindLocal reports whether tool name has a pure-Go local executor.
func FindLocal(name string) (LocalTool, bool) {
	for _, t := range localTools {
		if t.Name == name {
			return t, true
		}
	}

	return LocalTool{}, false
}

func decodeLocalArgs(raw json.RawMessage, dst any) *Error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return invalid("arguments are required")
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return invalid("arguments: " + err.Error())
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return invalid("arguments must be a single JSON object")
	}

	return nil
}

func checkLocalInput(input string) *Error {
	if len(input) > devtools.MaxInput {
		return &Error{
			Code:    CodeFileTooLarge,
			Message: "input exceeds the " + strconv.Itoa(devtools.MaxInput>>20) + " MiB limit for local execution",
		}
	}

	if !utf8.ValidString(input) {
		return invalid("input must be valid UTF-8 text")
	}

	return nil
}

func parseIndentMode(indent *int) (dataconvert.IndentMode, *Error) {
	if indent == nil {
		return dataconvert.Indent2Spaces, nil
	}

	switch *indent {
	case 0:
		return dataconvert.IndentMinified, nil
	case 2:
		return dataconvert.Indent2Spaces, nil
	case 4:
		return dataconvert.Indent4Spaces, nil
	default:
		return dataconvert.Indent2Spaces, invalid("indent must be 0, 2, or 4")
	}
}

func parseDataFormat(raw string) (dataconvert.Format, *Error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "json":
		return dataconvert.JSON, nil
	case "yaml", "yml":
		return dataconvert.YAML, nil
	case "csv":
		return dataconvert.CSV, nil
	case "xml":
		return dataconvert.XML, nil
	default:
		return "", invalid("format must be one of json, yaml, csv, or xml")
	}
}

func runLocalJSONFormat(ctx context.Context, rawArgs json.RawMessage) (any, *Error) {
	if err := ctx.Err(); err != nil {
		return nil, &Error{Code: CodeCancelled, Message: "the call was cancelled"}
	}

	var args struct {
		Input    *string `json:"input"`
		Indent   *int    `json:"indent"`
		SortKeys bool    `json:"sort_keys"`
	}
	if err := decodeLocalArgs(rawArgs, &args); err != nil {
		return nil, err
	}

	if args.Input == nil {
		return nil, invalid("input is required")
	}

	if err := checkLocalInput(*args.Input); err != nil {
		return nil, err
	}

	indentMode, err := parseIndentMode(args.Indent)
	if err != nil {
		return nil, err
	}

	res := dataconvert.TransformWithOptions(*args.Input, dataconvert.JSON, dataconvert.JSON, dataconvert.Options{
		Indent:   indentMode,
		SortKeys: args.SortKeys,
	})
	if !res.Valid {
		return nil, formatConvertError(res)
	}

	return JSONFormatResult{
		Tool:    "json-format",
		Output:  res.Output,
		Summary: res.Summary,
	}, nil
}

func runLocalDataConvert(ctx context.Context, rawArgs json.RawMessage) (any, *Error) {
	if err := ctx.Err(); err != nil {
		return nil, &Error{Code: CodeCancelled, Message: "the call was cancelled"}
	}

	var args struct {
		Input    *string `json:"input"`
		From     string  `json:"from"`
		To       string  `json:"to"`
		Indent   *int    `json:"indent"`
		SortKeys bool    `json:"sort_keys"`
		SafeCSV  bool    `json:"safe_csv"`
	}
	if err := decodeLocalArgs(rawArgs, &args); err != nil {
		return nil, err
	}

	if args.Input == nil {
		return nil, invalid("input is required")
	}

	if err := checkLocalInput(*args.Input); err != nil {
		return nil, err
	}

	from, err := parseDataFormat(args.From)
	if err != nil {
		return nil, err
	}

	to, err := parseDataFormat(args.To)
	if err != nil {
		return nil, err
	}

	indentMode, err := parseIndentMode(args.Indent)
	if err != nil {
		return nil, err
	}

	res := dataconvert.TransformWithOptions(*args.Input, from, to, dataconvert.Options{
		Indent:   indentMode,
		SortKeys: args.SortKeys,
		SafeCSV:  args.SafeCSV,
	})
	if !res.Valid {
		return nil, formatConvertError(res)
	}

	warnings := make([]string, 0, len(res.Warnings))
	for _, w := range res.Warnings {
		warnings = append(warnings, w.String())
	}

	return DataConvertResult{
		Tool:     "data-convert",
		From:     strings.ToLower(string(from)),
		To:       strings.ToLower(string(to)),
		Output:   res.Output,
		Summary:  res.Summary,
		Warnings: warnings,
		Formulas: res.Formulas,
	}, nil
}

func runLocalTokenCount(ctx context.Context, rawArgs json.RawMessage) (any, *Error) {
	if err := ctx.Err(); err != nil {
		return nil, &Error{Code: CodeCancelled, Message: "the call was cancelled"}
	}

	var args struct {
		Input *string `json:"input"`
	}
	if err := decodeLocalArgs(rawArgs, &args); err != nil {
		return nil, err
	}

	if args.Input == nil {
		return nil, invalid("input is required")
	}

	if err := checkLocalInput(*args.Input); err != nil {
		return nil, err
	}

	st := devtools.Stats(*args.Input)

	return TokenCountResult{
		Tool:       "token-count",
		Tokens:     st.Tokens,
		UpperBound: st.UpperBound,
		Characters: st.Characters,
		Words:      st.Words,
	}, nil
}

func formatConvertError(res dataconvert.Result) *Error {
	msg := strings.TrimSpace(res.Detail)
	if msg == "" {
		msg = strings.TrimSpace(res.Summary)
	}

	if msg == "" {
		msg = "could not convert input"
	}

	if res.Line > 0 {
		msg = fmt.Sprintf("line %d, column %d: %s", res.Line, res.Column, msg)
	}

	return invalid(msg)
}
