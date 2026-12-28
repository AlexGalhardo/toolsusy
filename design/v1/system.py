"""The design system sheet, one per theme: colours, type, spacing, components with their states and contrast."""

import contrast
import ds
from ds import (
	I,
	M,
	Node,
	R,
	T,
	button,
	checkbox,
	chips,
	cores,
	field,
	hr,
	iconbtn,
	logo,
	panel,
	progress,
	route,
	segmented,
	slider,
	switch,
	tag,
	tooltip,
)

OUT = ds.HERE / "00-design-system"
W, H = 1920, 2480

TOKENS = [
	("bg", "Window"),
	("side", "Sidebar"),
	("surface", "Panel"),
	("raised", "Button, track"),
	("line", "Divider"),
	("field", "Input border"),
	("text", "Text"),
	("muted", "Secondary"),
	("dim", "Hint"),
	("acc", "Signature"),
	("soft", "Selection"),
	("onacc", "On signature"),
	("ok", "Finished"),
	("warn", "Warning, online"),
	("danger", "Failed"),
]
TYPE = [
	("Screen title", 24, 2, False, "24 bold"),
	("Dialog and article title", 18, 2, False, "18 bold"),
	("Section title", 15, 1, False, "15 semi bold"),
	("Body, buttons, rows", 14, 0, False, "14 regular"),
	("Dense rows and options", 13, 0, False, "13 regular"),
	("Hints and captions", 12, 0, False, "12 regular, the smallest"),
	("8.4 MB · 4032 × 3024 · 62%", 12, 0, True, "12 Liberation Mono, figures"),
]
ICONS = [
	"house",
	"image",
	"film",
	"file-text",
	"archive",
	"download",
	"code-xml",
	"captions",
	"history",
	"book-open",
	"bot",
	"sparkles",
	"settings",
	"search",
	"sun",
	"moon",
	"upload",
	"folder-open",
	"plus",
	"x",
	"check",
	"circle-check",
	"circle-alert",
	"triangle-alert",
	"info",
	"globe",
	"lock",
	"key-round",
	"shield-check",
	"cpu",
	"refresh-cw",
	"trash-2",
	"copy",
	"maximize",
]
WIDGETS = [
	("Sidebar", "Sidebar"),
	("Buttons", "Button"),
	("Text and number fields", "Text input, number input"),
	("Select", "Select"),
	("Segmented", "Segmented control"),
	("Checkbox, switch, slider", "Checkbox, switch, slider"),
	("Progress", "Progress bar, meter"),
	("Code boxes (2FA)", "One-time code input"),
	("File and history lists", "List, table"),
	("Update window", "Dialog"),
	("Toast and tooltip", "Toast, tooltip"),
	("Editors (JSON)", "Code editor"),
	("Icons", "Icon (SVG, text colour)"),
]


def card(x: float, y: float, w: float, h: float, title: str) -> list[Node]:
	return [panel(x, y, w, h), T(x + 24, y + 20, title, 18, "text", 2)]


def swatches(x: float, y: float, mode: str) -> list[Node]:
	pal = ds.palette(mode)
	out = [T(x, y, f"{mode.capitalize()} theme", 14, "text", 1)]
	for i, (key, label) in enumerate(TOKENS):
		cx, cy = x + (i % 5) * 172, y + 28 + (i // 5) * 104
		out += [
			R(cx, cy, 160, 48, pal[key], 8, "field"),
			T(cx, cy + 56, label, 12, "text", 1, 160),
			T(cx, cy + 75, f"{key}  {pal[key]}", 12, "muted", 0, mono=True),
		]
	return out


def states(x: float, y: float) -> list[Node]:
	"""Rows are components, columns are states."""
	cols = ["Default", "Hover", "Focus", "Disabled", "Error", "Loading"]
	out = [T(x + 200 + i * 270, y, c.upper(), 12, "dim", 1) for i, c in enumerate(cols)]
	rows = [
		"Primary button",
		"Secondary button",
		"Quiet button",
		"Danger button",
		"Text field",
		"Select",
		"Checkbox",
		"Switch",
		"List row",
	]
	cy = y + 28
	for r, label in enumerate(rows):
		h = 92 if label in ("Text field", "Select") else 56
		out += [hr(x, cy, 200 + 6 * 270 - 40), M(x, cy + 30, label, 13, "text", 1)]
		for i, state in enumerate(cols):
			cx, by = x + 200 + i * 270, cy + 12
			if r < 4:
				kind = ["primary", "secondary", "quiet", "danger"][r]
				name, icon = [
					("Convert", "arrow-right"),
					("Add files", "plus"),
					("Cancel", "x"),
					("Delete", "trash-2"),
				][r]
				if state == "Error":
					out.append(
						M(cx, by + 18, "Errors show next to the field", 12, "dim")
						if r == 0
						else M(cx, by + 18, "Not used", 12, "dim")
					)
					continue
				if state == "Loading":
					name = ["Converting", "Adding", "Cancelling", "Deleting"][r]
				out += button(cx, by, name, icon, kind, 36, 14, 150, state.lower() if state != "Default" else "default")
			elif label in ("Text field", "Select"):
				select = label == "Select"
				key = {
					"Default": "default",
					"Hover": "default",
					"Focus": "focus",
					"Disabled": "disabled",
					"Error": "error",
					"Loading": "default",
				}[state]
				value = "Checking…" if state == "Loading" else ("WebP" if select else "1920")
				hint = ("Choose a format" if select else "Use 0 to 20000") if state == "Error" else None
				out += field(
					cx,
					by,
					230,
					None,
					value,
					None,
					36,
					13,
					select=select,
					state=key,
					hint=hint,
					placeholder=state == "Loading",
					trail="loader-circle" if state == "Loading" else None,
				)
				if state == "Hover":
					out.append(R(cx, by, 230, 36, None, 7, "muted", name="hover edge"))
			elif label in ("Checkbox", "Switch"):
				if state == "Error":
					if label == "Checkbox":
						out += [
							R(cx, by + 9, 18, 18, "bg", 5, "danger", 1.5),
							M(cx + 28, by + 18, "Required to continue", 12, "danger"),
						]
					else:
						out.append(M(cx, by + 18, "Not used", 12, "dim"))
					continue
				if state == "Loading":
					out.append(I(cx + 8, by + 8, "loader-circle", 20, "muted"))
					continue
				if label == "Checkbox":
					out += checkbox(cx, by + 9, False) + checkbox(cx + 32, by + 9, True)
					if state == "Focus":
						out.append(R(cx - 3, by + 6, 24, 24, None, 7, "acc", 2))
					if state == "Hover":
						out.append(R(cx, by + 9, 18, 18, None, 5, "text"))
					if state == "Disabled":
						out.append(R(cx, by + 9, 50, 18, "#80808099", 5, name="hover veil"))
				else:
					out += switch(cx, by + 8, False) + switch(cx + 48, by + 8, True)
					if state == "Focus":
						out.append(R(cx - 3, by + 5, 42, 26, None, 13, "acc", 2))
					if state == "Hover":
						out.append(R(cx, by + 8, 36, 20, None, 10, "text"))
					if state == "Disabled":
						out.append(R(cx, by + 8, 84, 20, "#80808099", 10, name="hover veil"))
			else:
				fill = {"Hover": "raised", "Error": "dangersoft"}.get(state)
				if fill:
					out.append(R(cx, by, 230, 36, fill, 7))
				if state == "Focus":
					out.append(R(cx, by, 230, 36, None, 7, "acc", 2))
				icon = {"Error": "circle-alert", "Loading": "loader-circle"}.get(state, "file-text")
				color = {"Disabled": "dim", "Error": "danger"}.get(state, "text")
				out += [
					I(cx + 10, by + 10, icon, 16, color if state != "Default" else "muted"),
					M(cx + 36, by + 18, "Loading files…" if state == "Loading" else "report-2026.pdf", 13, color),
				]
		cy += h
	return out


def build_nodes(mode: str) -> list[Node]:
	ds.theme(mode)
	out = [
		R(0, 0, W, H, "bg", 0),
		*logo(48, 36, 44),
		T(108, 34, f"Transylo design system v1: {mode} theme", 28, "text", 2),
		T(
			108,
			70,
			"One signature colour, two neutral ramps, three state colours. State is never colour alone: it has an icon and words.",
			14,
			"muted",
		),
	]
	y = 112
	out += card(48, y, 896, 752, "Colour tokens")
	out += swatches(72, y + 60, "dark") + swatches(72, y + 410, "light")

	x = 960
	out += card(x, y, 912, 450, "Type: Inter for words, Liberation Mono for figures and formats")
	cy = y + 62
	for text, size, bold, mono, use in TYPE:
		out += [
			M(x + 24, cy + 24, text, size, "text", bold, mono=mono),
			M(x + 24, cy + 24, use, 12, "muted", 0, 864, "right"),
			hr(x + 24, cy + 50, 864),
		]
		cy += 52
	out += card(x, y + 466, 912, 286, "Space, corners and sizes")
	sx = x + 24
	for v in (4, 8, 12, 16, 20, 24, 32):
		out += [R(sx, y + 528, v, 32, "acc", 2), M(sx, y + 578, str(v), 12, "muted", 0, mono=True)]
		sx += v + 34
	out.append(T(x + 500, y + 528, "4 px base. Tight inside a group,", 13, "muted"))
	out.append(T(x + 500, y + 550, "generous between groups.", 13, "muted"))
	for i, (radius, label) in enumerate([(5, "5 tags"), (7, "7 controls"), (10, "10 panels"), (14, "14 dialogs")]):
		rx = x + 24 + i * 130
		out += [R(rx, y + 610, 110, 48, "raised", radius, "field"), M(rx, y + 634, label, 12, "text", 0, 110, "center")]
	for i, line in enumerate(
		[
			"Controls 32 to 42 px high",
			"Sidebar 248 px (224 compact, 264 large)",
			"Options panel 380 px (340, 440)",
			"Focus: 2 px ring in the signature colour",
		]
	):
		out.append(T(x + 560, y + 604 + i * 24, line, 13, "muted"))
	out.append(
		T(
			x + 24,
			y + 686,
			"Density: the layout unit grows with the screen; text is never below 12 physical px.",
			13,
			"muted",
			0,
			860,
		)
	)

	y = 880
	out += card(48, y, 1824, 678, "Components and states")
	out += states(72, y + 62)

	y = 1574
	out += card(48, y, 896, 420, "Signature elements and other parts")
	out += [T(72, y + 60, "Route: what goes in and what comes out", 13, "muted", 1)]
	out += route(72, y + 86, "PNG", "WEBP") + route(176, y + 86, "DOCX", "PDF") + route(280, y + 86, "URL", "MP4")
	out += [T(480, y + 60, "Cores: one block per CPU core", 13, "muted", 1)]
	out += cores(480, y + 88, 6, 8) + [M(576, y + 96, "Using 6 of 8 CPU cores", 13, "text", 1)]
	out += [T(72, y + 132, "Progress and slider", 13, "muted", 1)]
	out += progress(72, y + 162, 320, 0.62) + slider(480, y + 156, 320, 0.82)
	out += [T(72, y + 196, "Tags", 13, "muted", 1)]
	tx = 72
	for label, tone, icon in [
		("Done", "ok", "circle-check"),
		("Needs internet", "warn", "globe"),
		("Failed", "danger", "circle-alert"),
		("Soon", "muted", None),
		("Available", "acc", None),
	]:
		out += tag(tx, y + 222, label, tone, icon)
		tx += ds.tag_width(label, 12, icon) + 10
	out += [T(72, y + 268, "Segmented and filter chips", 13, "muted", 1)]
	out += segmented(72, y + 294, ["None", "Fit", "Fill", "Exact"], 1, 320) + chips(
		420, y + 296, ["All", "Images", "PDF"], 0
	)
	out += [T(72, y + 350, "Toast, tooltip, icon buttons", 13, "muted", 1)]
	out += [
		R(72, y + 374, 300, 32, "text", 16, name="toast"),
		I(86, y + 382, "circle-check", 16, "bg"),
		M(110, y + 390, "Copied to the clipboard", 13, "bg", 1),
	]
	out += (
		tooltip(392, y + 376, "Show in folder")
		+ iconbtn(520, y + 374, "folder-open", 32, "text", "raised")
		+ iconbtn(560, y + 374, "ellipsis", 32)
		+ iconbtn(600, y + 374, "x", 32, "muted", None, "line")
	)

	out += card(x, y, 912, 420, "Icons: Lucide 1.61 (ISC), 1.75 stroke, one weight")
	for i, name in enumerate(ICONS):
		ix, iy = x + 24 + (i % 7) * 126, y + 64 + (i // 7) * 68
		out += [I(ix + 40, iy, name, 24, "text"), M(ix, iy + 40, name, 12, "muted", 0, 112, "center")]

	y = 2010
	out += card(48, y, 896, 440, "Contrast (WCAG AA), signature colour in use")
	rows = contrast.rows(ds.ACCENT, mode)
	shown = [
		r
		for r in rows
		if (r[0], r[1])
		in {
			("text", "bg"),
			("text", "surface"),
			("muted", "surface"),
			("muted", "raised"),
			("dim", "surface"),
			("dim", "raised"),
			("acc", "surface"),
			("acc", "soft"),
			("onacc", "acc"),
			("ok", "oksoft"),
			("warn", "surface"),
			("danger", "dangersoft"),
			("field", "surface"),
			("acc", "raised"),
		}
	]
	out += [
		T(72 + c, y + 56, t.upper(), 12, "dim", 1)
		for c, t in [(0, "Pair"), (190, "Sample"), (330, "Ratio"), (440, "Minimum"), (540, "Use")]
	]
	for i, (fg, bg, value, need, use) in enumerate(shown):
		ry = y + 78 + i * 24
		pal = ds.palette(mode)
		out += [
			M(72, ry + 12, f"{fg} / {bg}", 12, "text", 0, mono=True),
			R(262, ry + 1, 96, 22, pal[bg], 4, "line"),
			M(262, ry + 12, "Sample", 12, pal[fg], 1, 96, "center"),
			M(402, ry + 12, f"{value:.2f}:1", 12, "text", 1, mono=True),
			M(512, ry + 12, f"{need:g}:1", 12, "muted", 0, mono=True),
			M(612, ry + 12, use, 12, "muted", 0, 300),
		]
	out += card(x, y, 912, 440, "For the implementation: MyGo native widgets")
	out.append(
		T(
			x + 24,
			y + 52,
			"Names as listed in mygo.run/docs/ui; behaviour still to be proven in 1.0.0-beta.17.",
			12,
			"dim",
		)
	)
	for i, (part, widget) in enumerate(WIDGETS):
		ry = y + 80 + i * 26
		out += [
			M(x + 24, ry + 12, part, 13, "text", 1),
			M(x + 300, ry + 12, widget, 13, "muted"),
			hr(x + 24, ry + 25, 860),
		]
	return out


def build(board_class, lint) -> None:
	for mode in ("dark", "light"):
		nodes = build_nodes(mode)
		lint(f"design-system {mode}", nodes, W, H)
		if board_class:
			doc = board_class()
			doc.frame(f"design-system {mode}", nodes, W, H, OUT / f"design-system-{mode}.png", ds.palette(mode)["bg"])
			doc.save(OUT / f"design-system-{mode}.figcraft")
			doc.close()
	ds.theme("dark")
