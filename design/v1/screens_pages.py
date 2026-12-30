"""Download media, developer tools, transcription, queue and history, Learn, assistants, changelog, settings,
the update dialog and the fullscreen state. Names, sizes, dates and release notes are samples."""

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
	checkbox,
	cores,
	field,
	hr,
	iconbtn,
	panel,
	paragraph,
	progress,
	route,
	segmented,
	slider,
	switch,
	tag,
	tag_width,
	tw,
)
from screens_tools import tool_screen
from shell import CATALOG, CPU_TOTAL, View, base, header, scrim

NEXT = "v0.13.0"


# ---------------------------------------------------------------- download ----


def download(v: View) -> list[Node]:
	out = base(v, "download", queue=1)
	out += header(
		v, "Download media", "Saves a video or its audio from YouTube, Instagram, X or TikTok, at the quality you pick."
	)
	y = 108
	side = 340 if v.compact else 420
	w = v.cw - side - 16
	out += field(
		v.x, y, w - 118, None, "https://www.youtube.com/watch?v=sample-4k-timelapse", "link", 42, 14, mono=True
	)
	out += button(v.x + w - 108, y, "Check", "search", "secondary", 42, 14, 108)
	out += [
		I(v.x, y + 54, "globe", 14, "warn"),
		T(
			v.x + 22,
			y + 52,
			"Needs internet. Downloading may breach a platform’s terms of service: you are responsible for what you download.",
			12,
			"muted",
			0,
			w - 30,
		),
	]
	y += 84
	h = v.bottom - y
	out.append(panel(v.x, y, w, h))
	tw_, th = 256, 144
	out += [
		R(v.x + 20, y + 20, tw_, th, "raised", 8, name="thumbnail"),
		I(v.x + 20 + tw_ / 2 - 18, y + 20 + th / 2 - 18, "film", 36, "dim"),
		R(v.x + 20 + tw_ - 54, y + 20 + th - 30, 46, 22, "#000000b3", 4),
		M(v.x + 20 + tw_ - 54, y + 20 + th - 19, "04:12", 12, "#ffffff", 0, 46, "center", mono=True),
	]
	tx = v.x + 20 + tw_ + 20
	room = v.x + w - tx - 20
	out += [
		T(tx, y + 26, "Sample: time-lapse of a mountain pass", 18, "text", 2, room),
		T(tx, y + 54, "sample channel", 13, "muted", 0, room),
		T(tx, y + 82, "04:12 · about 86 MB at best quality", 12, "muted", 0, room, mono=True),
	]
	out += tag(tx, y + 112, "Ready to download", "ok", "circle-check")
	cy = y + th + 40
	out.append(T(v.x + 20, cy, "What would you like?", 14, "text", 1))
	cy += 30
	cw = (w - 40 - 12) / 2
	choices = [
		("film", "MP4, best quality", "The highest the platform offers, within the size cap.", True),
		("shrink", "MP4, smallest", "The smallest stream that still has picture and sound.", False),
		("audio-lines", "MP3, audio only", "The sound, re-encoded to MP3.", False),
		("scissors", "60-second clips", "Consecutive clips, one by one and as a zip.", False),
	]
	for i, (icon, title, hint, on) in enumerate(choices):
		cx, ry = v.x + 20 + (i % 2) * (cw + 12), cy + (i // 2) * 76
		out += [
			R(cx, ry, cw, 64, "soft" if on else "bg", 8, "acc" if on else "line", 1.5 if on else 1, name="choice"),
			I(cx + 16, ry + 22, icon, 20, "acc" if on else "muted"),
			T(cx + 50, ry + 13, title, 14, "text", 1, cw - 92),
			T(cx + 50, ry + 36, hint, 12, "muted", 0, cw - 62),
			R(cx + cw - 30, ry + 14, 16, 16, "bg", 8, "acc" if on else "field", 1.5),
		]
		if on:
			out.append(R(cx + cw - 26, ry + 18, 8, 8, "acc", 4))
	cy += 164
	out += switch(v.x + 20, cy, False) + [
		T(v.x + 66, cy + 1, "Compress afterwards and keep whichever file is smaller", 13, "text", 0, w - 90)
	]
	cy += 36
	out += field(v.x + 20, cy, 300, "Save to", "Videos/Toolsusy", "folder", 36, 13, trail="folder-open")
	bw = 160
	out += button(v.x + w - 20 - bw, cy + 22, "Download", "download", "primary", 36, 14, bw)
	cy += 84
	if cy + 112 < y + h:
		out += [hr(v.x + 20, cy, w - 40), T(v.x + 20, cy + 16, "Good to know", 13, "text", 1)]
		for i, (icon, line) in enumerate(
			[
				("lock", "Private or removed posts cannot be downloaded."),
				("hard-drive", "The file is saved straight to your folder. Nothing goes through a server of ours."),
				("list", "Downloads keep running while you use other tools."),
			]
		):
			out += [
				I(v.x + 20, cy + 43 + i * 24, icon, 14, "dim"),
				T(v.x + 42, cy + 42 + i * 24, line, 12, "muted", 0, w - 62),
			]

	px = v.right - side
	out += [panel(px, 108, side, v.bottom - 108), T(px + 18, 126, "Downloads", 15, "text", 1)]
	ry = 162
	items = [
		("Sample: city lights at night", "MP4, best quality", 0.62, "62% · 41 of 66 MB · 20 s left"),
		("Sample: podcast, episode 12", "MP3, audio only", None, "44 MB · saved 8 min ago"),
		("Sample: cooking in one pan", "60-second clips", None, "7 clips and a zip · saved 1 h ago"),
		("Private post", "MP4, best quality", -1, "This post is private or was removed."),
	]
	for title, kind, part, note in items:
		out.append(hr(px + 18, ry, side - 36))
		bad = part == -1
		icon = "circle-alert" if bad else ("loader-circle" if part else "circle-check")
		out += [
			I(px + 18, ry + 16, icon, 18, "danger" if bad else ("acc" if part else "ok")),
			T(px + 48, ry + 12, title, 13, "text", 1, side - 108),
			T(px + 48, ry + 34, kind, 12, "muted", 0, side - 108),
		]
		if part and not bad:
			out += progress(px + 48, ry + 58, side - 66, part)
			out.append(T(px + 48, ry + 72, note, 12, "muted", 0, side - 66))
			out += iconbtn(px + side - 46, ry + 14, "x", 30)
			ry += 100
		else:
			out.append(T(px + 48, ry + 54, note, 12, "danger" if bad else "dim", 0, side - 66))
			out += iconbtn(px + side - 46, ry + 14, "refresh-cw" if bad else "folder-open", 30)
			ry += 84
	return out


# ---------------------------------------------------------------- developer ---

DEV_GROUPS = [("Developer tools", "DATA AND SECRETS"), ("Brazil", "BRAZIL"), ("LLM and agents", "LLM AND AGENTS")]
JSON_IN = [
	"{",
	'  "tool": "image-convert",',
	'  "files": ["harbor-sunrise.png"],',
	'  "options": {',
	'    "to": "webp",',
	'    "quality": 82,',
	'    "keep_metadata": false',
	"  },",
	'  "parallel": 6',
	"}",
]
JSON_BAD = JSON_IN[:6] + ['    "keep_metadata": false,', "  },", '  "parallel": 6', "}"]
JSON_OUT = [
	"{",
	'  "files": [',
	'    "harbor-sunrise.png"',
	"  ],",
	'  "options": {',
	'    "keep_metadata": false,',
	'    "quality": 82,',
	'    "to": "webp"',
	"  },",
	'  "parallel": 6,',
	'  "tool": "image-convert"',
	"}",
]


def dev_list(v: View, x: float, w: float, active: str) -> list[Node]:
	y, h = 108, v.bottom - 108
	out = [panel(x, y, w, h)]
	cy = y + 12
	for group, label in DEV_GROUPS:
		rows = [t for t in CATALOG if t["group"] == group]
		if cy + 24 + 30 > y + h - 8:
			break
		out.append(T(x + 16, cy + 4, label, 12, "dim", 1))
		cy += 28
		for tool in rows:
			if cy + 30 > y + h - 8:
				break
			on = tool["name"] == active
			if on:
				out += [R(x + 8, cy, w - 16, 28, "soft", 6), R(x, cy + 6, 3, 16, "acc", 1.5)]
			online = tool["name"] in ("cep-lookup", "cnpj-lookup")
			out.append(
				M(
					x + 20,
					cy + 14,
					tool["title"],
					13,
					"text" if on else "muted",
					1 if on else 0,
					w - (60 if online else 32),
				)
			)
			if online:
				out.append(I(x + w - 34, cy + 7, "globe", 14, "warn"))
			cy += 29
		cy += 8
	return out


def editor(
	x: float,
	y: float,
	w: float,
	h: float,
	title: str,
	lines: list[str],
	tools: list[tuple[str, str]],
	error: int = 0,
	column: int = 0,
) -> list[Node]:
	out = [R(x, y, w, h, "bg", 10, "line", name="editor"), T(x + 16, y + 14, title, 13, "text", 1)]
	bx = x + w - 10
	for label, icon in reversed(tools):
		bw = button_width(label, icon, 12, 28)
		bx -= bw
		out += button(bx, y + 8, label, icon, "quiet", 28, 12, bw)
		bx -= 4
	out.append(hr(x, y + 44, w))
	ly = y + 56
	for i, line in enumerate(lines, 1):
		if ly + 22 > y + h - 8:
			break
		if i == error:
			out.append(R(x + 1, ly - 2, w - 2, 22, "dangersoft", 0, name="error line"))
		out.append(M(x + 16, ly + 9, str(i).rjust(2), 12, "danger" if i == error else "dim", 0, mono=True))
		stripped = line.lstrip(" ")
		indent = (len(line) - len(stripped)) * tw("0", 13, 0, True)
		out.append(M(x + 48 + indent, ly + 9, stripped, 13, "text", 0, w - 64 - indent, mono=True))
		if i == error:
			out.append(R(x + 48 + tw("0", 13, 0, True) * (column - 1), ly + 18, tw("0", 13, 0, True), 2, "danger", 0))
		ly += 22
	return out


def developer(v: View, bad: bool) -> list[Node]:
	out = base(v, "dev")
	out += header(
		v,
		"Format and validate JSON",
		"Pretty-prints, minifies and validates JSON. Nothing leaves this computer.",
		"Developer tools  /  Format and validate JSON",
	)
	lw = 216 if v.compact else 260
	out += dev_list(v, v.x, lw, "json-format")
	x = v.x + lw + 16
	w = v.right - x
	y = 108
	out.append(T(x, y + 9, "Indent", 13, "muted", 1))
	seg_x = x + tw("Indent", 13, 1) + 12
	out += segmented(seg_x, y, ["2 spaces", "4 spaces", "Minified"], 0, 270, 34, 13)
	sx = seg_x + 296
	out += switch(sx, y + 7, True) + [T(sx + 46, y + 9, "Sort keys", 13, "text")]
	status = "Invalid JSON: line 8, column 3" if bad else "Valid JSON"
	tone, icon = ("danger", "circle-alert") if bad else ("ok", "circle-check")
	out += tag(v.right - tag_width(status, 13, icon) - 4, y + 4, status, tone, icon, 13, 26)
	y += 48
	eh = v.bottom - y - (76 if bad else 48)
	half = (w - 16) / 2
	out += editor(
		x,
		y,
		half,
		eh,
		"JSON",
		JSON_BAD if bad else JSON_IN,
		[("Paste", "copy"), ("Clear", "trash-2")],
		8 if bad else 0,
		3,
	)
	if bad:
		ox = x + half + 16
		out += [
			R(ox, y, half, eh, "bg", 10, "line", name="editor"),
			T(ox + 16, y + 14, "Result", 13, "text", 1),
			hr(ox, y + 44, half),
			I(ox + half / 2 - 16, y + eh / 2 - 50, "braces", 32, "dim"),
			T(ox, y + eh / 2 - 6, "Nothing to show until the input is valid", 14, "muted", 0, half, "center"),
		]
		by = v.bottom - 62
		out += [
			R(x, by, w, 62, "dangersoft", 10, name="error banner"),
			I(x + 18, by + 21, "circle-alert", 20, "danger"),
			T(x + 50, by + 13, "Expected a property name, found }", 14, "text", 1, w - 220),
			T(
				x + 50,
				by + 35,
				"Line 8, column 3. A comma after the last entry is not allowed in JSON.",
				12,
				"muted",
				0,
				w - 220,
			),
		]
		out += button(x + w - 146, by + 14, "Go to the error", "arrow-right", "secondary", 34, 13, 132)
	else:
		out += editor(x + half + 16, y, half, eh, "Result", JSON_OUT, [("Copy", "copy"), ("Save", "download")])
		by = v.bottom - 38
		out += [
			R(x, by, w, 38, "soft", 8, "line", name="preview banner"),
			I(x + 14, by + 11, "info", 16, "acc"),
			M(
				x + 38,
				by + 19,
				"Preview capped at 16 KB to keep the UI responsive · Copy or Save exports the full output · localized notices active",
				12,
				"muted",
				0,
				w - 170,
			),
		]
		out += tag(x + w - tag_width("16 KB cap", 12) - 10, by + 8, "16 KB cap", "acc")
	return out


def dev_json(v: View) -> list[Node]:
	return developer(v, False)


def dev_json_error(v: View) -> list[Node]:
	return developer(v, True)


# ---------------------------------------------------------------- transcribe --


def provider(
	x: float, y: float, w: float, icon: str, title: str, lines: list[str], on: bool, badge: str, tone: str
) -> list[Node]:
	out = [
		R(x, y, w, 132, "soft" if on else "bg", 10, "acc" if on else "line", 1.5 if on else 1, name="choice"),
		I(x + 18, y + 18, icon, 22, "acc" if on else "muted"),
		R(x + w - 34, y + 18, 16, 16, "bg", 8, "acc" if on else "field", 1.5),
		T(x + 52, y + 20, title, 15, "text", 1, w - 96),
	]
	if on:
		out.append(R(x + w - 30, y + 22, 8, 8, "acc", 4))
	out += tag(x + 18, y + 52, badge, tone, "globe" if tone == "warn" else "lock")
	for i, line in enumerate(lines):
		out.append(T(x + 18, y + 84 + i * 20, line, 12, "muted", 0, w - 36))
	return out


def transcribe_setup(v: View) -> list[Node]:
	out = base(v, "transcribe")
	out += header(
		v,
		"Transcribe audio or video",
		"Speech to text with timestamps. Export as TXT, SRT or VTT.",
		"Transcription  /  New",
	)
	y = 108
	w = min(v.cw, 880)
	x = v.x + (v.cw - w) / 2
	out += [panel(x, y, w, 540)]
	ix, iw = x + 28, w - 56
	cy = y + 24
	out += [
		R(ix, cy, iw, 64, "bg", 10, "line"),
		R(ix + 14, cy + 14, 36, 36, "raised", 8),
		I(ix + 23, cy + 23, "audio-lines", 18, "acc"),
		T(ix + 64, cy + 13, "interview-episode-12.mp3", 14, "text", 1, iw - 220),
		T(ix + 64, cy + 36, "MP3 · 48:10 · 44 MB", 12, "muted", 0, mono=True),
	]
	out += button(ix + iw - 130, cy + 14, "Change file", "folder-open", "secondary", 36, 13, 116)
	cy += 88
	out.append(T(ix, cy, "Where should it run?", 14, "text", 1))
	cy += 28
	half = (iw - 16) / 2
	out += provider(
		ix,
		cy,
		half,
		"cpu",
		"On this computer",
		["Free and private. Slower on long files.", "Uses 6 of 8 CPU cores."],
		True,
		"Works offline",
		"ok",
	)
	out += provider(
		ix + half + 16,
		cy,
		half,
		"plug",
		"With an API",
		["Faster. Your provider may charge per minute.", "Needs an API key in Settings."],
		False,
		"Uploads your audio",
		"warn",
	)
	cy += 156
	out += field(
		ix,
		cy,
		half,
		"Model",
		"Small · 466 MB · downloaded",
		None,
		38,
		13,
		select=True,
		hint="Bigger models are more accurate and slower.",
	)
	out += field(ix + half + 16, cy, half, "Spoken language", "Detect automatically", "languages", 38, 13, select=True)
	cy += 96
	out += switch(ix, cy, True) + [T(ix + 46, cy + 1, "Keep timestamps", 13, "text", 1)]
	out += switch(ix + half + 16, cy, False) + [T(ix + half + 62, cy + 1, "Translate to English", 13, "text", 1)]
	cy += 48
	out.append(hr(ix, cy, iw))
	cy += 18
	out += cores(ix, cy + 12, 0, CPU_TOTAL) + [
		T(ix + 104, cy + 5, "About 9 minutes on this computer", 13, "text", 1),
		T(ix + 104, cy + 27, "An estimate from the file length and the model.", 12, "dim"),
	]
	out += button(ix + iw - 160, cy + 6, "Transcribe", "captions", "primary", 40, 14, 160)
	ry = y + 556
	if v.bottom - ry >= 110:
		out += [panel(x, ry, w, v.bottom - ry), T(ix, ry + 18, "Earlier transcripts", 15, "text", 1)]
		cy = ry + 50
		for name, meta, when in [
			("team-meeting.m4a", "32:05 · Portuguese · on this computer", "Yesterday"),
			("lecture-week-3.mp4", "48:10 · English · on this computer", "Dec 23"),
			("voice-note.wav", "06:02 · English · with an API", "Dec 21"),
			("podcast-11.mp3", "41:37 · Spanish · on this computer", "Dec 14"),
			("interview-raw.mov", "19:44 · English · on this computer", "Dec 12"),
		]:
			if cy + 44 > v.bottom - 8:
				break
			out += [
				hr(ix, cy, iw),
				I(ix, cy + 14, "captions", 16, "muted"),
				M(ix + 28, cy + 22, name, 13, "text", 1, iw * 0.34),
				M(ix + iw * 0.42, cy + 22, meta, 12, "muted", 0, iw * 0.4),
				M(ix, cy + 22, when, 12, "dim", 0, iw - 40, "right"),
				I(ix + iw - 16, cy + 14, "chevron-right", 16, "dim"),
			]
			cy += 44
	return out


SEGMENTS = [
	("00:00:00", "Welcome back. Today we are talking about keeping your files on your own machine."),
	("00:00:06", "Most converters on the web ask you to upload first and trust them later."),
	("00:00:12", "For a holiday photo that may be fine. For a signed contract it usually is not."),
	("00:00:19", "So the first question is simple: does this job need a server at all?"),
	("00:00:25", "Resizing an image, merging PDFs or cutting a clip can all happen locally."),
	("00:00:31", "Your processor has several cores, and most tools only ever use one of them."),
	("00:00:38", "If you run one job per core, a batch of a hundred photos finishes much sooner."),
	("00:00:45", "The exceptions are the things that live online, like downloading a video."),
	("00:00:52", "Those should say so clearly, before you press the button."),
	("00:00:58", "Let us start with images, because that is where most people begin."),
	("00:01:04", "A format is a trade between size, quality and who can open it."),
	("00:01:11", "WebP and AVIF are smaller, while PNG keeps every pixel as it was."),
	("00:01:18", "Pick the one your destination accepts, and keep the original."),
]
SRT = [
	"1",
	"00:00:00,000 --> 00:00:06,000",
	"Welcome back. Today we are",
	"talking about keeping your files",
	"on your own machine.",
	"",
	"2",
	"00:00:06,000 --> 00:00:12,000",
	"Most converters on the web ask",
	"you to upload first and trust",
	"them later.",
]


def transcribe_result(v: View) -> list[Node]:
	out = base(v, "transcribe")
	out += header(
		v,
		"interview-episode-12.mp3",
		"48:10 · English, detected · transcribed on this computer with the Small model",
		"Transcription  /  Result",
		actions=190,
	)
	out += button(v.right - 36 - 8 - 172, 32, "New transcription", "plus", "secondary", 36, 13, 172)
	y = 108
	side = v.inspector
	w = v.cw - side - 16
	h = v.bottom - y
	out.append(panel(v.x, y, w, h))
	out += [
		R(v.x + 18, y + 16, 40, 40, "acc", 20),
		I(v.x + 30, y + 28, "play", 16, "onacc"),
		M(v.x + 72, y + 36, "00:00:31", 13, "text", 1, mono=True),
	]
	wx = v.x + 160
	ww = w - 160 - 100
	bars = int(ww // 6)
	for i in range(bars):
		hh = 6 + ((i * 37) % 23) + (8 if (i * 7) % 11 < 3 else 0)
		out.append(R(wx + i * 6, y + 36 - hh / 2, 3, hh, "acc" if i < bars * 0.12 else "line", 1.5))
	out.append(M(v.x + w - 82, y + 36, "00:48:10", 13, "muted", 0, mono=True))
	out.append(hr(v.x, y + 72, w))
	out += field(v.x + 18, y + 84, w - 36, None, "Search in the transcript", "search", 34, 13, placeholder=True)
	ry = y + 130
	tx = v.x + 118
	for i, (stamp, text) in enumerate(SEGMENTS):
		lines = ds.wrap(text, 14, v.x + w - 24 - tx)
		rh = 14 + 21 * len(lines)
		if ry + rh > y + h - 8:
			break
		if i == 5:
			out += [
				R(v.x + 8, ry, w - 16, rh, "soft", 8, name="current line"),
				R(v.x + 8, ry + 8, 3, rh - 16, "acc", 1.5),
			]
		out.append(M(v.x + 24, ry + 18, stamp, 12, "acc" if i == 5 else "dim", 0, mono=True))
		for j, line in enumerate(lines):
			out.append(T(tx, ry + 9 + j * 21, line, 14, "text" if i == 5 else "muted"))
		ry += rh + 2

	px = v.right - side
	out += [panel(px, y, side, h), T(px + 18, y + 18, "Export", 15, "text", 1)]
	out += segmented(px + 18, y + 50, ["TXT", "SRT", "VTT"], 1, side - 36, 34, 13)
	cy = y + 100
	ph = h - 100 - 176
	out.append(R(px + 18, cy, side - 36, ph, "bg", 8, "line", name="preview"))
	ly = cy + 12
	for line in SRT:
		if ly + 19 > cy + ph - 6:
			break
		if line:
			out.append(
				T(px + 30, ly, line, 12, "dim" if "-->" in line or line.isdigit() else "text", 0, side - 60, mono=True)
			)
		ly += 19
	cy += ph + 16
	out += checkbox(px + 18, cy, True, 16) + [M(px + 44, cy + 8, "Include timestamps", 13)]
	cy += 32
	out += button(px + 18, cy, "Export SRT", "download", "primary", 40, 14, side - 36)
	cy += 50
	out += button(px + 18, cy, "Copy all text", "copy", "secondary", 40, 14, side - 36)
	return out


# ---------------------------------------------------------------- history -----

# name, src, dst, actor_kind, actor_label, status, telemetry, saved, dt_exact, rel, has_link
HISTORY = [
	("https://api.acme.dev/v1/invoices", "POST", "200", "human", "Human", "Done", "142 ms · 4.2 KB", "", "2026-12-29 15:28:14", "2m ago", True),
	("hero-banner.png", "PNG", "PNG", "human", "Human", "Done", "0.4 s · 1920→1200 px", "-42%", "2026-12-29 15:11:02", "19m ago", False),
	("8 product images", "PNG", "WEBP", "agent", "Agent", "Done", "2.1 s · 31.6→6.4 MB", "-80%", "2026-12-29 14:49:33", "41m ago", False),
	("invoices-q3.pdf", "PDF", "PDF", "rpa", "RPA", "Done", "6.8 s · 31 pages OCR", "", "2026-12-29 13:11:45", "2h ago", False),
	("brand-mark.png", "PNG", "SVG", "cli", "CLI", "Done", "0.4 s · 42→8 KB", "-81%", "2026-12-29 12:30:18", "3h ago", False),
	("report-annex.pdf", "PDF", "PDF", "human", "Human", "Failed", "0.2 s · Password protected", "", "2026-12-28 18:02:51", "1d ago", False),
	("api.acme.dev/graphql", "GQL", "200", "agent", "Agent", "Done", "89 ms · 11.8 KB", "", "2026-12-28 17:19:04", "1d ago", True),
	("sprites.zip", "ZIP", "PNG", "rpa", "RPA", "Done", "1.9 s · 48 frames packed", "1 atlas", "2026-12-28 16:45:12", "1d ago", False),
	("contract.docx", "DOCX", "PDF", "human", "Human", "Done", "2.7 s · 12 pages", "", "2026-12-26 17:31:09", "3d ago", False),
]

ACTOR_STYLE = {
	"human": ("user", "acc"),
	"agent": ("bot", "ok"),
	"rpa": ("zap", "warn"),
	"cli": ("terminal", "muted"),
}


def history(v: View) -> list[Node]:
	out = base(v, "history", queue=2)
	out += header(
		v,
		"Queue & history",
		"Exact timestamps, actor attribution (Human, Agent, RPA, CLI), run telemetry, and quick link actions.",
	)
	y = 108
	out.append(panel(v.x, y, v.cw, 140))
	out += [T(v.x + 18, y + 14, "Running now", 15, "text", 1)]
	label = f"Using 6 of {CPU_TOTAL} CPU cores"
	lx = v.right - 18 - tw(label, 13, 1)
	out.append(T(lx, y + 15, label, 13, "text", 1))
	out += cores(lx - 98, y + 15, 6, CPU_TOTAL)
	for i, (name, src, dst, part, note) in enumerate(
		[
			("product-shot-01.png and 9 more", "PNG", "WEBP", 0.49, "about 4 s left"),
			("report-2026.pdf (42 pages)", "PDF", "PDF", 0.74, "OCR pass"),
		]
	):
		ry = y + 48 + i * 42
		name_w = v.cw * 0.28
		out.append(M(v.x + 18, ry + 14, name, 13, "text", 0, name_w))
		out += route(v.x + 30 + name_w, ry + 3, src, dst)
		px = v.x + name_w + 180
		pw = v.right - px - 244
		out += progress(px, ry + 11, pw, part)
		out += [
			M(px + pw + 14, ry + 14, f"{round(part * 100)}%", 12, "text", 0, mono=True),
			M(px + pw + 58, ry + 14, note, 12, "muted", 0, 132),
		]
		out += iconbtn(v.right - 46, ry - 1, "x", 30)
	y += 154
	h = v.bottom - y
	out.append(panel(v.x, y, v.cw, h))
	out += segmented(v.x + 14, y + 14, ["All 128", "Done 119", "Failed 6", "Cancelled 3"], 0, None, 34, 13)
	search_w = 220 if v.compact else 260
	out += field(v.right - 18 - search_w, y + 14, search_w, None, "Search file, URL or tool", "search", 34, 13, placeholder=True)
	out += button(v.right - 18 - search_w - 10 - 118, y + 14, "Clear", "trash-2", "quiet", 34, 13, 118)
	# Actor filter row
	ay = y + 58
	out.append(M(v.x + 18, ay + 15, "Actor:", 12, "dim", 1))
	out += ds.chips(
		v.x + 68,
		ay,
		["All actors", "Human", "Agent", "RPA", "CLI"],
		0,
		28,
		12,
		8,
		limit=v.right - 18,
	)
	actions_w = 132
	inner = v.cw - 36 - actions_w
	cols = [
		("Item / URL", 0.0),
		("Route", 0.25),
		("Actor", 0.36),
		("Status", 0.46),
		("Telemetry", 0.55),
		("Date & time", 0.78),
	]
	cy = y + 100
	for col_label, frac in cols:
		out.append(T(v.x + 18 + inner * frac, cy, col_label.upper(), 12, "dim", 1))
	cy += 22
	shown = 0
	for name, src, dst, akind, alabel, status, telem, saved, dt_exact, rel, has_link in HISTORY:
		if cy + 44 > v.bottom - 34:
			break
		out.append(hr(v.x + 18, cy, v.cw - 36))
		xs = [v.x + 18 + inner * f for _, f in cols]
		out.append(M(xs[0], cy + 22, name, 13, "text", 1, inner * 0.235, mono=has_link))
		out += route(xs[1], cy + 11, src, dst)
		aicon, atone = ACTOR_STYLE[akind]
		out += tag(xs[2], cy + 11, alabel, atone, aicon, 12, 22)
		tone, icon = {
			"Done": ("ok", "circle-check"),
			"Failed": ("danger", "circle-alert"),
			"Cancelled": ("muted", "ban"),
		}[status]
		out += [I(xs[3], cy + 14, icon, 15, tone), M(xs[3] + 20, cy + 22, status, 12, tone, 1)]
		telem_text = f"{telem} · {saved}" if saved else telem
		out.append(M(xs[4], cy + 22, telem_text, 12, "ok" if saved.startswith("-") else "muted", 0, inner * 0.215))
		dt_str = dt_exact if v.compact else f"{dt_exact} · {rel}"
		out.append(M(xs[5], cy + 22, dt_str, 12, "dim", 0, inner * 0.21, mono=True))
		if has_link:
			out += iconbtn(v.right - 134, cy + 7, "copy", 30, "acc", "soft")
			out += iconbtn(v.right - 96, cy + 7, "external-link", 30, "acc", "soft")
		else:
			out += iconbtn(v.right - 96, cy + 7, "folder-open" if status == "Done" else "refresh-cw", 30)
		out += iconbtn(v.right - 58, cy + 7, "ellipsis", 30)
		cy += 44
		shown += 1
	out += [hr(v.x + 18, cy, v.cw - 36), M(v.x + 18, cy + 18, f"Showing {shown} of 128 · Copy link & Open site validate http(s) only", 12, "dim")]
	return out


# ---------------------------------------------------------------- learn -------

ARTICLES = [
	("Images", ["PNG, JPEG, WebP or AVIF?", "Why EXIF can reveal where you were", "Pixel art and vectors"]),
	("PDF", ["What PDF/A is for", "OCR: text you can search"]),
	("Files", ["ZIP, TAR and GZ"]),
]
COMPARE = [
	("Format", "Compression", "Transparency", "Animation", "Best for"),
	("PNG", "Lossless", "Yes", "No (APNG: yes)", "Screenshots, line art, logos"),
	("JPEG", "Lossy", "No", "No", "Photographs, wide support"),
	("WebP", "Both", "Yes", "Yes", "The web, smaller than PNG and JPEG"),
	("AVIF", "Both", "Yes", "Yes", "Smallest photos, newer software"),
	("GIF", "Lossless, 256 colours", "1 bit", "Yes", "Short simple animations"),
]


def learn(v: View) -> list[Node]:
	out = base(v, "learn")
	out += header(v, "Learn", "Short, plain explanations of the formats behind each tool. All of it works offline.")
	y = 108
	lw = 260 if v.compact else 300
	h = v.bottom - y
	out.append(panel(v.x, y, lw, h))
	cy = y + 14
	for group, titles in ARTICLES:
		out.append(T(v.x + 18, cy, group.upper(), 12, "dim", 1))
		cy += 24
		for title in titles:
			on = title.startswith("PNG")
			if on:
				out += [R(v.x + 8, cy, lw - 16, 32, "soft", 6), R(v.x, cy + 7, 3, 18, "acc", 1.5)]
			out.append(M(v.x + 18, cy + 16, title, 13, "text" if on else "muted", 1 if on else 0, lw - 34))
			cy += 34
		cy += 14
	x = v.x + lw + 16
	w = v.right - x
	out.append(panel(x, y, w, h))
	aw = min(w - 64, 920)
	ax = x + max(32, (w - aw) / 2)
	cy = y + 32
	out += [
		T(ax, cy, "PNG, JPEG, WebP or AVIF?", 28, "text", 2, aw),
		T(ax, cy + 46, "Images · 3 minute read", 12, "dim"),
	]
	cy += 80
	body, used = paragraph(
		ax,
		cy,
		"A lossless format keeps every pixel exactly as it was. A lossy one throws away detail the eye "
		"rarely notices, and the file gets much smaller. Which one to use depends on what the picture is and who has to open it.",
		15,
		aw,
		"muted",
		0,
		1.6,
	)
	out += body
	cy += used + 24
	fr = [0.12, 0.22, 0.15, 0.17, 0.34]
	out.append(R(ax, cy, aw, 40 + 40 * (len(COMPARE) - 1), "bg", 10, "line", name="table"))
	for r, cells in enumerate(COMPARE):
		ry = cy + 40 * r
		if r:
			out.append(hr(ax, ry, aw))
		cx = ax + 16
		for c, cell in enumerate(cells):
			out.append(
				M(
					cx,
					ry + 20,
					cell.upper() if not r else cell,
					12 if not r else 13,
					"dim" if not r else ("text" if not c else "muted"),
					1 if not r or not c else 0,
					aw * fr[c] - 16,
				)
			)
			cx += aw * fr[c]
	cy += 40 * len(COMPARE) + 28
	if cy + 120 < y + h:
		out += [T(ax, cy, "When in doubt", 18, "text", 2)]
		body, used = paragraph(
			ax,
			cy + 34,
			"Keep the original. Export WebP for the web, JPEG when the other side is old software, "
			"and PNG when text or sharp edges must stay crisp.",
			15,
			aw,
			"muted",
			0,
			1.6,
		)
		out += body
		cy += 34 + used + 24
	if cy + 68 < y + h:
		out += [
			R(ax, cy, aw, 60, "soft", 10),
			I(ax + 18, cy + 20, "image", 20, "acc"),
			M(ax + 50, cy + 30, "Try it on one of your pictures", 14, "text", 1, aw - 260),
		]
		out += button(ax + aw - 196, cy + 12, "Convert an image", "arrow-right", "primary", 36, 13, 180)
	return out


# ---------------------------------------------------------------- assistants --

CONFIG = [
	"{",
	'  "mcpServers": {',
	'    "toolsusy": {',
	'      "command": "toolsusy",',
	'      "args": ["mcp"],',
	'      "env": {',
	'        "TOOLSUSY_URL": "http://127.0.0.1:8080",',
	'        "TOOLSUSY_API_KEY": "vk_live_paste_your_scoped_key"',
	"      }",
	"    }",
	"  }",
	"}",
]
ASKS = [
	"Vectorize this PNG logo to clean SVG with vtracer.",
	"Convert every PNG in this folder to WebP at quality 82.",
	"Resize and watermark this product banner for social media.",
	"Merge these PDFs and then compress the result.",
]
AGENT_SCOPES = [
	("images", True),
	("pdf", True),
	("archives", True),
	("devtools", True),
	("apiclient:send", False),
]


def assistants(v: View) -> list[Node]:
	out = base(v, "assistants")
	out += header(
		v, "Agents (MCP)", "Let an AI agent use scoped Toolsusy tools over local loopback via the Model Context Protocol (MCP)."
	)
	y = 108
	w = round((v.cw - 16) * 0.56)
	h = v.bottom - y
	x = v.x
	out.append(panel(x, y, w, h))
	cy = y + 20
	steps = [
		("1", "Create a scoped key for the agent", "Pick only the ability scopes it needs. tokens:manage is never granted."),
		("2", "Add Toolsusy to your MCP client", "Select a client and paste this snippet into its MCP config."),
		("3", "Ask for something", "Uses TOOLSUSY_URL on local loopback while Toolsusy or its server is running."),
	]
	for n, title, sub in steps:
		out += [
			R(x + 20, cy, 28, 28, "soft", 14),
			M(x + 20, cy + 14, n, 13, "acc", 1, 28, "center"),
			T(x + 62, cy, title, 15, "text", 1, w - 82),
			T(x + 62, cy + 23, sub, 12, "muted", 0, w - 82),
		]
		cy += 50
		if n == "1":
			# 7 ability scope checkboxes in 2 neat rows
			col_w = (w - 86) / 4
			for idx, (scope_name, checked) in enumerate(AGENT_SCOPES):
				sx = x + 62 + (idx % 4) * col_w
				sy = cy + (idx // 4) * 28
				out += checkbox(sx, sy + 2, checked, 16)
				out.append(M(sx + 24, sy + 10, scope_name, 12, "text" if checked else "muted", 0, col_w - 28, mono=True))
			cy += 64
			out += button(x + 62, cy, "New scoped key", "key-round", "secondary", 34, 13, 146)
			out += [T(x + 220, cy + 9, "1 active key: “desktop-mcp” (5 scopes)", 12, "dim", 0, w - 240)]
			cy += 52
		if n == "2":
			out += segmented(
				x + 62,
				cy,
				["Claude Desktop", "Claude Code", "Cursor", "Gemini CLI"],
				0,
				w - 82,
				32,
				12,
			)
			cy += 42
			bh = 16 + 20 * len(CONFIG)
			out.append(R(x + 62, cy, w - 82, bh, "bg", 8, "line", name="code"))
			for i, line in enumerate(CONFIG):
				stripped = line.lstrip(" ")
				indent = (len(line) - len(stripped)) * tw("0", 12, 0, True)
				out.append(T(x + 76 + indent, cy + 8 + i * 20, stripped, 12, "text", 0, w - 110 - indent, mono=True))
			out += button(x + w - 20 - 86, cy + 8, "Copy", "copy", "secondary", 30, 12, 78)
			cy += bh + 12
			out += [
				I(x + 62, cy + 2, "info", 14, "acc"),
				T(
					x + 82,
					cy + 1,
					"TOOLSUSY_URL points to your running local instance (default http://127.0.0.1:8080).",
					12,
					"dim",
					0,
					w - 104,
				),
			]
			cy += 28
	rx = x + w + 16
	rw = v.right - rx
	out += [panel(rx, y, rw, 118), T(rx + 20, y + 18, "Server", 15, "text", 1)]
	out += tag(rx + rw - 20 - tag_width("Ready", 12, "circle-check"), y + 16, "Ready", "ok", "circle-check")
	out += [
		T(rx + 20, y + 50, "stdio: started by the agent · loopback TOOLSUSY_URL", 13, "muted", 0, rw - 40),
		T(rx + 20, y + 76, "Enforces key scopes · tokens:manage excluded · last call 2m ago", 13, "muted", 0, rw - 40),
	]
	yy = y + 134
	out += [panel(rx, yy, rw, 56 + 44 * len(ASKS)), T(rx + 20, yy + 18, "Things you can ask", 15, "text", 1)]
	for i, ask in enumerate(ASKS):
		ay = yy + 52 + i * 44
		out += [
			R(rx + 20, ay, rw - 40, 36, "bg", 8, "line"),
			I(rx + 32, ay + 10, "message-square", 16, "dim"),
			M(rx + 58, ay + 18, ask, 13, "muted", 0, rw - 118),
			I(rx + rw - 48, ay + 10, "copy", 16, "muted"),
		]
	yy += 56 + 44 * len(ASKS) + 16
	rest = v.bottom - yy
	if rest > 110:
		out += [panel(rx, yy, rw, rest), T(rx + 20, yy + 18, "Recent calls", 15, "text", 1)]
		cy = yy + 50
		for name, when, ok in [
			("image_vectorize", "2 min ago", True),
			("image_convert", "5 min ago", True),
			("pdf_merge", "12 min ago", True),
			("apiclient_send", "Yesterday", False),
			("json_format", "Yesterday", True),
		]:
			if cy + 30 > v.bottom - 8:
				break
			out += [
				I(rx + 20, cy + 6, "circle-check" if ok else "ban", 16, "ok" if ok else "warn"),
				M(rx + 46, cy + 14, name, 12, "text", 0, mono=True),
			]
			if not ok:
				out.append(M(rx + 180, cy + 14, "not allowed by this key", 12, "warn", 0, rw - 290))
			out.append(M(rx + 20, cy + 14, when, 12, "dim", 0, rw - 40, "right"))
			cy += 32
	return out


# ---------------------------------------------------------------- changelog ---

RELEASES = [
	(
		NEXT,
		"Dec 29, 2026",
		"Available",
		[
			("Added", "Minimalist API Client workbench (REST, GraphQL, JSON-RPC 2.0, gRPC, WebSocket & SSE)"),
			("Added", "Rich History with exact date/time, actor badges (Human / Agent / RPA / CLI), and Copy/Open links"),
			("Added", "Privacy-safe Error Reports with sanitized logs, Copy Report, and GitHub auto-report issues"),
		],
	),
	(
		VERSION,
		"Dec 29, 2026",
		"Installed",
		[
			("Added", "Scoped Agents (MCP) keys (7 abilities, tokens:manage excluded) and vtracer SVG vectorization"),
			("Changed", "Windows installer migrated to Inno Setup 7.1.1 x64; updater now compares semantic versions"),
			("Fixed", "Offloaded Data tool & probes off the UI thread with 16 KB preview cap and hardened sandboxes"),
		],
	),
	(
		"v0.11.0",
		"Dec 22, 2026",
		"",
		[
			("Added", "New Toolsusy name, Suzy brand identity and native MyGo desktop interface"),
			("Added", "Local transcription (Whisper) and configurable CPU core parallelism"),
		],
	),
	(
		"v0.10.0",
		"Nov 22, 2026",
		"",
		[
			("Added", "Everything runs in one process on SQLite in local mode"),
			("Fixed", "The app keeps running when one engine fails its check"),
		],
	),
]


def changelog(v: View) -> list[Node]:
	out = base(v, "changelog", update=True)
	out += header(v, "Changelog", "What changed in each release, newest first.", actions=190)
	out += button(v.right - 36 - 8 - 172, 32, "Check for updates", "refresh-cw", "secondary", 36, 13, 172)
	y = 108
	w = min(v.cw, 960) if v.cw < 1300 else 1100
	x = v.x
	for version, date, state, notes in RELEASES:
		h = 62 + 32 * len(notes)
		if y + h > v.bottom:
			break
		out += [
			panel(x, y, w, h),
			T(x + 22, y + 18, version, 18, "text", 2),
			T(x + 34 + tw(version, 18, 2), y + 23, date, 12, "dim"),
		]
		if state:
			tone = "acc" if state == "Available" else "ok"
			sx = x + w - 22 - tag_width(state, 12)
			out += tag(sx, y + 18, state, tone)
			if state == "Available":
				out += button(sx - 140, y + 13, "Update now", "download", "primary", 32, 13, 128)
		for i, (kind, text) in enumerate(notes):
			ry = y + 54 + i * 32
			out += tag(x + 22, ry + 2, kind, {"Added": "acc", "Fixed": "ok", "Changed": "warn"}[kind])
			out.append(M(x + 104, ry + 13, text, 13, "muted", 0, w - 130))
		y += h + 14
	ax = x + w + 16
	aw = min(v.right - ax, 420)
	if aw >= 260:
		out += [
			panel(ax, 108, aw, 232),
			*ds.logo(ax + 20, 128, 40),
			T(ax + 72, 127, "Toolsusy", 18, "text", 2),
			T(ax + 72, 152, f"{VERSION} · open source, MIT", 12, "muted", 0, aw - 90),
			hr(ax + 20, 188, aw - 40),
		]
		for i, (icon, label) in enumerate(
			[
				("external-link", "Release page on GitHub"),
				("code-xml", "Source code"),
				("file-text", "Licences of the engines"),
			]
		):
			out += [
				I(ax + 20, 204 + i * 40 + 8, icon, 16, "muted"),
				M(ax + 46, 204 + i * 40 + 16, label, 13, "text", 0, aw - 80),
				I(ax + aw - 36, 204 + i * 40 + 9, "chevron-right", 14, "dim"),
			]
	return out


# ---------------------------------------------------------------- settings ----


def card(x: float, y: float, w: float, h: float, icon: str, title: str) -> list[Node]:
	return [panel(x, y, w, h), I(x + 20, y + 19, icon, 18, "acc"), T(x + 48, y + 18, title, 15, "text", 1, w - 70)]


def settings(v: View) -> list[Node]:
	out = base(v, "settings", update=True)
	out += header(v, "Settings", "Saved as you change them, in the local database.")
	cols = 4 if v.cw >= 2100 else 3 if v.cw >= 1200 else 2
	gap = 16
	cw = min((v.cw - gap * (cols - 1)) / cols, 640)
	xs = [v.x + i * (cw + gap) for i in range(cols)]
	ys = [108.0] * cols
	iw = cw - 40

	def language(x: float, y: float) -> list[Node]:
		return (
			card(x, y, cw, 130, "languages", "Language")
			+ segmented(x + 20, y + 54, ["Português (BR)", "English", "Español"], 1, iw, 34, 13)
			+ [T(x + 20, y + 100, "Applies to the whole interface at once.", 12, "dim", 0, iw)]
		)

	def appearance(x: float, y: float) -> list[Node]:
		active = 0 if ds.is_light() else 1
		return (
			card(x, y, cw, 130, "sun", "Theme")
			+ segmented(x + 20, y + 54, ["Light", "Dark", "System"], active, iw, 34, 13, ["sun", "moon", "monitor"])
			+ [T(x + 20, y + 100, "Also at the bottom of the sidebar.", 12, "dim", 0, iw)]
		)

	def performance(x: float, y: float) -> list[Node]:
		o = card(x, y, cw, 166, "cpu", "CPU cores for parallel work")
		o += [
			T(x + 20, y + 54, "6 of 8 cores", 20, "text", 2),
			T(x + 20, y + 54 + 5, "2 left for the rest of the computer", 12, "muted", 0, iw, "right"),
		]
		o += slider(x + 20, y + 90, iw, 5 / 7)
		o += cores(x + 20, y + 126, 6, CPU_TOTAL, 14, (iw - 21) / 8)
		return o

	def keys(x: float, y: float) -> list[Node]:
		o = card(x, y, cw, 194, "key-round", "API keys")
		o.append(T(x + 20, y + 54, "Keys for the CLI, REST API and MCP assistants", 12.6, "muted", 1, iw))
		for i, (name, scope) in enumerate([("assistant", "Images, PDF"), ("build server", "All tools")]):
			ry = y + 84 + i * 30
			o += [
				M(x + 20, ry + 9, name, 13, "text", 0, iw * 0.4),
				M(x + 20 + iw * 0.45, ry + 9, scope, 12, "muted", 0, iw * 0.3),
				M(x + 20, ry + 9, "Revoke", 12, "danger", 1, iw, "right"),
			]
		o += button(x + 20, y + 150, "New key", "plus", "quiet", 28, 12, 96)
		return o

	def folders(x: float, y: float) -> list[Node]:
		o = card(x, y, cw, 236, "folder", "Folders")
		o += field(
			x + 20,
			y + 50,
			iw,
			"Save results to",
			"Pictures, Videos and Documents/Toolsusy",
			None,
			34,
			13,
			trail="folder-open",
		)
		o += field(
			x + 20,
			y + 112,
			iw,
			"Temporary work folder",
			"AppData/Local/Toolsusy/work",
			None,
			34,
			13,
			mono=True,
			trail="folder-open",
		)
		o += [
			T(x + 20, y + 178, "Database", 12.6, "muted", 1),
			T(x + 20, y + 204, "toolsusy.db · SQLite · 3.2 MB", 12, "text", 0, iw - 130, mono=True),
		]
		o += button(x + cw - 20 - 108, y + 196, "Back up", "save", "secondary", 30, 12, 108)
		return o

	def account(x: float, y: float) -> list[Node]:
		o = card(x, y, cw, 236, "shield-check", "Account and two-factor")
		o += [
			R(x + 20, y + 52, 36, 36, "raised", 18, "line"),
			M(x + 20, y + 70, "D", 14, "text", 1, 36, "center"),
			T(x + 68, y + 52, "demo", 14, "text", 1),
			T(x + 68, y + 73, "demo@example.com", 12, "muted", 0, iw - 60),
		]
		o.append(hr(x + 20, y + 102, iw))
		o += [
			T(x + 20, y + 116, "Two-factor authentication", 13, "text", 1),
			T(x + 20, y + 137, "8 backup codes unused", 12, "muted"),
		]
		o += switch(x + cw - 20 - 36, y + 122, True)
		half = (iw - 10) / 2
		o += button(x + 20, y + 172, "New backup codes", "key-round", "secondary", 34, 12, half)
		o += button(x + 30 + half, y + 172, "Change password", "lock", "secondary", 34, 12, half)
		return o

	def updates(x: float, y: float) -> list[Node]:
		o = card(x, y, cw, 176, "refresh-cw", "Updates")
		o += [
			T(x + 20, y + 54, f"{VERSION} installed", 13, "text", 1),
			T(x + 20, y + 75, f"{NEXT} is available on GitHub", 12, "acc", 1, iw - 120),
		]
		o += button(x + cw - 20 - 104, y + 56, "Update", "download", "primary", 34, 13, 104)
		o.append(hr(x + 20, y + 106, iw))
		o += switch(x + 20, y + 120, True) + [
			T(x + 66, y + 121, "Check for new releases at start", 13, "text", 0, iw - 50),
			T(x + 20, y + 148, "Asks GitHub for the latest release. Nothing else is sent.", 12, "dim", 0, iw),
		]
		return o

	blocks = [
		[(language, 130), (appearance, 130), (performance, 166)],
		[(keys, 194), (account, 236)],
		[(folders, 236), (updates, 176)],
	]
	if cols == 2:
		blocks = [
			[(language, 130), (appearance, 130), (performance, 166), (updates, 176)],
			[(keys, 194), (account, 236), (folders, 236)],
		]
	if cols == 4:
		blocks = [
			[(language, 130), (appearance, 130)],
			[(performance, 166), (updates, 176)],
			[(keys, 194), (account, 236)],
			[(folders, 236)],
		]
	hidden = 0
	for i, stack in enumerate(blocks):
		for draw, height in stack:
			if ys[i] + height > v.bottom:
				hidden += 1
				continue
			out += draw(xs[i], ys[i])
			ys[i] += height + gap
	if hidden:
		out += [
			I(xs[-1], v.bottom - 16, "chevron-down", 14, "acc"),
			T(xs[-1] + 20, v.bottom - 18, "Scroll for more settings", 12, "acc", 1),
		]
	return out


# ---------------------------------------------------------------- update ------


def update_dialog(v: View, stage: str) -> list[Node]:
	out = settings(v) + [scrim(v)]
	w = 560
	h = {"available": 376, "downloading": 252, "ready": 262}[stage]
	x, y = (v.w - w) / 2, (v.h - h) / 2
	out.append(R(x, y, w, h, "surface", 14, "line", name="dialog"))
	iw = w - 56
	icon = {"available": "download", "downloading": "loader-circle", "ready": "circle-check"}[stage]
	title = {
		"available": f"Toolsusy {NEXT} is available",
		"downloading": f"Downloading {NEXT}",
		"ready": f"{NEXT} is ready to install",
	}[stage]
	out += [
		R(x + 28, y + 28, 40, 40, "oksoft" if stage == "ready" else "soft", 10),
		I(x + 38, y + 38, icon, 20, "ok" if stage == "ready" else "acc"),
		T(x + 82, y + 28, title, 18, "text", 2, iw - 90),
		T(x + 82, y + 54, f"You have {VERSION} · released on GitHub", 12, "muted", 0, iw - 90),
	]
	out += iconbtn(x + w - 44, y + 12, "x", 30)
	cy = y + 92
	if stage == "available":
		out.append(R(x + 28, cy, iw, 180, "bg", 8, "line", name="notes"))
		ny = cy + 14
		for head, items in [
			("Added", ["Transcription of audio and video", "Choose how many CPU cores a batch may use"]),
			("Fixed", ["Large videos no longer stall near the end", "Drag and drop of folders on Windows"]),
		]:
			out.append(T(x + 44, ny, head, 13, "text", 1))
			ny += 24
			for item in items:
				out += [R(x + 46, ny + 7, 4, 4, "dim", 2), T(x + 60, ny, item, 13, "muted", 0, iw - 50)]
				ny += 22
			ny += 8
		out.append(T(x + 28, cy + 194, "61 MB · checked against its SHA-256 before it is installed", 12, "dim", 0, iw))
		by = y + h - 60
		out += button(x + w - 28 - 208, by, "Download and install", "download", "primary", 38, 14, 208)
		out += button(x + w - 28 - 208 - 10 - 90, by, "Later", None, "secondary", 38, 14, 90)
		out += button(x + 20, by, "Release page", "external-link", "quiet", 38, 13, 132)
	elif stage == "downloading":
		out += progress(x + 28, cy + 8, iw, 0.62, "acc", 8)
		out += [
			T(x + 28, cy + 28, "38 of 61 MB", 12, "muted", 0, mono=True),
			T(x + 28, cy + 28, "62%", 12, "text", 0, iw, "right", mono=True),
			T(x + 28, cy + 58, "You can keep working: jobs in the queue are not interrupted.", 13, "muted", 0, iw),
		]
		out += button(x + w - 28 - 90, y + h - 60, "Cancel", None, "secondary", 38, 14, 90)
	else:
		out += [
			I(x + 28, cy + 2, "shield-check", 18, "ok"),
			T(x + 56, cy + 1, "The checksum matches the release.", 13, "text", 1, iw - 30),
			T(x + 28, cy + 34, "Toolsusy closes, installs the update and opens again.", 13, "muted", 0, iw),
			T(x + 28, cy + 56, "2 jobs are still running and would be cancelled.", 13, "warn", 1, iw),
		]
		by = y + h - 60
		out += button(x + w - 28 - 150, by, "Restart now", "refresh-cw", "primary", 38, 14, 150)
		out += button(x + w - 28 - 150 - 10 - 190, by, "When the queue ends", "clock", "secondary", 38, 14, 190)
	return out


def update_available(v: View) -> list[Node]:
	return update_dialog(v, "available")


def update_downloading(v: View) -> list[Node]:
	return update_dialog(v, "downloading")


def update_ready(v: View) -> list[Node]:
	return update_dialog(v, "ready")


# ---------------------------------------------------------------- report bug --


def report_bug(v: View) -> list[Node]:
	out = base(v, "report_bug")
	out += header(
		v,
		"Report a bug",
		"Inspect sanitized local error logs, copy them for an issue, or open GitHub Issues directly.",
		actions=200,
	)
	out += button(v.right - 36 - 8 - 186, 32, "Open GitHub Issues", "external-link", "primary", 36, 13, 186)
	y = 108
	half = (v.cw - 16) / 2
	lx, rx = v.x, v.x + half + 16
	iw = half - 40

	# Left column: automatic error reporting toggle + GitHub PAT + direct link card
	out += card(lx, y, half, 138, "bug", "Automatic error reporting")
	out += switch(lx + half - 20 - 36, y + 18, True)
	out += [
		T(lx + 20, y + 54, "Sanitizes secrets, local paths and PII before storing any report.", 13, "muted", 0, iw),
		T(lx + 20, y + 84, "Nothing is sent automatically without your consent or token.", 12, "dim", 0, iw),
	]
	py = y + 154
	out += card(lx, py, half, 206, "key-round", "Optional GitHub token (Issues: Read & Write)")
	out += field(lx + 20, py + 54, iw - 134, "Fine-grained PAT", "github_pat_••••8a2f", None, 36, 12, mono=True)
	out += button(lx + half - 20 - 126, py + 76, "Save", None, "secondary", 36, 12, 60)
	out += button(lx + half - 20 - 60, py + 76, "Test", None, "secondary", 36, 12, 60)
	out.append(T(lx + 20, py + 128, "Stored in a 0600 file only, never in preferences.", 12, "dim", 0, iw))
	out += button(lx + 20, py + 158, "Remove token", "trash-2", "danger", 32, 12, 124)

	gy = py + 222
	if gy + 150 <= v.bottom:
		out += card(lx, gy, half, 146, "external-link", "GitHub Issues")
		out.append(T(lx + 20, gy + 54, "https://github.com/AlexGalhardo/toolsusy/issues", 13, "acc", 1, iw, mono=True))
		out.append(T(lx + 20, gy + 82, "Copy your sanitized error logs on the right and paste them into a new issue.", 12, "muted", 0, iw))
		out += button(lx + 20, gy + 106, "Open GitHub Issues", "external-link", "secondary", 32, 12, 168)

	# Right column: sanitized local error logs + Copy all error logs
	rh = v.bottom - y
	out += card(rx, y, half, rh, "file-text", "Recent sanitized error logs (3)")
	out += button(rx + half - 20 - 168, y + 14, "Copy all error logs", "copy", "secondary", 32, 12, 168)
	ly = y + 62
	for area, summary, detail in [
		("pdf-repair · 14m ago", "qpdf exit 2 · fp:9c4a12", "Input stream truncated near xref table (sanitized path: <file>.pdf)"),
		("grpc-reflect · 2h ago", "deadline exceeded · fp:3e81f0", "Server reflection v1 timed out after 10s on <redacted-host>"),
		("image-convert · Yesterday", "libvips decode · fp:7d20b4", "Corrupt PNG chunk header at offset 0x4120"),
	]:
		if ly + 96 > v.bottom - 16:
			break
		out += [
			R(rx + 20, ly, iw, 84, "bg", 8, "line"),
			T(rx + 32, ly + 12, area, 13, "text", 1, iw - 120),
			T(rx + 32, ly + 34, summary, 12, "acc", 0, iw - 120, mono=True),
			T(rx + 32, ly + 56, detail, 12, "dim", 0, iw - 32),
		]
		out += iconbtn(rx + half - 20 - 72, ly + 10, "copy", 30, "muted", "raised")
		out += iconbtn(rx + half - 20 - 36, ly + 10, "external-link", 30, "acc", "soft")
		ly += 96
	return out


# ---------------------------------------------------------------- fullscreen --


def fullscreen(v: View) -> list[Node]:
	"""Full screen: the sidebar folds to a rail so the batch gets the room, and a notice says how to leave."""
	rail = View(v.w, v.h, rail=True)
	out = tool_screen(rail, "image", "running")
	text = "Full screen. Press Esc or F11 to leave."
	w = tw(text, 13, 1) + 62
	x = (rail.w - w) / 2
	out += [
		R(x, 14, w, 38, "text", 19, name="toast"),
		I(x + 18, 25, "maximize", 16, "bg"),
		M(x + 44, 33, text, 13, "bg", 1),
	]
	return out


SCREENS = [
	("41-developer-json", dev_json),
	("42-developer-json-error", dev_json_error),
	("50-queue-history", history),
	("51-learn", learn),
	("52-assistants", assistants),
	("53-changelog", changelog),
	("54-settings", settings),
	("55-update-available", update_available),
	("56-update-downloading", update_downloading),
	("57-update-ready", update_ready),
	("58-fullscreen", fullscreen),
	("59-report-bug", report_bug),
]
