"""Signed-out screens: sign in, first run, two-factor, recovery and the backup codes."""

import ds
from ds import VERSION, I, M, Node, R, T, button, checkbox, field, paragraph, route, route_width, tw, vr
from shell import View, brand

ROUTES = [
	("PNG", "WEBP"),
	("MOV", "MP4"),
	("DOCX", "PDF"),
	("WAV", "MP3"),
	("GIF", "SVG"),
	("JSON", "YAML"),
	("PDF", "TXT"),
	("ZIP", "FILES"),
	("URL", "MP4"),
	("JPEG", "AVIF"),
	("MP4", "GIF"),
	("CSV", "JSON"),
	("XLSX", "PDF"),
	("FLAC", "OGG"),
	("PPTX", "PDF"),
	("MP3", "SRT"),
]
CODES = [
	"K7QM-2HVD-9XTA-4PLE",
	"R3NB-8WFC-5JYK-7DMQ",
	"T6ZA-4PSG-2CHU-9VRN",
	"M9DX-7KQE-3BFW-6TJP",
	"H2VY-5RNA-8GLS-4CZK",
	"P8JC-3TMX-6QEH-2WBF",
	"W4FK-9ULD-7NPR-5AXG",
	"C5SE-6YBH-4MVT-8QJZ",
]


def frame(v: View) -> tuple[list[Node], float, float]:
	"""Brand panel with the index of routes on the left, the form centred on the right."""
	left = round(v.w * 0.44)
	out = [
		R(0, 0, v.w, v.h, "bg", 0, name="window"),
		R(0, 0, left, v.h, "side", 0, name="brand panel"),
		vr(left, 0, v.h),
	]
	mx = max(48, round(left * 0.11))
	room = left - 2 * mx
	out += brand(mx, 48, 34)
	top = round(v.h * 0.26)
	out += [T(mx, top, "Your files stay on", 34, "text", 2), T(mx, top + 42, "this computer.", 34, "text", 2)]
	body, used = paragraph(
		mx,
		top + 104,
		"Convert, compress and edit images, video, audio, PDF and archives. "
		"Anything that needs the internet says so first.",
		15,
		min(room, 460),
	)
	out += body
	x, y = mx, top + 104 + used + 36
	rows = 0
	for src, dst in ROUTES:
		w = route_width(src, dst, 13)
		if x + w > mx + room:
			x, y, rows = mx, y + 40, rows + 1
		if rows >= 5 or y + 28 > v.h - 100:
			break
		out += route(x, y, src, dst, 13, 28)
		x += w + 10
	out += [I(mx, v.h - 56, "lock", 14, "dim"), T(mx + 22, v.h - 58, f"Open source · {VERSION}", 13, "dim")]
	toggle = "moon" if ds.is_light() else "sun"
	out += button(v.w - 156, 28, "Dark theme" if ds.is_light() else "Light theme", toggle, "quiet", 36, 13, 128)
	fw = 380
	return out, left + (v.w - left - fw) / 2, fw


def heading(x: float, y: float, title: str, sub: str | None, w: float) -> tuple[list[Node], float]:
	out = [T(x, y, title, 26, "text", 2)]
	y += 44
	if sub:
		body, used = paragraph(x, y, sub, 14, w)
		out += body
		y += used
	return out, y + 24


def sign_in(v: View) -> list[Node]:
	out, x, w = frame(v)
	y = (v.h - 420) / 2
	head, y = heading(x, y, "Sign in", None, w)
	out += head
	out += field(x, y, w, "Email", "demo@example.com", "user", 42)
	y += 82
	out += field(x, y, w, "Password", "••••••••••••", "lock", 42, state="focus", trail="eye")
	y += 82
	out += checkbox(x, y, True) + [M(x + 28, y + 9, "Keep me signed in on this computer", 13, "muted")]
	y += 42
	out += button(x, y, "Sign in", None, "primary", 42, 15, w)
	y += 62
	label = "Use a backup code"
	out += [M(x, y, "Forgot your password?", 13, "acc", 1), M(x + w - tw(label, 13, 1), y, label, 13, "acc", 1)]
	return out


def create_account(v: View) -> list[Node]:
	out, x, w = frame(v)
	y = (v.h - 620) / 2
	head, y = heading(
		x,
		y,
		"Create your account",
		"First run: this account lives only on this computer, in the local SQLite database.",
		w,
	)
	out += head
	out += field(x, y, w, "Name", "demo", "user", 42)
	y += 78
	out += field(x, y, w, "Email", "demo@example.com", None, 42)
	y += 78
	out += field(x, y, w, "Password", "••••••••••••••••", "lock", 42, trail="eye")
	y += 70
	seg = (w - 18) / 4
	out += [R(x + i * (seg + 6), y, seg, 4, "ok", 2) for i in range(4)]
	out += [T(x, y + 10, "Strong: 16 characters, not a common password", 12, "ok", 0)]
	y += 40
	out += field(x, y, w, "Confirm password", "••••••••••••••••", "lock", 42)
	y += 74
	out += [I(x, y, "check", 14, "ok"), T(x + 20, y - 1, "Passwords match", 12, "ok")]
	y += 34
	out += button(x, y, "Create account", None, "primary", 42, 15, w)
	y += 56
	out.append(T(x, y, "Two-factor authentication can be turned on later in Settings.", 12, "dim", 0, w, "center"))
	return out


def two_factor(v: View) -> list[Node]:
	out, x, w = frame(v)
	y = (v.h - 340) / 2
	head, y = heading(x, y, "Enter your code", "Open your authenticator app and type the 6-digit code for Transylo.", w)
	out += head
	bw = (w - 5 * 10) / 6
	for i, digit in enumerate(["4", "1", "9", "", "", ""]):
		bx = x + i * (bw + 10)
		focus = i == 3
		out.append(R(bx, y, bw, 56, "bg", 8, "acc" if focus else "field", 2 if focus else 1, name="code box"))
		if digit:
			out.append(M(bx, y + 28, digit, 24, "text", 1, bw, "center", mono=True))
		if focus:
			out.append(R(bx + bw / 2 - 1, y + 16, 2, 24, "acc", 0))
	y += 80
	out += button(x, y, "Verify", "shield-check", "primary", 42, 15, w)
	y += 66
	out.append(M(x, y, "Use a backup code instead", 13, "acc", 1, w, "center"))
	y += 30
	out.append(M(x, y, "Back to sign in", 13, "muted", 0, w, "center"))
	return out


def recovery(v: View) -> list[Node]:
	out, x, w = frame(v)
	y = (v.h - 420) / 2
	head, y = heading(
		x,
		y,
		"Use a backup code",
		"Type one of the codes you saved when you turned on two-factor authentication. Each code works once.",
		w,
	)
	out += head
	out += field(
		x,
		y,
		w,
		"Backup code",
		"K7QM-2HVD-9XTA-4PL",
		"key-round",
		46,
		14,
		state="error",
		mono=True,
		hint="That code is not valid or was already used.",
	)
	y += 106
	out += button(x, y, "Sign in with this code", None, "primary", 42, 15, w)
	y += 62
	out.append(M(x, y, "Use the authenticator app instead", 13, "acc", 1, w, "center"))
	y += 30
	out.append(M(x, y, "Lost both? Reset the password with the local reset file.", 13, "muted", 0, w, "center"))
	return out


def backup_codes(v: View) -> list[Node]:
	out, x, w = frame(v)
	w, x = 440, x - 30
	y = (v.h - 520) / 2
	head, y = heading(
		x,
		y,
		"Save your backup codes",
		"If you lose your authenticator, each of these signs you in once. They are shown only now.",
		w,
	)
	out += head
	out.append(R(x, y, w, 188, "surface", 10, "line", name="panel"))
	for i, code in enumerate(CODES):
		cx, cy = x + 20 + (i % 2) * (w / 2 - 4), y + 28 + (i // 2) * 44
		out += [M(cx, cy, f"{i + 1}", 12, "dim", 0, mono=True), M(cx + 18, cy, code, 14, "text", 0, mono=True)]
	y += 204
	half = (w - 12) / 2
	out += button(x, y, "Copy all", "copy", "secondary", 40, 14, half) + button(
		x + half + 12, y, "Save as text file", "download", "secondary", 40, 14, half
	)
	y += 62
	out += checkbox(x, y, True) + [M(x + 28, y + 9, "I saved these codes somewhere safe", 13, "text")]
	y += 40
	out += button(x, y, "Continue to Transylo", "arrow-right", "primary", 42, 15, w)
	return out


SCREENS = [
	("01-sign-in", sign_in),
	("02-create-account", create_account),
	("03-two-factor", two_factor),
	("04-recovery-backup-code", recovery),
	("05-backup-codes", backup_codes),
]
