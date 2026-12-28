package image

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// An SVG is XML that may name other files and hosts, and the parser librsvg
// uses has a use-after-free in DTD handling (CVE-2026-6653). So libvips is
// never given the file somebody uploaded: it is given a copy this package
// rewrote element by element, keeping only what draws.
//
// Rewriting rather than scanning means there is one parser whose reading
// counts. Whatever libxml2 would have made of a trick in the original bytes,
// it never sees them.

// The bounds of an SVG. A drawing is text, so these are generous for artwork
// and small for an attack.
const (
	// MaxSVGBytes is the largest SVG file rendered.
	MaxSVGBytes    = 5 << 20
	maxSVGDepth    = 256
	maxSVGElements = 200_000
)

const (
	svgNamespace      = "http://www.w3.org/2000/svg"
	xlinkNamespace    = "http://www.w3.org/1999/xlink"
	xmlNamespace      = "http://www.w3.org/XML/1998/namespace"
	xincludeNamespace = "http://www.w3.org/2001/XInclude"
	svgDeclaration    = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
)

// SVGError is an SVG this service will not render.
type SVGError struct {
	// Reason completes "That SVG file cannot be converted: ...".
	Reason string
	// TooLarge separates a limit from a refusal.
	TooLarge bool
}

// Error implements error.
func (e *SVGError) Error() string { return "image: svg refused: " + e.Reason }

// Message is the sentence to show the user.
func (e *SVGError) Message() string { return "That SVG file cannot be converted: " + e.Reason + "." }

func refuseSVG(reason string) error { return &SVGError{Reason: reason} }

const (
	reasonExternal  = "it refers to something outside the file"
	reasonMalformed = "it is not a well-formed SVG document in UTF-8"
)

// svgElements are the elements copied to the renderer. Anything else is
// dropped with its contents: scripts, foreign content, animation, and every
// editor's private elements.
var svgElements = map[string]bool{
	"svg": true, "g": true, "defs": true, "symbol": true, "use": true, "switch": true, "view": true,
	"title": true, "desc": true, "a": true, "style": true, "image": true,
	"path": true, "rect": true, "circle": true, "ellipse": true, "line": true, "polyline": true,
	"polygon": true, "text": true, "tspan": true, "textPath": true,
	"linearGradient": true, "radialGradient": true, "stop": true, "pattern": true,
	"clipPath": true, "mask": true, "marker": true, "filter": true,
	"feBlend": true, "feColorMatrix": true, "feComponentTransfer": true, "feComposite": true,
	"feConvolveMatrix": true, "feDiffuseLighting": true, "feDisplacementMap": true,
	"feDistantLight": true, "feDropShadow": true, "feFlood": true, "feFuncA": true, "feFuncB": true,
	"feFuncG": true, "feFuncR": true, "feGaussianBlur": true, "feMerge": true, "feMergeNode": true,
	"feMorphology": true, "feOffset": true, "fePointLight": true, "feSpecularLighting": true,
	"feSpotLight": true, "feTile": true, "feTurbulence": true,
}

// svgFrame is one open element.
type svgFrame struct {
	name xml.Name
	// namespaces are the prefixes this element declares.
	namespaces map[string]string
	// emit is false for a dropped element and everything inside it.
	emit bool
	// style collects a style sheet, which is only checked and written whole:
	// a rule split across comments or CDATA sections is one rule.
	style *strings.Builder
}

type svgSanitiser struct {
	out      *bufio.Writer
	stack    []svgFrame
	elements int
	rooted   bool
}

// svgSource counts what was read and remembers a failure of the reader, which
// is not the file's fault.
type svgSource struct {
	r    io.Reader
	read int
	err  error
}

func (s *svgSource) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	s.read += n

	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}

	return n, err
}

// SanitizeSVG writes to w the parts of the SVG in r that draw and reach
// nothing outside the file. It returns an *SVGError for a file that declares
// a DTD or entity, names an external resource, or breaks a limit.
func SanitizeSVG(w io.Writer, r io.Reader) error {
	source := &svgSource{r: io.LimitReader(r, MaxSVGBytes+1)}
	in := bufio.NewReader(source)

	// A byte order mark would otherwise read as text before the root.
	if head, err := in.Peek(3); err == nil && bytes.Equal(head, []byte("\xef\xbb\xbf")) {
		if _, err := in.Discard(len(head)); err != nil {
			return fmt.Errorf("image: read the svg: %w", err)
		}
	}

	s := &svgSanitiser{out: bufio.NewWriter(w)}
	err := s.copy(xml.NewDecoder(in))

	switch {
	case source.err != nil:
		return fmt.Errorf("image: read the svg: %w", source.err)
	case source.read > MaxSVGBytes:
		return &SVGError{
			Reason:   fmt.Sprintf("it is larger than the %d MB limit", MaxSVGBytes>>20),
			TooLarge: true,
		}
	case err != nil:
		return err
	}

	if err := s.out.Flush(); err != nil {
		return fmt.Errorf("image: write the sanitised svg: %w", err)
	}

	return nil
}

// copy walks the raw tokens. Raw, so that nothing is resolved on the
// document's behalf, which leaves matching the tags and the namespaces to
// this code.
func (s *svgSanitiser) copy(decoder *xml.Decoder) error {
	if err := s.write(svgDeclaration); err != nil {
		return err
	}

	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return refuseSVG(reasonMalformed)
		}

		switch t := token.(type) {
		case xml.StartElement:
			err = s.start(t)
		case xml.EndElement:
			err = s.end(t)
		case xml.CharData:
			err = s.text(t)
		case xml.Directive:
			err = refuseSVG("it has a DOCTYPE or an entity declaration; remove it and try again")
		case xml.ProcInst:
			if t.Target != "xml" {
				err = refuseSVG("it has a processing instruction, such as an external style sheet")
			}
		case xml.Comment:
		}

		if err != nil {
			return err
		}
	}

	if !s.rooted || len(s.stack) != 0 {
		return refuseSVG(reasonMalformed)
	}

	return nil
}

// write emits markup this package composed itself.
func (s *svgSanitiser) write(parts ...string) error {
	for _, part := range parts {
		if _, err := s.out.WriteString(part); err != nil {
			return fmt.Errorf("image: write the sanitised svg: %w", err)
		}
	}

	return nil
}

// escape emits text or an attribute value that came from the file.
func (s *svgSanitiser) escape(value []byte) error {
	if err := xml.EscapeText(s.out, value); err != nil {
		return fmt.Errorf("image: write the sanitised svg: %w", err)
	}

	return nil
}

// resolve returns the namespace a prefix stands for where the walk is.
func (s *svgSanitiser) resolve(prefix string) string {
	if prefix == "xml" {
		return xmlNamespace
	}

	for _, frame := range slices.Backward(s.stack) {
		if uri, ok := frame.namespaces[prefix]; ok {
			return uri
		}
	}

	return ""
}

func (s *svgSanitiser) start(t xml.StartElement) error {
	s.elements++

	switch {
	case s.elements > maxSVGElements:
		return &SVGError{Reason: "it has too many elements", TooLarge: true}
	case len(s.stack) >= maxSVGDepth:
		return &SVGError{Reason: "its elements are nested too deeply", TooLarge: true}
	case len(s.stack) == 0 && s.rooted:
		return refuseSVG(reasonMalformed)
	}

	frame := svgFrame{name: t.Name, namespaces: map[string]string{}, emit: true}

	for _, a := range t.Attr {
		switch {
		case a.Name.Space == "" && a.Name.Local == "xmlns":
			frame.namespaces[""] = a.Value
		case a.Name.Space == "xmlns":
			frame.namespaces[a.Name.Local] = a.Value
		}
	}

	parent := len(s.stack) - 1
	s.stack = append(s.stack, frame)
	current := &s.stack[len(s.stack)-1]

	if parent >= 0 {
		if s.stack[parent].style != nil {
			return refuseSVG("it has an element inside a style sheet")
		}

		current.emit = s.stack[parent].emit
	}

	if !current.emit {
		return nil
	}

	namespace := s.resolve(t.Name.Space)
	if namespace == xincludeNamespace {
		return refuseSVG(reasonExternal)
	}

	drawing := namespace == svgNamespace || namespace == ""
	root := parent < 0

	if root {
		if !drawing || t.Name.Local != "svg" {
			return refuseSVG("it is not an SVG document")
		}

		s.rooted = true
	}

	if !drawing {
		current.emit = false

		return nil
	}

	attributes, err := s.attributes(t)
	if err != nil {
		return err
	}

	if !svgElements[t.Name.Local] {
		current.emit = false

		return nil
	}

	if t.Name.Local == "style" {
		current.style = &strings.Builder{}
	}

	return s.open(t.Name.Local, attributes, root)
}

// open writes a start tag, declaring the two namespaces on the root.
func (s *svgSanitiser) open(element string, attributes []xml.Attr, root bool) error {
	if err := s.write("<", element); err != nil {
		return err
	}

	if root {
		if err := s.write(` xmlns="`, svgNamespace, `" xmlns:xlink="`, xlinkNamespace, `"`); err != nil {
			return err
		}
	}

	for _, a := range attributes {
		if err := s.write(" ", a.Name.Local, `="`); err != nil {
			return err
		}

		if err := s.escape([]byte(a.Value)); err != nil {
			return err
		}

		if err := s.write(`"`); err != nil {
			return err
		}
	}

	return s.write(">")
}

// attributes returns the attributes to copy, under the names to write them
// with, and refuses one that reaches outside the file. An element that will
// be dropped is checked too, so that its references are reported rather than
// silently lost.
func (s *svgSanitiser) attributes(t xml.StartElement) ([]xml.Attr, error) {
	var out []xml.Attr

	seen := map[string]bool{}

	for _, a := range t.Attr {
		name, local := "", a.Name.Local

		switch {
		case a.Name.Space == "xmlns" || strings.Contains(local, ":"):
		case a.Name.Space == "" && local == "xmlns":
		case a.Name.Space == "" && strings.HasPrefix(strings.ToLower(local), "on"):
		case a.Name.Space == "" && local == "href":
			name = local
		case a.Name.Space == "":
			name = local

			if err := checkValue(local, a.Value); err != nil {
				return nil, err
			}
		case local == "href" && s.resolve(a.Name.Space) == xlinkNamespace:
			name = "xlink:href"
		case (local == "space" || local == "lang") && s.resolve(a.Name.Space) == xmlNamespace:
			name = "xml:" + local
		}

		if name == "href" || name == "xlink:href" {
			// A hyperlink draws nothing and nothing follows it, so it is
			// dropped rather than refused.
			if t.Name.Local == "a" {
				continue
			}

			target := strings.TrimSpace(a.Value)
			if len(target) < 2 || target[0] != '#' {
				return nil, refuseSVG(reasonExternal)
			}
		}

		if name == "" || seen[name] {
			continue
		}

		seen[name] = true
		out = append(out, xml.Attr{Name: xml.Name{Local: name}, Value: a.Value})
	}

	return out, nil
}

// checkValue refuses an attribute that could make the renderer load
// something. Presentation attributes take the same url() a style sheet does.
func checkValue(name, value string) error {
	// Free text the renderer never parses.
	if strings.HasPrefix(name, "data-") || strings.HasPrefix(name, "aria-") {
		return nil
	}

	if name == "style" {
		return checkStyle(value)
	}

	return checkCSS(value)
}

// checkStyle also refuses every at-rule: @import loads a style sheet, and
// none of the others is needed to draw.
func checkStyle(value string) error {
	if strings.ContainsRune(value, '@') {
		return refuseSVG("its style sheet has an @ rule, such as @import")
	}

	return checkCSS(value)
}

// checkCSS allows url() only when it points at a fragment of the same file.
// Escapes are refused because they can spell url( in ways a comparison does
// not see.
func checkCSS(value string) error {
	if strings.ContainsRune(value, '\\') {
		return refuseSVG("it uses CSS escapes, which can hide a link")
	}

	rest := strings.ToLower(value)

	for {
		_, after, found := strings.Cut(rest, "url(")
		if !found {
			return nil
		}

		target := strings.TrimLeft(after, " \t\r\n\f")
		if target != "" && (target[0] == '"' || target[0] == '\'') {
			target = target[1:]
		}

		if !strings.HasPrefix(target, "#") {
			return refuseSVG(reasonExternal)
		}

		rest = after
	}
}

func (s *svgSanitiser) end(t xml.EndElement) error {
	if len(s.stack) == 0 || s.stack[len(s.stack)-1].name != t.Name {
		return refuseSVG(reasonMalformed)
	}

	frame := s.stack[len(s.stack)-1]
	s.stack = s.stack[:len(s.stack)-1]

	if !frame.emit {
		return nil
	}

	if frame.style != nil {
		if err := checkStyle(frame.style.String()); err != nil {
			return err
		}

		if err := s.escape([]byte(frame.style.String())); err != nil {
			return err
		}
	}

	return s.write("</", t.Name.Local, ">")
}

func (s *svgSanitiser) text(t xml.CharData) error {
	if len(s.stack) == 0 {
		if len(bytes.TrimSpace(t)) != 0 {
			return refuseSVG(reasonMalformed)
		}

		return nil
	}

	frame := s.stack[len(s.stack)-1]

	switch {
	case !frame.emit:
		return nil
	case frame.style != nil:
		// A strings.Builder write cannot fail.
		frame.style.Write(t)

		return nil
	default:
		return s.escape(t)
	}
}

// sniffBytes is how far into a file renderable looks for markup.
const sniffBytes = 4096

// renderable returns the path the engine may read for input: input itself for
// a raster image, and a sanitised copy in dir for anything that could be
// SVG.
//
// The content decides, never the name: libvips chooses its loader the same
// way. A relative path is read from dir, which is where the engine runs.
func renderable(dir, input string) (string, error) {
	path := input
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}

	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		// Nothing to sanitise and nothing to render: the engine reports it.
		return input, nil
	}

	if err != nil {
		return "", fmt.Errorf("image: open the input: %w", err)
	}

	defer func() { _ = file.Close() }()

	head := make([]byte, sniffBytes)

	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", fmt.Errorf("image: read the input: %w", err)
	}

	if !mayBeSVG(head[:n]) {
		return input, nil
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("image: rewind the input: %w", err)
	}

	return writeSanitised(dir, file)
}

func writeSanitised(dir string, source io.Reader) (string, error) {
	out, err := os.CreateTemp(dir, "sanitized-*.svg")
	if err != nil {
		return "", fmt.Errorf("image: create the sanitised svg: %w", err)
	}

	err = SanitizeSVG(out, source)
	if closeErr := out.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("image: close the sanitised svg: %w", closeErr)
	}

	if err != nil {
		return "", errors.Join(err, os.Remove(out.Name()))
	}

	return out.Name(), nil
}

// mayBeSVG reports whether libvips could read these first bytes as SVG:
// markup in any encoding, compressed data (svgz), or a head that is all
// padding and has not said what it is yet.
func mayBeSVG(head []byte) bool {
	switch {
	case len(head) == 0:
		return false
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b}):
		return true
	// An AVIF or HEIC box whose length byte happens to be '<'. No XML starts
	// with a zero byte and has "ftyp" there.
	case len(head) >= 8 && head[0] == 0 && string(head[4:8]) == "ftyp":
		return false
	}

	for _, mark := range []string{"\xef\xbb\xbf", "\xff\xfe", "\xfe\xff"} {
		head = bytes.TrimPrefix(head, []byte(mark))
	}

	head = bytes.TrimLeft(head, "\x00 \t\r\n\f\v")

	return len(head) == 0 || head[0] == '<'
}
