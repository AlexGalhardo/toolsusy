package desktopui

import (
	"context"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
)

// --- hash ---

type hashInput struct {
	source          int
	text, key, path string
}

type hashResult struct {
	sums []devtools.Digest
	err  error
}

type hashScreen struct {
	// source is 0 for text and 1 for a file.
	source                 *ui.Signal[int]
	text, key, draft, path *ui.Signal[string]
	task                   *devTask[hashInput, hashResult]
}

func newHashScreen() hashScreen {
	return hashScreen{
		source: ui.NewSignal(0),
		text:   ui.NewSignal("hello"),
		key:    ui.NewSignal(""),
		draft:  ui.NewSignal(""),
		path:   ui.NewSignal(""),
		task:   newDevTask[hashInput, hashResult](),
	}
}

// computeHash streams a file, so any size works, and stops with ctx.
func computeHash(ctx context.Context, in hashInput) hashResult {
	if in.source == 0 {
		if err := devtools.CheckSize(in.text); err != nil {
			return hashResult{err: err}
		}

		sums, err := devtools.Hash(ctx, strings.NewReader(in.text), []byte(in.key))

		return hashResult{sums: sums, err: err}
	}

	if in.path == "" {
		return hashResult{}
	}

	f, _, err := openDevFile(in.path)
	if err != nil {
		return hashResult{err: err}
	}
	defer func() { _ = f.Close() }()

	sums, err := devtools.Hash(ctx, f, []byte(in.key))

	return hashResult{sums: sums, err: err}
}

// hashFile makes the hash tool read this file.
func (a *App) hashFile(path string) {
	v := a.dev.hash

	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}

	v.source.Set(1)
	v.path.Set(path)
}

func (a *App) hashView() {
	v := a.dev.hash

	follow(a, v.task, func() hashInput {
		in := hashInput{source: v.source.Get(), key: v.key.Get()}
		if in.source == 0 {
			in.text = v.text.Get()
		} else {
			in.path = v.path.Get()
		}

		return in
	}, computeHash)

	devBar(func() {
		ui.Segmented(v.source, a.t("hash.text"), a.t("hash.file")).Label(a.t("hash.source"))
	})

	ui.DynamicOn(v.source.Get, func(source int) {
		if source == 0 {
			a.devInput(a.t("hash.text"), v.text, 120)

			return
		}

		a.hashFilePanel()
	})

	devRow(func() {
		devField(a.t("hash.key"), v.key, "")
	})

	ui.Dynamic(func() {
		r := v.task.result.Get()
		busy := v.task.busy.Get()

		switch {
		case busy && v.source.Peek() == 1:
			devHint(a.t("hash.working"))
		case r.err != nil:
			text := a.devError(r.err)
			a.devBanner(ToneDanger, func() string { return text })
		case len(r.sums) == 0:
			devHint(a.t("hash.nothing"))
		default:
			rows := make([][2]string, 0, len(r.sums)+1)
			for _, sum := range r.sums {
				rows = append(rows, [2]string{sum.Algorithm, sum.Hex()})
			}

			rows = append(rows, [2]string{a.t("hash.base64_of", r.sums[0].Algorithm), r.sums[0].Base64()})
			a.devLines(rows)
		}
	})

	devHint(a.t("hash.hint"))
}

func (a *App) hashFilePanel() {
	v := a.dev.hash
	add := func() {
		if raw := strings.TrimSpace(strings.Trim(v.draft.Peek(), `"'`)); raw != "" {
			v.draft.Set("")
			a.hashFile(raw)
		}
	}

	panel := ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(14), s.Gap(10), s.BorderStyle(s.Dashed))
	panel.OnFileDrop(func(paths []string) {
		if len(paths) > 0 {
			a.hashFile(paths[0])
		}
	})

	panel.Children(func() {
		ui.Text(func() string {
			if path := v.path.Get(); path != "" {
				return filepath.Base(path)
			}

			return a.t("tool.drop_one")
		}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))

		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(v.draft).Placeholder(a.t("tool.path_placeholder")).OnSubmit(add).
				Label(a.t("tool.path_label")).Style(styleField, s.Grow(1))
			ActionButton(a.t("common.add_path"), iconPlus, "secondary", add)
			ActionButton(a.t("tool.choose_one"), iconFolderOpen, "secondary", func() { a.pickDevFile(a.hashFile) })
			ActionButton(a.t("common.clear"), iconTrash, "quiet", func() { v.path.Set("") })
		})
	})
}

// --- password ---

type passwordScreen struct {
	length                                     *ui.Signal[float64]
	lower, upper, digits, symbols, noAmbiguous *ui.Signal[bool]
	seed                                       *ui.Signal[int]
	password                                   *ui.Signal[string]
	err                                        *ui.Signal[string]
}

func newPasswordScreen() passwordScreen {
	return passwordScreen{
		length:      ui.NewSignal(20.0),
		lower:       ui.NewSignal(true),
		upper:       ui.NewSignal(true),
		digits:      ui.NewSignal(true),
		symbols:     ui.NewSignal(true),
		noAmbiguous: ui.NewSignal(false),
		seed:        ui.NewSignal(0),
		password:    ui.NewSignal(""),
		err:         ui.NewSignal(""),
	}
}

type passwordInput struct {
	options devtools.PasswordOptions
	seed    int
}

func (v passwordScreen) options() devtools.PasswordOptions {
	return devtools.PasswordOptions{
		Length: int(v.length.Get()),
		Lower:  v.lower.Get(), Upper: v.upper.Get(), Digits: v.digits.Get(), Symbols: v.symbols.Get(),
		NoAmbiguous: v.noAmbiguous.Get(),
	}
}

func (a *App) passwordView() {
	v := a.dev.pass

	// Cheap and bounded, so it is drawn at once.
	ui.Watch(func() passwordInput { return passwordInput{options: v.options(), seed: v.seed.Get()} },
		func(in, _ passwordInput) {
			password, err := devtools.GeneratePassword(in.options)
			v.password.Set(password)

			if err != nil {
				v.err.Set(a.devError(err))

				return
			}

			v.err.Set("")
		})

	ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Text(v.password).Selectable().Label(a.t("password.result")).
			Style(styleMono, s.FontSize(20), s.TextColor(colorText), s.MinHeight(28))
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			a.copyButton(a.t("password.result"), func() string { return v.password.Peek() })
			ActionButton(a.t("password.again"), iconRefresh, "secondary", func() { v.seed.Set(v.seed.Peek() + 1) })
			ui.Text(func() string {
				bits := int(math.Round(devtools.EntropyBits(v.options())))

				return a.t("password.entropy", bits, a.t("password.strength."+devtools.Strength(bits)))
			}).Style(s.FontSize(13), s.TextColor(colorMuted))
			a.devNoticeText(a.t("password.result"))
		})
	})

	ui.Show(func() bool { return v.err.Get() != "" }, func() {
		a.devBanner(ToneDanger, func() string { return v.err.Get() })
	})

	devBar(func() {
		ui.Text(a.t("password.length")).Style(styleLabel)
		ui.NumberInput(v.length, 4, 128, 1).Label(a.t("password.length")).Style(s.Width(120))
		ui.Switch(v.lower, a.t("password.lower"))
		ui.Switch(v.upper, a.t("password.upper"))
		ui.Switch(v.digits, a.t("password.digits"))
		ui.Switch(v.symbols, a.t("password.symbols"))
		ui.Switch(v.noAmbiguous, a.t("password.no_ambiguous"))
	})

	devHint(a.t("password.hint"))
}

// --- identifiers ---

var idKinds = []struct {
	label string
	make  func() string
}{
	{"UUID v7", func() string { return devtools.NewUUIDv7(time.Now()) }},
	{"UUID v4", devtools.NewUUIDv4},
	{"ULID", func() string { return devtools.NewULID(time.Now()) }},
}

type uuidInput struct{ kind, count, seed int }

type uuidScreen struct {
	kind, seed *ui.Signal[int]
	count      *ui.Signal[float64]
	ids, probe *ui.Signal[string]
}

func newUUIDScreen() uuidScreen {
	return uuidScreen{
		kind:  ui.NewSignal(0),
		seed:  ui.NewSignal(0),
		count: ui.NewSignal(5.0),
		ids:   ui.NewSignal(""),
		probe: ui.NewSignal(""),
	}
}

func (a *App) uuidView() {
	v := a.dev.uuid

	ui.Watch(func() uuidInput {
		return uuidInput{kind: v.kind.Get(), count: int(v.count.Get()), seed: v.seed.Get()}
	}, func(in, _ uuidInput) {
		kind := idKinds[min(max(in.kind, 0), len(idKinds)-1)]

		ids := make([]string, min(max(in.count, 1), 100))
		for i := range ids {
			ids[i] = kind.make()
		}

		v.ids.Set(strings.Join(ids, "\n"))
	})

	devBar(func() {
		ui.Segmented(v.kind, idKinds[0].label, idKinds[1].label, idKinds[2].label).Label(a.t("uuid.kind"))
		ui.Text(a.t("uuid.count")).Style(styleLabel)
		ui.NumberInput(v.count, 1, 100, 1).Label(a.t("uuid.count")).Style(s.Width(120))
		ActionButton(a.t("uuid.generate"), iconRefresh, "primary", func() { v.seed.Set(v.seed.Peek() + 1) })
	})

	a.devOutput(a.t("uuid.identifiers"), "identifiers.txt", func() string { return v.ids.Get() })

	devRow(func() {
		devField(a.t("uuid.read"), v.probe, a.t("uuid.paste_one"))
	})

	ui.Dynamic(func() {
		probe := strings.TrimSpace(v.probe.Get())
		if probe == "" {
			return
		}

		kind, at, ok := devtools.DecodeID(probe)
		if !ok {
			a.devBanner(ToneWarn, func() string { return a.t("uuid.no_time") })

			return
		}

		a.devBanner(ToneOk, func() string { return a.t("uuid.made_at", kind, devtools.ISOTime(at)) })
	})
}

// --- JWT ---

type jwtResult struct {
	err                        error
	empty, unsigned, expired   bool
	header, payload            string
	expires, issued, notBefore string
}

type jwtScreen struct {
	token *ui.Signal[string]
	task  *devTask[string, jwtResult]
}

func newJWTScreen() jwtScreen {
	return jwtScreen{token: ui.NewSignal(""), task: newDevTask[string, jwtResult]()}
}

func decodeToken(_ context.Context, token string) jwtResult {
	if strings.TrimSpace(token) == "" {
		return jwtResult{empty: true}
	}

	jwt, err := devtools.DecodeJWT(token)
	if err != nil {
		return jwtResult{err: err}
	}

	date := func(t *time.Time) string {
		if t == nil {
			return ""
		}

		return devtools.ISOTime(*t)
	}

	return jwtResult{
		header:    devtools.Stringify(jwt.Header, 2),
		payload:   devtools.Stringify(jwt.Payload, 2),
		unsigned:  !jwt.SignaturePresent,
		expired:   jwt.ExpiresAt != nil && jwt.ExpiresAt.Before(time.Now()),
		expires:   date(jwt.ExpiresAt),
		issued:    date(jwt.IssuedAt),
		notBefore: date(jwt.NotBefore),
	}
}

func (a *App) jwtView() {
	v := a.dev.jwt

	follow(a, v.task, v.token.Get, decodeToken)

	a.devInput(a.t("jwt.token"), v.token, 110)
	a.devBanner(ToneWarn, func() string { return a.t("jwt.not_verified") })

	ui.Dynamic(func() {
		r := v.task.result.Get()

		switch {
		case r.empty:
			return
		case r.err != nil:
			text := a.devError(r.err)
			a.devBanner(ToneDanger, func() string { return text })

			return
		case r.header == "":
			return
		}

		if r.expires != "" {
			if r.expired {
				a.devBanner(ToneDanger, func() string { return a.t("jwt.expired", r.expires) })
			} else {
				a.devBanner(ToneOk, func() string { return a.t("jwt.not_expired", r.expires) })
			}
		}

		if r.issued != "" {
			devHint(a.t("jwt.issued_at", r.issued))
		}

		if r.notBefore != "" {
			devHint(a.t("jwt.not_before", r.notBefore))
		}

		if r.unsigned {
			a.devBanner(ToneDanger, func() string { return a.t("jwt.empty_signature") })
		}

		a.devOutput(a.t("jwt.header"), "header.json", func() string { return r.header })
		a.devOutput(a.t("jwt.payload"), "payload.json", func() string { return r.payload })
	})
}

// shortNumber prints a count without a decimal point.
func shortNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
