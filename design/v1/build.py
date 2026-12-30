"""Builds the Toolsusy UI v1 mockups through the FigCraft MCP. See ../README.md.

python build.py                  everything: identity, design system, screens in both themes, monitors, overview
python build.py check            layout check only (every screen, theme and monitor size), no files written
python build.py identity|system|screens|light|monitors|overview
python build.py screens <regex>  only the screens whose name matches, PNG only (the .figcraft is left alone)
"""

import json
import re
import sys
from pathlib import Path

import contrast
import ds
import identity
import screens_apiclient
import screens_auth
import screens_home
import screens_pages
import screens_suite
import screens_tools
import system
from ds import FigCraft, Node
from shell import View

HERE = Path(__file__).resolve().parent
DESKTOP = HERE / "desktop-1920x1080"
SCREENS = (
	screens_auth.SCREENS
	+ screens_home.SCREENS
	+ screens_tools.SCREENS
	+ screens_pages.SCREENS
	+ screens_apiclient.SCREENS
	+ screens_suite.SCREENS
)
LIGHT = [
	"01-sign-in",
	"02-create-account",
	"06-home",
	"11-image-convert-files",
	"13-image-convert-finished",
	"41-developer-json",
	"50-queue-history",
	"54-settings",
	"55-update-available",
	"59-report-bug",
	"60-api-client-rest",
	"61-api-client-graphql",
	"63-api-client-grpc",
	"65-qr-code-generator",
	"66-markdown-notes",
	"67-wifi-password",
	"68-todo-list",
	"69-network-diagnostics",
	"70-system-info",
	"71-regex-playground",
]
MONITOR_SCREENS = ["06-home", "11-image-convert-files", "50-queue-history", "54-settings"]
# rank, width, height, scale (how many physical pixels one layout unit takes). The ten sizes of the reference README.
MONITORS = [
	(1, 1920, 1080, 1.0),
	(2, 1536, 864, 0.85),
	(3, 1366, 768, 0.82),
	(4, 2560, 1440, 1.2),
	(5, 1280, 720, 0.8),
	(6, 1440, 900, 0.88),
	(7, 1600, 900, 0.9),
	(8, 2560, 1600, 1.2),
	(9, 3840, 2160, 1.75),
	(10, 3440, 1440, 1.2),
]


def scaled(node: Node, k: float) -> Node:
	if k == 1:
		return node
	out = dict(node)
	for key in ("x", "y", "width", "height"):
		if key in out:
			out[key] = round(out[key] * k, 2)
	if "path" in out:
		out["path"] = ds.scale_path(out["path"], k)
	props = dict(out["props"])
	for key in ("fontSize", "strokeWeight"):
		if key in props:
			props[key] = round(props[key] * k, 2)
	if "cornerRadius" in props:
		props["cornerRadius"] = round(props["cornerRadius"] * k, 2)
	if "dashes" in props:
		props["dashes"] = [d * k for d in props["dashes"]]
	out["props"] = props
	return out


# ---------------------------------------------------------------- check -------


def text_box(node: Node) -> tuple[float, float, float, float]:
	"""The area the glyphs cover, a little tighter than the line box."""
	p = node["props"]
	mono = p["fontFamily"] == ds.MONO
	bold = 0 if p["fontStyle"] == "Regular" else (2 if p["fontStyle"] == "Bold" else 1)
	size = p["fontSize"]
	floor, ds.FLOOR[0] = ds.FLOOR[0], 0
	width = ds.tw(node["text"], size, bold, mono)
	ds.FLOOR[0] = floor
	return node["x"], node["y"] + size * 0.22, node["x"] + width, node["y"] + size * 0.98


def node_box(node: Node) -> tuple[float, float, float, float]:
	if node["type"] == "text":
		return text_box(node)
	if node["type"] == "rectangle":
		return node["x"], node["y"], node["x"] + node["width"], node["y"] + node["height"]
	if "_size" in node:
		return node["x"], node["y"], node["x"] + node["_size"], node["y"] + node["_size"]
	return node["x"], node["y"], node["x"], node["y"]


def overlap(a: tuple, b: tuple, slack: float = 0.5) -> bool:
	return a[0] < b[2] - slack and b[0] < a[2] - slack and a[1] < b[3] - slack and b[1] < a[3] - slack


def inside(inner: tuple, outer: tuple, slack: float = 1.0) -> bool:
	return (
		inner[0] >= outer[0] - slack
		and inner[1] >= outer[1] - slack
		and inner[2] <= outer[2] + slack
		and inner[3] <= outer[3] + slack
	)


def problems(name: str, nodes: list[Node], w: float, h: float) -> list[str]:
	"""Anything outside the window, text on text, text crossing the edge of a box, and layers drawn over text."""
	found: list[str] = []
	for node in nodes:
		box = node_box(node)
		if box[0] < -1 or box[1] < -1 or box[2] > w + 1 or box[3] > h + 1:
			found.append(
				f"{name}: outside the window: {node.get('text', node.get('name', node['type']))} {[round(b) for b in box]}"
			)
	# Under a dialog's veil nothing has to be legible, so only the layers above the last veil are compared.
	start = max((i for i, n in enumerate(nodes) if n.get("name") == "scrim"), default=-1) + 1
	layers = nodes[start:]
	boxes = [node_box(n) for n in layers]
	texts = [i for i, n in enumerate(layers) if n["type"] == "text"]
	for pos, i in enumerate(texts):
		label = layers[i]["text"]
		for j in texts[pos + 1 :]:
			if overlap(boxes[i], boxes[j]):
				found.append(f"{name}: '{label}' over '{layers[j]['text']}'")
		for j, other in enumerate(layers):
			if other["type"] == "rectangle" and overlap(boxes[i], boxes[j]):
				# A toast is painted above the page on purpose.
				if other.get("name") == "toast":
					continue
				if not inside(boxes[i], boxes[j]):
					found.append(
						f"{name}: '{label}' crosses the edge of {other.get('name', 'a box')} {[round(b) for b in boxes[j]]}"
					)
				elif j > i and other["props"].get("fills") and other.get("name") != "hover veil":
					found.append(f"{name}: '{label}' is covered by {other.get('name', 'a box')}")
			elif "_size" in other and overlap(boxes[i], boxes[j]):
				found.append(f"{name}: {other['name']} over '{label}'")
	return found


# ---------------------------------------------------------------- build -------


class Board:
	"""One FigCraft document: frames are laid out in rows, exported one by one and saved together."""

	def __init__(self, wrap: float = 9000) -> None:
		self.craft = FigCraft()
		self.x = self.y = self.row = 0.0
		self.wrap = wrap

	def call(self, tool: str, args: dict) -> str:
		result = self.craft.call(tool, args)
		if result.startswith("ERROR"):
			raise SystemExit(f"{tool}: {result[:900]}")
		return result

	def frame(self, name: str, nodes: list[Node], w: float, h: float, out: Path, fill: str, scale: float = 1) -> None:
		if self.x and self.x + w > self.wrap:
			self.x, self.y, self.row = 0, self.y + self.row + 120, 0
		images = [(i, n["_img"]) for i, n in enumerate(nodes) if "_img" in n]
		children = [{k: v for k, v in n.items() if not k.startswith("_")} for n in nodes]
		made = json.loads(
			self.call(
				"create_node",
				{
					"type": "frame",
					"name": name,
					"x": self.x,
					"y": self.y,
					"width": w,
					"height": h,
					"props": {"fill": fill, "clip": True},
					"children": children,
					"fields": [],
				},
			)
		)
		if made.get("warnings"):
			print(name, made["warnings"][:4])
		for index, file in images:
			self.call(
				"run_command",
				{
					"command": "image.place",
					"params": {"path": Path(file).as_posix(), "target": made["children"][index]["id"], "mode": "fill"},
				},
			)
		out.parent.mkdir(parents=True, exist_ok=True)
		fmt = out.suffix[1:]
		self.call(
			"export",
			{
				"ids": [made["id"]],
				"format": fmt,
				"path": out.as_posix(),
				"scale": scale,
				**({"quality": 88} if fmt == "jpg" else {}),
			},
		)
		self.x += w + 80
		self.row = max(self.row, h)

	def save(self, path: Path) -> None:
		path.parent.mkdir(parents=True, exist_ok=True)
		self.call("save_file", {"path": path.as_posix()})

	def close(self) -> None:
		self.craft.close()


ISSUES: list[str] = []
CHECKED = [0]


def lint(name: str, nodes: list[Node], w: float, h: float) -> None:
	found = problems(name, nodes, w, h)
	CHECKED[0] += 1
	ISSUES.extend(found)
	if found:
		print("\n".join(found[:10]))


def layout(build, w: float, h: float, k: float, mode: str) -> tuple[list[Node], float, float, str]:
	ds.theme(mode)
	ds.FLOOR[0] = 12 / k
	nodes = build(View(w / k, h / k))
	fill = ds.C["bg"]
	ds.FLOOR[0] = 12
	return nodes, w / k, h / k, fill


def screens(mode: str, pattern: re.Pattern | None, write: bool) -> None:
	wanted = [(n, b) for n, b in SCREENS if (mode == "dark" or n in LIGHT) and (not pattern or pattern.search(n))]
	board = Board() if write else None
	for name, build in wanted:
		nodes, w, h, fill = layout(build, 1920, 1080, 1, mode)
		lint(f"{mode} 1920x1080 {name}", nodes, w, h)
		if board:
			board.frame(f"{mode}/{name}", nodes, w, h, DESKTOP / mode / f"{name}.png", fill)
	if board:
		if not pattern:
			board.save(DESKTOP / f"toolsusy-{mode}.figcraft")
		board.close()


def monitors(write: bool, only: int = 0) -> None:
	by_name = dict(SCREENS)
	for rank, width, height, k in MONITORS:
		if only and rank != only:
			continue
		folder = HERE / "monitors" / f"{rank:02d}-{width}x{height}"
		board = Board() if write else None
		for name in MONITOR_SCREENS:
			nodes, w, h, fill = layout(by_name[name], width, height, k, "dark")
			lint(f"{width}x{height} {name}", nodes, w, h)
			if board:
				board.frame(name, [scaled(n, k) for n in nodes], width, height, folder / f"{name}.jpg", fill)
		if board:
			board.save(folder / f"toolsusy-{width}x{height}.figcraft")
			board.close()


def sheet(out: Path, title: str, files: list[tuple[str, Path, float]], cols: int, width: int) -> None:
	"""A contact sheet made by FigCraft itself: every picture with its name. `files` carry their aspect ratio."""
	ds.theme("dark")
	pad, label = 24, 30
	heights = [round(width / aspect) for _, _, aspect in files]
	nodes: list[Node] = [ds.T(pad, 22, title, 30, "text", 2)]
	y = 84
	for r in range(0, len(files), cols):
		row = files[r : r + cols]
		tall = max(heights[r : r + cols])
		for i, (name, file, _) in enumerate(row):
			x = pad + i * (width + pad)
			rect = ds.R(x, y + label, width, heights[r + i], "surface", 0)
			rect["_img"] = file.as_posix()
			nodes += [ds.T(x, y + 4, name, 15, "muted", 1), rect]
		y += tall + label + pad
	board = Board()
	board.frame("contact sheet", nodes, pad + cols * (width + pad), y, out, "#000000")
	board.close()


def overview() -> None:
	files = [(n, DESKTOP / "dark" / f"{n}.png", 16 / 9) for n, _ in SCREENS]
	files += [(f"light · {n}", DESKTOP / "light" / f"{n}.png", 16 / 9) for n in LIGHT]
	sheet(
		HERE / "overview.png",
		"Toolsusy UI v1 · 1920×1080, dark and light · every name, size and number is a sample",
		files,
		5,
		640,
	)
	for name in MONITOR_SCREENS:
		items = [
			(f"{w}×{h}", HERE / "monitors" / f"{rank:02d}-{w}x{h}" / f"{name}.jpg", w / h) for rank, w, h, _ in MONITORS
		]
		sheet(HERE / "monitors" / f"overview-{name}.png", f"{name} on the ten sizes", items, 2, 1000)


def main(args: list[str]) -> int:
	mode = args[0] if args else "all"
	pattern = re.compile(args[1]) if len(args) > 1 and mode in ("screens", "light") else None
	write = mode != "check"
	if mode in ("all", "identity"):
		identity.build(Board, lint)
	if mode in ("all", "system", "check"):
		contrast.report(write)
		system.build(Board if write else None, lint)
	if mode == "check":
		identity.build(None, lint)
	if mode in ("all", "screens", "check"):
		screens("dark", pattern, write)
	if mode in ("all", "screens", "light", "check"):
		screens("light", pattern, write)
	if mode in ("all", "monitors", "check"):
		monitors(write, int(args[1]) if mode == "monitors" and len(args) > 1 else 0)
	if mode in ("all", "overview"):
		overview()
	ds.close_measurer()
	print(
		f"checked {CHECKED[0]} frames, {len(ISSUES)} layout problems, {len(ds.TRUNCATED)} texts shortened with an ellipsis"
	)
	if ds.TRUNCATED:
		print("shortened:", " | ".join(sorted(ds.TRUNCATED)))
	return 1 if ISSUES else 0


if __name__ == "__main__":
	sys.stdout.reconfigure(encoding="utf-8")
	sys.exit(main(sys.argv[1:]))
