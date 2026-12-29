package desktopui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/transylo/internal/detect"
	"github.com/AlexGalhardo/transylo/internal/devtools"
)

// maxDropped bounds the files one drop is read from.
const maxDropped = 64

// droppedKind is what a dropped file is, as far as suggesting tools goes.
type droppedKind struct {
	// kind is zero for a file no magic bytes name.
	kind detect.Kind
	// text says the file is UTF-8 text small enough for the text tools, and
	// format which structured text it is, empty for any other.
	text           bool
	format         DataFormat
	chat           bool
	anthropic, jwt bool
	small          bool
}

type homeDrop struct {
	paths []string
	kinds []droppedKind
	err   error
}

// sniffDropped reads what a dropped file is from its bytes. The extension only
// tells CSV and YAML, which no bytes do, apart from other text.
func sniffDropped(path string) (droppedKind, error) {
	f, size, err := openDevFile(path)
	if err != nil {
		return droppedKind{}, err
	}
	defer func() { _ = f.Close() }()

	out := droppedKind{small: size <= devtools.MaxInput}

	if kind, err := detect.Of(f); err == nil {
		out.kind = kind

		return out, nil
	}

	if !out.small {
		return out, nil
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return droppedKind{}, err
	}

	data, err := io.ReadAll(io.LimitReader(f, devtools.MaxInput))
	if err != nil {
		return droppedKind{}, err
	}

	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return out, nil
	}

	out.text = true
	sniffText(&out, strings.TrimSpace(strings.TrimPrefix(string(data), "\uFEFF")), strings.ToLower(filepath.Ext(path)))

	return out, nil
}

func sniffText(out *droppedKind, text, extension string) {
	switch {
	case (strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")) && json.Valid([]byte(text)):
		out.format = DataJSON

		var chat struct {
			System   json.RawMessage `json:"system"`
			Messages []struct {
				Role string `json:"role"`
			} `json:"messages"`
		}

		var list []struct {
			Role string `json:"role"`
		}

		switch {
		case json.Unmarshal([]byte(text), &chat) == nil && len(chat.Messages) > 0 && chat.Messages[0].Role != "":
			out.chat, out.anthropic = true, chat.System != nil
		case json.Unmarshal([]byte(text), &list) == nil && len(list) > 0 && list[0].Role != "":
			out.chat = true
		}
	case strings.HasPrefix(text, "<"):
		out.format = DataXML
	case extension == ".csv":
		out.format = DataCSV
	case extension == ".yaml" || extension == ".yml":
		out.format = DataYAML
	case strings.HasPrefix(text, "eyJ"):
		_, err := devtools.DecodeJWT(text)
		out.jwt = err == nil
	}
}

// catalogAliases are the names the catalogue gives a detected extension.
var catalogAliases = map[string]string{"jpg": "jpeg", "tiff": "tif", "gz": "gzip"}

// reads reports whether a tool reads the file, for every tool of the catalogue.
func (a *App) reads(entry ToolEntry, d droppedKind) bool {
	switch entry.Name {
	case "hash":
		return true
	case "base64":
		return d.small
	case "diff", "token-count", "llm-clean":
		return d.text
	case "json-format", "json-schema":
		return d.format == DataJSON
	case "data-convert":
		return d.format != ""
	case "chat-template":
		return d.chat
	case "jwt-decode":
		return d.jwt
	}

	if entry.Client || d.kind.MIME == "" {
		return false
	}

	if spec, ok := toolSpecs[entry.Name]; ok && spec.max == 0 {
		return false
	}

	// A tool that is not registered for want of an engine, or whose engine
	// reads nothing here, is judged by what the catalogue says it takes.
	if accepter, ok := a.backend.work.accepter(entry.Name); ok && len(accepter.Accepted()) > 0 {
		return slices.Contains(accepter.Accepted(), d.kind.MIME)
	}

	extension := strings.TrimPrefix(d.kind.Extension, ".")

	return slices.ContainsFunc(entry.In, func(in string) bool {
		return strings.EqualFold(in, extension) || strings.EqualFold(in, catalogAliases[extension])
	})
}

// fileLimit is the most files a tool takes at once.
func fileLimit(name string) int {
	switch name {
	case toolImageConvert, toolPDFMerge, toolVideoCompress:
		return maxDropped
	case "diff":
		return 2
	}

	if spec, ok := toolSpecs[name]; ok {
		return spec.max
	}

	return 1
}

// suggestions are the tools that read every dropped file: the ones made for
// their type first, the ones that read any file last.
func (a *App) suggestions(drop homeDrop) []ToolEntry {
	var out, generic []ToolEntry

	for i := range a.catalog {
		entry := a.catalog[i]
		if len(drop.kinds) == 0 || len(drop.kinds) > fileLimit(entry.Name) ||
			slices.ContainsFunc(drop.kinds, func(d droppedKind) bool { return !a.reads(entry, d) }) {
			continue
		}

		switch {
		case entry.Name == "hash" || entry.Name == "base64":
			generic = append(generic, entry)
		case ownScreens[entry.Name] != "" || entry.Name == "data-convert" || entry.Name == "jwt-decode":
			out = append([]ToolEntry{entry}, out...)
		default:
			out = append(out, entry)
		}
	}

	return append(out, generic...)
}

// HandleHomeDrop reads what was dropped on Home and suggests the tools for it.
func (a *App) HandleHomeDrop(paths []string) {
	if len(paths) == 0 {
		return
	}

	a.HomeDropHover.Set(false)

	paths = slices.Clone(paths[:min(len(paths), maxDropped)])
	for i, path := range paths {
		if abs, err := filepath.Abs(path); err == nil {
			paths[i] = abs
		}
	}

	dev := a.dev
	post := a.sessionPost()

	a.run(func() {
		drop := homeDrop{paths: paths}

		for _, path := range paths {
			kind, err := sniffDropped(path)
			if err != nil {
				drop.err = errors.Join(drop.err, err)

				continue
			}

			drop.kinds = append(drop.kinds, kind)
		}

		post(func() { dev.drop.Set(drop) })
	})
}

func (a *App) pickHomeFile() {
	a.pickDevFile(func(path string) { a.HandleHomeDrop([]string{path}) })
}

// openDropped opens a tool with the dropped files in it.
func (a *App) openDropped(name string) {
	drop := a.dev.drop.Peek()
	paths := drop.paths
	a.dev.drop.Set(homeDrop{})
	a.OpenTool(name)

	if len(paths) == 0 || len(drop.kinds) == 0 {
		return
	}

	first, path := drop.kinds[0], paths[0]

	switch name {
	case toolImageConvert:
		a.AddImagePaths(paths)
	case toolPDFMerge:
		a.AddPDFPaths(paths)
	case toolVideoCompress:
		a.AddMediaPaths(paths)
	case "json-format", "data-convert":
		a.loadDevFile(dataToolNotice, path, func(_ string, data []byte) error {
			a.DataFrom.Set(string(first.format))

			if name == "json-format" || first.format != DataJSON {
				a.DataTo.Set(string(DataJSON))
			}

			a.DataInput.Set(strings.TrimPrefix(string(data), "\uFEFF"))

			return nil
		})
	case "json-schema":
		a.dev.schema.mode.Set(0)
		a.loadDevText(a.t("schema.document_label"), path, a.dev.schema.document)
	case "diff":
		if first.format == DataJSON {
			a.dev.diff.mode.Set(1)
		}

		a.loadDevText(a.t("diff.left"), path, a.dev.diff.left)

		if len(paths) > 1 {
			a.loadDevText(a.t("diff.right"), paths[1], a.dev.diff.right)
		}
	case "chat-template":
		direction := 0
		if first.anthropic {
			direction = 1
		}

		a.dev.chat.direction.Set(direction)
		a.loadDevText(a.t("chat.input"), path, a.dev.chat.text[direction])
	case "token-count":
		a.loadDevText(a.t("tokens.text"), path, a.dev.tokens.text)
	case "llm-clean":
		a.loadDevText(a.t("clean.reply"), path, a.dev.clean.reply)
	case "jwt-decode":
		a.loadDevText(a.t("jwt.token"), path, a.dev.jwt.token)
	case "hash":
		a.hashFile(path)
	case "base64":
		a.encodeFile(path)
	default:
		a.AddToolPaths(name, paths)
	}
}

// dataToolNotice names the data tool's input for a message about it.
const dataToolNotice = "data-tool"

// homeSuggestions lists the tools that read what was dropped.
func (a *App) homeSuggestions() {
	ui.Column().Style(stylePanel, s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(14), s.Gap(10)).
		Children(func() {
			ui.Dynamic(func() {
				drop := a.dev.drop.Get()

				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
					names := make([]string, 0, len(drop.paths))
					for _, p := range drop.paths {
						names = append(names, filepath.Base(p))
					}

					ui.Text(a.t("home.dropped", strings.Join(names, ", "))).Style(
						s.Grow(1), s.MinWidth(0), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText),
						s.SingleLine(true))
					ActionButton(a.t("home.dismiss_drop"), iconX, "quiet", func() { a.dev.drop.Set(homeDrop{}) })
				})

				if drop.err != nil {
					text := a.devError(drop.err)
					devBanner(ToneDanger, func() string { return text })
				}

				tools := a.suggestions(drop)
				if len(tools) == 0 || drop.err != nil {
					ui.Text(a.t("home.no_reader")).Style(s.FontSize(13), s.TextColor(colorMuted))

					return
				}

				ui.Text(a.t("home.readers", len(tools))).Style(s.FontSize(12), s.TextColor(colorMuted))
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						for i := range tools {
							a.suggestionRow(tools[i])
						}
					})
				})
			})
		})
}

func (a *App) suggestionRow(tool ToolEntry) {
	ui.ButtonBase().Label(tool.Title).Style(
		s.Width(s.Fill),
		s.Padding(9, 10),
		s.Radius(7),
		s.Hover(s.Background(colorRaised)),
	).OnClick(func() { a.openDropped(tool.Name) }).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(toolIcon(tool.Name, tool.Group)).
				Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(colorAccent))
			ui.Text(tool.Title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(colorText), s.SingleLine(true))
			RouteBadge(tool.RouteSrc, tool.RouteDst, false)
		})
	})
}
