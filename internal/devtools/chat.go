package devtools

import (
	"strings"
)

func textOf(content any) string {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		var b strings.Builder

		for _, part := range v {
			if p, ok := part.(*Object); ok {
				if t, ok := p.value("text").(string); ok {
					b.WriteString(t)
				}
			}
		}

		return b.String()
	}

	return ""
}

// copyKey sets out's key to what from holds under name; an absent value stays
// absent.
func copyKey(out *Object, key string, from *Object, name string) {
	if v, ok := from.Get(name); ok {
		out.set(key, v)
	}
}

func messageList(input any) ([]any, bool) {
	if list, ok := input.([]any); ok {
		return list, true
	}

	o, _ := input.(*Object)
	list, ok := o.value("messages").([]any)

	return list, ok
}

func roleOf(item any) (*Object, string, error) {
	m, ok := item.(*Object)
	if !ok {
		return nil, "", refuse("chat_role")
	}

	role, ok := m.value("role").(string)
	if !ok {
		return nil, "", refuse("chat_role")
	}

	return m, role, nil
}

// OpenAIToAnthropic converts a parsed Chat Completions message list into the
// shape of the Messages API: the system prompt moves out of the list, assistant
// tool calls become tool_use blocks and tool replies become tool_result blocks.
func OpenAIToAnthropic(input any) (any, error) {
	list, ok := messageList(input)
	if !ok {
		return nil, refuse("chat_messages")
	}

	var system []string

	messages := []any{}
	// The Messages API wants roles to alternate; consecutive tool results are
	// one user turn.
	push := func(role string, blocks []any) {
		if n := len(messages); n > 0 {
			if last, ok := messages[n-1].(*Object); ok && last.value("role") == role {
				content, _ := last.value("content").([]any)
				last.set("content", append(content, blocks...))

				return
			}
		}

		messages = append(messages, newObject("role", role, "content", blocks))
	}

	for _, item := range list {
		m, role, err := roleOf(item)
		if err != nil {
			return nil, err
		}

		switch role {
		case "system", "developer":
			system = append(system, textOf(m.value("content")))
		case "tool":
			result := newObject("type", "tool_result")
			copyKey(result, "tool_use_id", m, "tool_call_id")
			result.set("content", textOf(m.value("content")))
			push("user", []any{result})
		case "assistant":
			blocks, err := assistantBlocks(m)
			if err != nil {
				return nil, err
			}

			push("assistant", blocks)
		default:
			push("user", []any{newObject("type", "text", "text", textOf(m.value("content")))})
		}
	}

	out := newObject()
	if len(system) > 0 {
		out.set("system", strings.Join(system, "\n\n"))
	}

	out.set("messages", messages)

	return out, nil
}

func assistantBlocks(m *Object) ([]any, error) {
	blocks := []any{}

	if t := textOf(m.value("content")); t != "" {
		blocks = append(blocks, newObject("type", "text", "text", t))
	}

	calls, _ := m.value("tool_calls").([]any)

	for _, c := range calls {
		call, _ := c.(*Object)
		function, _ := call.value("function").(*Object)

		arguments, ok := function.value("arguments").(string)
		if !ok {
			arguments = "{}"
		}

		args, err := ParseJSON(arguments)
		if err != nil {
			id, ok := call.value("id").(string)
			if !ok {
				id = "undefined"
			}

			return nil, refuse("chat_arguments", id)
		}

		block := newObject("type", "tool_use")
		copyKey(block, "id", call, "id")
		copyKey(block, "name", function, "name")
		block.set("input", args)
		blocks = append(blocks, block)
	}

	return blocks, nil
}

// AnthropicToOpenAI is the reverse of OpenAIToAnthropic.
func AnthropicToOpenAI(input any) (any, error) {
	in, _ := input.(*Object)

	list, ok := in.value("messages").([]any)
	if !ok {
		return nil, refuse("chat_object")
	}

	out := []any{}
	if system := textOf(in.value("system")); system != "" {
		out = append(out, newObject("role", "system", "content", system))
	}

	for _, item := range list {
		m, role, err := roleOf(item)
		if err != nil {
			return nil, err
		}

		if content, ok := m.value("content").(string); ok {
			out = append(out, newObject("role", role, "content", content))

			continue
		}

		out = appendBlocks(out, role, m)
	}

	return out, nil
}

// appendBlocks turns one message of content blocks into the messages OpenAI
// spells it as.
func appendBlocks(out []any, role string, m *Object) []any {
	content, _ := m.value("content").([]any)

	var (
		text    strings.Builder
		calls   []any
		results int
	)

	for _, c := range content {
		b, ok := c.(*Object)
		if !ok {
			continue
		}

		switch b.value("type") {
		case "text":
			switch t := b.value("text").(type) {
			case string:
				text.WriteString(t)
			case nil:
			default:
				text.WriteString(Stringify(t, 0))
			}
		case "tool_result":
			results++

			reply := newObject("role", "tool")
			copyKey(reply, "tool_call_id", b, "tool_use_id")
			reply.set("content", textOf(b.value("content")))
			out = append(out, reply)
		case "tool_use":
			input := b.value("input")
			if input == nil {
				input = newObject()
			}

			function := newObject()
			copyKey(function, "name", b, "name")
			function.set("arguments", Stringify(input, 0))

			call := newObject()
			copyKey(call, "id", b, "id")
			call.set("type", "function")
			call.set("function", function)
			calls = append(calls, call)
		}
	}

	if text.Len() == 0 && len(calls) == 0 && results > 0 {
		return out
	}

	var said any
	if text.Len() > 0 {
		said = text.String()
	}

	reply := newObject("role", role, "content", said)
	if len(calls) > 0 {
		reply.set("tool_calls", calls)
	}

	return append(out, reply)
}
