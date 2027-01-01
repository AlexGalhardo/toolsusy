package desktopui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
	brlookup "github.com/AlexGalhardo/toolsusy/internal/devtools/lookup"
)

// devTools is the state of the developer, Brazil and LLM screens. Like the
// benches it outlives a screen and never an account.
type devTools struct {
	// ctx ends with the account's session.
	ctx    context.Context
	cancel context.CancelFunc

	// notice is the confirmation next to the button that was last used.
	notice *ui.Signal[devNotice]
	// drop is what was dropped on Home.
	drop *ui.Signal[homeDrop]

	schema  schemaScreen
	diff    diffScreen
	hash    hashScreen
	pass    passwordScreen
	uuid    uuidScreen
	base64  base64Screen
	jwt     jwtScreen
	docs    documentsScreen
	cep     lookupScreen
	cnpj    lookupScreen
	people  peopleScreen
	tokens  tokensScreen
	clean   cleanScreen
	price   costScreen
	chat    chatScreen
	qr      qrScreen
	notes   notesScreen
	wifi    wifiScreen
	todo    todoScreen
	network networkScreen
	sysinfo sysinfoScreen
	regex   regexScreen
}

// devNotice is a message about the control named by at.
type devNotice struct {
	at, text string
	failed   bool
}

func newDevTools() *devTools {
	d := &devTools{notice: ui.NewSignal(devNotice{}), drop: ui.NewSignalFunc(homeDrop{}, nil)}
	d.ctx, d.cancel = context.WithCancel(context.Background())
	d.schema = newSchemaScreen()
	d.diff = newDiffScreen()
	d.hash = newHashScreen()
	d.pass = newPasswordScreen()
	d.uuid = newUUIDScreen()
	d.base64 = newBase64Screen()
	d.jwt = newJWTScreen()
	d.docs = newDocumentsScreen()
	d.cep, d.cnpj = newLookupScreen(), newLookupScreen()
	d.people = newPeopleScreen()
	d.tokens = newTokensScreen()
	d.clean = newCleanScreen()
	d.price = newCostScreen()
	d.chat = newChatScreen()
	d.qr = newQRScreen()
	d.notes = newNotesScreen()
	d.wifi = newWifiScreen()
	d.todo = newTodoScreen()
	d.network = newNetworkScreen()
	d.sysinfo = newSysinfoScreen()
	d.regex = newRegexScreen()

	return d
}

// devTask computes a screen's result off the UI thread. One computation runs at
// a time; a change made during it cancels it and runs the newest input.
type devTask[I comparable, R any] struct {
	result *ui.Signal[R]
	busy   *ui.Signal[bool]

	want             I
	started, running bool
	cancel           context.CancelFunc
}

func newDevTask[I comparable, R any]() *devTask[I, R] {
	var zero R

	return &devTask[I, R]{result: ui.NewSignalFunc(zero, nil), busy: ui.NewSignal(false)}
}

// run computes in unless it already did. It is called on the UI thread.
func (t *devTask[I, R]) run(a *App, in I, compute func(context.Context, I) R) {
	if t.started && t.want == in {
		return
	}

	t.want, t.started = in, true

	if t.running {
		t.cancel()

		return
	}

	t.start(a, compute)
}

func (t *devTask[I, R]) start(a *App, compute func(context.Context, I) R) {
	in := t.want
	ctx, cancel := context.WithCancel(a.dev.ctx)
	t.cancel, t.running = cancel, true
	t.busy.Set(true)

	post := a.sessionPost()

	a.run(func() {
		defer cancel()

		result := compute(ctx, in)

		post(func() {
			t.running = false

			if t.want != in {
				t.start(a, compute)

				return
			}

			t.busy.Set(false)
			t.result.Set(result)
		})
	})
}

// follow runs the task for what the screen holds, now and after every change.
func follow[I comparable, R any](a *App, t *devTask[I, R], in func() I, compute func(context.Context, I) R) {
	ui.Watch(in, func(v, _ I) { t.run(a, v, compute) })
}

// devMessage is a finding of internal/devtools in the screen's language.
func (a *App) devMessage(m devtools.Message) string {
	args := make([]any, len(m.Args))
	for i, arg := range m.Args {
		args[i] = arg
	}

	return a.t("devmsg."+m.Key, args...)
}

// devError is an error of a developer tool as the screen says it.
func (a *App) devError(err error) string {
	if syntax, ok := errors.AsType[*devtools.SyntaxError](err); ok {
		return a.t("dev.line_column", syntax.Line, syntax.Column, a.devMessage(syntax.Msg))
	}

	if refused, ok := errors.AsType[*devtools.MessageError](err); ok {
		return a.devMessage(refused.Message)
	}

	for _, item := range []struct {
		target error
		key    string
	}{
		{errDevTooLarge, "dev.file_too_large"},
		{errDevNotText, "dev.file_not_text"},
		{errDevNotFile, "dev.not_a_file"},
		{fs.ErrNotExist, "dev.file_unreadable"},
		{fs.ErrPermission, "dev.file_unreadable"},
		{brlookup.ErrNotFound, "lookup.not_found"},
		{brlookup.ErrUnreachable, "lookup.unreachable"},
		{brlookup.ErrFailed, "lookup.failed"},
		{brlookup.ErrInvalid, "lookup.invalid"},
	} {
		if errors.Is(err, item.target) {
			return a.t(item.key)
		}
	}

	return err.Error()
}

var (
	errDevTooLarge = errors.New("desktopui: the file is over the limit of a developer tool")
	errDevNotText  = errors.New("desktopui: the file is not UTF-8 text")
	errDevNotFile  = errors.New("desktopui: not a regular file")
)

// openDevFile opens a regular file: reading a pipe or a device would never end.
func openDevFile(path string) (*os.File, int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, fmt.Errorf("desktopui: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil, 0, errDevNotFile
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, 0, fmt.Errorf("desktopui: %w", err)
	}

	return f, info.Size(), nil
}

// readDevFile reads a file of at most devtools.MaxInput bytes.
func readDevFile(path string) ([]byte, error) {
	f, size, err := openDevFile(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	if size > devtools.MaxInput {
		return nil, errDevTooLarge
	}

	data, err := io.ReadAll(io.LimitReader(f, devtools.MaxInput+1))
	if err != nil {
		return nil, fmt.Errorf("desktopui: %w", err)
	}

	if len(data) > devtools.MaxInput {
		return nil, errDevTooLarge
	}

	return data, nil
}

// loadDevFile reads a file off the UI thread and hands its bytes to use. A
// failure is shown under the field named at.
func (a *App) loadDevFile(at, path string, use func(name string, data []byte) error) {
	post := a.sessionPost()
	dev := a.dev

	a.run(func() {
		data, err := readDevFile(path)

		post(func() {
			if err == nil {
				err = use(filepath.Base(path), data)
			}

			if err != nil {
				dev.notice.Set(devNotice{at: at, text: a.devError(err), failed: true})

				return
			}

			// Another field's failure stays.
			if dev.notice.Peek().at == at {
				dev.notice.Set(devNotice{})
			}
		})
	})
}

// loadDevText puts a text file into a field.
func (a *App) loadDevText(at, path string, target *ui.Signal[string]) {
	a.loadDevFile(at, path, func(_ string, data []byte) error {
		if !utf8.Valid(data) {
			return errDevNotText
		}

		target.Set(strings.TrimPrefix(string(data), "\uFEFF"))

		return nil
	})
}

// pickDevFile asks for one file and hands its path to use on the UI thread.
func (a *App) pickDevFile(use func(path string)) {
	title := a.t("tool.pick_title")
	post := a.sessionPost()

	// Not one Close waits for: the dialog stays until the person answers it.
	go func() {
		paths, err := a.host.PickFiles(title, nil, false)
		post(func() {
			switch {
			case err != nil:
				a.pickDevFileFailed(err)
			case len(paths) > 0:
				use(paths[0])
			}
		})
	}()
}

// pickDevFileFailed says that the file dialog did not work. The message has no
// field: the developer screens and Home both show it.
func (a *App) pickDevFileFailed(err error) {
	a.dev.notice.Set(devNotice{text: a.t("image.picker_failed", err.Error()), failed: true})
}

// saveText asks where to save content and writes it to the chosen path.
// Cancelling the dialog (an empty path) does nothing.
func (a *App) saveText(content, name string, say func(text string, failed bool)) {
	a.saveBytes([]byte(content), name, say)
}

// saveBytes asks where to save binary data and writes it to the chosen path.
// Cancelling the dialog (an empty path) does nothing.
func (a *App) saveBytes(data []byte, name string, say func(text string, failed bool)) {
	post := a.sessionPost()
	failed := func(err error) {
		post(func() { say(a.t("data.save_failed_detail", err.Error()), true) })
	}

	a.run(func() {
		target, err := a.host.SaveFile(name)
		if err != nil {
			failed(err)

			return
		}

		target = strings.TrimSpace(target)
		if target == "" {
			return
		}

		if err := os.WriteFile(target, data, 0o600); err != nil {
			failed(err)

			return
		}

		post(func() { say(a.t("common.saved_to", filepath.Base(target)), false) })
	})
}
