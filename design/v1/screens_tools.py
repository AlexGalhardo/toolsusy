"""The tool screen pattern: a file bench on the left, the options on the right, the run bar with CPU cores below.

Five states (empty, files added, running, finished, error) for three tools: image convert, video compress and
PDF merge. All file names and numbers are samples.
"""

from ds import (
	I,
	M,
	Node,
	R,
	T,
	button,
	button_width,
	checkbox,
	field,
	hr,
	iconbtn,
	panel,
	paragraph,
	progress,
	segmented,
	slider,
	switch,
	tag,
	tag_width,
	tw,
)
from shell import View, base, header, runbar

STATES = ["empty", "files", "running", "finished", "error"]
SAVE_TO = "Pictures/Toolsusy"

# name, detail, size, result size, saved, running part (None = waiting, 1 = done)
IMAGES = [
	("harbor-sunrise.png", "PNG · 4032 × 3024", "8.4 MB", "1.1 MB", "87%", 1.0),
	("product-shot-01.png", "PNG · 3000 × 3000", "6.2 MB", "742 KB", "88%", 1.0),
	("product-shot-02.png", "PNG · 3000 × 3000", "5.9 MB", "698 KB", "88%", 1.0),
	("team-offsite.jpg", "JPEG · 6000 × 4000", "4.8 MB", "2.0 MB", "58%", 0.72),
	("scan-receipt.tiff", "TIFF · 2480 × 3508", "3.1 MB", "318 KB", "90%", 0.55),
	("banner-wide.png", "PNG · 5120 × 1440", "2.3 MB", "402 KB", "83%", 0.31),
	("avatar-square.bmp", "BMP · 1024 × 1024", "3.0 MB", "96 KB", "97%", 0.18),
	("loading-loop.gif", "GIF · 640 × 360", "1.9 MB", "870 KB", "54%", 0.12),
	("map-export.png", "PNG · 4096 × 4096", "7.7 MB", "1.3 MB", "83%", 0.05),
	("cover-art.png", "PNG · 2048 × 2048", "2.8 MB", "356 KB", "87%", None),
]
VIDEOS = [
	("screen-recording.mov", "MOV · 1080p · 12:40", "842 MB", "196 MB", "77%", 0.64),
	("lecture-week-3.mp4", "MP4 · 720p · 48:10", "610 MB", "274 MB", "55%", 0.38),
	("birthday-clip.mkv", "MKV · 4K · 02:15", "386 MB", "71 MB", "82%", 0.21),
	("voice-note.wav", "WAV · 44.1 kHz · 06:02", "61 MB", "5.8 MB", "90%", None),
	("gameplay-highlights.webm", "WebM · 1440p · 08:31", "455 MB", "455 MB", "0%", None),
]
PDFS = [
	("cover.pdf", "PDF · 1 page", "214 KB", 1),
	("report-2026.pdf", "PDF · 42 pages", "2.4 MB", 42),
	("invoices-q3.pdf", "PDF · 31 pages", "1.6 MB", 31),
	("report-annex.pdf", "PDF · 22 pages", "1.1 MB", 22),
]

TOOLS = {
	"image": {
		"nav": "images",
		"crumb": "Images  /  Convert an image",
		"title": "Convert an image",
		"summary": "Between PNG, JPEG, WebP, AVIF and more, with control over quality and whether transparency is kept.",
		"route": ("PNG JPEG WEBP AVIF GIF TIFF BMP", "PNG JPEG WEBP AVIF"),
		"icon": "image",
		"drop": "Drop images here",
		"accept": "PNG, JPEG, WebP, AVIF, GIF, TIFF or BMP",
		"choose": "Choose images",
	},
	"video": {
		"nav": "media",
		"crumb": "Video & audio  /  Compress a video or audio file",
		"title": "Compress a video or audio file",
		"summary": "Makes a video or audio file smaller and reports how much was saved. If it cannot be improved, you keep the original.",
		"route": ("MP4 WEBM MKV MOV AVI MP3 WAV FLAC OGG AAC", "MP4 MP3"),
		"icon": "film",
		"drop": "Drop videos or audio here",
		"accept": "MP4, WebM, MKV, MOV, AVI, MP3, WAV, FLAC, OGG or AAC",
		"choose": "Choose files",
	},
	"pdf": {
		"nav": "pdf",
		"crumb": "PDF tools  /  Merge PDFs",
		"title": "Merge PDFs",
		"summary": "Joins several PDFs into one, in the order you arrange them.",
		"route": ("PDF PDF PDF", "PDF"),
		"icon": "combine",
		"drop": "Drop PDFs here",
		"accept": "Two or more PDF files",
		"choose": "Choose PDFs",
	},
}


def bench(v: View) -> tuple[float, float, float, float, float]:
	"""x, y, width and height of the file panel, and the x of the options panel."""
	y = 108
	h = v.bottom - 64 - 14 - y
	w = v.cw - v.inspector - 16
	return v.x, y, w, h, v.right - v.inspector


def panel_head(
	x: float,
	y: float,
	w: float,
	title: str,
	sub: str,
	actions: list[tuple[str, str, str]],
	tone: str = "",
	icon: str = "",
) -> list[Node]:
	"""The top line of the file panel: what is in it, and the buttons that act on the list."""
	out, tx, bx = [], x + 18, x + w - 12
	for label, ico, kind in reversed(actions):
		bw = button_width(label, ico, 13, 32)
		bx -= bw
		out += button(bx, y + 14, label, ico, kind, 32, 13, bw)
		bx -= 8
	if tone:
		out.append(I(tx, y + 20, icon, 20, tone))
		tx += 30
	out.append(M(tx, y + 30, title, 15, "text", 1))
	used = tx + tw(title, 15, 1) + 14
	out.append(M(used, y + 30, sub, 13, "muted", 0, max(20, bx - used - 8)))
	return out + [hr(x, y + 60, w)]


def empty_drop(x: float, y: float, w: float, h: float, spec: dict) -> list[Node]:
	cx, cy = x + 16, y + 16
	cw, ch = w - 32, h - 32
	mid = cy + ch / 2
	out = [
		R(cx, cy, cw, ch, "bg", 10, "field", 1, name="drop zone", dashes=[8, 6]),
		R(cx + cw / 2 - 32, mid - 108, 64, 64, "soft", 16),
		I(cx + cw / 2 - 15, mid - 91, spec["icon"], 30, "acc"),
		T(cx, mid - 24, spec["drop"], 20, "text", 2, cw, "center"),
		T(cx, mid + 10, spec["accept"], 13, "muted", 0, cw, "center"),
	]
	bw = button_width(spec["choose"], "folder-open", 14, 38)
	out += button(cx + cw / 2 - bw / 2, mid + 46, spec["choose"], "folder-open", "secondary", 38, 14, bw)
	note = "Files stay on this computer"
	nw = tw(note, 12) + 22
	out += [
		I(cx + cw / 2 - nw / 2, mid + 108, "lock", 14, "dim"),
		T(cx + cw / 2 - nw / 2 + 22, mid + 106, note, 12, "dim"),
	]
	return out


def file_tile(x: float, y: float, icon: str, tone: str = "muted") -> list[Node]:
	return [R(x, y, 34, 34, "raised", 7), I(x + 9, y + 9, icon, 16, tone)]


def columns(x: float, y: float, labels: list[tuple[str, float]]) -> list[Node]:
	out = [T(cx, y, label.upper(), 12, "dim", 1) for label, cx in labels]
	return out


def image_video_rows(v: View, kind: str, state: str, x: float, y: float, w: float, h: float) -> list[Node]:
	data = IMAGES if kind == "image" else VIDEOS
	if state == "error":
		data = [d for d in data]
	out: list[Node] = []
	icon = TOOLS[kind]["icon"]
	size_x = x + w - (300 if state == "files" else 420)
	if v.compact and state != "files":
		size_x = x + w - 380
	name_w = size_x - (x + 62) - 16
	top = y + 72
	out += columns(x, top, [("File", x + 62), ("Size", size_x)])
	if state == "files":
		out += columns(x, top, [("Format", x + w - 190)])
	elif state == "running":
		out += columns(x, top, [("Progress", size_x + 100)])
	else:
		out += columns(x, top, [("Result", size_x + 110), ("Saved", size_x + 220)])
	ry = top + 24
	rh = 52
	shown = 0
	failed = 4 if kind == "image" else 3
	for i, (name, detail, size, result, saved, part) in enumerate(data):
		if ry + rh > y + h - 28:
			break
		bad = state == "error" and i == failed
		out.append(hr(x + 18, ry, w - 36))
		if bad:
			out += [R(x + 8, ry + 2, w - 16, rh - 3, "dangersoft", 7, name="failed row")]
		out += file_tile(
			x + 18,
			ry + 9,
			"triangle-alert" if bad else ("audio-lines" if name.endswith((".wav", ".mp3")) else icon),
			"danger" if bad else "muted",
		)
		shown_name = name
		if state in ("finished", "error") and not bad:
			stem = name.rsplit(".", 1)[0]
			shown_name = (
				f"{stem}.webp"
				if kind == "image"
				else (f"{stem}-smaller.mp3" if name.endswith(".wav") else f"{stem}-smaller.mp4")
			)
			if saved == "0%":
				shown_name = name
		out.append(T(x + 62, ry + 9, shown_name, 13, "text", 1, name_w))
		if bad:
			message = (
				"Not a readable image: the file is truncated."
				if kind == "image"
				else "No audio or video stream was found in this file."
			)
			out.append(T(x + 62, ry + 30, message, 12, "danger", 0, name_w + 190))
		else:
			sub = detail
			if state == "finished" and saved == "0%":
				sub = "Already optimal: the original was kept"
			elif state == "error" and saved == "0%":
				sub = "Already optimal: the original was kept"
			out.append(T(x + 62, ry + 30, sub, 12, "warn" if "optimal" in sub else "muted", 0, name_w))
		if not bad:
			out.append(M(size_x, ry + 26, size, 12, "muted", mono=True))
		if state == "files":
			out.append(M(x + w - 210, ry + 26, name.rsplit(".", 1)[1].upper(), 12, "muted", mono=True))
			out += iconbtn(x + w - 122, ry + 10, "eye", 32, "acc", "soft")
			out += iconbtn(x + w - 86, ry + 10, "printer", 32, "muted", "raised")
			out += iconbtn(x + w - 50, ry + 10, "x", 32)
		elif state == "running":
			px = size_x + 100
			pw = x + w - 62 - px
			if part == 1:
				out += [I(px, ry + 18, "check", 16, "ok"), M(px + 24, ry + 26, f"Done · {result}", 12, "ok", 1)]
			elif part is None:
				out += [I(px, ry + 18, "clock", 16, "dim"), M(px + 24, ry + 26, "Waiting for a free core", 12, "dim")]
			else:
				out += progress(px, ry + 33, pw, part)
				label = "Converting" if kind == "image" else "Compressing"
				left = "" if kind == "image" else f" · about {max(1, round((1 - part) * 9))} min left"
				out += [
					T(px, ry + 10, label + left, 12, "muted", 0, pw - 48),
					T(px, ry + 10, f"{round(part * 100)}%", 12, "text", 0, pw, "right", mono=True),
				]
				out += iconbtn(x + w - 52, ry + 10, "x", 32)
		else:
			if bad:
				out += button(x + w - 156, ry + 10, "Try again", "refresh-cw", "secondary", 32, 12, 104)
				out += iconbtn(x + w - 46, ry + 10, "x", 32)
			else:
				out += [M(size_x + 110, ry + 26, result, 12, "text", 1, mono=True)]
				tone = "warn" if saved == "0%" else "ok"
				out += [
					I(size_x + 220, ry + 19, "arrow-down" if saved != "0%" else "check", 14, tone),
					M(size_x + 238, ry + 26, saved, 12, tone, 1, mono=True),
				]
				out += iconbtn(x + w - 88, ry + 10, "printer", 32, "muted", "raised")
				out += iconbtn(x + w - 52, ry + 10, "folder-open", 32)
		ry += rh
		shown += 1
	rest = len(data) - shown
	if rest:
		out += [hr(x + 18, ry, w - 36), M(x + 62, ry + 15, f"{rest} more in this batch, scroll to see them", 12, "dim")]
	else:
		out += drop_more(x, ry, w, y + h, "images" if kind == "image" else "videos or audio", state)
	return out


def drop_more(x: float, top: float, w: float, bottom: float, what: str, state: str) -> list[Node]:
	"""What is left of the file panel stays a drop target."""
	y, h = top + 16, bottom - top - 32
	if h < 56:
		return []
	label = f"Drop more {what} here to add them to the queue" if state == "running" else f"Drop more {what} here"
	return [
		R(x + 18, y, w - 36, h, None, 10, "line", 1.5, name="drop strip", dashes=[6, 6]),
		T(x + 18, y + h / 2 - 8, label, 13, "dim", 0, w - 36, "center"),
	]


def pdf_rows(v: View, state: str, x: float, y: float, w: float, h: float) -> list[Node]:
	out: list[Node] = []
	top = y + 72
	right = x + w
	status_x = right - (330 if state in ("running", "error") else 270)
	name_w = status_x - (x + 108) - 16
	out += columns(
		x, top, [("Order", x + 18), ("File", x + 108), ("Pages" if state == "files" else "Status", status_x)]
	)
	if state == "files":
		out += columns(x, top, [("Size", status_x + 90)])
	ry = top + 24
	rh = 60
	running = [("Added · 1 page", 1.0), ("Added · 42 pages", 1.0), ("Adding page 11 of 31", 0.35), ("Waiting", None)]
	for i, (name, detail, size, pages) in enumerate(PDFS):
		bad = state == "error" and i == 3
		out.append(hr(x + 18, ry, w - 36))
		if bad:
			out.append(R(x + 8, ry + 2, w - 16, rh - 3, "dangersoft", 7, name="failed row"))
		if state == "files":
			out.append(I(x + 18, ry + 22, "grip-vertical", 16, "dim"))
		out.append(M(x + 42, ry + 30, str(i + 1), 13, "muted", 1, mono=True))
		out += file_tile(x + 62, ry + 13, "lock" if bad else "file-text", "danger" if bad else "muted")
		out.append(T(x + 108, ry + 13, name, 13, "text", 1, name_w))
		out.append(
			T(
				x + 108,
				ry + 34,
				"This PDF is password protected." if bad else detail,
				12,
				"danger" if bad else "muted",
				0,
				name_w,
			)
		)
		if state == "files":
			out += [
				M(status_x, ry + 30, str(pages), 12, "muted", mono=True),
				M(status_x + 90, ry + 30, size, 12, "muted", mono=True),
			]
			out += iconbtn(right - 120, ry + 14, "arrow-up", 32, "dim" if i == 0 else "muted")
			out += iconbtn(right - 86, ry + 14, "arrow-down", 32, "dim" if i == 3 else "muted")
			out += iconbtn(right - 48, ry + 14, "x", 32)
		elif state == "running":
			label, part = running[i]
			tone = "ok" if part == 1 else ("dim" if part is None else "muted")
			icon = "check" if part == 1 else ("clock" if part is None else "loader-circle")
			out += [
				I(status_x, ry + 22 if part in (1, None) else ry + 14, icon, 16, tone),
				M(status_x + 24, ry + 30 if part in (1, None) else ry + 22, label, 12, tone, 1 if part == 1 else 0),
			]
			if part not in (1, None):
				out += progress(status_x, ry + 40, right - 24 - status_x, part)
		elif state == "finished":
			out += [
				I(status_x, ry + 22, "check", 16, "ok"),
				M(status_x + 24, ry + 30, f"Pages {['1', '2 to 43', '44 to 74', '75 to 96'][i]}", 12, "muted"),
			]
		else:
			if bad:
				out += button(right - 180, ry + 14, "Unlock it", "lock-keyhole", "secondary", 32, 12, 110)
				out += iconbtn(right - 54, ry + 14, "x", 32)
			else:
				out += [I(status_x, ry + 22, "check", 16, "ok"), M(status_x + 24, ry + 30, "Ready", 12, "muted")]
		ry += rh
	out.append(hr(x + 18, ry, w - 36))
	if state == "files":
		out += [
			I(x + 18, ry + 16, "info", 14, "dim"),
			T(
				x + 40,
				ry + 14,
				"Drag a row or use the arrows. The order here is the order of the pages.",
				12,
				"dim",
				0,
				w - 60,
			),
		]
		out += drop_more(x, ry + 34, w, y + h, "PDFs", state)
	elif state != "finished":
		out += drop_more(x, ry, w, y + h, "PDFs", state)
	if state == "finished" and ry + 118 < y + h:
		cy = ry + 20
		out += [
			R(x + 18, cy, w - 36, 84, "oksoft", 10, name="result"),
			R(x + 36, cy + 22, 40, 40, "bg", 8),
			I(x + 46, cy + 32, "file-text", 20, "ok"),
			T(x + 92, cy + 21, "merged.pdf", 16, "text", 2),
			T(x + 92, cy + 48, "96 pages · 5.2 MB · saved to Documents/Toolsusy", 12, "muted", 0, w - 440),
		]
		bx = x + w - 36
		for label, icon, kind in [("Print", "printer", "secondary"), ("Compress", "shrink", "secondary"), ("Open", "external-link", "secondary")]:
			bw = button_width(label, icon, 13, 34)
			bx -= bw
			out += button(bx, cy + 25, label, icon, kind, 34, 13, bw)
			bx -= 8
		out += drop_more(x, cy + 84, w, y + h, "PDFs", state)
	return out


def files_panel(v: View, kind: str, state: str) -> list[Node]:
	x, y, w, h, _ = bench(v)
	spec = TOOLS[kind]
	out = [panel(x, y, w, h)]
	if state == "empty":
		return out + empty_drop(x, y, w, h, spec)
	edit = [("Add files", "plus", "secondary"), ("Clear", "trash-2", "quiet")]
	heads = {
		"image": {
			"files": ("10 images", "46.1 MB", edit, "", ""),
			"running": ("Converting to WebP", "3 of 10 done", [], "", ""),
			"finished": (
				"10 images converted",
				"46.1 MB to 7.9 MB, 83% smaller, in 6.4 s",
				[("Clear", "trash-2", "quiet")],
				"ok",
				"circle-check",
			),
			"error": ("9 of 10 converted", "1 failed: see the row below", [], "danger", "circle-alert"),
		},
		"video": {
			"files": ("5 files", "2.3 GB", edit, "", ""),
			"running": ("Compressing", "0 of 5 done, about 12 min left", [], "", ""),
			"finished": (
				"5 files done",
				"2.3 GB to 1.0 GB, 57% smaller, in 14 min 20 s",
				[("Clear", "trash-2", "quiet")],
				"ok",
				"circle-check",
			),
			"error": ("4 of 5 done", "1 failed: see the row below", [], "danger", "circle-alert"),
		},
		"pdf": {
			"files": ("4 PDFs", "96 pages, 5.3 MB", edit, "", ""),
			"running": ("Merging", "page 54 of 96", [], "", ""),
			"finished": (
				"Merged into one PDF",
				"4 files, 96 pages, in 1.2 s",
				[("Clear", "trash-2", "quiet")],
				"ok",
				"circle-check",
			),
			"error": (
				"The merge did not run",
				"One file needs a password",
				[("Add files", "plus", "secondary")],
				"danger",
				"circle-alert",
			),
		},
	}
	title, sub, actions, tone, icon = heads[kind][state]
	out += panel_head(x, y, w, title, sub, actions, tone, icon)
	out += pdf_rows(v, state, x, y, w, h) if kind == "pdf" else image_video_rows(v, kind, state, x, y, w, h)
	return out


def image_options(x: float, y: float, w: float, h: float, state: str) -> list[Node]:
	"""The real options of image-convert: format, quality, resize, orientation and metadata."""
	dis = "disabled" if state == "running" else "default"
	iw = w - 36
	ix = x + 18
	half = (iw - 12) / 2
	cy = y + 54
	out = field(ix, cy, iw, "Output format", "WebP", None, 34, 13, select=True, state=dis)
	cy += 66
	out += [T(ix, cy, "Quality", 12.6, "muted", 1), T(ix, cy, "82 of 100", 12, "text", 0, iw, "right", mono=True)]
	out += slider(ix, cy + 22, iw, 0.82)
	cy += 56
	out.append(T(ix, cy, "Resize", 12.6, "muted", 1))
	out += segmented(ix, cy + 22, ["None", "Fit", "Fill", "Exact"], 1, iw, 32, 12.5)
	cy += 62
	out += field(ix, cy, half, None, "1920", None, 34, 13, state=dis, suffix="px wide")
	out += field(ix + half + 12, cy, half, None, "1080", None, 34, 13, state=dis, suffix="px high")
	cy += 42
	out += [T(ix, cy, "Fits inside the box. Nothing is cropped.", 12, "dim", 0, iw)]
	cy += 26
	out += checkbox(ix, cy, False, 16) + [M(ix + 26, cy + 8, "Allow making it larger", 13, "muted")]
	cy += 32
	out += field(ix, cy, half, "Rotate", "None", None, 34, 13, select=True, state=dis)
	out += field(ix + half + 12, cy, half, "Flip", "None", None, 34, 13, select=True, state=dis)
	cy += 70
	out.append(hr(ix, cy, iw))
	cy += 14
	out += switch(ix + iw - 36, cy, False) + [T(ix, cy + 1, "Keep EXIF metadata", 13, "text", 1)]
	note, used = paragraph(
		ix, cy + 24, "Off by default: EXIF can carry GPS position, device serial and time.", 12, iw, "dim"
	)
	out += note
	cy += 24 + used + 4
	if cy > y + h - 8:
		out = out_of_room(out, y + h)
	return out


def out_of_room(nodes: list[Node], bottom: float) -> list[Node]:
	"""Short windows scroll the options panel: drop what would fall below it and say so."""
	kept = [n for n in nodes if n["y"] + n.get("height", 18) <= bottom - 30]
	return kept


def video_options(x: float, y: float, w: float, h: float, state: str) -> list[Node]:
	"""video-compress has no options on purpose: the panel says what will happen instead."""
	ix, iw = x + 18, w - 36
	cy = y + 54
	out, used = paragraph(
		ix, cy, "Nothing to set up. The profile is chosen from what each file holds.", 13, iw, "muted"
	)
	cy += used + 18
	for icon, title, body in [
		("film", "Video becomes MP4", "Re-encoded only if the result is smaller."),
		("audio-lines", "Audio becomes MP3", "Chosen from the streams, not from the file name."),
		("shield-check", "Never larger", "If it cannot be improved, you keep the original and see 0% saved."),
	]:
		out += [
			R(ix, cy, 32, 32, "raised", 8),
			I(ix + 8, cy + 8, icon, 16, "acc"),
			T(ix + 44, cy, title, 13, "text", 1, iw - 44),
		]
		lines, height = paragraph(ix + 44, cy + 21, body, 12, iw - 44, "dim")
		out += lines
		cy += max(32, 21 + height) + 16
	out.append(hr(ix, cy, iw))
	cy += 14
	out += field(ix, cy, iw, "Name of the result", "{name}-smaller", None, 34, 13, state="disabled", mono=True)
	return out


def pdf_options(x: float, y: float, w: float, h: float, state: str) -> list[Node]:
	ix, iw = x + 18, w - 36
	cy = y + 54
	out = field(
		ix,
		cy,
		iw,
		"Name of the merged file",
		"merged",
		None,
		34,
		13,
		state="disabled" if state == "running" else "default",
		suffix=".pdf",
	)
	cy += 76
	out.append(T(ix, cy, "What is kept", 12.6, "muted", 1))
	cy += 26
	for icon, tone, text in [
		("check", "ok", "Every page, in the order of the list"),
		("check", "ok", "The links of every document"),
		("check", "ok", "The bookmarks of the first document"),
		("x", "warn", "Bookmarks of the other documents"),
	]:
		out += [I(ix, cy + 1, icon, 15, tone), T(ix + 24, cy, text, 13, "text", 0, iw - 24)]
		cy += 30
	cy += 8
	out.append(hr(ix, cy, iw))
	cy += 16
	out.append(T(ix, cy, "Next steps after merging", 12.6, "muted", 1))
	cy += 26
	for icon, label in [("shrink", "Compress a PDF"), ("lock", "Protect a PDF"), ("list-checks", "Add page numbers")]:
		out += [
			R(ix, cy, iw, 36, "raised", 8, "line"),
			I(ix + 12, cy + 10, icon, 16, "muted"),
			M(ix + 38, cy + 18, label, 13),
			I(ix + iw - 28, cy + 11, "chevron-right", 14, "dim"),
		]
		cy += 44
	return out


OPTIONS = {"image": image_options, "video": video_options, "pdf": pdf_options}


def options_panel(v: View, kind: str, state: str) -> list[Node]:
	_, y, _, h, x = bench(v)
	w = v.inspector
	out = [panel(x, y, w, h), T(x + 18, y + 18, "Options" if kind != "video" else "How it works", 15, "text", 1)]
	if state == "running" and kind != "video":
		label = "Locked while running"
		out += tag(x + w - 18 - tag_width(label, 12, "lock"), y + 16, label, "muted", "lock")
	return out + OPTIONS[kind](x, y, w, h, state)


RUN = {
	"image": {
		"empty": (
			0,
			"Will use up to 6 of 8 CPU cores",
			"Saves to Pictures/Toolsusy",
			[("Save to…", "folder", "secondary"), ("Convert", "arrow-right", "primary")],
			None,
		),
		"files": (
			0,
			"Will use 6 of 8 CPU cores",
			"Saves to Pictures/Toolsusy",
			[("Save to…", "folder", "secondary"), ("Convert 10 images", "arrow-right", "primary")],
			None,
		),
		"running": (
			6,
			"Using 6 of 8 CPU cores",
			"6 converting, 1 waiting, 3 done",
			[("Cancel all", "x", "danger")],
			0.49,
		),
		"finished": (
			0,
			"All cores free",
			"Saved to Pictures/Toolsusy",
			[("Convert more", "plus", "secondary"), ("Open folder", "folder-open", "primary")],
			None,
		),
		"error": (
			0,
			"All cores free",
			"9 results saved to Pictures/Toolsusy",
			[("Open folder", "folder-open", "secondary"), ("Retry failed", "refresh-cw", "primary")],
			None,
		),
	},
	"video": {
		"empty": (
			0,
			"Will use up to 6 of 8 CPU cores",
			"Saves to Videos/Toolsusy",
			[("Save to…", "folder", "secondary"), ("Compress", "shrink", "primary")],
			None,
		),
		"files": (
			0,
			"Will use 6 of 8 CPU cores",
			"3 files at a time, 2 cores each",
			[("Save to…", "folder", "secondary"), ("Compress 5 files", "shrink", "primary")],
			None,
		),
		"running": (
			6,
			"Using 6 of 8 CPU cores",
			"3 files at a time, 2 cores each",
			[("Cancel all", "x", "danger")],
			0.29,
		),
		"finished": (
			0,
			"All cores free",
			"Saved to Videos/Toolsusy",
			[("Compress more", "plus", "secondary"), ("Open folder", "folder-open", "primary")],
			None,
		),
		"error": (
			0,
			"All cores free",
			"4 results saved to Videos/Toolsusy",
			[("Open folder", "folder-open", "secondary"), ("Retry failed", "refresh-cw", "primary")],
			None,
		),
	},
	"pdf": {
		"empty": (
			0,
			"Merging uses 1 CPU core",
			"Saves to Documents/Toolsusy",
			[("Save to…", "folder", "secondary"), ("Merge PDFs", "combine", "primary")],
			None,
		),
		"files": (
			0,
			"Merging uses 1 of 8 CPU cores",
			"Saves to Documents/Toolsusy",
			[("Save to…", "folder", "secondary"), ("Merge 4 PDFs", "combine", "primary")],
			None,
		),
		"running": (1, "Using 1 of 8 CPU cores", "A merge is one job", [("Cancel", "x", "danger")], 0.56),
		"finished": (
			0,
			"All cores free",
			"Saved to Documents/Toolsusy",
			[("Merge more", "plus", "secondary"), ("Open folder", "folder-open", "primary")],
			None,
		),
		"error": (0, "All cores free", "Nothing was written", [("Merge the other 3", "combine", "primary")], None),
	},
}


def tool_screen(v: View, kind: str, state: str) -> list[Node]:
	spec = TOOLS[kind]
	out = base(v, spec["nav"], queue=1 if state == "running" else 0)
	out += header(v, spec["title"], spec["summary"], spec["crumb"], actions=130)
	out += button(v.right - 36 - 8 - 116, 32, "Favourite", "star", "secondary", 36, 13, 116)
	out += files_panel(v, kind, state)
	out += options_panel(v, kind, state)
	used, text, detail, actions, part = RUN[kind][state]
	out += runbar(v, used, text, detail, actions, part, "disabled" if state == "empty" else "default")
	return out


def screen(kind: str, state: str):
	return lambda v: tool_screen(v, kind, state)


SCREENS = [
	(f"{base_no + i}-{slug}-{state}", screen(kind, state))
	for base_no, slug, kind in [
		(10, "image-convert", "image"),
		(30, "pdf-merge", "pdf"),
	]
	for i, state in enumerate(STATES)
]
