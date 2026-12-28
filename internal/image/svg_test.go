package image_test

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlexGalhardo/transylo/internal/engine"
	vipsimage "github.com/AlexGalhardo/transylo/internal/image"
)

const svgOpen = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" ` +
	`width="10" height="10">`

func wrap(body string) string { return svgOpen + body + `</svg>` }

func sanitise(tb testing.TB, in string) (string, error) {
	tb.Helper()

	var out bytes.Buffer

	err := vipsimage.SanitizeSVG(&out, strings.NewReader(in))

	return out.String(), err
}

// SVG is a program as much as a picture. Each of these reaches outside the
// file, or reaches a part of the XML parser with a known use-after-free
// (CVE-2026-6653, the DTD internal subset), and none may get to the renderer.
func TestHostileSVGIsRefused(t *testing.T) {
	t.Parallel()

	utf16 := "\xff\xfe<\x00s\x00v\x00g\x00/\x00>\x00"

	cases := map[string]string{
		"external entity": `<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY x SYSTEM "file:///etc/passwd">]>` +
			wrap(`<text>&x;</text>`),
		"billion laughs": `<!DOCTYPE svg [<!ENTITY a "ha"><!ENTITY b "&a;&a;">]>` + wrap(`<text>&b;</text>`),
		"external DTD": `<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://evil.test/svg.dtd">` +
			wrap(``),
		"doctype after root":       wrap(`<!DOCTYPE x>`),
		"undeclared entity":        wrap(`<text>&xxe;</text>`),
		"stylesheet instruction":   `<?xml-stylesheet href="http://evil.test/a.css"?>` + wrap(``),
		"image from disk":          wrap(`<image href="file:///etc/passwd"/>`),
		"image from the network":   wrap(`<image xlink:href="http://169.254.169.254/latest"/>`),
		"relative image":           wrap(`<image href="../../secret.png"/>`),
		"embedded data image":      wrap(`<image href="data:image/svg+xml;base64,PHN2Zz4="/>`),
		"xlink under other prefix": wrap(`<use xmlns:z="http://www.w3.org/1999/xlink" z:href="other.svg#a"/>`),
		"external use":             wrap(`<use href="http://evil.test/a.svg#x"/>`),
		"external feImage":         wrap(`<filter id="f"><feImage href="/etc/passwd"/></filter>`),
		"external gradient":        wrap(`<linearGradient xlink:href="a.svg#g"/>`),
		"url in attribute":         wrap(`<rect fill="url(http://evil.test/a#p)"/>`),
		"url quoted and spaced":    wrap(`<rect filter="URL( 'file:///etc/passwd' )"/>`),
		"url in style attribute":   wrap(`<rect style="fill:url(//evil.test/p)"/>`),
		"url through char refs":    wrap(`<rect fill="u&#114;l(http://evil.test/p)"/>`),
		"url through CSS escape":   wrap(`<rect style="fill:u\72l(http://evil.test/p)"/>`),
		"url behind a CSS comment": wrap(`<rect style="fill:url(/**/http://evil.test/p)"/>`),
		"import in style":          wrap(`<style>@import "http://evil.test/a.css";</style>`),
		"import split by comment":  wrap(`<style>@im<!-- x -->port url(a.css);</style>`),
		"import split by CDATA":    wrap(`<style>@im<![CDATA[port "a.css";]]></style>`),
		"url in style element":     wrap(`<style>rect{fill:url(http://evil.test/p)}</style>`),
		"element in style":         wrap(`<style>a{}<g/>b{}</style>`),
		"xinclude":                 wrap(`<xi:include xmlns:xi="http://www.w3.org/2001/XInclude" href="/etc/passwd"/>`),
		"xinclude as default ns":   wrap(`<include xmlns="http://www.w3.org/2001/XInclude" href="a"/>`),
		"other encoding":           `<?xml version="1.0" encoding="UTF-7"?>` + wrap(``),
		"UTF-16":                   utf16,
		"not an SVG":               `<html><body/></html>`,
		"two roots":                wrap(``) + wrap(``),
		"unclosed":                 svgOpen + `<g>`,
		"mismatched tags":          wrap(`<g></rect>`),
		"empty":                    ``,
		"nested too deeply":        wrap(strings.Repeat(`<g>`, 1000) + strings.Repeat(`</g>`, 1000)),
		"too many elements":        wrap(strings.Repeat(`<g/>`, 200_001)),
	}

	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := sanitise(t, in)

			refusal, ok := errors.AsType[*vipsimage.SVGError](err)
			if !ok {
				t.Fatalf("err = %v, want a *image.SVGError", err)
			}

			if refusal.Message() == "" {
				t.Error("the refusal says nothing")
			}
		})
	}
}

func TestAnSVGPastTheSizeLimitIsRefused(t *testing.T) {
	t.Parallel()

	in := wrap(`<desc>` + strings.Repeat("a", vipsimage.MaxSVGBytes) + `</desc>`)

	_, err := sanitise(t, in)

	refusal, ok := errors.AsType[*vipsimage.SVGError](err)
	if !ok || !refusal.TooLarge {
		t.Fatalf("err = %v, want a too-large refusal", err)
	}
}

// What a design tool writes has to come through: gradients and clips by
// fragment, a style sheet, text, and the tool's own private elements, which
// are dropped along with anything that runs.
func TestAnOrdinarySVGSurvives(t *testing.T) {
	t.Parallel()

	in := "\ufeff" + `<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<!-- Created with Inkscape -->
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"
  xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" width="64" height="64" viewBox="0 0 64 64"
  inkscape:export-filename="C:\art\a.png" onload="alert(1)">
  <metadata><rdf xmlns="http://www.w3.org/1999/02/22-rdf-syntax-ns#"/></metadata>
  <inkscape:grid type="xygrid"/>
  <script>fetch('http://evil.test')</script>
  <foreignObject><iframe xmlns="http://www.w3.org/1999/xhtml" src="http://evil.test"/></foreignObject>
  <defs>
    <linearGradient id="a"><stop offset="0" stop-color="#f00"/></linearGradient>
    <linearGradient id="b" xlink:href="#a"/>
    <clipPath id="c"><rect width="10" height="10"/></clipPath>
  </defs>
  <style type="text/css"><![CDATA[ .k > rect { fill: url(#b); font-family: "Inter" } ]]></style>
  <a xlink:href="https://example.com/"><rect class="k" width="32" height="32" clip-path="url(#c)"
    style="fill:url('#a');stroke:#000" data-name="a\b"/></a>
  <use href="#c"/>
  <text x="1" y="1">Fish &amp; chips &lt;b&gt;</text>
</svg>`

	out, err := sanitise(t, in)
	if err != nil {
		t.Fatalf("sanitise: %v", err)
	}

	for _, want := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"`,
		`viewBox="0 0 64 64"`, `xlink:href="#a"`, `<use href="#c">`, `fill: url(#b)`,
		`clip-path="url(#c)"`, `Fish &amp; chips &lt;b&gt;`, `<rect class="k"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("lost %q:\n%s", want, out)
		}
	}

	for _, gone := range []string{
		"inkscape", "script", "onload", "foreignObject", "iframe", "evil.test", "example.com",
		"metadata", "<!", "Created with",
	} {
		if strings.Contains(out, gone) {
			t.Errorf("kept %q:\n%s", gone, out)
		}
	}

	decoder := xml.NewDecoder(strings.NewReader(out))

	for {
		if _, err := decoder.Token(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("the output is not well formed: %v\n%s", err, out)
		}
	}
}

// Whatever goes in, what comes out holds no declaration and no instruction,
// and is already clean.
func FuzzSanitizeSVG(f *testing.F) {
	f.Add(wrap(`<rect fill="url(#a)"/>`))
	f.Add(`<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY a "b">]><svg/>`)
	f.Add(wrap(`<style><![CDATA[]]]]><![CDATA[><!DOCTYPE x>]]></style>`))
	f.Add(wrap(`<text a="&#60;!DOCTYPE">&#60;?pi?&#62;</text>`))

	f.Fuzz(func(t *testing.T, in string) {
		out, err := sanitise(t, in)
		if err != nil {
			return
		}

		body := strings.TrimPrefix(out, `<?xml version="1.0" encoding="UTF-8"?>`)
		if strings.Contains(body, "<!") || strings.Contains(body, "<?") {
			t.Fatalf("a declaration survived %q:\n%s", in, out)
		}

		again, err := sanitise(t, out)
		if err != nil || again != out {
			t.Fatalf("not stable for %q: %v\n%s\n%s", in, err, out, again)
		}
	})
}

// svgRunner stands in for libvips: it reports an SVG of the given size, and
// keeps the bytes of the file the first probe was given.
type svgRunner struct {
	width, height string
	commands      []engine.Command
	read          string
}

func (r *svgRunner) Run(_ context.Context, cmd engine.Command) (engine.Result, error) {
	r.commands = append(r.commands, cmd)

	if cmd.Stdout == nil {
		return engine.Result{}, nil
	}

	if r.read == "" {
		body, err := os.ReadFile(cmd.Args[len(cmd.Args)-1])
		if err != nil {
			return engine.Result{}, err
		}

		r.read = string(body)
	}

	_, err := cmd.Stdout.Write([]byte("width: " + r.width + "\nheight: " + r.height + "\nvips-loader: svgload\n"))

	return engine.Result{}, err
}

// rendered reports whether anything beyond the header probe ran.
func (r *svgRunner) rendered() bool {
	for i := range r.commands {
		if r.commands[i].Path == "vips" {
			return true
		}
	}

	return false
}

func render(t *testing.T, body, name string, o vipsimage.EditOptions, runner *svgRunner) error {
	t.Helper()

	dir := t.TempDir()
	input := filepath.Join(dir, name)

	if err := os.WriteFile(input, []byte(body), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err := vipsimage.Edit(context.Background(), vipsimage.Engine{Vips: "vips", VipsHeader: "vipsheader"},
		runner, dir, input, o)

	return err
}

func toPNG() vipsimage.EditOptions {
	return vipsimage.EditOptions{Encode: vipsimage.Options{To: vipsimage.PNG}}
}

// No process may open the upload itself: the probe parses the XML too.
func TestTheEngineOnlyEverReadsTheSanitisedCopy(t *testing.T) {
	t.Parallel()

	runner := &svgRunner{width: "10", height: "10"}

	if err := render(t, wrap(`<script>x</script><rect/>`), "input.svg", toPNG(), runner); err != nil {
		t.Fatalf("render: %v", err)
	}

	if !strings.Contains(runner.read, "<rect") || strings.Contains(runner.read, "script") {
		t.Errorf("the probe read:\n%s", runner.read)
	}

	for _, cmd := range runner.commands {
		if strings.Contains(strings.Join(cmd.Args, " "), "input.svg") {
			t.Errorf("%s was given the upload: %v", cmd.Path, cmd.Args)
		}
	}
}

// The content decides, not the name, and a path relative to the job directory
// is read from there, as the engine would read it.
func TestMarkupIsSanitisedWhateverItIsCalled(t *testing.T) {
	t.Parallel()

	hostile := `<!DOCTYPE svg [<!ENTITY a "b">]>` + wrap(``)

	for name, body := range map[string]string{
		"input.png":  hostile,
		"input.svg":  "\n\t  " + hostile,
		"input.jpg":  strings.Repeat(" ", 5000) + hostile,
		"input.webp": "\x1f\x8b\x08\x00compressed svg",
	} {
		runner := &svgRunner{width: "10", height: "10"}

		err := render(t, body, name, toPNG(), runner)
		if _, ok := errors.AsType[*vipsimage.SVGError](err); !ok || len(runner.commands) != 0 {
			t.Errorf("%s: err = %v after %d processes", name, err, len(runner.commands))
		}
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "relative.svg"), []byte(hostile), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	runner := &svgRunner{width: "10", height: "10"}
	e := vipsimage.Engine{Vips: "vips", VipsHeader: "vipsheader"}

	for name, run := range map[string]func() error{
		"convert": func() error {
			_, err := vipsimage.Convert(context.Background(), e, runner, dir, "relative.svg",
				vipsimage.Options{To: vipsimage.PNG})

			return err
		},
		"compress": func() error {
			_, err := vipsimage.Compress(context.Background(), e, runner, dir, "relative.svg",
				vipsimage.CompressOptions{})

			return err
		},
	} {
		if _, ok := errors.AsType[*vipsimage.SVGError](run()); !ok || len(runner.commands) != 0 {
			t.Errorf("%s ran %d processes on a hostile file", name, len(runner.commands))
		}
	}
}

// An AVIF's leading box length can be the byte '<'; a comment can spell the
// same "ftyp" at the same place.
func TestOnlyARealMediaBoxEscapesTheSanitiser(t *testing.T) {
	t.Parallel()

	avif := "\x00\x00\x00<ftypavif" + strings.Repeat("\x00", 64)
	runner := &svgRunner{width: "10", height: "10"}

	if err := render(t, avif, "input.avif", toPNG(), runner); err != nil || runner.read != avif {
		t.Errorf("an AVIF was treated as markup: %v", err)
	}

	runner = &svgRunner{width: "10", height: "10"}
	err := render(t, `<!--ftyp --><!DOCTYPE svg>`+wrap(``), "input.svg", toPNG(), runner)

	if _, ok := errors.AsType[*vipsimage.SVGError](err); !ok {
		t.Errorf("err = %v, want a refusal", err)
	}
}

// A vector image renders at whatever size is asked for, so the cap has to be
// on the result as well as on the file's own size.
func TestAnSVGCannotBeRenderedPastThePixelCap(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		width, height string
		options       vipsimage.Options
	}{
		"declared size": {"100000", "100000", vipsimage.Options{}},
		"upscaled fit": {"10", "10", vipsimage.Options{
			Resize: vipsimage.ResizeFit, Width: 20000, Upscale: true,
		}},
		"fill that renders far more than it keeps": {"10", "10", vipsimage.Options{
			Resize: vipsimage.ResizeFill, Width: 10, Height: 20000, Upscale: true,
		}},
		"exact": {"10", "10", vipsimage.Options{Resize: vipsimage.ResizeExact, Width: 20000, Height: 20000}},
	}

	for name, c := range cases {
		c.options.To = vipsimage.PNG
		runner := &svgRunner{width: c.width, height: c.height}

		err := render(t, wrap(``), "input.svg", vipsimage.EditOptions{Encode: c.options}, runner)
		if _, ok := errors.AsType[*vipsimage.DimensionError](err); !ok || runner.rendered() {
			t.Errorf("%s: err = %v, rendered = %v", name, err, runner.rendered())
		}
	}

	runner := &svgRunner{width: "10", height: "10"}
	options := vipsimage.EditOptions{Encode: vipsimage.Options{
		To: vipsimage.PNG, Resize: vipsimage.ResizeFit, Width: 20000,
	}}

	if err := render(t, wrap(``), "input.svg", options, runner); err != nil {
		t.Errorf("a fit that does not upscale renders at the file's own size: %v", err)
	}
}

// An SVG usually has no background, and JPEG has no transparency: left to the
// encoder, a black drawing comes out on black.
func TestAnSVGBecomesAJPEGOnWhite(t *testing.T) {
	t.Parallel()

	for name, edit := range map[string]vipsimage.EditOptions{
		"plain":   {},
		"rotated": {Rotate: vipsimage.Rotate90},
	} {
		for _, to := range []vipsimage.Format{vipsimage.JPEG, vipsimage.PNG} {
			edit.Encode = vipsimage.Options{To: to}
			runner := &svgRunner{width: "10", height: "10"}

			if err := render(t, wrap(``), "input.svg", edit, runner); err != nil {
				t.Fatalf("%s to %s: %v", name, to, err)
			}

			var save string

			for _, cmd := range runner.commands {
				if len(cmd.Args) > 2 && cmd.Args[0] == "thumbnail" {
					save = cmd.Args[2]
				}
			}

			if got := strings.Contains(save, "background=255"); got != (to == vipsimage.JPEG) {
				t.Errorf("%s to %s saves as %s", name, to, save)
			}
		}
	}
}

func TestSVGIsReadAndNeverWritten(t *testing.T) {
	t.Parallel()

	if format, ok := vipsimage.FormatOf("image/svg+xml"); !ok || format != vipsimage.SVG {
		t.Fatalf("FormatOf = %q, %v", format, ok)
	}

	listing := "  VipsForeignLoadSvgFile (svgload), load SVG with rsvg (.svg, .svgz, .svg.gz)\n"
	runner := &recording{listing: listing}

	caps, err := vipsimage.Capabilities(context.Background(),
		vipsimage.Engine{Vips: "vips", VipsHeader: "vipsheader"}, runner, t.TempDir())
	if err != nil {
		t.Fatalf("capabilities: %v", err)
	}

	for _, c := range caps {
		if c.Format == vipsimage.SVG && (!c.Read || c.Write) {
			t.Errorf("SVG read=%v write=%v", c.Read, c.Write)
		}
	}
}

// recording answers `vips -l` with a listing.
type recording struct{ listing string }

func (r *recording) Run(_ context.Context, cmd engine.Command) (engine.Result, error) {
	if cmd.Stdout != nil {
		if _, err := cmd.Stdout.Write([]byte(r.listing)); err != nil {
			return engine.Result{}, err
		}
	}

	return engine.Result{}, nil
}
