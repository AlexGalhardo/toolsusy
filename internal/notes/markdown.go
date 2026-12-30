// Package notes provides an Obsidian-style Markdown notes vault with safe GFM
// rendering, #tags extraction, [[wikilinks]] & backlinks, and SQLite persistence.
package notes

import (
	"html"
	"regexp"
	"slices"
	"strings"
)

var (
	reTag      = regexp.MustCompile(`(?:^|[\s(])#([A-Za-z0-9][A-Za-z0-9_/-]{0,48})`)
	reWikilink = regexp.MustCompile(`\[\[([^\]|#]+)(?:#[^\]|]+)?(?:\|([^\]]+))?\]\]`)
	reCodeSpan = regexp.MustCompile("`([^`\n]+)`")
	reBold     = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reItalic   = regexp.MustCompile(`\*([^*\n]+)\*`)
	reStrike   = regexp.MustCompile(`~~([^~\n]+)~~`)
	reMDLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
)

// ExtractTags returns sorted, deduplicated lowercase #tags found outside fenced code blocks.
func ExtractTags(md string) []string {
	stripped := stripFencedCode(md)
	seen := make(map[string]struct{})
	var out []string
	for _, m := range reTag.FindAllStringSubmatch(stripped, -1) {
		tag := strings.ToLower(strings.TrimSpace(m[1]))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; !ok {
			seen[tag] = struct{}{}
			out = append(out, tag)
		}
	}
	slices.Sort(out)
	return out
}

// ExtractWikilinks returns deduplicated [[Target]] note titles referenced in md.
func ExtractWikilinks(md string) []string {
	stripped := stripFencedCode(md)
	seen := make(map[string]struct{})
	var out []string
	for _, m := range reWikilink.FindAllStringSubmatch(stripped, -1) {
		target := strings.TrimSpace(m[1])
		if target == "" {
			continue
		}
		key := strings.ToLower(target)
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			out = append(out, target)
		}
	}
	return out
}

// WordStats returns word count and rune count for md.
func WordStats(md string) (words, chars int) {
	return len(strings.Fields(md)), len([]rune(md))
}

func stripFencedCode(md string) string {
	var b strings.Builder
	inFence := false
	for line := range strings.SplitSeq(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if !inFence {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// RenderMarkdownHTML renders GFM-subset Markdown to XSS-safe HTML. Every input
// character is HTML-escaped before allowlisted inline formatting is applied.
func RenderMarkdownHTML(md string) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out strings.Builder

	inCode := false
	inList := false
	listTag := ""

	closeList := func() {
		if inList {
			out.WriteString("</" + listTag + ">\n")
			inList = false
			listTag = ""
		}
	}

	for i := 0; i < len(lines); i++ {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)

		if strings.HasPrefix(trimmed, "```") {
			closeList()
			if !inCode {
				lang := html.EscapeString(strings.TrimSpace(strings.TrimPrefix(trimmed, "```")))
				if lang != "" {
					out.WriteString(`<pre><code class="language-` + lang + `">`)
				} else {
					out.WriteString(`<pre><code>`)
				}
				inCode = true
			} else {
				out.WriteString("</code></pre>\n")
				inCode = false
			}
			continue
		}
		if inCode {
			out.WriteString(html.EscapeString(raw))
			out.WriteByte('\n')
			continue
		}

		if trimmed == "" {
			closeList()
			continue
		}

		// Horizontal rule.
		if trimmed == "---" || trimmed == "***" || trimmed == "___" {
			closeList()
			out.WriteString("<hr/>\n")
			continue
		}

		// Headings #..######.
		if strings.HasPrefix(trimmed, "#") {
			level := 0
			for level < len(trimmed) && level < 6 && trimmed[level] == '#' {
				level++
			}
			if level > 0 && level < len(trimmed) && trimmed[level] == ' ' {
				closeList()
				tag := "h" + string(rune('0'+level))
				out.WriteString(
					"<" + tag + ">" + renderInline(strings.TrimSpace(trimmed[level+1:])) + "</" + tag + ">\n",
				)
				continue
			}
		}

		// Blockquote / callout.
		if strings.HasPrefix(trimmed, ">") {
			closeList()
			body := strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
			out.WriteString("<blockquote>" + renderInline(body) + "</blockquote>\n")
			continue
		}

		// GFM Pipe Table (header + separator row).
		if strings.Contains(trimmed, "|") && i+1 < len(lines) && isTableSep(lines[i+1]) {
			closeList()
			headers := splitTableRow(trimmed)
			out.WriteString("<table><thead><tr>")
			for _, h := range headers {
				out.WriteString("<th>" + renderInline(h) + "</th>")
			}
			out.WriteString("</tr></thead><tbody>")
			i++ // skip separator
			for i+1 < len(lines) && strings.Contains(strings.TrimSpace(lines[i+1]), "|") {
				i++
				cells := splitTableRow(strings.TrimSpace(lines[i]))
				out.WriteString("<tr>")
				for _, cell := range cells {
					out.WriteString("<td>" + renderInline(cell) + "</td>")
				}
				out.WriteString("</tr>")
			}
			out.WriteString("</tbody></table>\n")
			continue
		}

		// Task list / unordered list.
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			if !inList || listTag != "ul" {
				closeList()
				out.WriteString("<ul>\n")
				inList = true
				listTag = "ul"
			}
			item := strings.TrimSpace(trimmed[2:])
			switch {
			case strings.HasPrefix(item, "[x] ") || strings.HasPrefix(item, "[X] "):
				out.WriteString(
					`<li class="task done"><input type="checkbox" checked disabled/> ` + renderInline(
						item[4:],
					) + "</li>\n",
				)
			case strings.HasPrefix(item, "[ ] "):
				out.WriteString(
					`<li class="task"><input type="checkbox" disabled/> ` + renderInline(item[4:]) + "</li>\n",
				)
			default:
				out.WriteString("<li>" + renderInline(item) + "</li>\n")
			}
			continue
		}

		// Ordered list (e.g. "1. item").
		if idx := strings.Index(trimmed, ". "); idx > 0 && idx <= 3 && isAllDigits(trimmed[:idx]) {
			if !inList || listTag != "ol" {
				closeList()
				out.WriteString("<ol>\n")
				inList = true
				listTag = "ol"
			}
			out.WriteString("<li>" + renderInline(strings.TrimSpace(trimmed[idx+2:])) + "</li>\n")
			continue
		}

		closeList()
		out.WriteString("<p>" + renderInline(trimmed) + "</p>\n")
	}

	if inCode {
		out.WriteString("</code></pre>\n")
	}
	closeList()
	return out.String()
}

func renderInline(s string) string {
	escaped := html.EscapeString(s)

	// Inline code first, protecting contents with placeholders.
	var codes []string
	escaped = reCodeSpan.ReplaceAllStringFunc(escaped, func(m string) string {
		inner := m[1 : len(m)-1]
		idx := len(codes)
		codes = append(codes, "<code>"+inner+"</code>")
		return "\x00CODE" + string(rune('A'+idx%26)) + "\x00"
	})

	// [[wikilinks]] -> clickable data-wikilink links.
	escaped = reWikilink.ReplaceAllStringFunc(escaped, func(m string) string {
		sub := reWikilink.FindStringSubmatch(m)
		target := strings.TrimSpace(sub[1])
		label := target
		if len(sub) > 2 && strings.TrimSpace(sub[2]) != "" {
			label = strings.TrimSpace(sub[2])
		}
		return `<a href="#note" class="wikilink" data-wikilink="` + target + `">` + label + `</a>`
	})

	// [text](url) with strict protocol allowlist (blocks javascript: / data: XSS).
	escaped = reMDLink.ReplaceAllStringFunc(escaped, func(m string) string {
		sub := reMDLink.FindStringSubmatch(m)
		label, rawURL := sub[1], sub[2]
		lower := strings.ToLower(strings.TrimSpace(rawURL))
		if !strings.HasPrefix(lower, "https://") &&
			!strings.HasPrefix(lower, "http://") &&
			!strings.HasPrefix(lower, "mailto:") {
			return label
		}
		return `<a href="` + rawURL + `" target="_blank" rel="noopener noreferrer">` + label + `</a>`
	})

	escaped = reBold.ReplaceAllString(escaped, "<strong>$1</strong>")
	escaped = reItalic.ReplaceAllString(escaped, "<em>$1</em>")
	escaped = reStrike.ReplaceAllString(escaped, "<del>$1</del>")

	for i, codeHTML := range codes {
		token := "\x00CODE" + string(rune('A'+i%26)) + "\x00"
		escaped = strings.Replace(escaped, token, codeHTML, 1)
	}
	return escaped
}

func isTableSep(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "-") || !strings.Contains(trimmed, "|") {
		return false
	}
	for _, r := range trimmed {
		if r != '|' && r != '-' && r != ':' && r != ' ' && r != '\t' {
			return false
		}
	}
	return true
}

func splitTableRow(line string) []string {
	s := strings.Trim(strings.TrimSpace(line), "|")
	parts := strings.Split(s, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
