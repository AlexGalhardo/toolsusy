package desktopui

import "github.com/AlexGalhardo/toolsusy/internal/devtools/dataconvert"

// DataFormat names one of the structured text formats of the data tool.
type DataFormat = dataconvert.Format

// The formats the data tool knows.
const (
	DataJSON = dataconvert.JSON
	DataYAML = dataconvert.YAML
	DataCSV  = dataconvert.CSV
	DataXML  = dataconvert.XML
)

// DataFormats lists the formats in UI order.
var DataFormats = dataconvert.Formats

// IndentMode controls pretty-printing vs minification.
type IndentMode = dataconvert.IndentMode

// The indentations the data tool offers.
const (
	Indent2Spaces  = dataconvert.Indent2Spaces
	Indent4Spaces  = dataconvert.Indent4Spaces
	IndentMinified = dataconvert.IndentMinified
)

// DataTransformResult is the converted output, or the error with its 1-based
// line and column where one is known.
type DataTransformResult = dataconvert.Result

// DefaultSampleJSON is the sample JSON matching design/v1/screens_pages.py.
const DefaultSampleJSON = dataconvert.DefaultSampleJSON

type dataOptions = dataconvert.Options

// TransformData validates, formats and converts structured text. It refuses
// what it cannot convert faithfully.
func TransformData(input string, from, to DataFormat, indent IndentMode, sortKeys bool) DataTransformResult {
	return dataconvert.Transform(input, from, to, indent, sortKeys)
}
