"""Home: the tool index. A list that can be scanned, not a wall of cards."""

from ds import I, M, Node, R, T, button, chips, field, hr, panel, route, route_width, star, tw
from shell import CATALOG, View, base, header

ICONS = {
	"pixels-to-svg": "pen-tool",
	"image-convert": "image",
	"image-compress": "shrink",
	"video-convert": "film",
	"video-to-gif": "file-video",
	"audio-convert": "audio-lines",
	"video-download": "download",
	"video-clip": "scissors",
	"video-compress": "shrink",
	"transcribe": "captions",
	"pdf-merge": "combine",
	"pdf-split": "scissors",
	"pdf-compress": "shrink",
	"pdf-protect": "lock",
	"pdf-unlock": "lock-keyhole",
	"pdf-sign": "pen-tool",
	"pdf-ocr": "eye",
	"pdf-to-image": "file-image",
	"images-to-pdf": "image",
	"pdf-rotate": "rotate-cw",
	"sprite-split": "grid-2x2",
	"sprite-build": "layout-grid",
	"archive-create": "file-archive",
	"archive-extract": "package",
	"json-format": "braces",
	"json-schema": "list-checks",
	"data-convert": "refresh-cw",
	"diff": "list",
	"hash": "hash",
	"password": "key-round",
	"uuid": "binary",
	"base64": "binary",
	"jwt-decode": "shield-check",
	"cpf-cnpj": "check",
	"cep-lookup": "map-pin",
	"cnpj-lookup": "building-2",
	"fake-person": "users",
	"token-count": "hash",
	"llm-clean": "wand-sparkles",
	"llm-cost": "coins",
	"chat-template": "message-square",
}
ONLINE = {"video-download", "cep-lookup", "cnpj-lookup"}
GROUPS = [
	("Images", "Images"),
	("Video and audio", "Video & audio"),
	("Archives and data", "Archives"),
	("PDF tools", "PDF tools"),
	("Developer tools", "Developer"),
	("Brazil", "Brazil"),
	("LLM and agents", "LLM & agents"),
]
FAVOURITES = [
	("image-convert", "Convert an image"),
	("pdf-merge", "Merge PDFs"),
	("video-compress", "Compress a video or audio file"),
	("json-format", "Format and validate JSON"),
]
RECENT = [
	("lecture-week-3.mp4", "Compress video", "2 min ago", "ok"),
	("8 images", "Convert to WEBP", "25 min ago", "ok"),
	("invoices-q3.pdf", "OCR a PDF", "1 h ago", "ok"),
	("voice-note.wav", "Convert audio", "3 h ago", "ok"),
	("report-annex.pdf", "Merge PDFs", "Yesterday", "danger"),
]


def formats(tool: dict) -> tuple[str, str]:
	"""First format of each side, plus how many more there are."""

	def short(values: list[str]) -> str:
		first = {
			"Any file": "ANY",
			"Text": "TEXT",
			"Settings": "NEW",
			"Number": "NUM",
			"Report": "REPORT",
			"Address": "ADDRESS",
			"Company": "COMPANY",
			"Diff": "DIFF",
		}.get(values[0], values[0].upper())
		return first + (f"+{len(values) - 1}" if len(values) > 1 else "")

	return "" if tool["in"] == ["Settings"] else short(tool["in"]), short(tool["out"])


def tools(query: str = "") -> list[tuple[str, list[dict]]]:
	found = []
	extra = {
		"name": "transcribe",
		"title": "Transcribe audio or video",
		"in": ["MP3", "MP4", "WAV", "M4A"],
		"out": ["TXT", "SRT", "VTT"],
		"group": "Video and audio",
		"summary": "speech to text",
	}
	for group, label in GROUPS:
		rows = [t for t in [*CATALOG, extra] if t["group"] == group]
		if query:
			rows = [t for t in rows if query in " ".join([t["title"], t["name"], *t["in"], *t["out"]]).lower()]
		if rows:
			found.append((label, rows))
	return found


def row(x: float, y: float, w: float, tool: dict, hover: bool = False, h: float = 30) -> list[Node]:
	out = []
	if hover:
		out.append(R(x + 6, y, w - 12, h, "raised", 6, name="hover row"))
	y += (h - 30) / 2
	out.append(I(x + 16, y + 7, ICONS.get(tool["name"], "file-text"), 16, "acc" if hover else "muted"))
	src, dst = formats(tool)
	rw = route_width(src, dst, 12) - 16
	if src and tw(tool["title"], 13) > w - rw - 70:
		src = ""
		rw = route_width(src, dst, 12) - 16
	rx = x + w - 16 - rw
	if tool["name"] in ONLINE:
		out.append(I(rx - 22, y + 8, "globe", 14, "warn"))
		rx -= 26
	out.append(M(x + 42, y + 15, tool["title"], 13, "text", 0, rx - x - 52))
	return out + route(x + w - 16 - rw, y + 4, src, dst, 12, 22, False, "dim")


def index(
	x: float, y: float, w: float, h: float, cols: int, groups: list[tuple[str, list[dict]]], hover: str = ""
) -> list[Node]:
	"""The tallest rows (up to 40 px) with which every tool still fits; at 30 px the rest is reached by scrolling."""
	for rh in range(40, 29, -1):
		nodes, hidden = flow(x, y, w, h, cols, groups, hover, rh)
		if not hidden:
			break
	return nodes


def flow(
	x: float, y: float, w: float, h: float, cols: int, groups: list[tuple[str, list[dict]]], hover: str, rh: int
) -> tuple[list[Node], int]:
	"""Groups flow down the columns; a group that does not fit continues at the top of the next one."""
	gap = 16
	cw = (w - gap * (cols - 1)) / cols
	total = sum(34 + rh * len(rows) + 8 for _, rows in groups)
	target = min(h - 16, max(total / cols + 48, 200))
	out, col, cy, hidden = [], 0, 8.0, 0
	panels = [panel(x + i * (cw + gap), y, cw, h) for i in range(cols)]
	for label, rows in groups:
		pending = list(rows)
		continued = False
		while pending:
			if cy + 34 + rh * min(2, len(pending)) > target and col < cols - 1:
				col, cy = col + 1, 8.0
			limit = target if col < cols - 1 else h - 30
			if cy + 34 + rh > limit:
				hidden += len(pending)
				break
			cx = x + col * (cw + gap)
			title = f"{label} (continued)" if continued else label
			out += [
				T(cx + 16, y + cy + 10, title.upper(), 12, "dim", 1),
				T(cx + 16, y + cy + 10, str(len(rows)), 12, "dim", 0, cw - 32, "right"),
			]
			cy += 34
			while pending and cy + rh <= limit:
				tool = pending.pop(0)
				out += row(cx, y + cy, cw, tool, tool["name"] == hover, rh)
				cy += rh
			cy += 8
			continued = True
			if pending:
				if col < cols - 1:
					col, cy = col + 1, 8.0
				else:
					hidden += len(pending)
					break
	if hidden:
		out += [
			I(x + (cols - 1) * (cw + gap) + 16, y + h - 24, "chevron-down", 14, "acc"),
			T(
				x + (cols - 1) * (cw + gap) + 36,
				y + h - 26,
				f"Scroll for {hidden} more " + ("tool" if hidden == 1 else "tools"),
				12,
				"acc",
				1,
			),
		]
	return panels + out, hidden


def results(x: float, y: float, w: float, h: float, groups: list[tuple[str, list[dict]]]) -> list[Node]:
	out = [panel(x, y, w, h)]
	found = [(label, tool) for label, rows in groups for tool in rows]
	cy = y + 8
	for i, (label, tool) in enumerate(found):
		if cy + 64 > y + h - 40:
			break
		if not i:
			out.append(R(x + 8, cy, w - 16, 60, "soft", 8, name="selected result"))
		src, dst = formats(tool)
		rw = route_width(src, dst, 12)
		out += [
			I(x + 24, cy + 20, ICONS.get(tool["name"], "file-text"), 20, "acc" if not i else "muted"),
			T(x + 58, cy + 11, tool["title"], 14, "text", 1, w - rw - 220),
			T(x + 58, cy + 33, tool["summary"], 12, "muted", 0, w - rw - 220),
			T(x + w - rw - 150, cy + 21, label, 12, "dim", 0, 120, "right"),
		]
		out += route(x + w - rw - 18, cy + 19, src, dst, 12)
		cy += 64
	out += [hr(x + 16, cy + 4, w - 32), T(x + 24, cy + 18, "↑ ↓ to move, Enter to open, Esc to clear", 12, "dim")]
	return out


def drop_card(x: float, y: float, w: float) -> list[Node]:
	return [
		R(x, y, w, 132, "surface", 10, "field", 1, name="drop zone", dashes=[6, 5]),
		R(x + w / 2 - 20, y + 16, 40, 40, "soft", 10),
		I(x + w / 2 - 10, y + 26, "upload", 20, "acc"),
		T(x, y + 66, "Drop any file here", 14, "text", 1, w, "center"),
		T(x, y + 90, "Toolsusy suggests the tools that read it", 12, "muted", 0, w, "center"),
	]


def home_screen(v: View, query: str = "") -> list[Node]:
	out = base(v, "home", queue=2)
	out += header(
		v,
		"What do you need to do?",
		f"{len(CATALOG) + 1} tools. Everything runs on this computer, except the ones marked with a globe.",
	)
	rail = 0 if v.compact else 360 if v.large else 320
	iw = v.cw - (rail + 20 if rail else 0)
	y = 108
	out += field(
		v.x,
		y,
		iw,
		None,
		query or "Search by name or format: try “webp” or “merge”",
		"search",
		42,
		14,
		placeholder=not query,
		state="focus" if query else "default",
		suffix="Ctrl K",
	)
	y += 54
	groups = tools(query)
	if query:
		n = sum(len(r) for _, r in groups)
		out.append(M(v.x, y + 15, f"{n} tools match “{query}”", 13, "muted"))
		out += button(v.x + iw - 130, y, "Clear search", "x", "quiet", 30, 13, 130)
	else:
		out += chips(
			v.x,
			y,
			["All", "Images", "Video & audio", "PDF", "Archives", "Developer", "Brazil", "LLM & agents"],
			0,
			limit=v.x + iw,
		)
	y += 44
	if not rail:
		fw = (v.cw - 36) / 4
		for i, (name, title) in enumerate(FAVOURITES):
			fx = v.x + i * (fw + 12)
			out += [
				R(fx, y, fw, 40, "surface", 8, "line", name="favourite"),
				I(fx + 12, y + 12, ICONS[name], 16, "acc"),
				M(fx + 38, y + 20, title, 13, "text", 1, fw - 68),
				star(fx + fw - 26, y + 13, True),
			]
		y += 52
	h = v.bottom - y
	cols = max(1, int((iw + 16) // 376))
	if query:
		out += results(v.x, y, iw, h, groups)
	else:
		out += index(v.x, y, iw, h, min(cols, 4), groups, "pdf-merge")
	if rail:
		rx = v.right - rail
		ry = 108
		out += drop_card(rx, ry, rail)
		ry += 148
		fh = 44 + 36 * len(FAVOURITES) + 8
		out += [panel(rx, ry, rail, fh), T(rx + 16, ry + 16, "Favourites", 14, "text", 1)]
		for i, (name, title) in enumerate(FAVOURITES):
			fy = ry + 44 + i * 36
			out += [
				I(rx + 16, fy + 10, ICONS[name], 16, "muted"),
				M(rx + 42, fy + 18, title, 13, "text", 0, rail - 82),
				star(rx + rail - 30, fy + 11, True),
			]
		ry += fh + 16
		rh = v.bottom - ry
		out += [
			panel(rx, ry, rail, rh),
			T(rx + 16, ry + 16, "Recent", 14, "text", 1),
			T(rx + 16, ry + 17, "View history", 12, "acc", 1, rail - 32, "right"),
		]
		fy = ry + 46
		for name, tool, when, state in RECENT:
			if fy + 52 > ry + rh:
				break
			out += [
				I(rx + 16, fy + 9, "circle-check" if state == "ok" else "circle-alert", 16, state),
				T(rx + 42, fy + 4, name, 13, "text", 1, rail - 58),
				T(
					rx + 42,
					fy + 24,
					tool if state == "ok" else f"{tool} failed",
					12,
					"muted" if state == "ok" else "danger",
					0,
					rail - 140,
				),
				T(rx + 16, fy + 24, when, 12, "dim", 0, rail - 32, "right"),
			]
			fy += 52
	return out


def home(v: View) -> list[Node]:
	return home_screen(v)


def home_search(v: View) -> list[Node]:
	return home_screen(v, "webp")


SCREENS = [("06-home", home), ("07-home-search", home_search)]
