package desktopui

import (
	"context"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
)

const (
	sampleSchema = `{
  "type": "object",
  "required": ["name", "age"],
  "properties": {
    "name": { "type": "string", "minLength": 2 },
    "age": { "type": "integer", "minimum": 0 }
  }
}`
	sampleDocument = `{"name": "A", "age": -1}`
	sampleTool     = `{
  "name": "get_weather",
  "description": "Get the current weather for a city. Use when asked about weather.",
  "input_schema": {
    "type": "object",
    "properties": { "city": { "type": "string", "description": "City name" } },
    "required": ["city"]
  }
}`
)

// --- JSON Schema ---

type schemaInput struct {
	mode                 int
	schema, sample, tool string
}

type schemaReport struct {
	err error
	// in is the field a parse error is in.
	in        string
	issues    []devtools.Issue
	unchecked []string
	check     *devtools.ToolCheck
}

type schemaScreen struct {
	mode                   *ui.Signal[int]
	schema, document, tool *ui.Signal[string]
	task                   *devTask[schemaInput, schemaReport]
}

func newSchemaScreen() schemaScreen {
	return schemaScreen{
		mode:     ui.NewSignal(0),
		schema:   ui.NewSignal(sampleSchema),
		document: ui.NewSignal(sampleDocument),
		tool:     ui.NewSignal(sampleTool),
		task:     newDevTask[schemaInput, schemaReport](),
	}
}

func checkSchema(_ context.Context, in schemaInput) schemaReport {
	if in.mode == 1 {
		definition, err := devtools.ParseJSON(in.tool)
		if err != nil {
			return schemaReport{err: err, in: "schema.tool_label"}
		}

		check := devtools.CheckTool(definition)

		return schemaReport{check: &check}
	}

	schema, err := devtools.ParseJSON(in.schema)
	if err != nil {
		return schemaReport{err: err, in: "schema.schema_label"}
	}

	document, err := devtools.ParseJSON(in.sample)
	if err != nil {
		return schemaReport{err: err, in: "schema.document_label"}
	}

	issues, err := devtools.Validate(schema, document)
	if err != nil {
		return schemaReport{err: err}
	}

	return schemaReport{issues: issues, unchecked: devtools.UnsupportedKeywords(schema)}
}

func (a *App) schemaView() {
	v := a.dev.schema

	follow(a, v.task, func() schemaInput {
		return schemaInput{mode: v.mode.Get(), schema: v.schema.Get(), sample: v.document.Get(), tool: v.tool.Get()}
	}, checkSchema)

	devBar(func() {
		ui.Segmented(v.mode, a.t("schema.mode_document"), a.t("schema.mode_tool")).Label(a.t("schema.mode"))
	})

	ui.DynamicOn(v.mode.Get, func(mode int) {
		if mode == 1 {
			a.devInput(a.t("schema.tool_label"), v.tool, 240)

			return
		}

		devRow(func() {
			a.devInput(a.t("schema.schema_label"), v.schema, 220)
			a.devInput(a.t("schema.document_label"), v.document, 220)
		})
	})

	ui.Dynamic(func() {
		a.schemaReportView(v.task.result.Get())
	})
}

func (a *App) schemaReportView(r schemaReport) {
	if r.err != nil {
		text := a.devError(r.err)
		if r.in != "" {
			text = a.t("dev.in_field", a.t(r.in), text)
		}

		a.devBanner(ToneDanger, func() string { return text })

		return
	}

	var lines []string

	switch {
	case r.check != nil:
		a.devBanner(map[bool]Tone{true: ToneOk, false: ToneWarn}[len(r.check.Errors)+len(r.check.Warnings) == 0],
			func() string {
				if len(r.check.Errors)+len(r.check.Warnings) == 0 {
					return a.t("schema.nothing_to_fix", r.check.Format)
				}

				return a.t("schema.tool_findings", r.check.Format, len(r.check.Errors), len(r.check.Warnings))
			})

		for _, m := range r.check.Errors {
			lines = append(lines, a.t("schema.error_line", a.devMessage(m)))
		}

		for _, m := range r.check.Warnings {
			lines = append(lines, a.t("schema.warning_line", a.devMessage(m)))
		}
	case len(r.issues) == 0:
		a.devBanner(ToneOk, func() string { return a.t("schema.valid") })
	default:
		a.devBanner(ToneDanger, func() string { return a.t("schema.invalid", len(r.issues)) })

		for _, issue := range r.issues {
			lines = append(lines, issue.Path+"  "+a.devMessage(issue.Msg))
		}
	}

	if len(r.unchecked) > 0 {
		a.devBanner(ToneWarn, func() string { return a.t("schema.unchecked", strings.Join(r.unchecked, ", ")) })
	}

	if len(lines) > 0 {
		report := strings.Join(lines, "\n")
		a.devOutput(a.t("schema.report"), "report.txt", func() string { return report })
	}
}

// --- diff ---

type diffInput struct {
	mode        int
	left, right string
}

type diffRow struct {
	id   int
	op   devtools.Op
	text string
}

type diffResult struct {
	err error
	// in is the side a parse error is in.
	in             string
	rows           []diffRow
	text           string
	added, removed int
	changes        int
}

type diffScreen struct {
	mode        *ui.Signal[int]
	left, right *ui.Signal[string]
	task        *devTask[diffInput, diffResult]
}

func newDiffScreen() diffScreen {
	return diffScreen{
		mode:  ui.NewSignal(0),
		left:  ui.NewSignal("one\ntwo\nthree"),
		right: ui.NewSignal("one\n2\nthree\nfour"),
		task:  newDevTask[diffInput, diffResult](),
	}
}

// maxDiffLine is how much of one line a row draws.
const maxDiffLine = 500

func (r *diffResult) add(op devtools.Op, mark, text string) {
	r.rows = append(r.rows, diffRow{id: len(r.rows), op: op, text: mark + text})
}

func compare(_ context.Context, in diffInput) diffResult {
	var out diffResult

	if in.mode == 0 {
		lines, err := devtools.DiffLines(in.left, in.right)
		if err != nil {
			return diffResult{err: err}
		}

		for _, l := range lines {
			switch l.Op {
			case devtools.Add:
				out.added++
				out.add(l.Op, "+ ", l.Text)
			case devtools.Del:
				out.removed++
				out.add(l.Op, "- ", l.Text)
			case devtools.Same:
				out.add(l.Op, "  ", l.Text)
			}
		}

		out.changes = out.added + out.removed
	} else {
		left, err := devtools.ParseJSON(in.left)
		if err != nil {
			return diffResult{err: err, in: "diff.left"}
		}

		right, err := devtools.ParseJSON(in.right)
		if err != nil {
			return diffResult{err: err, in: "diff.right"}
		}

		for _, c := range devtools.DiffJSON(left, right) {
			out.changes++
			out.add(devtools.Same, "", c.Path+"  ["+string(c.Kind)+"]")

			if c.Kind != devtools.Added {
				out.add(devtools.Del, "- ", c.Before)
			}

			if c.Kind != devtools.Removed {
				out.add(devtools.Add, "+ ", c.After)
			}
		}
	}

	lines := make([]string, len(out.rows))
	for i, row := range out.rows {
		lines[i] = row.text
	}

	out.text = strings.Join(lines, "\n")

	return out
}

func (a *App) diffView() {
	v := a.dev.diff

	follow(a, v.task, func() diffInput {
		return diffInput{mode: v.mode.Get(), left: v.left.Get(), right: v.right.Get()}
	}, compare)

	devBar(func() {
		ui.Segmented(v.mode, a.t("diff.mode_text"), a.t("diff.mode_json")).Label(a.t("diff.mode"))
	})

	devRow(func() {
		a.devInput(a.t("diff.left"), v.left, 180)
		a.devInput(a.t("diff.right"), v.right, 180)
	})

	ui.Dynamic(func() {
		r := v.task.result.Get()

		if r.err != nil {
			text := a.devError(r.err)
			if r.in != "" {
				text = a.t("dev.in_field", a.t(r.in), text)
			}

			a.devBanner(ToneDanger, func() string { return text })

			return
		}

		a.devBanner(map[bool]Tone{true: ToneOk, false: ToneAccent}[r.changes == 0], func() string {
			switch {
			case r.changes == 0 && v.mode.Peek() == 1:
				return a.t("diff.equal_json")
			case r.changes == 0:
				return a.t("diff.equal_text")
			case v.mode.Peek() == 1:
				return a.t("diff.changes", r.changes)
			}

			return a.t("diff.lines", r.added, r.removed)
		})

		a.diffRows(r)
	})
}

// diffRows draws only the rows in view, so a long diff stays fast.
func (a *App) diffRows(r diffResult) {
	name := a.t("diff.result")

	devPanel(name, func() {
		a.devNoticeText(name)
		a.copyButton(name, func() string { return r.text })
		ActionButton(a.t("data.save"), iconDownload, "secondary", func() {
			a.saveText(r.text, "changes.diff", func(said string, failed bool) {
				a.dev.notice.Set(devNotice{at: name, text: said, failed: failed})
			})
		}).Label(a.t("dev.save_named", name))
	}, func() {
		height := float32(min(len(r.rows)*22+8, 320))

		ui.List(r.rows, func(row diffRow) string { return strconv.Itoa(row.id) },
			func(row diffRow, _ ui.ListRow) {
				look := s.Of(s.Width(s.Fill), s.Padding(2, 12))

				switch row.op {
				case devtools.Add:
					look = s.Of(look, s.Background(colorOkSoft))
				case devtools.Del:
					look = s.Of(look, s.Background(colorDangerSoft))
				case devtools.Same:
				}

				shown := row.text
				if runes := []rune(shown); len(runes) > maxDiffLine {
					shown = string(runes[:maxDiffLine]) + "…"
				}

				ui.Row().Style(look).Children(func() {
					ui.Text(shown).Style(styleMono, s.FontSize(13), s.TextColor(colorText), s.SingleLine(true))
				})
			}).Style(s.Width(s.Fill), s.Height(height))
	})
}

// --- Base64 ---

type base64Input struct {
	mode    int
	urlSafe bool
	text    string
	// file is the immutable attached file, nil for none.
	file *base64File
}

type base64Result struct {
	out string
	err error
}

type base64File struct {
	id   int
	name string
	data []byte
}

type base64Screen struct {
	mode    *ui.Signal[int]
	urlSafe *ui.Signal[bool]
	text    *ui.Signal[string]
	file    *ui.Signal[*base64File]
	task    *devTask[base64Input, base64Result]
}

func newBase64Screen() base64Screen {
	return base64Screen{
		mode:    ui.NewSignal(0),
		urlSafe: ui.NewSignal(false),
		text:    ui.NewSignal("Hello, toolsusy!"),
		file:    ui.NewSignal[*base64File](nil),
		task:    newDevTask[base64Input, base64Result](),
	}
}

// encodeFile attaches a file, of any bytes, to be encoded.
func (a *App) encodeFile(path string) {
	v := a.dev.base64

	a.loadDevFile(a.t("base64.file"), path, func(name string, data []byte) error {
		a.mu.Lock()
		a.nextID++
		id := a.nextID
		a.mu.Unlock()

		v.mode.Set(0)
		v.file.Set(&base64File{id: id, name: name, data: data})

		return nil
	})
}

func (a *App) base64View() {
	v := a.dev.base64

	follow(a, v.task, func() base64Input {
		return base64Input{mode: v.mode.Get(), urlSafe: v.urlSafe.Get(), text: v.text.Get(), file: v.file.Get()}
	}, func() func(context.Context, base64Input) base64Result {
		return func(_ context.Context, in base64Input) base64Result {
			if in.mode == 1 {
				if err := devtools.CheckSize(in.text); err != nil {
					return base64Result{err: err}
				}

				out, err := devtools.DecodeBase64Text(in.text)

				return base64Result{out: out, err: err}
			}

			if in.file != nil {
				return base64Result{out: devtools.EncodeBase64(in.file.data, in.urlSafe)}
			}

			if err := devtools.CheckSize(in.text); err != nil {
				return base64Result{err: err}
			}

			return base64Result{out: devtools.EncodeBase64([]byte(in.text), in.urlSafe)}
		}
	}())

	output := func() string {
		return v.task.result.Get().out
	}

	devBar(func() {
		ui.Segmented(v.mode, a.t("base64.encode"), a.t("base64.decode")).Label(a.t("base64.direction"))
		ui.Show(func() bool { return v.mode.Get() == 0 }, func() {
			ui.Switch(v.urlSafe, a.t("base64.url_safe"))
			ActionButton(a.t("base64.choose_file"), iconFolderOpen, "secondary", func() {
				a.pickDevFile(a.encodeFile)
			})
		})
		ActionButton(a.t("base64.use_result"), iconArrowUp, "quiet", func() {
			result := output()
			v.file.Set(nil)
			v.text.Set(result)
		})
		a.devNoticeText(a.t("base64.file"))
	})

	ui.DynamicOn(func() int {
		if v.mode.Get() != 0 {
			return 0
		}
		f := v.file.Get()
		if f == nil {
			return 0
		}
		return f.id
	}, func(fileID int) {
		if fileID == 0 {
			a.devInput(a.t("base64.input"), v.text, 140)

			return
		}

		devBar(func() {
			f := v.file.Peek()
			if f == nil {
				return
			}
			ui.Text(f.name+" · "+FormatBytes(int64(len(f.data)))).
				Style(s.Grow(1), s.FontSize(13), s.TextColor(colorText), s.SingleLine(true))
			ActionButton(a.t("base64.remove_file"), iconX, "quiet", func() { v.file.Set(nil) })
		})
	})

	ui.Dynamic(func() {
		if err := v.task.result.Get().err; err != nil {
			text := a.devError(err)
			a.devBanner(ToneDanger, func() string { return text })
		}
	})

	a.devOutput(a.t("dev.output"), "base64.txt", output)
}

// --- chat messages ---

type chatInput struct {
	direction int
	text      string
}

type chatResult struct {
	out string
	err error
}

type chatScreen struct {
	direction *ui.Signal[int]
	// text is kept for each direction, which take different shapes.
	text [2]*ui.Signal[string]
	task *devTask[chatInput, chatResult]
}

func newChatScreen() chatScreen {
	return chatScreen{
		direction: ui.NewSignal(0),
		text: [2]*ui.Signal[string]{
			ui.NewSignal(`[
  { "role": "system", "content": "You answer in one sentence." },
  { "role": "user", "content": "What is Go?" }
]`),
			ui.NewSignal(`{
  "system": "You answer in one sentence.",
  "messages": [{ "role": "user", "content": "What is Go?" }]
}`),
		},
		task: newDevTask[chatInput, chatResult](),
	}
}

func convertChat(_ context.Context, in chatInput) chatResult {
	value, err := devtools.ParseJSON(in.text)
	if err != nil {
		return chatResult{err: err}
	}

	convert := devtools.OpenAIToAnthropic
	if in.direction == 1 {
		convert = devtools.AnthropicToOpenAI
	}

	out, err := convert(value)
	if err != nil {
		return chatResult{err: err}
	}

	return chatResult{out: devtools.Stringify(out, 2)}
}

func (a *App) chatView() {
	v := a.dev.chat

	follow(a, v.task, func() chatInput {
		direction := v.direction.Get()

		return chatInput{direction: direction, text: v.text[direction].Get()}
	}, convertChat)

	devBar(func() {
		ui.Segmented(v.direction, a.t("chat.to_anthropic"), a.t("chat.to_openai")).Label(a.t("chat.direction"))
	})

	ui.DynamicOn(v.direction.Get, func(direction int) {
		a.devInput(a.t("chat.input"), v.text[direction], 200)
	})

	ui.Dynamic(func() {
		if err := v.task.result.Get().err; err != nil {
			text := a.devError(err)
			a.devBanner(ToneDanger, func() string { return text })
		}
	})

	a.devOutput(a.t("dev.output"), "messages.json", func() string { return v.task.result.Get().out })
	devHint(a.t("chat.hint"))
}
