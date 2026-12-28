"""WCAG 2.2 contrast of every colour pair the mockups use, computed from the tokens in ds.py."""

import ds

TEXT = 4.5
SHAPE = 3.0
# foreground, background, minimum, where it is used
PAIRS = [
	*[("text", bg, TEXT, "body text") for bg in ("bg", "surface", "side", "raised", "soft", "dangersoft", "oksoft")],
	*[
		("muted", bg, TEXT, "secondary text")
		for bg in ("bg", "surface", "side", "raised", "soft", "dangersoft", "oksoft")
	],
	*[("dim", bg, TEXT, "hints and captions") for bg in ("bg", "surface", "side", "raised", "soft")],
	*[("acc", bg, TEXT, "links and active labels") for bg in ("bg", "surface", "side", "soft")],
	("onacc", "acc", TEXT, "primary button label"),
	*[("ok", bg, TEXT, "finished state") for bg in ("bg", "surface", "oksoft")],
	*[("warn", bg, TEXT, "warning state") for bg in ("bg", "surface", "warnsoft")],
	*[("danger", bg, TEXT, "error state") for bg in ("bg", "surface", "dangersoft")],
	*[("field", bg, SHAPE, "input and checkbox border") for bg in ("bg", "surface")],
	*[("acc", bg, SHAPE, "focus ring and progress bar") for bg in ("raised", "surface")],
]


def luminance(value: str) -> float:
	channels = [int(value[i : i + 2], 16) / 255 for i in (1, 3, 5)]
	r, g, b = (c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4 for c in channels)
	return 0.2126 * r + 0.7152 * g + 0.0722 * b


def ratio(a: str, b: str) -> float:
	high, low = sorted((luminance(a), luminance(b)), reverse=True)
	return (high + 0.05) / (low + 0.05)


def rows(accent: str, mode: str) -> list[tuple[str, str, float, float, str]]:
	pal = ds.palette(mode, accent)
	return [(fg, bg, ratio(pal[fg], pal[bg]), need, use) for fg, bg, need, use in PAIRS]


def report(write: bool) -> None:
	lines = [
		"# Contrast report",
		"",
		"Computed by `v1/contrast.py` from the tokens in `v1/ds.py` (WCAG 2.2 relative luminance).",
		"Minimum is 4.5:1 for text and 3:1 for borders, focus rings and progress bars (1.4.3 and 1.4.11).",
		"Disabled controls are exempt and are not listed.",
		"",
	]
	failures = []
	for accent in ds.ACCENTS:
		lines += [
			f"## Accent: {accent}" + (" (in use)" if accent == ds.ACCENT else ""),
			"",
			"| Foreground | Background | Use | Minimum | Dark | Light |",
			"| --- | --- | --- | --: | --: | --: |",
		]
		for dark, light in zip(rows(accent, "dark"), rows(accent, "light"), strict=True):
			fg, bg, d, need, use = dark
			value = light[2]
			lines.append(f"| `{fg}` | `{bg}` | {use} | {need:g} | {d:.2f} | {value:.2f} |")
			failures += [
				f"{accent} {mode} {fg} on {bg}: {v:.2f} < {need}"
				for mode, v in (("dark", d), ("light", value))
				if v < need
			]
		lines.append("")
	worst = min(
		(r / need, f"{a} {m} {f} on {b} {r:.2f}:1")
		for a in ds.ACCENTS
		for m in ("dark", "light")
		for f, b, r, need, _ in rows(a, m)
	)
	print(
		f"contrast: {len(PAIRS)} pairs x {len(ds.ACCENTS)} accents x 2 themes, {len(failures)} below the minimum; tightest: {worst[1]}"
	)
	if write:
		out = ds.HERE / "00-design-system" / "contrast.md"
		out.parent.mkdir(exist_ok=True)
		out.write_text("\n".join(lines).rstrip() + "\n", encoding="utf-8", newline="\n")
	if failures:
		raise SystemExit("\n".join(failures))


if __name__ == "__main__":
	report(False)
