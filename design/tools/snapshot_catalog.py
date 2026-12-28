"""Refreshes v1/catalog.json, the tool catalogue the mockups draw, from app/catalog/*.go (read only)."""

import json
import re
from pathlib import Path

DESIGN = Path(__file__).resolve().parents[1]
SOURCE = DESIGN.parent / "app" / "catalog"
OUT = DESIGN / "v1" / "catalog.json"


def strings(block: str, field: str) -> list[str]:
	return re.findall(r'"([^"]+)"', re.search(rf"{field}:\s+\[\]string\{{([^}}]*)\}}", block)[1])


def main() -> None:
	groups = dict(re.findall(r'(Group\w+)\s*=\s*"([^"]+)"', (SOURCE / "catalog.go").read_text(encoding="utf-8")))
	tools = []
	for file in sorted(SOURCE.glob("*.go")):
		for block in re.findall(r"\n\t\{\n(.*?)\n\t\},", file.read_text(encoding="utf-8"), re.S):
			name = re.search(r'Name:\s+"([^"]+)"', block)
			if not name:
				continue
			summary = re.search(r'Summary:\s+((?:"(?:[^"\\]|\\.)*"\s*\+?\s*)+)', block)[1]
			tools.append(
				{
					"name": name[1],
					"title": re.search(r'Title:\s+"([^"]+)"', block)[1],
					"summary": "".join(re.findall(r'"((?:[^"\\]|\\.)*)"', summary)),
					"in": strings(block, "In"),
					"out": strings(block, "Out"),
					"group": groups[re.search(r"Group:\s+(Group\w+)", block)[1]],
				}
			)
	OUT.write_text(json.dumps(tools, indent="\t") + "\n", encoding="utf-8", newline="\n")
	print(f"{len(tools)} tools written to {OUT.relative_to(DESIGN.parent)}")


if __name__ == "__main__":
	main()
