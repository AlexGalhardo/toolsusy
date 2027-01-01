package desktopui

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
	brlookup "github.com/AlexGalhardo/toolsusy/internal/devtools/lookup"
)

// --- CPF and CNPJ ---

type documentsScreen struct {
	masked, alphanumeric         *ui.Signal[bool]
	madeCPF, madeCNPJ, cpf, cnpj *ui.Signal[string]
}

func newDocumentsScreen() documentsScreen {
	return documentsScreen{
		masked:       ui.NewSignal(true),
		alphanumeric: ui.NewSignal(false),
		madeCPF:      ui.NewSignal(""),
		madeCNPJ:     ui.NewSignal(""),
		cpf:          ui.NewSignal(""),
		cnpj:         ui.NewSignal(""),
	}
}

func (a *App) generateDocuments() {
	v := a.dev.docs
	cpf, cnpj := devtools.CPFGenerate(), devtools.CNPJGenerate(v.alphanumeric.Peek())

	if v.masked.Peek() {
		cpf, cnpj = devtools.CPFFormat(cpf), devtools.CNPJFormat(cnpj)
	}

	v.madeCPF.Set(cpf)
	v.madeCNPJ.Set(cnpj)
}

func (a *App) documentsView() {
	v := a.dev.docs

	devBar(func() {
		ui.Switch(v.masked, a.t("documents.punctuation"))
		ui.Switch(v.alphanumeric, a.t("documents.alphanumeric"))
		ActionButton(a.t("documents.generate"), iconRefresh, "primary", a.generateDocuments)
	})

	ui.Dynamic(func() {
		if v.madeCPF.Get() == "" {
			return
		}

		a.devLines([][2]string{{"CPF", v.madeCPF.Get()}, {"CNPJ", v.madeCNPJ.Get()}})
	})
	devHint(a.t("documents.generate_hint"))

	for _, field := range []struct {
		label, placeholder string
		value              *ui.Signal[string]
		valid              func(string) bool
	}{
		{a.t("documents.check_cpf"), "000.000.000-00", v.cpf, devtools.CPFValid},
		{a.t("documents.check_cnpj"), "00.000.000/0000-00 · 12.ABC.345/01DE-35", v.cnpj, devtools.CNPJValid},
	} {
		devRow(func() {
			devField(field.label, field.value, field.placeholder)
		})
		ui.Dynamic(func() {
			value := field.value.Get()
			switch {
			case strings.TrimSpace(value) == "":
			case field.valid(value):
				a.devBanner(ToneOk, func() string { return a.t("documents.correct") })
			default:
				a.devBanner(ToneDanger, func() string { return a.t("documents.wrong") })
			}
		})
	}

	devHint(a.t("documents.validate_hint"))
}

// --- CEP and CNPJ lookups ---

type lookupState struct {
	// value is what was asked for.
	value  string
	busy   bool
	fields []brlookup.Field
	err    error
}

type lookupScreen struct {
	input *ui.Signal[string]
	state *ui.Signal[lookupState]
}

func newLookupScreen() lookupScreen {
	return lookupScreen{input: ui.NewSignal(""), state: ui.NewSignalFunc(lookupState{}, nil)}
}

// lookUp asks a registry off the UI thread. Nothing is sent until the person
// asks for it.
func (a *App) lookUp(
	screen lookupScreen,
	value string,
	find func(context.Context, string) (json.RawMessage, error),
	fields func([]byte) ([]brlookup.Field, error),
) {
	if state := screen.state.Peek(); state.busy && state.value == value {
		return
	}

	screen.state.Set(lookupState{value: value, busy: true})

	post := a.sessionPost()
	ctx := a.dev.ctx

	a.run(func() {
		body, err := find(ctx, value)

		var found []brlookup.Field
		if err == nil {
			found, err = fields(body)
		}

		post(func() {
			// A newer question replaced this one.
			if screen.state.Peek().value == value {
				screen.state.Set(lookupState{value: value, fields: found, err: err})
			}
		})
	})
}

func (a *App) lookUpCEP() {
	if cep, ok := devtools.CEPNormalize(a.dev.cep.input.Peek()); ok {
		a.lookUp(a.dev.cep, cep, a.lookups.CEP, brlookup.CEPFields)
	}
}

func (a *App) lookUpCNPJ() {
	if value := a.dev.cnpj.input.Peek(); devtools.CNPJValid(value) {
		a.lookUp(a.dev.cnpj, devtools.CNPJClean(value), a.lookups.CNPJ, brlookup.CNPJFields)
	}
}

// lookupView is the screen both registries share. normalise returns what the
// input asks for, false while it is not complete.
func (a *App) lookupView(
	screen lookupScreen,
	name, placeholder string,
	normalise func(string) (string, bool),
	warning func(string) string,
	search func(),
) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.End)).Children(func() {
		devField(name, screen.input, placeholder).OnSubmit(search)
		ActionButton(a.t("lookup.search"), iconSearch, "primary", search).Disabled(func() bool {
			_, ok := normalise(screen.input.Get())

			return !ok || screen.state.Get().busy
		})
	})

	ui.Dynamic(func() {
		if text := warning(screen.input.Get()); text != "" {
			a.devBanner(ToneWarn, func() string { return text })
		}
	})

	ui.Dynamic(func() {
		state := screen.state.Get()

		// A record is shown only while the field still asks for it.
		if asked, ok := normalise(screen.input.Get()); !ok || asked != state.value {
			return
		}

		switch {
		case state.busy:
			devHint(a.t("lookup.searching"))
		case state.err != nil:
			text := a.devError(state.err)
			a.devBanner(ToneDanger, func() string { return text })
		default:
			rows := make([][2]string, len(state.fields))
			for i, f := range state.fields {
				rows[i] = [2]string{a.t("lookup.field." + f.Key), f.Value}
			}

			a.devLines(rows)
		}
	})
}

func (a *App) cepView() {
	a.lookupView(a.dev.cep, "CEP", "01310-100", devtools.CEPNormalize, func(input string) string {
		if _, ok := devtools.CEPNormalize(input); input == "" || ok {
			return ""
		}

		return a.t("lookup.cep_digits")
	}, a.lookUpCEP)
	devHint(a.t("lookup.cep_source"))
}

func (a *App) cnpjView() {
	normalise := func(input string) (string, bool) {
		return devtools.CNPJClean(input), devtools.CNPJValid(input)
	}
	a.lookupView(a.dev.cnpj, "CNPJ", "00.000.000/0000-00", normalise, func(input string) string {
		if len(devtools.CNPJClean(input)) < 14 || devtools.CNPJValid(input) {
			return ""
		}

		return a.t("lookup.cnpj_wrong")
	}, a.lookUpCNPJ)
	devHint(a.t("lookup.cnpj_source"))
}

// --- fake people ---

type peopleInput struct{ count, seed int }

type peopleScreen struct {
	count        *ui.Signal[float64]
	format, seed *ui.Signal[int]
	people       *ui.Signal[[]devtools.Person]
}

func newPeopleScreen() peopleScreen {
	return peopleScreen{
		count:  ui.NewSignal(5.0),
		format: ui.NewSignal(0),
		seed:   ui.NewSignal(0),
		people: ui.NewSignalFunc([]devtools.Person(nil), nil),
	}
}

func (a *App) peopleView() {
	v := a.dev.people

	// The format changes how the people are written, not who they are.
	ui.Watch(func() peopleInput { return peopleInput{count: int(v.count.Get()), seed: v.seed.Get()} },
		func(in, _ peopleInput) { v.people.Set(devtools.FakePeople(in.count, time.Now())) })

	devBar(func() {
		ui.Text(a.t("person.count")).Style(styleLabel)
		ui.NumberInput(v.count, 1, devtools.MaxPeople, 1).Label(a.t("person.count")).Style(s.Width(120))
		ui.Segmented(v.format, "JSON", "CSV").Label(a.t("person.format"))
		ActionButton(a.t("uuid.generate"), iconRefresh, "primary", func() { v.seed.Set(v.seed.Peek() + 1) })
	})

	ui.DynamicOn(v.format.Get, func(format int) {
		write, file := devtools.PeopleJSON, "people.json"
		if format == 1 {
			write, file = devtools.PeopleCSV, "people.csv"
		}

		a.devOutput(a.t("person.people"), file, func() string { return write(v.people.Get()) })
	})

	devHint(a.t("person.hint"))
}
