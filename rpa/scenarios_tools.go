package main

import (
	"path/filepath"
)

func runImagesAll(r *robot) error {
	return steps(
		r.pressStep("Images"),
		r.captureStep("cat-images"),

		// 1. Pixel art to SVG (pure-Go: runs end-to-end + exercises all options).
		r.pressStep("Pixel art to SVG"),
		r.seeStep("Drop a file here"),
		r.disabledStep("Start", true),
		r.captureStep("05-tool-empty"),
		r.pressStep("Toggle favourite"),
		r.pressStep("Toggle favourite"),
		r.selectStep("Mode", "One square per pixel"),
		r.selectStep("Mode", "Merged rectangles"),
		r.selectStep("Transparency", "Remove partial transparency"),
		r.selectStep("Transparency", "Keep partial transparency"),
		r.fillStep("Scale", "2"),
		r.addStep("sprite.png"),
		r.seeStep("sprite.png"),
		r.captureStep("06-tool-files"),
		r.pressStep("Start"),
		r.seeStep("Results"),
		r.captureStep("07-tool-finished"),

		// 2. Split a sprite sheet (pure-Go: runs end-to-end on spritesheet.png).
		r.pressStep("Images"),
		r.pressStep("Split a sprite sheet"),
		r.fillStep("Cell width (px)", "32"),
		r.fillStep("Cell height (px)", "32"),
		r.pressRoleStep("switch", "Trim empty borders"),
		r.pressRoleStep("switch", "Trim empty borders"),
		r.addStep("spritesheet.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 3. Build a sprite sheet (pure-Go: runs end-to-end on frames.zip).
		r.pressStep("Images"),
		r.pressStep("Build a sprite sheet"),
		r.selectStep("Layout", "Compact"),
		r.selectStep("Layout", "Grid"),
		r.fillStep("Padding (px)", "2"),
		r.pressRoleStep("switch", "Power of two size"),
		r.pressRoleStep("switch", "Power of two size"),
		r.addStep("frames.zip"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 4. Convert an image (own workbench: all controls + run if vips present).
		r.pressStep("Images"),
		r.pressStep("Convert an image"),
		r.captureStep("09-image-convert"),
		r.fillStep("Image file path", filepath.Join(r.dir, "sprite.png")),
		r.pressStep("Add path"),
		r.seeStep("sprite.png"),
		func() error {
			if hasEngine("vips") && hasEngine("vipsheader") {
				return steps(
					r.selectStep("Output format", "PNG"),
					r.selectStep("Output format", "WebP"),
				)
			}
			return nil
		},
		r.incStep("Quality"),
		r.decStep("Quality"),
		r.pressAnyStep("Fit"),
		r.fillStep("Resize width", "64"),
		r.fillStep("Resize height", "64"),
		r.pressRoleStep("checkBox", "Allow making it larger"),
		r.pressAnyStep("Fill"),
		r.pressAnyStep("Exact"),
		r.pressAnyStep("None"),
		r.selectStep("Rotate", "90° clockwise"),
		r.selectStep("Rotate", "None"),
		r.selectStep("Flip", "Horizontal"),
		r.selectStep("Flip", "None"),
		r.pressRoleStep("switch", "Keep EXIF metadata"),
		r.pressRoleStep("switch", "Keep EXIF metadata"),
		func() error {
			if hasEngine("vips") && hasEngine("vipsheader") {
				return steps(r.pressStep("Convert images"), r.seeStep("1 image converted"))
			}
			return steps(r.seeStep("Engine missing"), r.seeStep("Install libvips"))
		},
		r.pressStep("Clear"),

		// 5. Compress an image (all controls + run if vips present).
		r.pressStep("Images"),
		r.pressStep("Compress an image"),
		r.captureStep("08-image-compress"),
		r.selectStep("Mode", "Lossless"),
		r.selectStep("Mode", "Automatic"),
		r.fillStep("Quality", "80"),
		r.addStep("sprite.png"),
		func() error {
			if hasEngine("vips") && hasEngine("vipsheader") {
				return steps(r.pressStep("Start"), r.seeStep("Results"))
			}
			return steps(r.seeStep("Engine missing"), r.seeStep("Install libvips"))
		},

		// 6. Vectorize an image (all controls + run if vtracer present).
		r.pressStep("Images"),
		r.pressStep("Vectorize an image"),
		r.selectStep("Preset", "poster"),
		r.selectStep("Preset", "Automatic"),
		r.fillStep("Filter speckle (px)", "4"),
		r.addStep("sprite.png"),
		func() error {
			if hasEngine("vtracer") {
				return steps(r.pressStep("Start"), r.seeStep("Results"))
			}
			return steps(r.seeStep("Engine missing"), r.seeStep("Install vtracer"))
		},

		// 7-15. All 9 pure-Go iLoveIMG tools (run end-to-end on sprite.png with zero external engines).
		r.pressStep("Images"),
		r.pressStep("Resize an image"),
		r.fillStep("Width (px)", "32"),
		r.addStep("sprite.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		r.pressStep("Images"),
		r.pressStep("Crop an image"),
		r.addStep("sprite.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		r.pressStep("Images"),
		r.pressStep("Rotate & flip an image"),
		r.addStep("sprite.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		r.pressStep("Images"),
		r.pressStep("Watermark an image"),
		r.fillStep("Watermark text", "TOOLSUSY"),
		r.addStep("sprite.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		r.pressStep("Images"),
		r.pressStep("Meme generator"),
		r.fillStep("Top caption", "LOCAL FIRST"),
		r.addStep("sprite.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		r.pressStep("Images"),
		r.pressStep("Blur or pixelate image"),
		r.addStep("sprite.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		r.pressStep("Images"),
		r.pressStep("Photo editor & filters"),
		r.addStep("sprite.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),
		r.captureStep("suite-image-editor"),

		r.pressStep("Images"),
		r.pressStep("Upscale an image"),
		r.addStep("sprite.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		r.pressStep("Images"),
		r.pressStep("Remove background"),
		r.addStep("sprite.png"),
		r.pressStep("Start"),
		r.seeStep("Results"),
	)
}

func runSuiteProductivityNetwork(r *robot) error {
	return steps(
		// 1. QR Code generator (scannable visual QR + multi-format downloads + embed/share).
		r.pressStep("Developer tools"),
		r.captureStep("cat-dev"),
		r.pressStep("QR Code generator"),
		r.seeContainsStep("Version "),
		r.seeStep("Scannable QR preview"),
		r.seeStep("WebP (.webp)"),
		r.seeStep("PDF (.pdf)"),
		r.pressAnyStep("H"),
		r.pressStep("Generate QR"),
		r.seeContainsStep("ECC H"),
		r.pressStep("Copy Embed HTML"),
		r.pressStep("Copy Share Link"),
		r.captureStep("suite-qr"),

		// 2. Markdown Notes (Obsidian-style tags, wikilinks & live rendered visual preview).
		r.pressStep("Developer tools"),
		r.pressStep("Markdown Notes"),
		r.seeStep("Live preview"),
		r.seeContainsStep("Release Checklist"),
		r.seeContainsStep("#work"),
		r.pressAnyStep("Preview"),
		r.seeContainsStep("Pure-Go QR encoder with multi-format export"),
		r.pressAnyStep("Split"),
		r.captureStep("suite-notes"),

		// 3. Wi-Fi Password Viewer (local-only inspector + reveal toggle).
		r.pressStep("Developer tools"),
		r.pressStep("Wi-Fi Password Viewer"),
		r.seeStep("Local-only · passphrases are never logged."),
		r.captureStep("suite-wifi"),
		r.pressStep("Reveal / Hide"),
		r.pressStep("Reveal / Hide"),

		// 4. Categorized TodoList (Google Tasks-style lists, starring, due dates & Completed drawer).
		r.pressStep("Developer tools"),
		r.pressStep("Categorized TodoList"),
		r.seeStep("My Tasks"),
		r.seeStep("Starred"),
		r.seeStep("Completed (1)"),
		r.fillStep("Task", "Ship Toolsusy v0.14.1"),
		r.pressStep("Today"),
		r.pressStep("Add task"),
		r.seeContainsStep("Ship Toolsusy v0.14.1"),
		r.captureStep("suite-todolist"),
		r.pressStep("Starred"),
		r.seeContainsStep("Review Toolsusy v0.14.1 release notes"),

		// 5. Network & Diagnostics (DNS lookup on example.com + switch tabs + Local).
		r.pressStep("Developer tools"),
		r.pressStep("Network & Diagnostics"),
		r.fillStep("Hostname or IP", "example.com"),
		r.pressAnyStep("DNS"),
		r.pressStep("Run"),
		r.seeContainsStep("Host: example.com"),
		r.captureStep("suite-network"),
		r.pressAnyStep("Ping"),
		r.pressAnyStep("Trace"),
		r.pressAnyStep("Ports"),
		r.pressAnyStep("Local"),
		r.pressStep("Run"),

		// 6. System Information (local hardware & OS report).
		r.pressStep("Developer tools"),
		r.pressStep("System Information"),
		r.pressStep("Collect system info"),
		r.seeContainsStep("OS"),
		r.captureStep("suite-sysinfo"),

		// 7. Regex Playground (live Go RE2 match & replacement preview).
		r.pressStep("Developer tools"),
		r.pressStep("Regex Playground"),
		r.seeContainsStep("Engine: Go RE2 · 2 matches"),
		r.seeContainsStep("alex [at] toolsusy.dev"),
		r.captureStep("suite-regex"),
	)
}

func runArchivesAll(r *robot) error {
	return steps(
		r.pressStep("Archives"),
		r.captureStep("cat-archives"),

		// 1. Create an archive (pure-Go: multi-file add, reorder up/down, archive name & format -> Results).
		r.pressStep("Create an archive"),
		r.fillStep("Archive name", "rpa-bundle"),
		r.addStep("sprite.png"),
		r.seeStep("sprite.png"),
		r.addStep("cover.pdf"),
		r.seeStep("cover.pdf"),
		r.pressStep("Move cover.pdf up"),
		r.pressStep("Move cover.pdf down"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 2. Extract an archive (pure-Go: extracts frames.zip -> Results).
		r.pressStep("Archives"),
		r.pressStep("Extract an archive"),
		r.addStep("frames.zip"),
		r.pressStep("Start"),
		r.seeStep("Results"),
	)
}

func runPDFQPDFAll(r *robot) error {
	if !hasEngine("qpdf") {
		return steps(
			r.pressStep("PDF tools"),
			r.captureStep("cat-pdf"),
			r.pressStep("Merge PDFs"),
			r.seeStep("Engine missing"),
			r.captureStep("10-pdf-engine-missing"),
		)
	}

	return steps(
		r.pressStep("PDF tools"),
		r.captureStep("cat-pdf"),

		// 1. Merge PDFs (own screen: add 2 PDFs, reorder up/down, custom output name, Merge -> Merged).
		r.pressStep("Merge PDFs"),
		r.fillStep("PDF file path", filepath.Join(r.dir, "cover.pdf")),
		r.pressStep("Add PDF path"),
		r.seeStep("cover.pdf"),
		r.fillStep("Add PDF path", filepath.Join(r.dir, "annex.pdf")),
		r.pressStep("Add PDF path"),
		r.seeStep("annex.pdf"),
		r.pressStep("Move annex.pdf up"),
		r.pressStep("Move annex.pdf down"),
		r.fillStep("Merged PDF name", "rpa-merged"),
		r.captureStep("10-pdf-merge-files"),
		r.pressStep("Merge PDFs"),
		r.seeStep("Merged into one PDF"),
		r.captureStep("11-pdf-merge-finished"),
		r.pressStep("Merge more"),

		// 2. Split a PDF (multi.pdf -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Split a PDF"),
		r.selectStep("Mode", "By ranges"),
		r.selectStep("Mode", "Every n pages"),
		r.fillStep("Pages per file", "1"),
		r.addStep("multi.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 3. Extract pages (multi.pdf, page 1 -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Extract pages"),
		r.fillStep("Pages", "1"),
		r.addStep("multi.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 4. Remove pages (multi.pdf, remove page 2 -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Remove pages"),
		r.fillStep("Pages", "2"),
		r.addStep("multi.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 5. Organise a PDF (multi.pdf, reorder 2,1 -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Organise a PDF"),
		r.fillStep("Pages", "2,1"),
		r.addStep("multi.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 6. Rotate a PDF (cover.pdf, 180° + switch -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Rotate a PDF"),
		r.selectStep("Rotate clockwise", "180°"),
		r.pressRoleStep("switch", "Set instead of adding"),
		r.addStep("cover.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),
		r.captureStep("12-pdf-rotate-finished"),

		// 7. Crop a PDF (cover.pdf, margins -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Crop a PDF"),
		r.fillStep("Trim left (points)", "10"),
		r.fillStep("Trim top (points)", "10"),
		r.addStep("cover.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 8. Repair a PDF (cover.pdf -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Repair a PDF"),
		r.addStep("cover.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 9. Protect a PDF (cover.pdf + open/owner password + Printing/Changes + switch -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Protect a PDF"),
		r.captureStep("13-pdf-protect"),
		r.fillStep("Password to open", pdfOpenPassword),
		r.fillStep("Owner password", pdfOwnerPassword),
		r.selectStep("Printing", "Low quality"),
		r.selectStep("Changes allowed", "Nothing"),
		r.pressRoleStep("switch", "Allow copying text"),
		r.addStep("cover.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 10. Unlock a PDF (protected.pdf + password -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Unlock a PDF"),
		r.fillStep("Password", pdfOpenPassword),
		r.addStep("protected.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 11. Sign a PDF (cover.pdf + signer.p12 + password/reason/location -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Sign a PDF"),
		r.fillStep("Certificate password", certPassword),
		r.fillStep("Reason", "Toolsusy RPA QA"),
		r.fillStep("Location", "Local"),
		r.addStep("cover.pdf"),
		r.addStep("signer.p12"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 12. Add page numbers (multi.pdf + Label/Position/First number -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Add page numbers"),
		r.fillStep("Label", "{n} / {total}"),
		r.selectStep("Position", "Bottom right"),
		r.fillStep("First number", "1"),
		r.addStep("multi.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 13. Add a watermark (cover.pdf + Watermark text + Bold switch -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("Add a watermark"),
		r.fillStep("Watermark text", "RPA DRAFT"),
		r.selectStep("Position", "Centre"),
		r.pressRoleStep("switch", "Bold"),
		r.addStep("cover.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),

		// 14. PDF forms (cover.pdf + list action -> Results).
		r.pressStep("PDF tools"),
		r.pressStep("PDF forms"),
		r.selectStep("Action", "Flatten the form"),
		r.selectStep("Action", "List the fields"),
		r.addStep("cover.pdf"),
		r.pressStep("Start"),
		r.seeStep("Results"),
	)
}

func runPDFOptionalEnginesAll(r *robot) error {
	return steps(
		// 15. Images to PDF (libvips).
		r.pressStep("PDF tools"),
		r.pressStep("Images to PDF"),
		r.selectStep("Orientation", "Landscape"),
		r.selectStep("Fit", "Cover the page"),
		r.fillStep("Margin (points)", "12"),
		r.addStep("sprite.png"),
		func() error {
			if hasEngine("vips") {
				return steps(r.pressStep("Start"), r.seeStep("Results"))
			}
			return r.see("Engine missing")
		},

		// 16. Word to PDF (LibreOffice).
		r.pressStep("PDF tools"),
		r.pressStep("Word to PDF"),
		r.seeStep("Drop a file here"),
		func() error {
			if !hasEngine("soffice") {
				return steps(r.seeStep("Engine missing"), r.seeStep("Install LibreOffice"))
			}
			return nil
		},

		// 17. PowerPoint to PDF (LibreOffice).
		r.pressStep("PDF tools"),
		r.pressStep("PowerPoint to PDF"),
		r.seeStep("Drop a file here"),
		func() error {
			if !hasEngine("soffice") {
				return r.see("Engine missing")
			}
			return nil
		},

		// 18. Excel to PDF (LibreOffice).
		r.pressStep("PDF tools"),
		r.pressStep("Excel to PDF"),
		r.seeStep("Drop a file here"),
		func() error {
			if !hasEngine("soffice") {
				return r.see("Engine missing")
			}
			return nil
		},

		// 19. PDF to JPG or PNG (qpdf + pdftoppm).
		r.pressStep("PDF tools"),
		r.pressStep("PDF to JPG or PNG"),
		r.fillStep("Resolution (DPI)", "150"),
		r.addStep("cover.pdf"),
		func() error {
			if hasEngine("qpdf") && hasEngine("pdftoppm") {
				return steps(r.pressStep("Start"), r.seeStep("Results"))
			}
			return steps(r.seeStep("Engine missing"), r.seeStep("Install Poppler"))
		},

		// 20. PDF to PDF/A (qpdf + gs).
		r.pressStep("PDF tools"),
		r.pressStep("PDF to PDF/A"),
		r.selectStep("PDF/A conformance", "3"),
		r.selectStep("PDF/A conformance", "2"),
		r.addStep("cover.pdf"),
		func() error {
			if hasEngine("qpdf") && hasEngine("gs") {
				return steps(r.pressStep("Start"), r.seeStep("Results"))
			}
			return steps(r.seeStep("Engine missing"), r.seeStep("Install Ghostscript"))
		},

		// 21. PDF to text or Markdown (qpdf + pdftotext).
		r.pressStep("PDF tools"),
		r.pressStep("PDF to text or Markdown"),
		r.selectStep("Format", "markdown"),
		r.pressRoleStep("switch", "Keep column layout"),
		r.pressRoleStep("switch", "Rule between pages (Markdown)"),
		r.addStep("cover.pdf"),
		func() error {
			if hasEngine("qpdf") && hasEngine("pdftotext") {
				return steps(r.pressStep("Start"), r.seeStep("Results"))
			}
			return r.see("Engine missing")
		},

		// 22. Compress a PDF (qpdf + gs).
		r.pressStep("PDF tools"),
		r.pressStep("Compress a PDF"),
		r.selectStep("Compression level", "Strong"),
		r.selectStep("Compression level", "Balanced"),
		r.addStep("cover.pdf"),
		func() error {
			if hasEngine("qpdf") && hasEngine("gs") {
				return steps(r.pressStep("Start"), r.seeStep("Results"))
			}
			return r.see("Engine missing")
		},

		// 23. OCR a PDF or picture (ocrmypdf).
		r.pressStep("PDF tools"),
		r.pressStep("OCR a PDF or picture"),
		r.pressRoleStep("switch", "Straighten tilted pages"),
		r.addStep("cover.pdf"),
		func() error {
			if hasEngine("ocrmypdf") {
				return steps(r.pressStep("Start"), r.seeStep("Results"))
			}
			return steps(r.seeStep("Engine missing"), r.seeStep("Install OCRmyPDF"))
		},

		// 24. Compare two PDFs (qpdf + pdftotext).
		r.pressStep("PDF tools"),
		r.pressStep("Compare two PDFs"),
		r.addStep("cover.pdf"),
		r.addStep("annex.pdf"),
		func() error {
			if hasEngine("qpdf") && hasEngine("pdftotext") {
				return steps(r.pressStep("Start"), r.seeStep("Results"))
			}
			return r.see("Engine missing")
		},
	)
}

func runDevDataAndSchema(r *robot) error {
	return steps(
		r.pressStep("Developer tools"),
		r.captureStep("cat-dev"),

		// 1 & 2. Format and validate JSON + Convert JSON, YAML, CSV and XML (shared dataToolView).
		r.pressStep("Format and validate JSON"),
		r.writeStep("Data input", `{"z":1,"a":2,"tool":"toolsusy","offline":true}`),
		r.seeStep("Valid JSON"),
		r.captureStep("14-data-valid"),
		r.pressAnyStep("4 spaces"),
		r.pressAnyStep("Minified"),
		r.pressAnyStep("2 spaces"),
		r.pressRoleStep("switch", "Sort keys"),
		r.pressStep("Copy output"),
		r.seeStep("Copied"),
		// Convert JSON -> YAML, JSON -> XML, JSON -> CSV with formula injection guard!
		r.selectStep("Target format", "YAML"),
		r.seeStep("Valid JSON"),
		r.selectStep("Target format", "XML"),
		r.seeStep("Valid JSON"),
		r.writeStep("Data input", `[{"name":"alice","formula":"=SUM(A1)"}]`),
		r.selectStep("Target format", "CSV"),
		r.seeContainsStep("Cells that a spreadsheet would run as a formula"),
		r.pressRoleStep("switch", "Safe for spreadsheets: add an apostrophe to those cells"),
		r.selectStep("Target format", "JSON"),
		// Sample, Clear, and Invalid JSON error banner check.
		r.pressStep("Sample"),
		r.seeStep("Valid JSON"),
		r.pressStep("Clear"),
		r.seeStep("Empty input"),
		r.writeStep("Data input", "{\n  \"broken\": true,\n}"),
		r.seeContainsStep("Invalid JSON"),
		r.captureStep("15-data-invalid"),
		// Also open "Convert JSON, YAML, CSV and XML" entry directly from catalog.
		r.pressStep("Developer tools"),
		r.pressStep("Convert JSON, YAML, CSV and XML"),
		r.seeStep("Format, validate and convert data"),

		// 3. Validate against a JSON Schema (Document mode invalid & valid + LLM tool definition mode).
		r.pressStep("Developer tools"),
		r.pressStep("Validate against a JSON Schema"),
		r.seeContainsStep("The document is not valid."),
		r.pressStep("Copy Report"),
		r.fillStep("Document", `{"name": "Alex", "age": 30}`),
		r.seeStep("The document is valid."),
		r.pressAnyStep("An LLM tool definition"),
		r.seeContainsStep("Detected format:"),
		r.pressAnyStep("A document against a schema"),
	)
}

func runDevTextAndSecrets(r *robot) error {
	// Valid future JWT (exp 2099), expired JWT (exp 2000), and unsigned JWT.
	validJWT := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9." +
		"eyJzdWIiOiJycGEiLCJleHAiOjQxMDI0NDQ4MDB9.sig123"
	expiredJWT := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9." +
		"eyJzdWIiOiJycGEiLCJleHAiOjk0NjY4NDgwMH0.sig123"
	unsignedJWT := "eyJhbGciOiJub25lIn0.eyJzdWIiOiJycGEifQ."

	return steps(
		// 4. Diff JSON and text (Text mode changed/equal + JSON mode changed/equal).
		r.pressStep("Developer tools"),
		r.pressStep("Diff JSON and text"),
		r.fillStep("Right", "one\ntwo\n3"),
		r.seeStep("Lines added: 1, removed: 1"),
		r.captureStep("17-diff"),
		r.pressStep("Copy Differences"),
		r.pressAnyStep("JSON, key by key"),
		r.fillStep("Left", `{"a":1,"b":2}`),
		r.fillStep("Right", `{"b":2,"a":1}`),
		r.seeStep("The documents are equal. Key order does not count."),
		r.fillStep("Right", `{"a":1,"b":9}`),
		r.seeStep("Changes: 1"),
		// Restore Text mode with sample diff for later Light theme screenshot regression.
		r.pressAnyStep("Text, line by line"),
		r.fillStep("Left", "one\ntwo\nthree"),
		r.fillStep("Right", "one\ntwo\n3"),
		r.seeStep("Lines added: 1, removed: 1"),

		// 5. Hash and HMAC (Text + HMAC key + Copy SHA-256 + File mode on sprite.png).
		r.pressStep("Developer tools"),
		r.pressStep("Hash and HMAC"),
		r.fillStep("Text", "toolsusy"),
		r.seeStep("Copy SHA-256"),
		r.fillStep("HMAC key (optional)", "secret-hmac"),
		r.pressStep("Copy SHA-256"),
		r.captureStep("16-hash"),
		r.pressAnyStep("File"),
		r.fillStep("File path", filepath.Join(r.dir, "sprite.png")),
		r.pressStep("Add path"),
		r.seeStep("sprite.png"),
		r.seeStep("Copy SHA-256"),
		r.pressStep("Clear"),
		r.pressAnyStep("Text"),

		// 6. Strong password generator (Length, all 5 toggles, all-off error, Generate another, Copy).
		r.pressStep("Developer tools"),
		r.pressStep("Strong password generator"),
		r.pressStep("Increase"),
		r.pressStep("Decrease"),
		r.pressRoleStep("switch", "Avoid look-alikes (O 0 l 1 I)"),
		r.pressRoleStep("switch", "Lowercase (a-z)"),
		r.pressRoleStep("switch", "Uppercase (A-Z)"),
		r.pressRoleStep("switch", "Digits (0-9)"),
		r.pressRoleStep("switch", "Symbols"),
		r.seeStep("choose at least one character type"),
		r.pressRoleStep("switch", "Lowercase (a-z)"),
		r.pressRoleStep("switch", "Uppercase (A-Z)"),
		r.pressRoleStep("switch", "Digits (0-9)"),
		r.pressRoleStep("switch", "Symbols"),
		r.pressStep("Generate another"),
		r.pressStep("Copy Password"),
		r.captureStep("18-password"),

		// 7. UUID and ULID (v7, v4, ULID, count, Generate, Copy, timestamp probe valid & invalid).
		r.pressStep("Developer tools"),
		r.pressStep("UUID and ULID"),
		r.pressAnyStep("UUID v4"),
		r.pressAnyStep("ULID"),
		r.pressAnyStep("UUID v7"),
		r.pressStep("Increase"),
		r.pressStep("Generate"),
		r.pressStep("Copy Identifiers"),
		r.fillStep("Read the time out of a UUID v7 or ULID", "not-an-id"),
		r.seeStep("That is not a UUID v7 or a ULID, so it carries no time."),
		r.fillStep("Read the time out of a UUID v7 or ULID", "018f4b2a-7c00-7000-8000-000000000001"),
		r.seeContainsStep("UUID v7 made at"),

		// 8. Base64 encode and decode (URL-safe switch, Use result as input, Decode round-trip, invalid Base64).
		r.pressStep("Developer tools"),
		r.pressStep("Base64 encode and decode"),
		r.fillStep("Input", "Hello Toolsusy RPA"),
		r.pressRoleStep("switch", "URL-safe, no padding"),
		r.pressRoleStep("switch", "URL-safe, no padding"),
		r.pressStep("Copy Output"),
		r.pressStep("Use result as input"),
		r.pressAnyStep("Base64 to text"),
		r.seeContainsStep("Hello Toolsusy RPA"),
		r.fillStep("Input", "!!!invalid-base64!!!"),
		r.seeContainsStep("not valid Base64"),
		r.pressAnyStep("Text to Base64"),

		// 9. Decode a JWT (valid future, expired, unsigned, malformed, Copy Header & Payload).
		r.pressStep("Developer tools"),
		r.pressStep("Decode a JWT"),
		r.fillStep("Token", validJWT),
		r.seeContainsStep("Not expired:"),
		r.pressStep("Copy Header"),
		r.pressStep("Copy Payload"),
		r.fillStep("Token", expiredJWT),
		r.seeContainsStep("Expired:"),
		r.fillStep("Token", unsignedJWT),
		r.seeStep("The token has an empty signature."),
		r.fillStep("Token", "bad.jwt"),
		r.seeStep("a JWT has three dot-separated parts"),
	)
}

func runBrazilAll(r *robot) error {
	return steps(
		// 1. CPF and CNPJ (switches, generate, valid/invalid CPF & CNPJ).
		r.pressStep("Developer tools"),
		r.pressAnyStep("Brazil"),
		r.pressStep("CPF and CNPJ"),
		r.pressRoleStep("switch", "With punctuation"),
		r.pressRoleStep("switch", "With punctuation"),
		r.pressRoleStep("switch", "Alphanumeric CNPJ"),
		r.pressStep("Generate a pair"),
		r.pressStep("Copy CPF"),
		r.pressStep("Copy CNPJ"),
		r.pressRoleStep("switch", "Alphanumeric CNPJ"),
		r.fillStep("Check a CPF", "111.111.111-11"),
		r.seeStep("The check digits are wrong."),
		r.fillStep("Check a CPF", "529.982.247-25"),
		r.seeStep("The check digits are correct."),
		r.fillStep("Check a CNPJ", "11.222.333/0001-00"),
		r.seeStep("The check digits are wrong."),
		r.fillStep("Check a CNPJ", "11.222.333/0001-81"),
		r.seeStep("The check digits are correct."),
		r.captureStep("19-cpf-cnpj"),

		// 2. Look up a CEP (offline validation + Look up button disabled/enabled state).
		r.pressStep("Developer tools"),
		r.pressAnyStep("Brazil"),
		r.pressStep("Look up a CEP"),
		r.fillStep("CEP", "123"),
		r.seeStep("A CEP has eight digits."),
		r.disabledStep("Look up", true),
		r.fillStep("CEP", "01310-100"),
		r.disabledStep("Look up", false),

		// 3. Look up a CNPJ (offline validation + Look up button disabled/enabled state).
		r.pressStep("Developer tools"),
		r.pressAnyStep("Brazil"),
		r.pressStep("Look up a CNPJ"),
		r.fillStep("CNPJ", "11.222.333/0001-00"),
		r.seeStep("The check digits are wrong, so nothing was looked up."),
		r.disabledStep("Look up", true),
		r.fillStep("CNPJ", "11.222.333/0001-81"),
		r.disabledStep("Look up", false),

		// 4. Fake person generator (Count, JSON/CSV segmented, Generate, Copy).
		r.pressStep("Developer tools"),
		r.pressAnyStep("Brazil"),
		r.pressStep("Fake person generator"),
		r.pressStep("Increase"),
		r.pressAnyStep("CSV"),
		r.pressAnyStep("JSON"),
		r.pressStep("Generate"),
		r.pressStep("Copy People"),
	)
}

func runLLMAll(r *robot) error {
	return steps(
		// 1. Count tokens (Text input + metrics + Copy).
		r.pressStep("Developer tools"),
		r.pressAnyStep("LLM & agents"),
		r.pressStep("Count tokens"),
		r.fillStep("Text", "Toolsusy runs offline on your computer with zero telemetry."),
		r.seeStep("Estimated tokens"),
		r.seeStep("Conservative upper bound"),
		r.pressStep("Copy Estimated tokens"),

		// 2. Clean LLM output (default repaired JSON + Copy + no-JSON warning).
		r.pressStep("Developer tools"),
		r.pressAnyStep("LLM & agents"),
		r.pressStep("Clean LLM output"),
		r.seeStep("JSON values found: 1"),
		r.seeStep("Repaired: trailing commas were removed."),
		r.pressStep("Copy JSON 1"),
		r.fillStep("Model reply", "Just plain text with no JSON at all."),
		r.seeStep("No valid JSON object or array in the reply."),

		// 3. Estimate LLM cost (default $45.00 + Calls increment + Reset prices + Copy).
		r.pressStep("Developer tools"),
		r.pressAnyStep("LLM & agents"),
		r.pressStep("Estimate LLM cost"),
		r.seeStep("$45.00"),
		r.captureStep("20-llm-cost"),
		r.pressNthStep("button", "Increase", 2),
		r.pressNthStep("button", "Decrease", 2),
		r.pressStep("Reset prices"),
		r.pressStep("Copy Prices"),

		// 4. Convert chat messages (OpenAI -> Anthropic, Anthropic -> OpenAI, invalid JSON error).
		r.pressStep("Developer tools"),
		r.pressAnyStep("LLM & agents"),
		r.pressStep("Convert chat messages"),
		r.seeContainsStep(`"system"`),
		r.pressStep("Copy Output"),
		r.pressAnyStep("Anthropic to OpenAI"),
		r.seeContainsStep(`"role": "system"`),
		r.fillStep("Messages", "{broken"),
		r.seeContainsStep("Expected"),
		r.pressAnyStep("OpenAI to Anthropic"),
	)
}

func runHistoryAndLightTheme(r *robot) error {
	return steps(
		r.pressStep("History"),
		r.seeStep("sprite.png"),
		r.captureStep("21-history"),
		// Status filters: Finished -> Failed -> All.
		r.pressAnyStep("Finished"),
		r.seeStep("sprite.png"),
		r.pressAnyStep("Failed"),
		r.pressAnyStep("All"),
		// Actor filters: Human -> Agent -> RPA -> CLI -> All actors.
		r.pressAnyStep("Human"),
		r.pressAnyStep("Agent"),
		r.pressAnyStep("RPA"),
		r.seeStep("sprite.png"),
		r.pressAnyStep("CLI"),
		r.pressAnyStep("All actors"),
		// Search history field.
		r.writeStep("Search history", "sprite"),
		r.seeStep("sprite.png"),
		r.writeStep("Search history", ""),
		// Light theme visual spot-checks across workbench, diff, and home drop card.
		r.pressStep("Light theme"),
		r.pressStep("Images"),
		r.pressStep("Pixel art to SVG"),
		r.captureStep("22-tool-light"),
		r.pressStep("Developer tools"),
		r.pressStep("Diff JSON and text"),
		r.seeStep("Lines added: 1, removed: 1"),
		r.captureStep("23-diff-light"),
		r.pressStep("Home"),
		r.captureStep("24-home-drop-card"),
		r.pressStep("Dark theme"),
		// Exercise Clear history button at the end of the suite and verify empty state.
		r.pressStep("History"),
		r.pressStep("Clear history"),
		r.seeStep("No runs yet"),
	)
}
