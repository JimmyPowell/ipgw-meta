"""Render the short, offline UI changelog for GitHub Releases."""
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
BLOCK = "<!-- changelog-start -->\n__BUNDLED_NOTES__\n<!-- changelog-end -->"
HEADINGS = {"新增": "✨ 新增", "改进": "🚀 改进", "修复": "🐛 修复"}


def render(tag, source, notes, template):
    target = re.search(r'^const historyIntroVersion = "([^"]+)"', source, re.M)
    core = re.search(r'^const DefaultCoreVersion = "([^"]+)"', source, re.M)
    if not target or tag != "ui-v" + target[1]:
        raise ValueError("UI release tag mismatch")
    if BLOCK not in template or any(
        template.count(marker) != 1 or marker in notes for marker in BLOCK.splitlines()
    ):
        raise ValueError("Invalid UI release note delimiters")

    items, _, footer = notes.strip().partition("\n\n")
    if not core or not footer.startswith(f"内核 `{core[1]}`") or "\n" in footer:
        raise ValueError("Bundled protocol version mismatch")
    groups = {}
    for line in items.splitlines():
        match = re.fullmatch(r"- \*\*(新增|改进|修复)\*\* (\S.*)", line)
        if not match:
            raise ValueError("Expected a tagged release note")
        groups.setdefault(match[1], []).append("- " + match[2])
    if not groups:
        raise ValueError("Missing UI release notes")
    sections = ["### " + HEADINGS[label] + "\n\n" + "\n".join(rows)
                for label, rows in groups.items()]
    body = "\n\n".join([*sections, footer])
    return template.replace("__TAG__", tag).replace("__BUNDLED_NOTES__", body)


if __name__ == "__main__":
    try:
        result = render(
            sys.argv[1],
            (ROOT / "internal/webui/version.go").read_text(encoding="utf-8"),
            (ROOT / "web/src/release-notes.md").read_text(encoding="utf-8"),
            (ROOT / ".github/release-notes/ui-release.md.tmpl").read_text(encoding="utf-8"),
        )
    except ValueError as error:
        raise SystemExit(str(error)) from error
    print(result, end="")
