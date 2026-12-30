"""The window every signed-in screen sits in: size tiers, sidebar, page header and run bar."""

import json

import ds
from ds import (
	VERSION,
	I,
	M,
	Node,
	R,
	T,
	button,
	button_width,
	cores,
	cores_width,
	hr,
	iconbtn,
	tag,
	tag_width,
	tw,
	vr,
)

CATALOG: list[dict] = json.loads((ds.HERE / "catalog.json").read_text(encoding="utf-8"))
GROUP_ICON = {
	"Images": "image",
	"PDF tools": "file-text",
	"Archives and data": "archive",
	"Developer tools": "code-xml",
	"Brazil": "map-pin",
	"LLM and agents": "bot",
}
CPU_TOTAL = 8
CPU_SET = 6


def count(*groups: str) -> int:
	return sum(t["group"] in groups for t in CATALOG)


NAV_TOOLS = [
	("images", "Images", "image", str(count("Images"))),
	("pdf", "PDF tools", "file-text", str(count("PDF tools"))),
	("archives", "Archives", "archive", str(count("Archives and data"))),
	("dev", "Developer tools", "code-xml", str(count("Developer tools", "Brazil", "LLM and agents"))),
	("apiclient", "API Client", "plug", "5"),
]
NAV_ECOSYSTEM = [
	("doclip", "DoClip", "external-link"),
	("stuarty", "Stuarty", "external-link"),
]
NAV_APP = [
	("history", "Queue & history", "history"),
	("learn", "Learn", "book-open"),
	("assistants", "Agents", "bot"),
	("changelog", "Changelog", "sparkles"),
	("licenses", "Licenses", "scale"),
	("report_bug", "Report Bug", "bug"),
	("settings", "Settings", "settings"),
]


class View:
	"""The window in layout units and the widths that follow from it."""

	def __init__(self, w: float, h: float, rail: bool = False) -> None:
		self.w, self.h = w, h
		self.compact = w < 1700
		self.large = w >= 2300
		self.rail = rail
		self.side = 72 if rail else 224 if self.compact else 264 if self.large else 248
		self.pad = 20 if self.compact else 28
		self.x = self.side + self.pad
		self.right = w - self.pad
		self.cw = self.right - self.x
		self.bottom = h - self.pad
		self.inspector = 340 if self.compact else 440 if self.large else 380


def brand(x: float, y: float, size: float = 28, label: bool = True) -> list[Node]:
	out = ds.logo(x, y, size)
	if label:
		out.append(M(x + size + 10, y + size / 2, "Toolsusy", size * 0.68, "text", 2))
	return out


def sidebar(v: View, active: str, queue: int = 0, update: bool = False) -> list[Node]:
	side = v.side
	out = [R(0, 0, side, v.h, "side", 0, name="sidebar"), vr(side, 0, v.h)]
	light = ds.is_light()
	if v.rail:
		out += brand(21, 18, 30, label=False)
		out += iconbtn(16, 62, "search", 40)
		y = 112
		for key, _label, icon, *_ in [("home", "Home", "house"), *NAV_TOOLS]:
			on = key == active
			if on:
				out += [R(14, y, 44, 38, "soft", 8), R(0, y + 8, 3, 22, "acc", 1.5)]
			out.append(I(26, y + 9, icon, 20, "acc" if on else "muted"))
			y += 42
		ry = max(y + 6, v.h - 108 - len(NAV_APP) * 40 - 16)
		out.append(hr(16, ry, side - 32))
		ry += 12
		for key, _label, icon in NAV_APP:
			on = key == active
			if on:
				out += [R(14, ry, 44, 38, "soft", 8), R(0, ry + 8, 3, 22, "acc", 1.5)]
			out.append(I(26, ry + 9, icon, 20, "acc" if on else "muted"))
			ry += 40
		out += iconbtn(16, v.h - 100, "moon" if light else "sun", 40, "muted", None, "line")
		out += [
			M(0, v.h - 40, VERSION, 12, "dim", 0, side, "center"),
			M(0, v.h - 22, "demo", 12, "muted", 0, side, "center"),
		]
		return out

	out += brand(20, 18)
	out += [
		R(12, 60, side - 24, 36, "bg", 8, "line", name="sidebar search"),
		I(24, 70, "search", 16, "dim"),
		M(48, 78, "Search tools", 13, "dim"),
		R(side - 66, 67, 46, 22, None, 5, "line"),
		M(side - 66, 78, "Ctrl K", 12, "dim", 0, 46, "center"),
	]

	def item(y: float, key: str, label: str, icon: str, badge: str | None = None, note: str | None = None) -> None:
		on = key == active
		if on:
			out.extend([R(12, y, side - 24, 36, "soft", 8, name="active item"), R(0, y + 8, 3, 20, "acc", 1.5)])
		out.extend(
			[
				I(24, y + 9, icon, 18, "acc" if on else "muted"),
				M(52, y + 18, label, 14, "text" if on else "muted", 1 if on else 0),
			]
		)
		if badge:
			out.append(M(side - 60, y + 18, badge, 12, "muted" if on else "dim", 0, 36, "right"))
		if note:
			w = tag_width(note)
			out.extend(tag(side - 20 - w, y + 7, note, "muted"))

	y = 108
	item(y, "home", "Home", "house")
	y += 42
	out.append(T(24, y, "TOOLS", 12, "dim", 1))
	y += 22
	for key, label, icon, badge in NAV_TOOLS:
		item(y, key, label, icon, badge)
		y += 36

	# Ecosystem links separated by <hr/> (Toolsusy -> DoClip & Stuarty)
	y += 6
	out.append(hr(16, y, side - 32))
	y += 8
	for key, label, icon in NAV_ECOSYSTEM:
		item(y, key, label, icon)
		y += 34

	# Foot: utility links pinned above the DoClip-style single-row theme toggle and user + version.
	fy = v.h - 108
	ay = max(y + 8, fy - len(NAV_APP) * 34 - 14)
	out.append(hr(16, ay, side - 32))
	ay += 8
	for key, label, icon in NAV_APP:
		item(ay, key, label, icon, str(queue) if key == "history" and queue else None)
		ay += 34

	out.append(hr(12, fy, side - 24))
	# DoClip-style single-row theme toggle button
	theme_label = "Dark theme" if light else "Light theme"
	theme_icon = "moon" if light else "sun"
	out += [
		R(12, fy + 12, side - 24, 34, "bg", 8, "line", name="theme toggle"),
		I(24, fy + 21, theme_icon, 16, "muted"),
		M(48, fy + 29, theme_label, 13, "muted", 1),
	]
	out += [
		R(16, fy + 60, 32, 32, "raised", 16, "line"),
		M(16, fy + 76, "D", 13, "text", 1, 32, "center"),
		T(58, fy + 59, "demo", 13, "text", 1),
		T(58, fy + 77, VERSION, 12, "dim"),
	]
	if update:
		out += [
			R(58 + tw(VERSION, 12) + 8, fy + 81, 7, 7, "acc", 3.5),
			T(58 + tw(VERSION, 12) + 19, fy + 77, "Update", 12, "acc", 1),
		]
	out.append(I(side - 34, fy + 68, "log-out", 16, "muted"))
	return out


def base(v: View, active: str, queue: int = 0, update: bool = False) -> list[Node]:
	return [R(0, 0, v.w, v.h, "bg", 0, name="window"), *sidebar(v, active, queue, update)]


def header(
	v: View,
	title: str,
	sub: str | None = None,
	crumb: str | None = None,
	fullscreen: bool = True,
	actions: int = 0,
	back: bool = True,
) -> list[Node]:
	"""Title block on the left (with Go Back button), window actions on the right. Content starts at y = 108."""
	tx = v.x + (44 if back else 0)
	room = v.cw - 120 - actions - (44 if back else 0)
	out = []
	if back:
		out += iconbtn(v.x, 34 if crumb else 28, "arrow-left", 34, "muted", "surface", "line")
	if crumb:
		out.append(T(tx, 20, crumb, 12, "dim", 0, room))
		out.append(T(tx, 38, title, 24, "text", 2, room))
	else:
		out.append(T(tx, 30, title, 24, "text", 2, room))
	if sub:
		out.append(T(tx, 72, sub, 13, "muted", 0, v.cw - (44 if back else 0) - 20))
	if fullscreen:
		out += iconbtn(v.right - 36, 32, "minimize" if v.rail else "maximize", 36, "muted", None, "line")
	return out


def runbar(
	v: View,
	used: int,
	text: str,
	detail: str,
	actions: list[tuple[str, str | None, str]],
	part: float | None = None,
	state: str = "default",
) -> list[Node]:
	"""The bottom strip of a tool screen: CPU cores, where results go, and the screen's buttons."""
	y, h = v.bottom - 64, 64
	out = [R(v.x, y, v.cw, h, "surface", 10, "line", name="run bar")]
	out += cores(v.x + 18, y + 24, used, CPU_TOTAL)
	tx = v.x + 18 + cores_width(CPU_TOTAL) + 16
	bx = v.right - 14
	buttons = []
	for label, icon, kind in reversed(actions):
		w = button_width(label, icon, 14, 38)
		bx -= w
		dis = "disabled" if state == "disabled" and kind == "primary" else "default"
		buttons += button(bx, y + 13, label, icon, kind, 38, 14, w, dis)
		bx -= 10
	room = bx - tx - 14
	if part is not None:
		pw = min(280, room * 0.34)
		px = bx - pw - 52
		out += ds.progress(px, y + 29, pw, part)
		out.append(M(px + pw + 10, y + 32, f"{round(part * 100)}%", 12, "text", 0, mono=True))
		room = px - tx - 20
	out += [T(tx, y + 14, text, 13, "text", 1, room), T(tx, y + 35, detail, 12, "muted", 0, room)]
	return out + buttons


def scrim(v: View) -> Node:
	return R(0, 0, v.w, v.h, "scrim", 0, name="scrim")
