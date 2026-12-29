package devtools

import (
	"regexp"
)

// ToolCheck is what CheckTool found in a tool definition. Format is "openai",
// "anthropic", "bare" or "unknown".
type ToolCheck struct {
	Format   string
	Errors   []Message
	Warnings []Message
}

var toolName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// CheckTool looks at an LLM tool definition for what makes a model call it
// badly: a name providers reject, a missing description, a parameters schema
// that is not an object, required fields that are not declared.
func CheckTool(definition any) ToolCheck {
	out := ToolCheck{Format: "unknown"}

	def, ok := definition.(*Object)
	if !ok {
		out.Errors = append(out.Errors, message("tool_not_object"))

		return out
	}

	var name, description, parameters any

	function, hasFunction := def.value("function").(*Object)
	_, hasInput := def.Get("input_schema")

	switch {
	case def.value("type") == "function" && hasFunction:
		out.Format = "openai"
		name, description = function.value("name"), function.value("description")
		parameters = function.value("parameters")
	case hasInput:
		out.Format = "anthropic"
		name, description = def.value("name"), def.value("description")
		parameters = def.value("input_schema")
	default:
		out.Format = "bare"
		name, description = def.value("name"), def.value("description")
		parameters = def.value("parameters")
	}

	if n, ok := name.(string); !ok || !toolName.MatchString(n) {
		out.Errors = append(out.Errors, message("tool_name"))
	}

	switch d, ok := description.(string); {
	case !ok || jsTrim(d) == "":
		out.Warnings = append(out.Warnings, message("tool_no_description"))
	case utf16Len(d) < 20:
		out.Warnings = append(out.Warnings, message("tool_short"))
	}

	params, ok := parameters.(*Object)
	if !ok {
		out.Errors = append(out.Errors, message("tool_no_parameters"))

		return out
	}

	checkParameters(params, &out)

	return out
}

func checkParameters(params *Object, out *ToolCheck) {
	if params.value("type") != "object" {
		out.Errors = append(out.Errors, message("tool_root_type"))
	}

	properties, _ := params.value("properties").(*Object)

	if required, ok := params.value("required").([]any); ok {
		for _, r := range required {
			name, ok := r.(string)
			if !ok {
				name = canonical(r)
			}

			if _, declared := properties.Get(name); !declared {
				out.Errors = append(out.Errors, message("tool_undeclared", name))
			}
		}
	}

	for _, k := range properties.Keys() {
		p, ok := properties.value(k).(*Object)
		if !ok {
			out.Errors = append(out.Errors, message("tool_property", k))

			continue
		}

		typed := false

		for _, keyword := range []string{"type", "$ref", "anyOf", "oneOf", "enum"} {
			if _, ok := p.Get(keyword); ok {
				typed = true
			}
		}

		if !typed {
			out.Warnings = append(out.Warnings, message("tool_untyped", k))
		}

		if _, ok := p.value("description").(string); !ok {
			out.Warnings = append(out.Warnings, message("tool_undescribed", k))
		}
	}

	if _, ok := params.Get("additionalProperties"); !ok && out.Format == "openai" {
		out.Warnings = append(out.Warnings, message("tool_strict"))
	}
}
