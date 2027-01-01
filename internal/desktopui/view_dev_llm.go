package desktopui

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
)

// --- token count ---

type tokensResult struct {
	stats devtools.TextStats
	err   error
}

type tokensScreen struct {
	text *ui.Signal[string]
	task *devTask[string, tokensResult]
}

func newTokensScreen() tokensScreen {
	return tokensScreen{text: ui.NewSignal(""), task: newDevTask[string, tokensResult]()}
}

func countTokens(_ context.Context, text string) tokensResult {
	if err := devtools.CheckSize(text); err != nil {
		return tokensResult{err: err}
	}

	return tokensResult{stats: devtools.Stats(text)}
}

func (a *App) tokensView() {
	v := a.dev.tokens

	follow(a, v.task, v.text.Get, countTokens)

	a.devInput(a.t("tokens.text"), v.text, 240)

	ui.Dynamic(func() {
		r := v.task.result.Get()
		if r.err != nil {
			text := a.devError(r.err)
			a.devBanner(ToneDanger, func() string { return text })

			return
		}

		number := func(n int) string { return devtools.GroupDigits(strconv.Itoa(n)) }

		a.devLines([][2]string{
			{a.t("tokens.estimated"), number(r.stats.Tokens)},
			{a.t("tokens.upper"), number(r.stats.UpperBound)},
			{a.t("tokens.characters"), number(r.stats.Characters)},
			{a.t("tokens.words"), number(r.stats.Words)},
		})
	})

	a.devBanner(ToneWarn, func() string { return a.t("tokens.estimate") })
}

// --- clean model output ---

const sampleReply = "Sure! Here is the data you asked for:\n\n```json\n{\n  \"name\": \"toolsusy\",\n" +
	"  \"tags\": [\"go\", \"react\",],\n}\n```\n\nLet me know if you need anything else!"

// maxFoundShown is how many of the JSON values found are drawn.
const maxFoundShown = 10

type foundJSON struct {
	text     string
	repaired bool
}

type cleanResult struct {
	found   []foundJSON
	total   int
	cleaned string
	err     error
}

type cleanScreen struct {
	reply *ui.Signal[string]
	task  *devTask[string, cleanResult]
}

func newCleanScreen() cleanScreen {
	return cleanScreen{reply: ui.NewSignal(sampleReply), task: newDevTask[string, cleanResult]()}
}

func cleanReply(_ context.Context, reply string) cleanResult {
	found, err := devtools.ExtractJSON(reply)
	if err != nil {
		return cleanResult{err: err}
	}

	out := cleanResult{total: len(found), cleaned: devtools.CleanMarkdown(reply)}

	for _, f := range found[:min(len(found), maxFoundShown)] {
		out.found = append(out.found, foundJSON{text: devtools.Stringify(f.Value, 2), repaired: f.Repaired})
	}

	return out
}

func (a *App) cleanView() {
	v := a.dev.clean

	follow(a, v.task, v.reply.Get, cleanReply)

	a.devInput(a.t("clean.reply"), v.reply, 200)

	ui.Dynamic(func() {
		r := v.task.result.Get()
		if r.err != nil {
			text := a.devError(r.err)
			a.devBanner(ToneDanger, func() string { return text })

			return
		}

		if r.total == 0 {
			a.devBanner(ToneWarn, func() string { return a.t("clean.none") })
		} else {
			a.devBanner(ToneOk, func() string { return a.t("clean.found", r.total) })
		}

		for i, f := range r.found {
			if f.repaired {
				a.devBanner(ToneWarn, func() string { return a.t("clean.repaired") })
			}

			a.devOutput("JSON "+strconv.Itoa(i+1), "reply-"+strconv.Itoa(i+1)+".json",
				func() string { return f.text })
		}

		a.devOutput(a.t("clean.cleaned"), "reply.md", func() string { return r.cleaned })
	})
}

// --- cost ---

type modelPrice struct {
	model         string
	input, output *ui.Signal[float64]
}

type costScreen struct {
	input, output, calls *ui.Signal[float64]
	prices               []modelPrice
}

func newCostScreen() costScreen {
	v := costScreen{input: ui.NewSignal(2000.0), output: ui.NewSignal(500.0), calls: ui.NewSignal(1000.0)}

	for _, p := range devtools.DefaultPrices() {
		v.prices = append(
			v.prices,
			modelPrice{model: p.Model, input: ui.NewSignal(p.Input), output: ui.NewSignal(p.Output)},
		)
	}

	return v
}

func (v costScreen) reset() {
	for i, p := range devtools.DefaultPrices() {
		v.prices[i].input.Set(p.Input)
		v.prices[i].output.Set(p.Output)
	}
}

// costOf is what calls of this model cost, read from the screen's signals.
func (v costScreen) costOf(p modelPrice, calls float64) float64 {
	price := devtools.Price{Model: p.model, Input: p.input.Get(), Output: p.output.Get()}

	return devtools.Cost(price, v.input.Get(), v.output.Get(), calls)
}

// table is what Copy takes, as tab-separated values.
func (v costScreen) table() string {
	rows := []string{"Model\tInput $/M\tOutput $/M\tOne call\tAll calls"}
	for _, p := range v.prices {
		rows = append(rows, strings.Join([]string{
			p.model, shortNumber(p.input.Get()), shortNumber(p.output.Get()),
			devtools.FormatUSD(v.costOf(p, 1)), devtools.FormatUSD(v.costOf(p, v.calls.Get())),
		}, "\t"))
	}

	return strings.Join(rows, "\n")
}

const (
	maxTokens = 1e12
	maxPrice  = 1e6
)

func (a *App) costView() {
	v := a.dev.price
	keep := ui.NumberInputOptions{KeepPrecision: true}

	devBar(func() {
		for _, f := range []struct {
			label string
			value *ui.Signal[float64]
			low   float64
		}{
			{a.t("cost.input_tokens"), v.input, 0},
			{a.t("cost.output_tokens"), v.output, 0},
			{a.t("cost.calls"), v.calls, 1},
		} {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(f.label).Style(styleLabel)
				ui.NumberInput(f.value, f.low, maxTokens, 1).Label(f.label).Style(s.Width(180))
			})
		}
	})

	name := a.t("cost.table")

	devPanel(name, func() {
		a.devNoticeText(name)
		ActionButton(a.t("cost.reset"), iconRefresh, "quiet", v.reset)
		a.copyButton(name, v.table)
	}, func() {
		cell := func(width float32) s.Attr { return s.Of(s.Width(width), s.NoShrink(true), s.FontSize(12)) }
		row := s.Of(s.Width(s.Fill), s.Padding(6, 12), s.Gap(10), s.Align(s.Center))

		ui.Row().Style(row).Children(func() {
			head := s.Of(s.FontWeight(s.Semibold), s.TextColor(colorDim))
			ui.Text(a.t("cost.model")).Style(head, s.Grow(1), s.MinWidth(0), s.FontSize(12))
			ui.Text(a.t("cost.input_price")).Style(head, cell(130))
			ui.Text(a.t("cost.output_price")).Style(head, cell(130))
			ui.Text(a.t("cost.one_call")).Style(head, cell(90))
			ui.Text(a.t("cost.all_calls")).Style(head, cell(100))
		})

		for _, p := range v.prices {
			ui.Row().Style(row, s.BorderWidth(1, 0, 0, 0), s.BorderColor(colorLine)).Children(func() {
				ui.Text(p.model).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(colorText))
				ui.NumberInput(p.input, 0, maxPrice, 0.1, keep).Label(a.t("cost.input_price_of", p.model)).
					Style(s.Width(130))
				ui.NumberInput(p.output, 0, maxPrice, 0.1, keep).Label(a.t("cost.output_price_of", p.model)).
					Style(s.Width(130))
				ui.Text(func() string { return devtools.FormatUSD(v.costOf(p, 1)) }).
					Style(cell(90), styleMono, s.TextColor(colorMuted))
				ui.Text(func() string { return devtools.FormatUSD(v.costOf(p, v.calls.Get())) }).
					Style(cell(100), styleMono, s.FontWeight(s.Semibold), s.TextColor(colorText))
			})
		}
	})

	hosts := make([]string, 0, len(devtools.PriceSources))

	for _, source := range devtools.PriceSources {
		if u, err := url.Parse(source); err == nil {
			hosts = append(hosts, u.Host)
		}
	}

	devHint(a.t("cost.hint", devtools.PricesDate, strings.Join(hosts, ", ")))
}
