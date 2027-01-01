package desktopui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// markdownPreviewView renders live visual Markdown (headings, checklists,
// bullet/numbered lists, blockquotes, fenced code blocks, tables, horizontal
// rules, bold/italic/bold-italic/code/strikethrough/links, #tags, and
// [[wikilinks]]) in a clean document pane similar to markdownlivepreview.com.
func markdownPreviewView(raw string) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(16, 18),
		s.Radius(10),
		s.Background(colorSide),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.Gap(10),
	).Children(func() {
		if strings.TrimSpace(raw) == "" {
			ui.Text("Start typing Markdown to see the live formatted preview.").
				Style(s.FontSize(13), s.TextColor(colorDim))
			return
		}

		for i := 0; i < len(lines); {
			line := lines[i]
			trimmed := strings.TrimSpace(line)

			if trimmed == "" {
				i++
				continue
			}

			// Fenced code block (``` or ~~~).
			if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
				fence := trimmed[:3]
				lang := strings.TrimSpace(strings.TrimPrefix(trimmed, fence))
				i++
				var codeLines []string
				for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence) {
					codeLines = append(codeLines, lines[i])
					i++
				}
				if i < len(lines) {
					i++
				}
				renderMarkdownCodeBlock(lang, strings.Join(codeLines, "\n"))
				continue
			}

			// Horizontal rule.
			if isMarkdownHR(trimmed) {
				ui.Box().Style(s.Width(s.Fill), s.Padding(4, 0)).Children(func() {
					ui.Divider().Style(s.Background(colorLine))
				})
				i++
				continue
			}

			// ATX Heading (# .. ######).
			if level, text := parseMarkdownHeading(trimmed); level > 0 {
				renderMarkdownHeading(level, text)
				i++
				continue
			}

			// Blockquote (> ...).
			if strings.HasPrefix(trimmed, ">") {
				var quoteLines []string
				for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
					q := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">"))
					quoteLines = append(quoteLines, q)
					i++
				}
				renderMarkdownBlockquote(strings.Join(quoteLines, " "))
				continue
			}

			// Pipe table (| a | b | followed by | --- | --- |).
			if strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && isMarkdownTableSep(lines[i+1]) {
				header := splitMarkdownTableRow(line)
				i += 2
				var rows [][]string
				for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
					rows = append(rows, splitMarkdownTableRow(lines[i]))
					i++
				}
				renderMarkdownTable(header, rows)
				continue
			}

			// Task list / unordered list / ordered list.
			if kind, marker, text := parseMarkdownListLine(trimmed); kind != "" {
				renderMarkdownListItem(kind, marker, text)
				i++
				continue
			}

			// Paragraph: gather consecutive plain lines.
			var para []string
			for i < len(lines) {
				cur := strings.TrimSpace(lines[i])
				if cur == "" || strings.HasPrefix(cur, "```") || strings.HasPrefix(cur, "~~~") ||
					isMarkdownBlockStart(cur) ||
					(strings.HasPrefix(cur, "|") && i+1 < len(lines) && isMarkdownTableSep(lines[i+1])) {
					break
				}
				para = append(para, cur)
				i++
			}
			renderMarkdownInline(strings.Join(para, " "), 14, colorText)
		}
	})
}

func isMarkdownBlockStart(trimmed string) bool {
	if strings.HasPrefix(trimmed, ">") || isMarkdownHR(trimmed) {
		return true
	}
	if level, _ := parseMarkdownHeading(trimmed); level > 0 {
		return true
	}
	kind, _, _ := parseMarkdownListLine(trimmed)
	return kind != ""
}

func renderMarkdownHeading(level int, text string) {
	sizes := [...]float32{24, 19, 16, 15, 14, 13}
	size := sizes[min(level-1, len(sizes)-1)]
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(6, 0, 2, 0)).Children(func() {
		ui.Text(stripInlineMarkers(text)).Selectable().Style(
			s.FontSize(size),
			s.FontWeight(s.Bold),
			s.TextColor(colorText),
		)
		if level <= 2 {
			ui.Divider().Style(s.Background(colorLine))
		}
	})
}

func renderMarkdownCodeBlock(lang, code string) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Radius(8),
		s.Background(colorBg),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.Gap(6),
	).Children(func() {
		if lang != "" {
			ui.Text(strings.ToUpper(lang)).
				Style(styleMono, s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(colorDim))
		}
		ui.Text(code).Selectable().Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.LineHeight(1.45))
	})
}

func renderMarkdownBlockquote(text string) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Padding(8, 12),
		s.Background(colorRaised),
		s.BorderWidth(0, 0, 0, 3),
		s.BorderColor(colorAccent),
		s.Radius(4),
	).Children(func() {
		renderMarkdownInline(text, 13, colorMuted)
	})
}

func renderMarkdownListItem(kind, marker, text string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start), s.Padding(1, 0, 1, 6)).Children(func() {
		switch kind {
		case "check-done":
			ui.Box().Style(
				s.Padding(1, 5),
				s.Radius(4),
				s.Background(colorAccentSoft),
				s.BorderWidth(1),
				s.BorderColor(colorAccent),
				s.NoShrink(true),
			).Children(func() {
				ui.Text("✓").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colorAccent))
			})
			ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				renderMarkdownInlineStriked(text, 14, colorMuted)
			})
		case "check-open":
			ui.Box().Style(
				s.Padding(1, 5),
				s.Radius(4),
				s.Background(colorBg),
				s.BorderWidth(1),
				s.BorderColor(colorLine),
				s.NoShrink(true),
			).Children(func() {
				ui.Text(" ").Style(s.FontSize(11), s.TextColor(colorDim))
			})
			ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				renderMarkdownInline(text, 14, colorText)
			})
		default:
			ui.Text(marker).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorAccent), s.NoShrink(true))
			ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				renderMarkdownInline(text, 14, colorText)
			})
		}
	})
}

func renderMarkdownTable(header []string, rows [][]string) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(6),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.Background(colorBg),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(6, 10),
			s.Gap(12),
			s.Background(colorRaised),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(colorLine),
		).Children(func() {
			for _, h := range header {
				ui.Text(stripInlineMarkers(h)).Style(
					s.Grow(1),
					s.MinWidth(0),
					s.FontSize(12),
					s.FontWeight(s.Semibold),
					s.TextColor(colorText),
				)
			}
		})
		for rowIdx, row := range rows {
			rowStyle := []s.Attr{
				s.Width(s.Fill),
				s.Padding(6, 10),
				s.Gap(12),
			}
			if rowIdx < len(rows)-1 {
				rowStyle = append(rowStyle, s.BorderWidth(0, 0, 1, 0), s.BorderColor(colorLine))
			}
			ui.Row().Style(rowStyle...).Children(func() {
				for idx := range header {
					cell := ""
					if idx < len(row) {
						cell = row[idx]
					}
					ui.Text(stripInlineMarkers(cell)).Selectable().Style(
						s.Grow(1),
						s.MinWidth(0),
						s.FontSize(13),
						s.TextColor(colorText),
					)
				}
			})
		}
	})
}

type mdSpanKind uint8

const (
	mdPlain mdSpanKind = iota
	mdBold
	mdItalic
	mdBoldItalic
	mdCode
	mdStrike
	mdLink
	mdWikilink
	mdTag
)

type mdSpan struct {
	kind mdSpanKind
	text string
	url  string
}

func renderMarkdownInline(text string, fontSize float32, baseColor s.Color) {
	renderMarkdownInlineStyled(text, fontSize, baseColor, false)
}

func renderMarkdownInlineStriked(text string, fontSize float32, baseColor s.Color) {
	renderMarkdownInlineStyled(text, fontSize, baseColor, true)
}

func renderMarkdownInlineStyled(text string, fontSize float32, baseColor s.Color, strikeAll bool) {
	spans := parseMarkdownInlineSpans(text)
	ui.RichText(func() {
		for _, sp := range spans {
			switch sp.kind {
			case mdBold:
				ui.Text(sp.text).Style(
					s.FontSize(fontSize),
					s.FontWeight(s.Bold),
					s.TextColor(baseColor),
					s.Strikethrough(strikeAll),
				)
			case mdItalic:
				ui.Text(sp.text).Style(
					s.FontSize(fontSize),
					s.Italic(true),
					s.TextColor(baseColor),
					s.Strikethrough(strikeAll),
				)
			case mdBoldItalic:
				ui.Text(sp.text).Style(
					s.FontSize(fontSize),
					s.FontWeight(s.Bold),
					s.Italic(true),
					s.TextColor(baseColor),
					s.Strikethrough(strikeAll),
				)
			case mdCode:
				ui.Text(sp.text).Style(
					styleMono,
					s.FontSize(fontSize-1),
					s.TextColor(colorAccent),
					s.Background(colorBg),
					s.Padding(1, 5),
					s.Radius(4),
					s.Margin(0, 2),
				)
			case mdStrike:
				ui.Text(sp.text).Style(
					s.FontSize(fontSize),
					s.TextColor(colorDim),
					s.Strikethrough(true),
				)
			case mdLink:
				ui.Text(sp.text).Style(
					s.FontSize(fontSize),
					s.FontWeight(s.Semibold),
					s.TextColor(colorAccent),
					s.Underline(true),
				)
			case mdWikilink:
				ui.Text(sp.text).Style(
					s.FontSize(fontSize),
					s.FontWeight(s.Semibold),
					s.TextColor(colorAccent),
					s.Background(colorAccentSoft),
					s.Padding(1, 5),
					s.Radius(4),
					s.Margin(0, 2),
				)
			case mdTag:
				ui.Text(sp.text).Style(
					s.FontSize(fontSize-1),
					s.FontWeight(s.Semibold),
					s.TextColor(colorAccent),
					s.Background(colorAccentSoft),
					s.Padding(1, 6),
					s.Radius(999),
					s.Margin(0, 2),
				)
			default:
				ui.Text(sp.text).Style(
					s.FontSize(fontSize),
					s.TextColor(baseColor),
					s.Strikethrough(strikeAll),
				)
			}
		}
	}).Style(s.LineHeight(1.5))
}

func parseMarkdownInlineSpans(src string) []mdSpan {
	var out []mdSpan
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			out = append(out, mdSpan{kind: mdPlain, text: plain.String()})
			plain.Reset()
		}
	}

	for i := 0; i < len(src); {
		rest := src[i:]
		// [[Wikilink]]
		if strings.HasPrefix(rest, "[[") {
			if end := strings.Index(rest[2:], "]]"); end > 0 {
				flush()
				out = append(out, mdSpan{kind: mdWikilink, text: rest[2 : 2+end]})
				i += 4 + end
				continue
			}
		}
		// ***bold italic***
		if strings.HasPrefix(rest, "***") {
			if end := strings.Index(rest[3:], "***"); end > 0 {
				flush()
				out = append(out, mdSpan{kind: mdBoldItalic, text: rest[3 : 3+end]})
				i += 6 + end
				continue
			}
		}
		// **bold** or __bold__
		if strings.HasPrefix(rest, "**") || strings.HasPrefix(rest, "__") {
			delim := rest[:2]
			if end := strings.Index(rest[2:], delim); end > 0 {
				flush()
				out = append(out, mdSpan{kind: mdBold, text: rest[2 : 2+end]})
				i += 4 + end
				continue
			}
		}
		// ~~strike~~
		if strings.HasPrefix(rest, "~~") {
			if end := strings.Index(rest[2:], "~~"); end > 0 {
				flush()
				out = append(out, mdSpan{kind: mdStrike, text: rest[2 : 2+end]})
				i += 4 + end
				continue
			}
		}
		// `code`
		if rest[0] == '`' {
			if end := strings.IndexByte(rest[1:], '`'); end > 0 {
				flush()
				out = append(out, mdSpan{kind: mdCode, text: rest[1 : 1+end]})
				i += 2 + end
				continue
			}
		}
		// [label](url)
		if rest[0] == '[' {
			if closeBracket := strings.IndexByte(rest, ']'); closeBracket > 1 &&
				closeBracket+1 < len(rest) && rest[closeBracket+1] == '(' {
				if closeParen := strings.IndexByte(rest[closeBracket+2:], ')'); closeParen >= 0 {
					flush()
					out = append(out, mdSpan{
						kind: mdLink,
						text: rest[1:closeBracket],
						url:  rest[closeBracket+2 : closeBracket+2+closeParen],
					})
					i += closeBracket + 3 + closeParen
					continue
				}
			}
		}
		// *italic*
		if rest[0] == '*' && !strings.HasPrefix(rest, "**") {
			if end := strings.IndexByte(rest[1:], '*'); end > 0 {
				flush()
				out = append(out, mdSpan{kind: mdItalic, text: rest[1 : 1+end]})
				i += 2 + end
				continue
			}
		}
		// _italic_ (only at word boundary so snake_case stays plain)
		if rest[0] == '_' && !strings.HasPrefix(rest, "__") && (i == 0 || src[i-1] == ' ' || src[i-1] == '\t') {
			if end := strings.IndexByte(rest[1:], '_'); end > 0 {
				flush()
				out = append(out, mdSpan{kind: mdItalic, text: rest[1 : 1+end]})
				i += 2 + end
				continue
			}
		}
		// #tag (word boundary)
		if rest[0] == '#' && (i == 0 || src[i-1] == ' ' || src[i-1] == '\t') {
			j := 1
			for j < len(rest) && isTagByte(rest[j]) {
				j++
			}
			if j > 1 {
				flush()
				out = append(out, mdSpan{kind: mdTag, text: rest[:j]})
				i += j
				continue
			}
		}
		plain.WriteByte(src[i])
		i++
	}
	flush()
	if len(out) == 0 {
		out = append(out, mdSpan{kind: mdPlain, text: ""})
	}
	return out
}

func isTagByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

func parseMarkdownHeading(trimmed string) (int, string) {
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' && level < 6 {
		level++
	}
	if level > 0 && level < len(trimmed) && trimmed[level] == ' ' {
		return level, strings.TrimSpace(trimmed[level+1:])
	}
	return 0, ""
}

func isMarkdownHR(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	ch := trimmed[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for i := range len(trimmed) {
		if trimmed[i] == ch {
			count++
		} else if trimmed[i] != ' ' {
			return false
		}
	}
	return count >= 3
}

func parseMarkdownListLine(trimmed string) (kind, marker, text string) {
	switch {
	case strings.HasPrefix(trimmed, "- [x] ") || strings.HasPrefix(trimmed, "- [X] "):
		return "check-done", "✓", strings.TrimSpace(trimmed[6:])
	case strings.HasPrefix(trimmed, "- [ ] "):
		return "check-open", "○", strings.TrimSpace(trimmed[6:])
	case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ "):
		return "ul", "•", strings.TrimSpace(trimmed[2:])
	}
	if dot := strings.Index(trimmed, ". "); dot > 0 && dot <= 3 {
		if _, err := strconv.Atoi(trimmed[:dot]); err == nil {
			return "ol", trimmed[:dot+1], strings.TrimSpace(trimmed[dot+2:])
		}
	}
	return "", "", ""
}

func isMarkdownTableSep(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "|") && strings.Contains(t, "---")
}

func splitMarkdownTableRow(line string) []string {
	t := strings.Trim(strings.TrimSpace(line), "|")
	parts := strings.Split(t, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func stripInlineMarkers(src string) string {
	var b strings.Builder
	for _, sp := range parseMarkdownInlineSpans(src) {
		b.WriteString(sp.text)
	}
	return b.String()
}
