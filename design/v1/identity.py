"""Three proposals for the signature colour and the logo, each on a sample of the sidebar and a primary button.

Writes the SVG logos and a board in 00-identity/.
"""

import ds
from ds import I, M, Node, R, T, button, logo, paragraph, progress, route, tw, vr

OUT = ds.HERE / "00-identity"
W, H = 1920, 1240

PROPOSALS = [
	(
		"cobalt",
		"A · Cobalt + Route",
		"Recommended",
		"A T whose bar is an arrow: one format going to another. Blue reads as action and never competes with "
		"the green, amber and red of finished, warning and failed. The arrow is still readable at 16 px.",
	),
	(
		"lagoon",
		"B · Lagoon + Morph",
		"",
		"A square half and a round half: one shape turning into another. Keeps the cyan of the web app today, "
		"but sits close to the success green for some colour-blind people, and the mark reads like a letter D.",
	),
	(
		"orchid",
		"C · Orchid + Turn",
		"",
		"Two corners chasing each other: the cycle of a conversion. The most distinctive colour in this category, "
		"but it reads as a creative or media app and leans towards the error red.",
	),
]


def svg(accent: str, variant: str) -> str:
	"""variant: dark or light (tile for that theme) or mono (glyph only, currentColor)."""
	shapes = []
	pal = ds.palette("light" if variant == "light" else "dark", accent)
	ink = "currentColor" if variant == "mono" else pal["onacc"]
	for path, width in ds.LOGOS[ds.LOGO_OF[accent]]:
		if width:
			shapes.append(
				f'<path d="{path}" fill="none" stroke="{ink}" stroke-width="{width}" stroke-linecap="round" stroke-linejoin="round"/>'
			)
		else:
			shapes.append(f'<path d="{path}" fill="{ink}"/>')
	tile = "" if variant == "mono" else f'\n  <rect width="32" height="32" rx="7.5" fill="{pal["acc"]}"/>'
	body = "".join(f"\n  {s}" for s in shapes)
	return f'<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32" role="img" aria-label="Toolsusy">{tile}{body}\n</svg>\n'


def sample(x: float, y: float, w: float, accent: str, mode: str) -> list[Node]:
	"""A slice of the sidebar and a slice of a tool screen in one theme."""
	ds.theme(mode, accent)
	out = [R(x, y, w, 300, "bg", 12, "line"), R(x + 1, y + 1, 196, 298, "side", 11), vr(x + 197, y + 1, 298)]
	out += logo(x + 16, y + 16, 28, accent) + [M(x + 54, y + 30, "Toolsusy", 19, "text", 2)]
	for i, (label, icon) in enumerate(
		[("Home", "house"), ("Images", "image"), ("Video & audio", "film"), ("PDF tools", "file-text")]
	):
		iy = y + 66 + i * 38
		on = label == "Images"
		if on:
			out += [R(x + 10, iy, 178, 34, "soft", 8), R(x, iy + 7, 3, 20, "acc", 1.5)]
		out += [
			I(x + 22, iy + 8, icon, 18, "acc" if on else "muted"),
			M(x + 50, iy + 17, label, 14, "text" if on else "muted", 1 if on else 0),
		]
	out += [
		T(x + 22, y + 238, "Theme", 12, "dim", 1),
		R(x + 10, y + 258, 178, 30, "bg", 8, "line"),
		I(x + 22, y + 265, "sun" if mode == "light" else "moon", 15, "text"),
		M(x + 46, y + 273, "Light" if mode == "light" else "Dark", 13, "text", 1),
	]
	mx = x + 218
	mw = w - 238
	out += [T(mx, y + 20, "Convert an image", 18, "text", 2), *route(mx, y + 52, "PNG", "WEBP")]
	out += [
		T(mx, y + 94, "harbor-sunrise.png", 13, "text", 1),
		T(mx, y + 94, "62%", 12, "muted", 0, mw, "right", mono=True),
	]
	out += progress(mx, y + 120, mw, 0.62)
	out += button(mx, y + 146, "Convert 4 files", "arrow-right", "primary", 40, 14, mw)
	out += button(mx, y + 198, "Add files", "plus", "secondary", 36, 13, mw, "focus")
	out += [
		M(mx, y + 262, "See the queue", 13, "acc", 1),
		I(mx + tw("See the queue", 13, 1) + 6, y + 255, "arrow-right", 14, "acc"),
	]
	return out


def column(x: float, accent: str, title: str, badge: str, why: str) -> list[Node]:
	ds.theme("dark")
	out = [T(x, 108, title, 22, "text", 2)]
	if badge:
		out += ds.tag(x + tw(title, 22, 2) + 12, 111, badge, "ok", "check", 12, 22)
	body, _ = paragraph(x, 146, why, 14, 590)
	out += body
	pal_d, pal_l = ds.palette("dark", accent), ds.palette("light", accent)
	sy = 232
	for i, (label, value) in enumerate(
		[
			("Dark accent", pal_d["acc"]),
			("Dark soft", pal_d["soft"]),
			("Light accent", pal_l["acc"]),
			("Light soft", pal_l["soft"]),
		]
	):
		sx = x + i * 148
		out += [
			R(sx, sy, 138, 44, value, 8, "line"),
			T(sx, sy + 52, label, 12, "text", 1),
			T(sx, sy + 70, value, 12, "muted", 0, mono=True),
		]
	ly = 336
	out += [R(x, ly, 291, 116, "#111215", 10, "line"), R(x + 299, ly, 291, 116, "#f6f5f1", 10, "line")]
	for half, mode in ((0, "dark"), (299, "light")):
		ds.theme(mode, accent)
		cx = x + half + 20
		for size in (64, 32, 24, 16):
			out += logo(cx, ly + 16 + (64 - size), size, accent)
			out.append(M(cx, ly + 98, f"{size}", 12, "dim", 0, size, "center", mono=True))
			cx += size + 24
	ds.theme("dark")
	ly += 128
	out += [R(x, ly, 291, 56, "#111215", 10, "line"), R(x + 299, ly, 291, 56, "#f6f5f1", 10, "line")]
	for half, mode in ((0, "dark"), (299, "light")):
		ds.theme(mode, accent)
		out += logo(x + half + 20, ly + 12, 32, accent, tile=False) + [
			M(x + half + 62, ly + 28, "Toolsusy", 22, "text", 2)
		]
		out.append(M(x + half + 20, ly + 28, "one colour", 12, "dim", 0, 251, "right"))
	out += sample(x, 536, 590, accent, "dark")
	out += sample(x, 852, 590, accent, "light")
	ds.theme("dark")
	return out


def board() -> list[Node]:
	ds.theme("dark")
	out = [
		R(0, 0, W, H, "bg", 0),
		T(48, 30, "Toolsusy identity: three proposals", 30, "text", 2),
		T(48, 74, "Each one is the same interface with one token changed. Screens are built with A.", 14, "muted"),
	]
	for i, proposal in enumerate(PROPOSALS):
		out += column(48 + i * 618, *proposal)
	ds.theme("dark")
	out.append(
		T(
			48,
			H - 50,
			"The mark is drawn on a 32 px grid; SVG files in this folder: tile for dark, tile for light, one colour.",
			13,
			"dim",
		)
	)
	return out


def build(board_class, lint) -> None:
	nodes = board()
	lint("identity", nodes, W, H)
	if not board_class:
		return
	OUT.mkdir(exist_ok=True)
	for accent, *_ in PROPOSALS:
		name = ds.LOGO_OF[accent]
		for variant in ("dark", "light", "mono"):
			(OUT / f"logo-{accent}-{name}-{variant}.svg").write_text(
				svg(accent, variant), encoding="utf-8", newline="\n"
			)
	doc = board_class()
	doc.frame("identity", nodes, W, H, OUT / "identity.png", ds.palette("dark")["bg"])
	doc.save(OUT / "identity.figcraft")
	doc.close()
