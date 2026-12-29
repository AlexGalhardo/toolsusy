package desktopui

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/devtools/dataconvert"
)

// dataKey is everything a data conversion depends on.
type dataKey struct {
	input    string
	from, to DataFormat
	options  dataOptions
}

// dataTaskResult carries the off-thread Data tool conversion result together
// with the key that produced it.
type dataTaskResult struct {
	ready bool
	key   dataKey
	res   DataTransformResult
}

// dataState owns the Data / JSON / YAML / CSV / XML tool signals and off-thread
// conversion task.
type dataState struct {
	DataInput     *ui.Signal[string]
	DataFrom      *ui.Signal[string]
	DataTo        *ui.Signal[string]
	DataIndentIdx *ui.Signal[int]
	DataSortKeys  *ui.Signal[bool]
	DataNotice    *ui.Signal[string]
	DataSafeCSV   *ui.Signal[bool]
	dataTask      *devTask[dataKey, dataTaskResult]
}

func newDataState() *dataState {
	return &dataState{
		DataInput:     ui.NewSignal(""),
		DataFrom:      ui.NewSignal(""),
		DataTo:        ui.NewSignal(""),
		DataIndentIdx: ui.NewSignal(0),
		DataSortKeys:  ui.NewSignal(false),
		DataNotice:    ui.NewSignal(""),
		DataSafeCSV:   ui.NewSignal(false),
	}
}

func (s *dataState) reset() {
	s.DataInput.Set(DefaultSampleJSON)
	s.DataFrom.Set(string(DataJSON))
	s.DataTo.Set(string(DataJSON))
	s.DataIndentIdx.Set(int(Indent2Spaces))
	s.DataSortKeys.Set(false)
	s.DataSafeCSV.Set(false)
	s.dataTask = newDevTask[dataKey, dataTaskResult]()
	s.DataNotice.Set("")
}

func computeDataTransform(_ context.Context, k dataKey) dataTaskResult {
	return dataTaskResult{
		ready: true,
		key:   k,
		res:   dataconvert.TransformWithOptions(k.input, k.from, k.to, k.options),
	}
}

func (a *App) currentDataKey() dataKey {
	return dataKey{
		input: a.DataInput.Get(),
		from:  DataFormat(a.DataFrom.Get()),
		to:    DataFormat(a.DataTo.Get()),
		options: dataOptions{
			Indent:   IndentMode(a.DataIndentIdx.Get()),
			SortKeys: a.DataSortKeys.Get(),
			SafeCSV:  a.DataSafeCSV.Get(),
		},
	}
}

func (a *App) peekDataKey() dataKey {
	return dataKey{
		input: a.DataInput.Peek(),
		from:  DataFormat(a.DataFrom.Peek()),
		to:    DataFormat(a.DataTo.Peek()),
		options: dataOptions{
			Indent:   IndentMode(a.DataIndentIdx.Peek()),
			SortKeys: a.DataSortKeys.Peek(),
			SafeCSV:  a.DataSafeCSV.Peek(),
		},
	}
}

// CurrentDataResult returns the latest off-thread Data tool result signal.
func (a *App) CurrentDataResult() DataTransformResult {
	return a.dataTask.result.Get().res
}

// peekDataResult returns the full Data tool result for an event handler (Copy /
// Save), reusing the off-thread result when it already matches the current key.
func (a *App) peekDataResult() DataTransformResult {
	k := a.peekDataKey()
	if out := a.dataTask.result.Peek(); out.ready && out.key == k {
		return out.res
	}

	return dataconvert.TransformWithOptions(k.input, k.from, k.to, k.options)
}

// SaveDataOutputAsync saves the formatted/converted text output to disk via
// Host.SaveFile (or falls back to an atomic file in OutputDir).
func (a *App) SaveDataOutputAsync() {
	res := a.peekDataResult()
	if !res.Valid || res.Output == "" {
		return
	}

	a.saveText(res.Output, "converted."+strings.ToLower(a.DataTo.Peek()), func(said string, _ bool) {
		a.DataNotice.Set(said)
	})
}
