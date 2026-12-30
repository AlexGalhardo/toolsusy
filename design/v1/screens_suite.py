"""Phase 2 Productivity, Network Diagnostics, System Info, QR Code & Regex Suite screens
(Plan 023) for Toolsusy UI v1, sharing exact design tokens and margins with DoClip v2."""

from ds import (
	I,
	M,
	Node,
	R,
	T,
	button,
	checkbox,
	chips,
	field,
	hr,
	iconbtn,
	panel,
	progress,
	segmented,
	tag,
	tag_width,
)
from shell import View, base, header


def card_head(x: float, y: float, w: float, icon: str, title: str) -> list[Node]:
	return [
		I(x + 18, y + 16, icon, 18, "acc"),
		T(x + 44, y + 14, title, 15, "text", 1, w - 64),
	]


def check_row(x: float, y: float, on: bool, label: str, w: float) -> list[Node]:
	return checkbox(x, y, on) + [T(x + 28, y, label, 13, "muted" if on else "text", 0, w - 30)]


# ---------------------------------------------------------------- 65: QR Code -


def qr_code_generator(v: View) -> list[Node]:
	out = base(v, "dev")
	out += header(
		v,
		"QR Code generator",
		"Build crisp SVG or PNG QR codes for URLs, Wi-Fi, email, phone and vCard payloads completely offline.",
		crumb="Tools  /  Developer tools",
		actions=220,
	)
	out += button(v.right - 36 - 8 - 96, 32, "Print", "printer", "secondary", 36, 13, 96)
	out += button(v.right - 36 - 8 - 96 - 8 - 110, 32, "Export PNG", "download", "primary", 36, 13, 110)

	y = 108
	h = v.bottom - y
	rw = 420 if not v.compact else 360
	lw = v.cw - rw - 16

	# Left: Payload builder & controls
	out.append(panel(v.x, y, lw, h))
	out += card_head(v.x, y, lw, "qr-code", "Payload & style")
	out += segmented(v.x + 18, y + 52, ["Text / URL", "Wi-Fi", "Email", "Phone", "vCard"], 1, min(lw - 36, 540), 34, 13)

	fy = y + 104
	out += field(v.x + 18, fy, lw - 36, "Network SSID", "Studio-5G", "wifi", 38, 13)
	out += field(v.x + 18, fy + 74, (lw - 48) / 2, "Security", "WPA / WPA2 / WPA3", "lock", 38, 13, select=True)
	out += field(v.x + 30 + (lw - 48) / 2, fy + 74, (lw - 48) / 2, "Passphrase", "••••••••••••", "eye", 38, 13)

	oy = fy + 160
	out.append(hr(v.x + 18, oy, lw - 36))
	out.append(T(v.x + 18, oy + 16, "Error correction", 13, "text", 1))
	out += segmented(v.x + 18, oy + 42, ["L (7%)", "M (15%)", "Q (25%)", "H (30%)"], 1, min(lw - 36, 420), 34, 12)

	sy = oy + 96
	cw = (lw - 60) / 3
	out += field(v.x + 18, sy, cw, "Size (px)", "512", None, 36, 13, mono=True)
	out += field(v.x + 30 + cw, sy, cw, "Foreground", "#111215", None, 36, 13, mono=True)
	out += field(v.x + 42 + cw * 2, sy, cw, "Background", "#FFFFFF", None, 36, 13, mono=True)

	out += [
		hr(v.x + 18, sy + 82, lw - 36),
		T(v.x + 18, sy + 98, "Encoded payload", 12, "dim", 1),
		R(v.x + 18, sy + 120, lw - 36, 44, "bg", 8, "line"),
		M(v.x + 30, sy + 142, "WIFI:T:WPA;S:Studio-5G;P:••••••••;;", 12, "acc", 0, lw - 64, mono=True),
	]

	# Right: Live vector QR preview
	rx = v.x + lw + 16
	out.append(panel(rx, y, rw, h))
	out += card_head(rx, y, rw, "eye", "Live preview")
	qr_size = min(260, rw - 64)
	qx = rx + (rw - qr_size) / 2
	qy = y + 66
	out.append(R(qx, qy, qr_size, qr_size, "#ffffff", 12, "line", name="qr canvas"))
	# Stylized QR finder squares + data modules
	pad = 24
	finder = 54
	for fx, fyy in [(qx + pad, qy + pad), (qx + qr_size - pad - finder, qy + pad), (qx + pad, qy + qr_size - pad - finder)]:
		out += [
			R(fx, fyy, finder, finder, "#111215", 4),
			R(fx + 8, fyy + 8, finder - 16, finder - 16, "#ffffff", 2),
			R(fx + 16, fyy + 16, finder - 32, finder - 32, "#111215", 2),
		]
	for mx, my in [(94, 34), (118, 46), (140, 34), (94, 96), (124, 114), (154, 100), (186, 114), (110, 152), (144, 166), (182, 156), (148, 198), (192, 192)]:
		if mx + 18 < qr_size - pad and my + 18 < qr_size - pad:
			out.append(R(qx + mx, qy + my, 16, 16, "#111215", 2))

	by = qy + qr_size + 24
	out.append(M(rx, by, "Version 3 · ECC M · 512 × 512 px", 12, "muted", 0, rw, "center", mono=True))
	bw = (rw - 48) / 2
	out += button(rx + 18, by + 26, "Download SVG", "download", "secondary", 36, 13, bw)
	out += button(rx + 30 + bw, by + 26, "Copy SVG", "copy", "secondary", 36, 13, bw)
	out += button(rx + 18, by + 72, "Download PNG", "download", "primary", 36, 13, rw - 36)
	return out


# ---------------------------------------------------------------- 66: Notes ---


def markdown_notes(v: View) -> list[Node]:
	out = base(v, "dev")
	out += header(
		v,
		"Markdown Notes",
		"Obsidian-style local Markdown vault with folders, #tags, [[wikilinks]], live GFM preview and backlinks.",
		crumb="Tools  /  Developer tools",
		actions=250,
	)
	out += button(v.right - 36 - 8 - 102, 32, "Export .md", "download", "secondary", 36, 13, 102)
	out += button(v.right - 36 - 8 - 102 - 8 - 96, 32, "New note", "plus", "primary", 36, 13, 96)

	y = 108
	h = v.bottom - y
	lw = 264 if not v.compact else 232
	out.append(panel(v.x, y, lw, h))
	out += field(v.x + 12, y + 12, lw - 24, None, "Search notes or #tag", "search", 34, 12)
	out += chips(v.x + 12, y + 56, ["#work", "#ideas", "#books"], 0, 26, 12)
	out.append(hr(v.x + 12, y + 92, lw - 24))

	cy = y + 104
	for folder, notes in [
		("Projects", [("Architecture v0.13", True, "2m ago"), ("Release checklist", False, "1h ago")]),
		("Reading", [("Designing Data-Intensive", False, "Yesterday"), ("Rust Atomics & Locks", False, "3d ago")]),
	]:
		out += [I(v.x + 14, cy + 2, "folder", 14, "dim"), T(v.x + 34, cy + 1, folder, 12, "dim", 1, lw - 48)]
		cy += 24
		for title, active, when in notes:
			if active:
				out += [R(v.x + 8, cy, lw - 16, 44, "soft", 6), R(v.x, cy + 8, 3, 28, "acc", 1.5)]
			out.append(T(v.x + 18, cy + 6, title, 13, "text" if active else "muted", 1 if active else 0, lw - 32))
			out.append(T(v.x + 18, cy + 24, when, 12, "dim", 0, lw - 32))
			cy += 48
		cy += 8

	# Split Editor + Live Preview
	wx = v.x + lw + 16
	ww = v.right - wx
	out.append(panel(wx, y, ww, h))
	out += [
		T(wx + 18, y + 16, "Architecture v0.13", 16, "text", 2, ww - 340),
		*segmented(wx + ww - 270, y + 12, ["Split", "Editor", "Preview"], 0, 252, 30, 12),
		hr(wx, y + 52, ww),
	]

	mid = (ww - 36) / 2
	ey = y + 66
	eh = h - 114
	out.append(R(wx + 14, ey, mid, eh, "bg", 8, "line", name="md editor"))
	md_lines = [
		"# Architecture v0.13",
		"",
		"Linked: [[Release checklist]] #work",
		"",
		"## Milestones",
		"- [x] Pure-Go QR encoder",
		"- [x] Local SQLite notes vault",
		"- [ ] Network diagnostics suite",
	]
	ly = ey + 14
	for i, line in enumerate(md_lines, 1):
		out.append(M(wx + 24, ly + 8, str(i).rjust(2), 12, "dim", 0, mono=True))
		out.append(M(wx + 52, ly + 8, line, 13, "acc" if line.startswith("#") else "text", 0, mid - 64, mono=True))
		ly += 24

	px = wx + 22 + mid
	out.append(R(px, ey, mid, eh, "bg", 8, "line", name="md preview"))
	out += [
		T(px + 18, ey + 16, "Architecture v0.13", 20, "text", 2, mid - 36),
		T(px + 18, ey + 48, "Linked: Release checklist · #work", 13, "acc", 1, mid - 36),
		T(px + 18, ey + 82, "Milestones", 15, "text", 1, mid - 36),
		*check_row(px + 18, ey + 112, True, "Pure-Go QR encoder", mid - 36),
		*check_row(px + 18, ey + 140, True, "Local SQLite notes vault", mid - 36),
		*check_row(px + 18, ey + 168, False, "Network diagnostics suite", mid - 36),
		hr(px + 18, ey + eh - 72, mid - 36),
		T(px + 18, ey + eh - 56, "Backlinks (1): Release checklist", 12, "muted", 0, mid - 36),
	]

	out += [
		hr(wx, y + h - 40, ww),
		M(wx + 18, y + h - 20, "42 words · 286 chars · Saved locally", 12, "dim"),
	]
	return out


# ---------------------------------------------------------------- 67: Wi-Fi ---


def wifi_password(v: View) -> list[Node]:
	out = base(v, "dev")
	out += header(
		v,
		"Wi-Fi Password Viewer",
		"Inspect the active Wi-Fi network and saved passphrases on this machine. Strictly local-only.",
		crumb="Tools  /  Developer tools",
		actions=190,
	)
	out += tag(v.right - 36 - 8 - tag_width("Local-only · Never logged", 12, "shield-check"), 38, "Local-only · Never logged", "ok", "shield-check")

	y = 108
	out.append(panel(v.x, y, v.cw, 224))
	out += card_head(v.x, y, v.cw, "wifi", "Currently connected network")
	out += tag(v.right - 18 - tag_width("Signal 92%", 12, "circle-check"), y + 14, "Signal 92%", "ok", "circle-check")

	out += [
		T(v.x + 18, y + 58, "Studio-5G", 22, "text", 2),
		T(v.x + 18, y + 90, "Interface: Wi-Fi  ·  Security: WPA3-Personal  ·  Band: 5 GHz", 13, "muted"),
		R(v.x + 18, y + 124, min(460, v.cw - 36), 44, "bg", 8, "line"),
		M(v.x + 32, y + 146, "••••••••••••••••••••", 14, "text", 1, 320, mono=True),
	]
	bx = v.x + 18
	out += button(bx, y + 178, "Reveal password", "eye", "secondary", 34, 13, 160)
	out += button(bx + 170, y + 178, "Copy password", "copy", "secondary", 34, 13, 150)
	out += button(bx + 330, y + 178, "Generate Wi-Fi QR", "qr-code", "primary", 34, 13, 180)

	# Saved Wi-Fi profiles table
	ty = y + 240
	th = v.bottom - ty
	out.append(panel(v.x, ty, v.cw, th))
	out += card_head(v.x, ty, v.cw, "list", "Saved local Wi-Fi profiles (4)")
	ry = ty + 54
	for ssid, sec, active in [
		("Studio-5G", "WPA3-Personal", True),
		("Home-Fiber-5G", "WPA2-Personal", False),
		("Office-Dev", "WPA2-Personal", False),
		("CoffeeLab-Guest", "Open", False),
	]:
		if ry + 56 > v.bottom - 12:
			break
		out += [
			hr(v.x + 18, ry, v.cw - 36),
			I(v.x + 18, ry + 18, "wifi", 18, "acc" if active else "muted"),
			T(v.x + 48, ry + 12, ssid, 14, "text", 1),
			T(v.x + 48, ry + 32, sec, 12, "muted"),
		]
		if active:
			out += tag(v.x + 240, ry + 16, "Connected", "ok")
		out += button(v.right - 18 - 110, ry + 12, "View", "eye", "secondary", 32, 12, 110)
		ry += 56
	return out


# ---------------------------------------------------------------- 68: TodoList -


def todo_list(v: View) -> list[Node]:
	out = base(v, "dev")
	out += header(
		v,
		"Categorized TodoList",
		"Organize tasks into custom colored categories with priorities, due dates and Markdown checklist export.",
		crumb="Tools  /  Developer tools",
		actions=220,
	)
	out += button(v.right - 36 - 8 - 116, 32, "Export MD", "download", "secondary", 36, 13, 116)
	out += button(v.right - 36 - 8 - 116 - 8 - 96, 32, "Print", "printer", "secondary", 36, 13, 96)

	y = 108
	h = v.bottom - y
	lw = 264 if not v.compact else 232
	out.append(panel(v.x, y, lw, h))
	out += [
		T(v.x + 16, y + 16, "CATEGORIES", 12, "dim", 1),
		*button(v.x + 14, y + 42, "New category", "plus", "secondary", 34, 13, lw - 28),
	]
	cy = y + 90
	for name, cnt, color, active in [
		("All tasks", "12", "acc", False),
		("Filmes 2027", "4", "acc", True),
		("Livros para ler", "5", "ok", False),
		("Estudos", "2", "warn", False),
		("Compras", "1", "danger", False),
	]:
		if active:
			out += [R(v.x + 8, cy, lw - 16, 38, "soft", 6), R(v.x, cy + 7, 3, 24, "acc", 1.5)]
		out += [
			R(v.x + 18, cy + 14, 10, 10, color, 5),
			M(v.x + 36, cy + 19, name, 13, "text" if active else "muted", 1 if active else 0, lw - 76),
			M(v.x + lw - 44, cy + 19, cnt, 12, "dim", 0, 28, "right"),
		]
		cy += 42

	wx = v.x + lw + 16
	ww = v.right - wx
	out.append(panel(wx, y, ww, h))
	out += [
		T(wx + 18, y + 16, "Filmes 2027", 18, "text", 2),
		*segmented(wx + ww - 270, y + 12, ["All", "Active", "Completed"], 0, 252, 30, 12),
		*field(wx + 18, y + 58, ww - 142, None, "Add a new task to Filmes 2027...", "plus", 38, 13),
		*button(wx + ww - 114, y + 58, "Add task", "plus", "primary", 38, 13, 96),
	]

	ty = y + 114
	for done, title, prio, tone, due in [
		(False, "Dune: Messiah (IMAX)", "High", "danger", "2027-01-15"),
		(False, "Spider-Man: Beyond the Spider-Verse", "Medium", "warn", "2027-06-04"),
		(True, "The Odyssey (Christopher Nolan)", "High", "ok", "Watched"),
		(False, "Project Hail Mary", "Low", "muted", "2027-03-20"),
	]:
		out += [
			hr(wx + 18, ty, ww - 36),
			*check_row(wx + 18, ty + 18, done, title, ww - 260),
			*tag(wx + ww - 220, ty + 15, prio, tone),
			M(wx + ww - 120, ty + 27, due, 12, "dim", 0, 100, "right", mono=True),
		]
		ty += 56
	return out


# ---------------------------------------------------------------- 69: Network -


def network_diagnostics(v: View) -> list[Node]:
	out = base(v, "dev")
	out += header(
		v,
		"Network & Diagnostics",
		"DNS lookup, Ping latency & packet loss, Traceroute, TCP/UDP port checker and local open ports.",
		crumb="Tools  /  Developer tools",
		actions=200,
	)
	out += tag(v.right - 36 - 8 - tag_width("SSRF Guard Active", 12, "shield-check"), 38, "SSRF Guard Active", "ok", "shield-check")

	y = 108
	out += segmented(v.x, y, ["DNS Lookup", "Ping & Loss", "Traceroute", "Port Checker", "Local Ports & PIDs"], 4, min(v.cw, 740), 36, 13)

	# Local Ports & Processes panel
	py = y + 50
	ph = v.bottom - py
	out.append(panel(v.x, py, v.cw, ph))
	out += field(v.x + 18, py + 16, 360, None, "Filter by port, protocol or process...", "search", 36, 13)
	out += button(v.right - 18 - 110, py + 16, "Refresh", "refresh-cw", "secondary", 36, 13, 110)
	out += button(v.right - 18 - 110 - 8 - 130, py + 16, "Copy report", "copy", "secondary", 36, 13, 130)

	hy = py + 68
	cols = [(18, "PROTO"), (110, "LOCAL ADDRESS"), (340, "PORT"), (440, "STATE"), (570, "PID"), (680, "PROCESS")]
	for dx, col in cols:
		out.append(T(v.x + dx, hy, col, 12, "dim", 1))
	ry = hy + 26
	for proto, addr, port, state, pid, proc in [
		("TCP", "127.0.0.1", "8080", "LISTEN", "14820", "toolsusy.exe"),
		("TCP", "127.0.0.1", "5173", "LISTEN", "19204", "bun.exe"),
		("TCP", "127.0.0.1", "5432", "LISTEN", "4112", "postgres.exe"),
		("UDP", "0.0.0.0", "5353", "OPEN", "2884", "mDNSResponder"),
		("TCP", "::1", "3000", "LISTEN", "11052", "doclip-web.exe"),
	]:
		if ry + 48 > v.bottom - 16:
			break
		out += [
			hr(v.x + 18, ry, v.cw - 36),
			M(v.x + 18, ry + 24, proto, 13, "acc", 1, mono=True),
			M(v.x + 110, ry + 24, addr, 13, "text", 0, mono=True),
			M(v.x + 340, ry + 24, port, 13, "text", 1, mono=True),
			*tag(v.x + 440, ry + 12, state, "ok"),
			M(v.x + 570, ry + 24, pid, 13, "muted", 0, mono=True),
			M(v.x + 680, ry + 24, proc, 13, "text", 1),
		]
		ry += 48
	return out


# ---------------------------------------------------------------- 70: SysInfo -


def system_info(v: View) -> list[Node]:
	out = base(v, "dev")
	out += header(
		v,
		"System Information",
		"Inspect local CPU, RAM, disks, GPU, OS, architecture, uptime and network interfaces.",
		crumb="Tools  /  Developer tools",
		actions=280,
	)
	out += button(v.right - 36 - 8 - 104, 32, "Refresh", "refresh-cw", "secondary", 36, 13, 104)
	out += button(v.right - 36 - 8 - 104 - 8 - 140, 32, "Copy Markdown", "copy", "primary", 36, 13, 140)

	y = 108
	gap = 16
	cw = (v.cw - gap) / 2
	lx, rx = v.x, v.x + cw + gap

	# Card 1: OS & Host
	out.append(panel(lx, y, cw, 184))
	out += card_head(lx, y, cw, "terminal", "OS & Host")
	for i, (k, val) in enumerate([("Operating System", "Windows 11 Pro (Build 26100)"), ("Architecture", "amd64 · Go 1.26"), ("Hostname & Uptime", "DEV-WORKSTATION · 4d 12h 18m")]):
		out += [T(lx + 18, y + 54 + i * 38, k, 12, "dim"), T(lx + 18, y + 70 + i * 38, val, 13, "text", 1, cw - 36)]

	# Card 2: CPU & Memory
	out.append(panel(rx, y, cw, 184))
	out += card_head(rx, y, cw, "cpu", "CPU & Memory")
	out += [
		T(rx + 18, y + 54, "AMD Ryzen 9 7950X · 16 cores / 32 threads", 13, "text", 1, cw - 36),
		T(rx + 18, y + 84, "RAM Usage: 18.4 GB / 64.0 GB (29%)", 12, "muted", 0, cw - 36),
		*progress(rx + 18, y + 108, cw - 36, 0.29, "acc", 8),
		T(rx + 18, y + 132, "GPU: NVIDIA GeForce RTX 4080 · 16 GB VRAM", 13, "text", 0, cw - 36),
	]

	# Card 3: Disks
	y2 = y + 200
	h2 = v.bottom - y2
	out.append(panel(lx, y2, cw, h2))
	out += card_head(lx, y2, cw, "hard-drive", "Disks & Storage")
	dy = y2 + 56
	for mount, fs, usage, pct in [("C:\\ (System NVMe)", "NTFS", "412 GB / 1.0 TB", 0.41), ("D:\\ (Media Vault)", "NTFS", "1.4 TB / 2.0 TB", 0.70)]:
		out += [
			T(lx + 18, dy, mount, 14, "text", 1),
			T(lx + cw - 140, dy, fs, 12, "dim", 0, 122, "right", mono=True),
			*progress(lx + 18, dy + 28, cw - 36, pct, "ok" if pct < 0.6 else "warn", 8),
			T(lx + 18, dy + 44, usage, 12, "muted", 0, cw - 36, mono=True),
		]
		dy += 88

	# Card 4: Network Interfaces
	out.append(panel(rx, y2, cw, h2))
	out += card_head(rx, y2, cw, "globe", "Network Interfaces")
	ny = y2 + 56
	for iface, status, ip in [("Ethernet", "UP", "192.168.1.42  ·  fe80::2a1f"), ("Wi-Fi", "UP", "192.168.1.88  ·  5 GHz"), ("Loopback", "UP", "127.0.0.1  ·  ::1")]:
		out += [
			hr(rx + 18, ny, cw - 36),
			T(rx + 18, ny + 12, iface, 14, "text", 1),
			*tag(rx + cw - 72, ny + 10, status, "ok"),
			T(rx + 18, ny + 36, ip, 12, "muted", 0, cw - 36, mono=True),
		]
		ny += 66
	return out


# ---------------------------------------------------------------- 71: Regex ---


def regex_playground(v: View) -> list[Node]:
	out = base(v, "dev")
	out += header(
		v,
		"Regex Playground",
		"Test regular expressions live with flags, capture groups, replacement preview and Go RE2 verification.",
		crumb="Tools  /  Developer tools",
		actions=220,
	)
	out += segmented(v.right - 36 - 8 - 220, 32, ["JS RegExp", "Go RE2"], 1, 220, 36, 12)

	y = 108
	out.append(panel(v.x, y, v.cw, 96))
	out += field(v.x + 18, y + 14, v.cw - 320, "Regular expression", r"(?P<user>[a-z0-9._-]+)@(?P<domain>[a-z0-9.-]+\.[a-z]{2,})", "code-xml", 38, 13, mono=True)
	out += chips(v.right - 284, y + 40, ["g", "i", "m", "s", "u"], 0, 32, 12)

	y2 = y + 112
	h2 = v.bottom - y2
	rw = 380 if not v.compact else 330
	lw = v.cw - rw - 16

	# Left: Test string + Replace
	out.append(panel(v.x, y2, lw, h2))
	out += [
		*card_head(v.x, y2, lw, "file-text", "Test string & replacement"),
		*tag(v.x + lw - 18 - tag_width("2 matches · 0.1 ms", 12, "circle-check"), y2 + 14, "2 matches · 0.1 ms", "ok", "circle-check"),
		R(v.x + 18, y2 + 54, lw - 36, 180, "bg", 8, "line"),
		T(v.x + 30, y2 + 68, "Contact alex@toolsusy.dev or support@doclip.app for help.", 13, "text", 0, lw - 64, mono=True),
		R(v.x + 18, y2 + 250, lw - 36, 38, "bg", 8, "line"),
		M(v.x + 30, y2 + 269, "Replace:  $user [at] $domain", 13, "acc", 0, lw - 64, mono=True),
		T(v.x + 18, y2 + 306, "Replacement preview", 12, "dim", 1),
		R(v.x + 18, y2 + 328, lw - 36, 84, "bg", 8, "line"),
		T(v.x + 30, y2 + 344, "Contact alex [at] toolsusy.dev or support [at] doclip.app for help.", 13, "ok", 0, lw - 64, mono=True),
	]

	# Right: Capture groups + Presets
	rx = v.x + lw + 16
	out.append(panel(rx, y2, rw, h2))
	out += card_head(rx, y2, rw, "list-checks", "Matches & capture groups")
	my = y2 + 54
	for idx, full, g1, g2 in [
		("Match 1", "alex@toolsusy.dev", "user: alex", "domain: toolsusy.dev"),
		("Match 2", "support@doclip.app", "user: support", "domain: doclip.app"),
	]:
		out += [
			R(rx + 18, my, rw - 36, 92, "bg", 8, "line"),
			T(rx + 30, my + 10, idx, 12, "dim", 1),
			T(rx + 30, my + 30, full, 13, "acc", 1, rw - 60, mono=True),
			T(rx + 30, my + 54, f"{g1}  ·  {g2}", 12, "muted", 0, rw - 60, mono=True),
		]
		my += 104
	out += [
		hr(rx + 18, my + 4, rw - 36),
		T(rx + 18, my + 18, "Quick presets", 12, "dim", 1),
		*chips(rx + 18, my + 42, ["Email", "URL", "IPv4", "UUID", "SemVer"], 0, 28, 12),
	]
	return out


SCREENS = [
	("65-qr-code-generator", qr_code_generator),
	("66-markdown-notes", markdown_notes),
	("67-wifi-password", wifi_password),
	("68-todo-list", todo_list),
	("69-network-diagnostics", network_diagnostics),
	("70-system-info", system_info),
	("71-regex-playground", regex_playground),
]
