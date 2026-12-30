package desktopui

import (
	"strconv"

	"github.com/AlexGalhardo/toolsusy/app/tools"
	"github.com/AlexGalhardo/toolsusy/internal/pdf"
	"github.com/AlexGalhardo/toolsusy/internal/vtracer"
)

// toolSpec is what the generic screen needs to know about one pipeline tool
// that the tool itself does not publish. The form is generated from options,
// the tool's own option type, so a field added to it shows up on the screen.
type toolSpec struct {
	// engines are the programs the tool runs.
	engines []string
	// min and max bound the files of one run. A max of zero takes no file.
	min, max int
	options  any
	// choices lists the values of the fields that take one of a set.
	choices map[string][]string
	// defaults prefill the form. A multiple choice takes a comma list.
	defaults map[string]string
}

// ownScreens are the pipeline tools with a screen designed for them.
var ownScreens = map[string]Route{
	toolImageConvert: RouteImageConvert,
	toolPDFMerge:     RoutePDFMerge,
}

// toolEngines are the programs the tools with a screen of their own run.
var toolEngines = map[string][]string{
	toolImageConvert: {engineVips, engineVipsHeader},
	toolPDFMerge:     {pdf.EngineQPDF},
}

const (
	engineVips       = "vips"
	engineVipsHeader = "vipsheader"
	engineVTracer    = "vtracer"

	maxArchiveFiles = 64
)

// engineTitles name an engine the way somebody would search for it.
var engineTitles = map[string]string{
	engineVips:            "libvips",
	engineVipsHeader:      "libvips",
	engineVTracer:         "vtracer",
	pdf.EngineQPDF:        "qpdf",
	pdf.EngineGhostscript: "Ghostscript (gs)",
	pdf.EnginePDFToPPM:    "Poppler (pdftoppm)",
	pdf.EnginePDFToText:   "Poppler (pdftotext)",
	pdf.EngineLibreOffice: "LibreOffice (soffice)",
	pdf.EngineOCRmyPDF:    "OCRmyPDF (ocrmypdf)",
}

func enginesOf(name string) []string {
	if spec, ok := toolSpecs[name]; ok {
		return spec.engines
	}

	return toolEngines[name]
}

var (
	vipsEngines   = []string{engineVips, engineVipsHeader}
	qpdfEngines   = []string{pdf.EngineQPDF}
	officeEngines = []string{pdf.EngineLibreOffice}
)

// toolSpecs describes every pipeline tool without a screen of its own.
var toolSpecs = map[string]toolSpec{
	"pixels-to-svg": {
		min: 1, max: 1, options: tools.PixelSVGOptions{},
		choices: map[string][]string{"mode": tools.PixelSVGModes(), "alpha": tools.PixelSVGAlphas()},
		defaults: map[string]string{
			"mode": tools.PixelSVGModes()[1], "alpha": tools.PixelSVGAlphas()[0],
		},
	},
	tools.NameImageCompress: {
		engines: vipsEngines, min: 1, max: 1, options: tools.ImageCompressOptions{},
		choices: map[string][]string{"mode": withDefaultChoice(tools.ImageCompressModes())},
	},
	tools.NameImageVectorize: {
		engines: []string{engineVTracer}, min: 1, max: 1, options: tools.ImageToSVGOptions{},
		choices: map[string][]string{
			"preset":       withDefaultChoice(vtracer.Presets()),
			"mode":         withDefaultChoice(vtracer.Modes()),
			"hierarchical": withDefaultChoice(vtracer.Hierarchicals()),
		},
	},
	tools.NameImageResize: {
		min: 1, max: 1, options: tools.ImageResizeOptions{},
		choices: map[string][]string{
			"mode":   {"fit", "fill", "exact"},
			"format": withDefaultChoice([]string{"png", "jpeg"}),
		},
		defaults: map[string]string{"mode": "fit"},
	},
	tools.NameImageCrop: {
		min: 1, max: 1, options: tools.ImageCropOptions{},
		choices: map[string][]string{
			"aspect":  withDefaultChoice(tools.ImageCropAspects()),
			"gravity": withDefaultChoice(tools.ImageCropGravities()),
			"format":  withDefaultChoice([]string{"png", "jpeg"}),
		},
		defaults: map[string]string{"aspect": "1:1", "gravity": "center"},
	},
	tools.NameImageRotate: {
		min: 1, max: 1, options: tools.ImageRotateOptions{},
		choices: map[string][]string{
			"degrees": {"90", "180", "270", "0"},
			"flip":    withDefaultChoice([]string{"horizontal", "vertical", "both"}),
			"format":  withDefaultChoice([]string{"png", "jpeg"}),
		},
		defaults: map[string]string{"degrees": "90"},
	},
	tools.NameImageWatermark: {
		min: 1, max: 1, options: tools.ImageWatermarkOptions{},
		choices: map[string][]string{
			"position": tools.ImageWatermarkPositions(),
			"color":    {"white", "black", "red", "yellow", "blue"},
		},
		defaults: map[string]string{"position": "bottom-right", "opacity": "0.45", "color": "white"},
	},
	tools.NameImageMeme: {
		min: 1, max: 1, options: tools.ImageMemeOptions{},
		defaults: map[string]string{"uppercase": "true"},
	},
	tools.NameImageBlur: {
		min: 1, max: 1, options: tools.ImageBlurOptions{},
		choices:  map[string][]string{"effect": {"blur", "pixelate"}},
		defaults: map[string]string{"effect": "blur", "strength": "12"},
	},
	tools.NameImageAdjust: {
		min: 1, max: 1, options: tools.ImageAdjustOptions{},
		choices: map[string][]string{
			"filter":       tools.ImageAdjustFilters(),
			"border_color": {"white", "black", "gray"},
		},
		defaults: map[string]string{"filter": "none", "border_color": "white"},
	},
	tools.NameImageUpscale: {
		min: 1, max: 1, options: tools.ImageUpscaleOptions{},
		choices: map[string][]string{
			"scale":  {"2", "3", "4"},
			"format": withDefaultChoice([]string{"png", "jpeg"}),
		},
		defaults: map[string]string{"scale": "2", "sharpen": "35"},
	},
	tools.NameImageRemoveBG: {
		min: 1, max: 1, options: tools.ImageRemoveBGOptions{},
		choices:  map[string][]string{"mode": {"edges", "global"}},
		defaults: map[string]string{"tolerance": "24", "mode": "edges", "color": "auto", "feather": "2"},
	},
	tools.NameSpriteSplit: {
		min: 1, max: 1, options: tools.SpriteSplitOptions{},
		choices: map[string][]string{"mode": tools.SpriteModes(), "metadata": tools.SpriteMetaFormats()},
		defaults: map[string]string{
			"mode": tools.SpriteModes()[0], "cell_w": "32", "cell_h": "32", "metadata": "json-hash",
		},
	},
	tools.NameSpriteBuild: {
		min: 1, max: 1, options: tools.SpriteBuildOptions{},
		choices:  map[string][]string{"layout": tools.SpriteLayouts(), "metadata": tools.SpriteMetaFormats()},
		defaults: map[string]string{"layout": tools.SpriteLayouts()[0], "metadata": "json-hash"},
	},

	tools.NamePDFSplit: {
		engines: qpdfEngines, min: 1, max: 1, options: tools.PDFSplitOptions{},
		choices:  map[string][]string{"mode": {"every", "ranges"}},
		defaults: map[string]string{"mode": "every", "every": "1"},
	},
	tools.NamePDFExtractPages: {engines: qpdfEngines, min: 1, max: 1, options: tools.PDFPagesOptions{}},
	tools.NamePDFRemovePages:  {engines: qpdfEngines, min: 1, max: 1, options: tools.PDFPagesOptions{}},
	tools.NamePDFOrganise:     {engines: qpdfEngines, min: 1, max: 1, options: tools.PDFPagesOptions{}},
	tools.NamePDFRotate: {
		engines: qpdfEngines, min: 1, max: 1, options: tools.PDFRotateOptions{},
		choices:  map[string][]string{"degrees": {"90", "180", "270"}},
		defaults: map[string]string{"degrees": "90"},
	},
	tools.NamePDFCrop: {engines: qpdfEngines, min: 1, max: 1, options: tools.PDFCropOptions{}},
	tools.NameImagesToPDF: {
		engines: []string{engineVips}, min: 1, max: pdf.MaxImagesPerPDF, options: tools.ImagesToPDFOptions{},
		choices: map[string][]string{
			"page_size": pdf.PageSizeNames(), "orientation": pdf.Orientations(), "fit": pdf.Fits(),
		},
		defaults: map[string]string{
			"page_size": pdf.PageSizeNames()[0], "orientation": string(pdf.OrientAuto), "fit": string(pdf.FitContain),
		},
	},
	tools.NameWordToPDF:       {engines: officeEngines, min: 1, max: 1, options: tools.PDFOfficeOptions{}},
	tools.NamePowerPointToPDF: {engines: officeEngines, min: 1, max: 1, options: tools.PDFOfficeOptions{}},
	tools.NameExcelToPDF:      {engines: officeEngines, min: 1, max: 1, options: tools.PDFOfficeOptions{}},
	tools.NamePDFToImage: {
		engines: []string{pdf.EngineQPDF, pdf.EnginePDFToPPM}, min: 1, max: 1, options: tools.PDFToImageOptions{},
		choices:  map[string][]string{"format": pdf.RasterFormats()},
		defaults: map[string]string{"format": string(pdf.RasterPNG), "dpi": strconv.Itoa(pdf.DefaultDPI)},
	},
	tools.NamePDFToPDFA: {
		engines: []string{pdf.EngineQPDF, pdf.EngineGhostscript}, min: 1, max: 1, options: tools.PDFToPDFAOptions{},
		choices:  map[string][]string{"part": {"1", "2", "3"}},
		defaults: map[string]string{"part": "2"},
	},
	tools.NamePDFToText: {
		engines: []string{pdf.EngineQPDF, pdf.EnginePDFToText}, min: 1, max: 1, options: tools.PDFToTextOptions{},
		choices:  map[string][]string{"format": {"text", "markdown"}},
		defaults: map[string]string{"format": "text"},
	},
	tools.NamePDFCompress: {
		engines: []string{pdf.EngineQPDF, pdf.EngineGhostscript}, min: 1, max: 1, options: tools.PDFCompressOptions{},
		choices:  map[string][]string{"level": pdf.CompressLevels()},
		defaults: map[string]string{"level": string(pdf.CompressBalanced)},
	},
	tools.NamePDFRepair: {engines: qpdfEngines, min: 1, max: 1, options: tools.PDFRepairOptions{}},
	tools.NamePDFOCR: {
		engines: []string{pdf.EngineOCRmyPDF}, min: 1, max: 1, options: tools.PDFOCROptions{},
		choices:  map[string][]string{"languages": pdf.OCRLanguages()},
		defaults: map[string]string{"languages": "eng"},
	},
	tools.NamePDFProtect: {
		engines: qpdfEngines, min: 1, max: 1, options: tools.PDFProtectOptions{},
		choices: map[string][]string{"print": pdf.Printings(), "modify": pdf.Modifications()},
		defaults: map[string]string{
			"print": string(pdf.PrintFull), "modify": string(pdf.ModifyAll),
		},
	},
	tools.NamePDFUnlock: {engines: qpdfEngines, min: 1, max: 1, options: tools.PDFUnlockOptions{}},
	tools.NamePDFCompare: {
		engines: []string{pdf.EngineQPDF, pdf.EnginePDFToText}, min: 2, max: 2, options: tools.PDFCompareOptions{},
	},
	tools.NamePDFSign: {engines: qpdfEngines, min: 2, max: 2, options: tools.PDFSignOptions{}},
	tools.NamePDFPageNumbers: {
		engines: qpdfEngines, min: 1, max: 1, options: tools.PDFPageNumberOptions{},
		choices: map[string][]string{"position": pdf.Positions()},
		defaults: map[string]string{
			"format": "{n}", "position": string(pdf.BottomCenter), "start_at": "1",
		},
	},
	tools.NamePDFWatermark: {
		engines: qpdfEngines, min: 1, max: 1, options: tools.PDFWatermarkOptions{},
		choices: map[string][]string{"position": pdf.Positions()},
		defaults: map[string]string{
			"position": string(pdf.Center), "opacity": "0.18", "rotate": "45",
		},
	},
	tools.NamePDFForms: {
		engines: qpdfEngines, min: 1, max: 1, options: tools.PDFFormsOptions{},
		choices:  map[string][]string{"action": {"list", "fill", "flatten"}},
		defaults: map[string]string{"action": "list"},
	},

	"archive-create": {
		min: 1, max: maxArchiveFiles, options: tools.ArchiveCreateOptions{},
		choices:  map[string][]string{"format": tools.ArchiveFormats()},
		defaults: map[string]string{"format": tools.ArchiveFormats()[0]},
	},
	"archive-extract": {min: 1, max: 1, options: tools.ArchiveExtractOptions{}},
}

// withDefaultChoice puts "leave it to the tool" first.
func withDefaultChoice(values []string) []string { return append([]string{""}, values...) }
