"""Toolsusy design system v1: tokens, text measurement and components for the FigCraft mockups.

Every screen is a flat list of layers built from these functions. Text is measured by FigCraft itself (the same
engine that draws it), so layout and the overflow check do not depend on an estimate.
"""

import json
import os
import re
import sys
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
TOOLS = HERE.parent / "tools"
sys.path.insert(0, str(TOOLS))

from figcraft_mcp import FigCraft  # noqa: E402

Node = dict[str, Any]

FONT = "Inter"
MONO = "Liberation Mono"
VERSION = "v0.12.0"

# ---------------------------------------------------------------- colour ------

# The signature colour is one token: change ACCENT (or set TOOLSUSY_ACCENT) and every screen follows.
ACCENTS: dict[str, dict[str, dict[str, str]]] = {
	"cobalt": {
		"dark": {"acc": "#86abff", "soft": "#1a2644", "onacc": "#0a1430"},
		"light": {"acc": "#2450c4", "soft": "#e3eafb", "onacc": "#ffffff"},
	},
	"lagoon": {
		"dark": {"acc": "#4fc9cf", "soft": "#10302f", "onacc": "#04191b"},
		"light": {"acc": "#096a73", "soft": "#dcefef", "onacc": "#ffffff"},
	},
	"orchid": {
		"dark": {"acc": "#de9bd6", "soft": "#33203a", "onacc": "#24081f"},
		"light": {"acc": "#8d2f80", "soft": "#f4e3f1", "onacc": "#ffffff"},
	},
}
ACCENT = os.environ.get("TOOLSUSY_ACCENT", "cobalt")

NEUTRALS = {
	"dark": {
		"bg": "#111215",
		"side": "#0c0d0f",
		"surface": "#181a1f",
		"raised": "#22252c",
		"line": "#2c3038",
		"field": "#6e7686",
		"text": "#f1f2f4",
		"muted": "#abb2be",
		"dim": "#919aa9",
		"ok": "#58d391",
		"oksoft": "#122a1e",
		"warn": "#e8b552",
		"warnsoft": "#2d2411",
		"danger": "#ff8f86",
		"dangersoft": "#351b1b",
		"scrim": "#050608b8",
	},
	"light": {
		"bg": "#f6f5f1",
		"side": "#eeece6",
		"surface": "#ffffff",
		"raised": "#ecebe5",
		"line": "#dcdad2",
		"field": "#85827a",
		"text": "#17181c",
		"muted": "#4d515a",
		"dim": "#5c6069",
		"ok": "#166b39",
		"oksoft": "#e2f1e7",
		"warn": "#7f5100",
		"warnsoft": "#f9efd6",
		"danger": "#b3231d",
		"dangersoft": "#fbe8e6",
		"scrim": "#17181c8c",
	},
}


def palette(mode: str, accent: str = "") -> dict[str, str]:
	return {**NEUTRALS[mode], **ACCENTS[accent or ACCENT][mode]}


C: dict[str, str] = palette("dark")


def theme(mode: str, accent: str = "") -> None:
	C.clear()
	C.update(palette(mode, accent))


def is_light() -> bool:
	return C["bg"] == NEUTRALS["light"]["bg"]


def col(value: str) -> str:
	return C.get(value, value)


# ---------------------------------------------------------------- measure -----

FLOOR = [12.0]
TRUNCATED: set[str] = set()
_measurer: FigCraft | None = None
_widths: dict[tuple[str, int, bool], float] = {}
STYLES = ["Regular", "Semi Bold", "Bold"]


def S(size: float) -> float:
	"""No text on screen is smaller than 12 px, whatever the monitor."""
	return max(size, FLOOR[0])


def tw(value: str, size: float, bold: int = 0, mono: bool = False) -> float:
	"""Width of one line of `value`, measured by FigCraft at 100 px and scaled."""
	global _measurer
	key = (value, 1 if bold else 0, mono) if not mono else (value, int(bool(bold)), True)
	if key not in _widths:
		if _measurer is None:
			_measurer = FigCraft()
		reply = _measurer.call(
			"create_node",
			{
				"type": "text",
				"x": 0,
				"y": 0,
				"text": value or " ",
				"fields": ["width"],
				"props": {
					"fontSize": 100,
					"fontFamily": MONO if mono else FONT,
					"fontStyle": "Bold" if mono and bold else ("Regular" if mono else STYLES[1 if bold else 0]),
				},
			},
		)
		if reply.startswith("ERROR"):
			raise SystemExit(reply)
		_widths[key] = json.loads(reply)["node"]["width"]
	return _widths[key] * S(size) / 100 * (1.012 if bold == 2 else 1.0)


def close_measurer() -> None:
	global _measurer
	if _measurer:
		_measurer.close()
		_measurer = None


def fit(value: str, size: float, width: float, bold: int = 0, mono: bool = False) -> str:
	if tw(value, size, bold, mono) <= width:
		return value
	TRUNCATED.add(value)
	while value and tw(value.rstrip() + "…", size, bold, mono) > width:
		value = value[:-1]
	return value.rstrip() + "…"


def wrap(value: str, size: float, width: float, bold: int = 0) -> list[str]:
	"""Greedy word wrap, so the number of lines is known while laying out."""
	lines, line = [], ""
	for word in value.split():
		candidate = f"{line} {word}".strip()
		if line and tw(candidate, size, bold) > width:
			lines.append(line)
			line = word
		else:
			line = candidate
	return lines + [line] if line else lines


# ---------------------------------------------------------------- primitives --


def R(
	x: float,
	y: float,
	w: float,
	h: float,
	fill: str | None = None,
	r: float = 8,
	stroke: str | None = None,
	sw: float = 1,
	name: str | None = None,
	dashes: list[float] | None = None,
) -> Node:
	props: Node = {"cornerRadius": r, "fills": [col(fill)] if fill else []}
	if stroke:
		props.update({"stroke": col(stroke), "strokeWeight": sw, "strokeAlign": "inside"})
	if dashes:
		props["dashes"] = dashes
	node: Node = {"type": "rectangle", "x": x, "y": y, "width": max(w, 0.5), "height": max(h, 0.5), "props": props}
	if name:
		node["name"] = name
	return node


def T(
	x: float,
	y: float,
	value: str,
	size: float = 14,
	color: str = "text",
	bold: int = 0,
	w: float | None = None,
	align: str = "left",
	mono: bool = False,
) -> Node:
	"""One line of text whose line box starts at `y`. `bold`: 0 regular, 1 semi bold, 2 bold. `w` truncates and aligns."""
	size = S(size)
	if w is not None:
		value = fit(value, size, w, bold, mono)
		if align != "left":
			free = w - tw(value, size, bold, mono)
			x += free / 2 if align == "center" else free
	if mono:
		y += size * 0.1  # the mono face has its baseline higher in the line box than Inter
	family = MONO if mono else FONT
	style = ("Bold" if bold else "Regular") if mono else STYLES[bold]
	return {
		"type": "text",
		"x": round(x, 2),
		"y": round(y, 2),
		"text": value,
		"props": {"fill": col(color), "fontSize": size, "fontFamily": family, "fontStyle": style},
	}


def M(
	x: float,
	cy: float,
	value: str,
	size: float = 14,
	color: str = "text",
	bold: int = 0,
	w: float | None = None,
	align: str = "left",
	mono: bool = False,
) -> Node:
	"""Text centred vertically on `cy`."""
	size = S(size)
	return T(x, cy - size * (0.667 if mono else 0.605), value, size, color, bold, w, align, mono)


def paragraph(
	x: float, y: float, value: str, size: float, width: float, color: str = "muted", bold: int = 0, leading: float = 1.5
) -> tuple[list[Node], float]:
	"""Wrapped text as one layer per line. Returns the layers and the height used."""
	size = S(size)
	step = round(size * leading)
	lines = wrap(value, size, width, bold)
	return [T(x, y + i * step, line, size, color, bold) for i, line in enumerate(lines)], step * len(lines)


def hr(x: float, y: float, w: float, color: str = "line") -> Node:
	return R(x, y, w, 1, color, 0)


def vr(x: float, y: float, h: float, color: str = "line") -> Node:
	return R(x, y, 1, h, color, 0)


def panel(x: float, y: float, w: float, h: float, fill: str = "surface", r: float = 10) -> Node:
	return R(x, y, w, h, fill, r, "line", name="panel")


# ---------------------------------------------------------------- icons -------

ICONS: dict[str, list] = json.loads((TOOLS / "lucide.json").read_text(encoding="utf-8"))
NUM = re.compile(r"[-+]?(?:\d*\.\d+|\d+)(?:e[-+]?\d+)?")


def scale_path(path: str, k: float) -> str:
	out = []
	for cmd, body in re.findall(r"([a-zA-Z])([^a-zA-Z]*)", path):
		if cmd in "aA":
			vals, i, n = [], 0, 0
			while i < len(body):
				if body[i] in " ,\n":
					i += 1
					continue
				if n % 7 in (3, 4):
					vals.append(body[i])
					i += 1
				else:
					m = NUM.match(body, i)
					number = float(m[0])
					vals.append(f"{number if n % 7 == 2 else number * k:.3f}")
					i = m.end()
				n += 1
			out.append(cmd + " ".join(vals))
		else:
			out.append(cmd + " ".join(f"{float(v) * k:.3f}" for v in NUM.findall(body)))
	return " ".join(out)


def _shape(kind: str, a: dict) -> str:
	f = {k: float(v) for k, v in a.items() if k not in ("key", "d", "points", "fill")}
	if kind == "path":
		d = a["d"]
		# A leading "m" is absolute on its own, but relative once it follows another shape.
		if d[0] == "m":
			d = re.sub(r"^m\s*(-?(?:\d*\.\d+|\d+))[ ,]*(-?(?:\d*\.\d+|\d+))\s*", r"M\1 \2 l", d)
			d = re.sub(r"l\s*(?=[a-zA-Z])|l\s*$", "", d)
		return d
	if kind == "line":
		return f"M{f['x1']} {f['y1']}L{f['x2']} {f['y2']}"
	if kind in ("circle", "ellipse"):
		rx, ry = f.get("r", f.get("rx")), f.get("r", f.get("ry"))
		return f"M{f['cx'] - rx} {f['cy']}a{rx} {ry} 0 1 0 {2 * rx} 0a{rx} {ry} 0 1 0 {-2 * rx} 0Z"
	if kind == "rect":
		x, y, w, h, r = f.get("x", 0), f.get("y", 0), f["width"], f["height"], f.get("rx", f.get("ry", 0))
		return (
			f"M{x + r} {y}L{x + w - r} {y}A{r} {r} 0 0 1 {x + w} {y + r}L{x + w} {y + h - r}A{r} {r} 0 0 1 {x + w - r} {y + h}"
			f"L{x + r} {y + h}A{r} {r} 0 0 1 {x} {y + h - r}L{x} {y + r}A{r} {r} 0 0 1 {x + r} {y}Z"
		)
	points = a["points"].replace(",", " ").split()
	pairs = [f"{points[i]} {points[i + 1]}" for i in range(0, len(points), 2)]
	return "M" + "L".join(pairs) + ("Z" if kind == "polygon" else "")


def icon_path(name: str) -> str:
	return " ".join(_shape(kind, attrs) for kind, attrs in ICONS[name])


def vector(
	x: float, y: float, path: str, stroke: str | None, sw: float = 1, fill: str | None = None, name: str = "vector"
) -> Node:
	props: Node = {"fills": [col(fill)] if fill else [], "strokeCap": "round", "strokeJoin": "round"}
	if stroke:
		props.update({"stroke": col(stroke), "strokeWeight": sw, "strokeAlign": "center"})
	else:
		props["strokes"] = []
	return {"type": "vector", "x": x, "y": y, "path": path, "closed": bool(fill), "props": props, "name": name}


def I(x: float, y: float, name: str, size: float = 18, color: str = "text", sw: float | None = None) -> Node:
	"""A Lucide icon in a `size` square with its top left corner at x, y."""
	k = size / 24
	node = vector(x, y, scale_path(icon_path(name), k), color, sw or max(1.3, 1.75 * k), name=f"icon/{name}")
	node["_size"] = size
	return node


# ---------------------------------------------------------------- logo --------

# Three marks on a 32 grid. Each is a list of (path, stroke width); width 0 means a filled shape.
LOGOS: dict[str, list[tuple[str, float]]] = {
	# "Suzy": an AI agent visor with an open-end wrench antenna and a 4-point AI sparkle (tools + easy).
	"suzy": [
		("M13.5 12.2 L13.5 8.6", 2.5),
		("M11.3 3.6 L12.0 6.5 L15.0 6.5 L15.7 3.6 C16.9 4.2 17.5 5.4 17.3 6.8 C17.0 8.3 15.6 9.3 13.5 9.3 C11.4 9.3 10.0 8.3 9.7 6.8 C9.5 5.4 10.1 4.2 11.3 3.6 Z", 0),
		("M9.8 12.4 L20.2 12.4 C23.3 12.4 25.6 14.7 25.6 17.8 L25.6 20.8 C25.6 23.9 23.3 26.2 20.2 26.2 L9.8 26.2 C6.7 26.2 4.4 23.9 4.4 20.8 L4.4 17.8 C4.4 14.7 6.7 12.4 9.8 12.4 Z", 2.65),
		("M11.0 17.6 L11.0 20.8", 2.9),
		("M17.2 19.9 C18.1 17.5 20.5 17.5 21.4 19.9", 2.5),
		("M25.4 3.4 C25.4 6.2 26.2 7.0 29.0 7.0 C26.2 7.0 25.4 7.8 25.4 10.6 C25.4 7.8 24.6 7.0 21.8 7.0 C24.6 7.0 25.4 6.2 25.4 3.4 Z", 0),
	],
	# "Bot": symmetric agent visor with wrench crown, headset nubs and a sparkle eye.
	"bot": [
		("M16.0 10.6 L16.0 7.8", 2.8),
		("M13.0 3.8 C11.9 5.0 12.1 7.1 13.7 7.9 C15.1 8.6 16.9 8.6 18.3 7.9 C19.9 7.1 20.1 5.0 19.0 3.8 L17.4 5.9 L14.6 5.9 Z", 0),
		("M4.2 17.2 L4.2 20.8", 2.6),
		("M27.8 17.2 L27.8 20.8", 2.6),
		("M11.2 11.2 L20.8 11.2 C23.6 11.2 25.6 13.2 25.6 16.0 L25.6 21.6 C25.6 24.4 23.6 26.4 20.8 26.4 L11.2 26.4 C8.4 26.4 6.4 24.4 6.4 21.6 L6.4 16.0 C6.4 13.2 8.4 11.2 11.2 11.2 Z", 2.8),
		("M12.4 16.8 L12.4 20.4", 3.0),
		("M19.8 15.2 C19.8 17.7 20.5 18.6 23.0 18.6 C20.5 18.6 19.8 19.5 19.8 22.0 C19.8 19.5 19.1 18.6 16.6 18.6 C19.1 18.6 19.8 17.7 19.8 15.2 Z", 0),
	],
	# "Spark": friendly agent visor with a centered AI sparkle antenna and smile.
	"spark": [
		("M16.0 10.8 L16.0 8.5", 2.4),
		("M16.0 2.6 C16.0 5.3 16.8 6.1 19.5 6.1 C16.8 6.1 16.0 6.9 16.0 9.6 C16.0 6.9 15.2 6.1 12.5 6.1 C15.2 6.1 16.0 5.3 16.0 2.6 Z", 0),
		("M10.5 11.0 L21.5 11.0 C24.6 11.0 27.0 13.4 27.0 16.5 L27.0 21.2 C27.0 24.3 24.6 26.7 21.5 26.7 L10.5 26.7 C7.4 26.7 5.0 24.3 5.0 21.2 L5.0 16.5 C5.0 13.4 7.4 11.0 10.5 11.0 Z", 2.8),
		("M11.8 16.4 L11.8 18.8", 2.8),
		("M20.2 16.4 L20.2 18.8", 2.8),
		("M13.2 21.8 C14.6 23.4 17.4 23.4 18.8 21.8", 2.2),
	],
}
LOGO_OF = {"cobalt": "suzy", "lagoon": "bot", "orchid": "spark"}


def logo(x: float, y: float, size: float, accent: str = "", tile: bool = True) -> list[Node]:
	"""The mark: a rounded tile in the accent with the glyph in the colour that reads on it."""
	accent = accent or ACCENT
	k = size / 32
	ink = "onacc" if tile else "acc"
	pal = palette("light" if is_light() else "dark", accent)
	out = [R(x, y, size, size, pal["acc"], 7.5 * k, name="logo tile")] if tile else []
	for path, width in LOGOS[LOGO_OF[accent]]:
		out.append(
			vector(
				x,
				y,
				scale_path(path, k),
				pal[ink] if width else None,
				width * k,
				fill=None if width else pal[ink],
				name="logo glyph",
			)
		)
	return out


# ---------------------------------------------------------------- components --


def button_width(label: str, icon: str | None = None, size: float = 14, h: float = 36) -> float:
	return round(tw(label, size, 1) + (size * 1.2 + 8 if icon else 0) + h * 0.8)


def button(
	x: float,
	y: float,
	label: str,
	icon: str | None = None,
	kind: str = "secondary",
	h: float = 36,
	size: float = 14,
	w: float | None = None,
	state: str = "default",
) -> list[Node]:
	"""Kinds: primary (one per view), secondary, quiet, danger. States: default, hover, focus, disabled, loading."""
	width = w or button_width(label, icon, size, h)
	fill, stroke, color = {
		"primary": ("acc", None, "onacc"),
		"secondary": ("raised", "line", "text"),
		"quiet": (None, None, "muted"),
		"danger": ("dangersoft", None, "danger"),
	}[kind]
	if state == "disabled":
		fill, stroke, color = "raised", "line", "dim"
	out = []
	if state == "focus":
		out.append(R(x - 3, y - 3, width + 6, h + 6, None, 10, "acc", 2, name="focus ring"))
	if state == "hover" and kind == "quiet":
		fill, color = "raised", "text"
	if fill:
		out.append(R(x, y, width, h, fill, 7, stroke, name=f"button/{kind}"))
	if state == "hover" and kind != "quiet":
		out.append(R(x, y, width, h, "#ffffff1f" if not is_light() else "#0000001a", 7, name="hover veil"))
	isz = size * 1.2
	if state == "loading":
		icon = "loader-circle"
	content = tw(label, size, 1) + (isz + 8 if icon else 0)
	cx = x + (width - content) / 2
	if icon:
		out.append(I(cx, y + (h - isz) / 2, icon, isz, color))
		cx += isz + 8
	return out + [M(cx, y + h / 2, label, size, color, 1)]


def iconbtn(
	x: float,
	y: float,
	name: str,
	s: float = 32,
	color: str = "muted",
	fill: str | None = None,
	stroke: str | None = None,
) -> list[Node]:
	k = round(s * 0.52)
	out = [R(x, y, s, s, fill, 7, stroke, name="icon button")] if fill or stroke else []
	return out + [I(x + (s - k) / 2, y + (s - k) / 2, name, k, color)]


def field(
	x: float,
	y: float,
	w: float,
	label: str | None,
	value: str,
	icon: str | None = None,
	h: float = 36,
	size: float = 14,
	placeholder: bool = False,
	select: bool = False,
	state: str = "default",
	hint: str | None = None,
	mono: bool = False,
	suffix: str | None = None,
	trail: str | None = None,
) -> list[Node]:
	"""Input or select. With a label it takes 22 px more; a hint or error line takes 20 px more."""
	out = []
	if label:
		out.append(T(x, y, label, size * 0.9, "muted", 1))
		y += 22
	stroke, sw = {"focus": ("acc", 2), "error": ("danger", 1.5)}.get(state, ("field", 1))
	fill = "raised" if state == "disabled" else "bg"
	out.append(R(x, y, w, h, fill, 7, "line" if state == "disabled" else stroke, sw, name="field"))
	tx = x + 12
	if icon:
		out.append(I(tx, y + (h - size * 1.15) / 2, icon, size * 1.15, "dim"))
		tx += size * 1.15 + 9
	right = x + w - 12
	if select:
		out.append(I(right - size, y + (h - size) / 2, "chevron-down", size, "muted"))
		right -= size + 8
	if trail:
		out.append(I(right - size * 1.15, y + (h - size * 1.15) / 2, trail, size * 1.15, "muted"))
		right -= size * 1.15 + 8
	if suffix:
		sfx = tw(suffix, size * 0.92)
		out.append(M(right - sfx, y + h / 2, suffix, size * 0.92, "dim"))
		right -= sfx + 8
	color = "dim" if placeholder or state == "disabled" else "text"
	out.append(M(tx, y + h / 2, value, size, color, 0, right - tx, mono=mono))
	if state == "focus" and not select:
		caret = tx + (0 if placeholder else min(tw(value, size, 0, mono), right - tx)) + 1
		out.append(R(caret, y + h * 0.25, 1.5, h * 0.5, "acc", 0, name="caret"))
	if hint:
		tone = "danger" if state == "error" else "dim"
		if state == "error":
			out += [
				I(x, y + h + 6, "circle-alert", 14, "danger"),
				T(x + 20, y + h + 5, hint, size * 0.86, tone, 0, w - 20),
			]
		else:
			out.append(T(x, y + h + 5, hint, size * 0.86, tone, 0, w))
	return out


def checkbox(x: float, y: float, on: bool, s: float = 18) -> list[Node]:
	out = [R(x, y, s, s, "acc" if on else "bg", 5, None if on else "field", name="checkbox")]
	return out + ([I(x + s * 0.14, y + s * 0.14, "check", s * 0.72, "onacc", 2.4)] if on else [])


def switch(x: float, y: float, on: bool, h: float = 20) -> list[Node]:
	w = h * 1.8
	return [
		R(x, y, w, h, "acc" if on else "bg", h / 2, None if on else "field", name="switch"),
		R(x + (w - h + 3 if on else 3), y + 3, h - 6, h - 6, "onacc" if on else "muted", h / 2, name="knob"),
	]


def segmented(
	x: float,
	y: float,
	items: list[str],
	active: int,
	w: float | None = None,
	h: float = 34,
	size: float = 13,
	icons: list[str] | None = None,
) -> list[Node]:
	if w:
		widths = [(w - 6) / len(items)] * len(items)
	else:
		widths = [round(tw(i, size, 1) + 28 + (size + 7 if icons else 0)) for i in items]
	out = [R(x, y, sum(widths) + 6, h, "bg", 8, "line", name="segmented")]
	cx = x + 3
	for i, (label, iw) in enumerate(zip(items, widths, strict=True)):
		on = i == active
		if on:
			out.append(R(cx, y + 3, iw, h - 6, "raised", 6, "line", name="segment"))
		room = iw - 8 - (size + 7 if icons else 0)
		text = fit(label, size, room, 1 if on else 0)
		content = tw(text, size, 1 if on else 0) + (size + 7 if icons else 0)
		tx = cx + (iw - content) / 2
		if icons:
			out.append(I(tx, y + (h - size) / 2, icons[i], size, "text" if on else "muted"))
			tx += size + 7
		out.append(M(tx, y + h / 2, text, size, "text" if on else "muted", 1 if on else 0))
		cx += iw
	return out


def chips(
	x: float,
	y: float,
	items: list[str],
	active: int,
	h: float = 30,
	size: float = 13,
	gap: float = 8,
	limit: float | None = None,
) -> list[Node]:
	"""Filter chips. Those that would pass `limit` (a right edge) are left out."""
	out = []
	for i, label in enumerate(items):
		w = round(tw(label, size, 1 if i == active else 0) + 26)
		if limit and x + w > limit:
			break
		out += [
			R(x, y, w, h, "soft" if i == active else None, h / 2, "acc" if i == active else "line", name="chip"),
			M(x, y + h / 2, label, size, "acc" if i == active else "muted", 1 if i == active else 0, w, "center"),
		]
		x += w + gap
	return out


def tag_width(label: str, size: float = 12, icon: str | None = None) -> float:
	return round(tw(label, size, 1) + 16 + (size + 6 if icon else 0))


def tag(
	x: float, y: float, label: str, tone: str = "muted", icon: str | None = None, size: float = 12, h: float = 22
) -> list[Node]:
	"""A state label. Tones: muted, acc, ok, warn, danger. Colour is never the only cue: it has words."""
	w = tag_width(label, size, icon)
	fill = {"muted": "raised", "acc": "soft"}.get(tone, f"{tone}soft")
	out = [R(x, y, w, h, fill, 5, name="tag")]
	tx = x + 8
	if icon:
		out.append(I(tx, y + (h - size) / 2, icon, size, tone))
		tx += size + 6
	return out + [M(tx, y + h / 2, label, size, tone, 1)]


def route_width(src: str, dst: str, size: float = 12) -> float:
	return round((tw(src, size, 0, True) + 6 if src else 0) + tw(dst, size, 0, True) + size * 1.1 + 22)


def route(
	x: float, y: float, src: str, dst: str, size: float = 12, h: float = 22, boxed: bool = True, color: str = "muted"
) -> list[Node]:
	"""The signature element: what goes in, what comes out."""
	out = [R(x, y, route_width(src, dst, size), h, None, 5, "line", name="route")] if boxed else []
	tx = x + 8 if boxed else x
	if src:
		out.append(M(tx, y + h / 2, src, size, color, mono=True))
		tx += tw(src, size, 0, True) + 6
	out.append(I(tx, y + (h - size) / 2, "arrow-right", size, "acc"))
	return out + [M(tx + size * 1.1 + 6, y + h / 2, dst, size, color, mono=True)]


def progress(x: float, y: float, w: float, part: float, tone: str = "acc", h: float = 6) -> list[Node]:
	out = [R(x, y, w, h, "raised", h / 2, name="track")]
	if part > 0:
		out.append(R(x, y, max(h, w * part), h, tone, h / 2, name="bar"))
	return out


def slider(x: float, y: float, w: float, part: float) -> list[Node]:
	"""20 px tall."""
	return [
		R(x, y + 8, w, 4, "raised", 2),
		R(x, y + 8, w * part, 4, "acc", 2),
		R(x + (w - 16) * part, y + 2, 16, 16, "#ffffff", 8, "acc", 2, name="thumb"),
	]


def cores(x: float, y: float, used: int, total: int, h: float = 16, bw: float = 8) -> list[Node]:
	"""The second signature element: one block per CPU core, lit while it works."""
	return [
		R(x + i * (bw + 3), y, bw, h, "acc" if i < used else "raised", 2, None if i < used else "line", name="core")
		for i in range(total)
	]


def cores_width(total: int, bw: float = 8) -> float:
	return total * (bw + 3) - 3


def star(x: float, y: float, on: bool, size: float = 14) -> Node:
	node = I(x, y, "star", size, "acc" if on else "dim")
	if on:
		node["props"]["fills"] = [col("acc")]
		node["closed"] = True
	return node


def tooltip(x: float, y: float, label: str, size: float = 12) -> list[Node]:
	w = tw(label, size) + 20
	return [R(x, y, w, 28, "text", 6, name="tooltip"), M(x + 10, y + 14, label, size, "bg")]
