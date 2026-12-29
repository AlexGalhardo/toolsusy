package main

import (
	"os/exec"
	"path/filepath"
)

type scenario struct {
	name string
	run  func(*robot) error
}

// scenarios run in order on one window: each starts where the last one ended.
var scenarios = []scenario{
	{"first-run", func(r *robot) error {
		return steps(
			// Centered auth card: left marketing panel must not be present.
			r.absentStep("Your files stay on this computer."),
			// Toggle theme from the auth form footer and back to Dark.
			r.pressStep("Toggle theme"),
			r.captureStep("01-create-account-light"),
			r.pressStep("Toggle theme"),
			// Exercise DoClip validation rules: reject short name (<4 chars) first.
			r.fillStep("Name", "ab!"),
			r.fillStep("Email", robotEmail),
			r.fillStep("Password", robotPassword),
			r.fillStep("Confirm password", robotPassword),
			r.pressStep("Create account"),
			r.seeStep("The name field must be at least 4 characters."),
			// Reject special characters in name.
			r.fillStep("Name", "alex!"),
			r.pressStep("Create account"),
			r.seeStep("Name must use only lowercase letters and digits (no spaces or special characters)."),
			// Reject short email (<12 chars).
			r.fillStep("Name", robotName),
			r.fillStep("Email", "a@b.co"),
			r.pressStep("Create account"),
			r.seeStep("The email field must be at least 12 characters."),
			// Valid DoClip-compliant signup succeeds.
			r.fillStep("Name", robotName),
			r.fillStep("Email", robotEmail),
			r.fillStep("Password", robotPassword),
			r.fillStep("Confirm password", robotPassword),
			r.captureStep("01-create-account"),
			r.pressStep("Create account"),
			r.seeStep("Search tools"),
			r.captureStep("02-home"),
		)
	}},
	{"theme", func(r *robot) error {
		return steps(
			r.pressStep("Light theme"),
			r.captureStep("03-home-light"),
			r.pressStep("Dark theme"),
			// Exercise fullscreen toggle button and exit back to normal window.
			r.pressStep("Toggle fullscreen"),
			r.pressStep("Toggle fullscreen"),
		)
	}},
	{"navigation", func(r *robot) error {
		return steps(
			r.pressStep("Archives"),
			r.captureStep("cat-archives"),
			r.pressStep("Download media"),
			r.captureStep("screen-download"),
			r.pressStep("Transcription"),
			r.captureStep("screen-transcribe"),
			r.pressStep("Learn"),
			r.captureStep("screen-learn"),
			r.pressStep("Agents"),
			r.captureStep("screen-assistants"),
			r.pressStep("Changelog"),
			r.captureStep("screen-changelog"),
			r.pressStep("Licenses"),
			r.captureStep("screen-licenses"),
		)
	}},
	{"api-client", func(r *robot) error {
		return steps(
			r.pressStep("API Client"),
			r.seeStep("Copy as cURL"),
			r.captureStep("screen-apiclient"),
			// Execute a real offline loopback REST GET request and verify 200 OK.
			r.writeStep("Request URL", r.apiURL+"/ping"),
			r.pressStep("Send"),
			r.seeStep("200 OK"),
			r.captureStep("screen-apiclient-response"),
			// Switch across all 5 protocol tabs.
			r.pressAnyStep("GraphQL"),
			r.pressAnyStep("JSON-RPC"),
			r.pressAnyStep("gRPC"),
			r.pressAnyStep("WS / SSE"),
			r.pressAnyStep("REST"),
			// Switch environment pills and back to No Env.
			r.pressAnyStep("Local"),
			r.pressAnyStep("No Env"),
		)
	}},
	{"settings", func(r *robot) error {
		return steps(
			r.pressStep("Settings"),
			r.seeStep("CPU cores for parallel work"),
			r.seeStep("Interface zoom"),
			r.seeStep("Error reports"),
			r.captureStep("04-settings"),
			// Exercise DoClip-style Zoom 80% -> 120% -> 100% default.
			r.pressAnyStep("80%"),
			r.captureStep("04-settings-zoom-80"),
			r.pressAnyStep("120%"),
			r.captureStep("04-settings-zoom-120"),
			r.pressAnyStep("100%"),
			// Exercise live language switch PT-BR -> English.
			r.pressAnyStep("Português (BR)"),
			r.seeStep("Zoom da interface"),
			r.pressAnyStep("English"),
			r.seeStep("Interface zoom"),
		)
	}},
	{"sign-in", func(r *robot) error {
		return steps(
			r.pressStep("Sign out"),
			r.absentStep("Your files stay on this computer."),
			r.fillStep("Email", robotEmail),
			r.fillStep("Password", "not the password"),
			r.pressStep("Sign in"),
			r.seeStep("Invalid email or password."),
			r.fillStep("Password", robotPassword),
			r.pressStep("Sign in"),
			r.seeStep("Search tools"),
		)
	}},
	{"image", func(r *robot) error {
		return steps(
			// Capture the Video & audio and Images category overviews first.
			r.pressStep("Video & audio"),
			r.captureStep("cat-media"),
			// An image tool that needs no engine runs from end to end.
			r.pressStep("Images"),
			r.captureStep("cat-images"),
			r.pressStep("Pixel art to SVG"),
			r.seeStep("Drop a file here"),
			r.captureStep("05-tool-empty"),
			r.addStep("sprite.png"),
			r.seeStep("sprite.png"),
			r.captureStep("06-tool-files"),
			r.pressStep("Start"),
			r.seeStep("Results"),
			r.captureStep("07-tool-finished"),
			// And one that needs libvips says whether it is there.
			r.pressStep("Images"),
			r.pressStep("Compress an image"),
			r.seeStep("Start"),
			r.captureStep("08-image-compress"),
			r.pressStep("Images"),
			r.pressStep("Convert an image"),
			r.captureStep("09-image-convert"),
		)
	}},
	{"pdf", func(r *robot) error {
		open := []func() error{r.pressStep("PDF tools"), r.captureStep("cat-pdf"), r.pressStep("Merge PDFs")}
		if _, err := exec.LookPath("qpdf"); err != nil {
			return steps(append(open, r.seeStep("Engine missing"), r.captureStep("10-pdf-engine-missing"))...)
		}

		return steps(append(open,
			r.fillStep("PDF file path", filepath.Join(r.dir, "cover.pdf")),
			r.pressStep("Add PDF path"),
			r.seeStep("cover.pdf"),
			r.fillStep("Add PDF path", filepath.Join(r.dir, "annex.pdf")),
			r.pressStep("Add PDF path"),
			r.seeStep("annex.pdf"),
			r.captureStep("10-pdf-merge-files"),
			r.pressStep("Merge PDFs"),
			r.seeStep("Merged into one PDF"),
			r.captureStep("11-pdf-merge-finished"),
			r.pressStep("PDF tools"),
			r.pressStep("Rotate a PDF"),
			r.addStep("cover.pdf"),
			r.pressStep("Start"),
			r.seeStep("Results"),
			r.captureStep("12-pdf-rotate-finished"),
			r.pressStep("PDF tools"),
			r.pressStep("Protect a PDF"),
			r.captureStep("13-pdf-protect"),
		)...)
	}},
	{"data", func(r *robot) error {
		return steps(
			r.pressStep("Developer tools"),
			r.captureStep("cat-dev"),
			r.pressStep("Format and validate JSON"),
			r.writeStep("Data input", `{"tool":"toolsusy","offline":true}`),
			r.seeStep("Valid JSON"),
			r.captureStep("14-data-valid"),
			r.writeStep("Data input", "{\n  \"broken\": true,\n}"),
			r.captureStep("15-data-invalid"),
		)
	}},
	{"developer", func(r *robot) error {
		return steps(
			r.pressStep("Developer tools"),
			r.pressStep("Hash and HMAC"),
			r.fillStep("Text", "toolsusy"),
			r.seeStep("Copy SHA-256"),
			r.captureStep("16-hash"),
			r.pressStep("Developer tools"),
			r.pressStep("Diff JSON and text"),
			r.fillStep("Right", "one\ntwo\n3"),
			r.seeStep("Lines added: 1, removed: 1"),
			r.captureStep("17-diff"),
			r.pressStep("Developer tools"),
			r.pressStep("Strong password generator"),
			r.pressStep("Generate another"),
			r.captureStep("18-password"),
		)
	}},
	{"brazil-and-llm", func(r *robot) error {
		// The lookups are left out: the robot does not depend on the internet.
		return steps(
			r.pressStep("Developer tools"),
			r.pressStep("Brazil"),
			r.pressStep("CPF and CNPJ"),
			r.pressStep("Generate a pair"),
			r.fillStep("Check a CPF", "529.982.247-25"),
			r.seeStep("The check digits are correct."),
			r.captureStep("19-cpf-cnpj"),
			r.pressStep("Developer tools"),
			r.pressStep("LLM & agents"),
			r.pressStep("Estimate LLM cost"),
			r.seeStep("$45.00"),
			r.captureStep("20-llm-cost"),
		)
	}},
	{"history", func(r *robot) error {
		return steps(
			r.pressStep("Queue & history"),
			r.seeStep("sprite.png"),
			r.captureStep("21-history"),
			// Exercise actor filter & status filter buttons.
			r.pressAnyStep("RPA"),
			r.seeStep("sprite.png"),
			r.pressAnyStep("All actors"),
			r.pressStep("Light theme"),
			r.pressStep("Images"),
			r.pressStep("Pixel art to SVG"),
			r.captureStep("22-tool-light"),
			r.pressStep("Developer tools"),
			r.pressStep("Diff JSON and text"),
			// The screen kept what was typed into it.
			r.seeStep("Lines added: 1, removed: 1"),
			r.captureStep("23-diff-light"),
			r.pressStep("Home"),
			r.captureStep("24-home-drop-card"),
			r.pressStep("Dark theme"),
		)
	}},
}

// steps runs each step until one fails.
func steps(all ...func() error) error {
	for _, step := range all {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (r *robot) fillStep(label, text string) func() error {
	return func() error { return r.fill(label, text) }
}

func (r *robot) pressStep(label string) func() error { return func() error { return r.press(label) } }

func (r *robot) pressAnyStep(label string) func() error {
	return func() error { return r.pressAny(label) }
}

func (r *robot) seeStep(label string) func() error { return func() error { return r.see(label) } }

func (r *robot) absentStep(label string) func() error {
	return func() error { return r.absent(label) }
}

// addStep adds one of the seed files to the generic tool screen.
func (r *robot) addStep(name string) func() error {
	return func() error {
		return steps(r.fillStep("File path", filepath.Join(r.dir, name)), r.pressStep("Add path"))
	}
}

func (r *robot) writeStep(label, text string) func() error {
	return func() error { return r.write(label, text) }
}

func (r *robot) captureStep(name string) func() error { return func() error { return r.capture(name) } }

func (r *robot) see(label string) error {
	_, err := r.find("", label)

	return err
}
