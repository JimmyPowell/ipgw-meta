"""Validate packaged release notes without contacting GitHub or creating a tag."""

import json
import re
import runpy
import unittest
from pathlib import Path

renderer = runpy.run_path(str(Path(__file__).with_name("render-ui-notes.py")))
root = renderer["ROOT"]
source = (root / "internal/webui/version.go").read_text(encoding="utf-8")
notes = (root / "web/src/release-notes.md").read_text(encoding="utf-8")
templates = root / ".github/release-notes"
template = (templates / "ui-release.md.tmpl").read_text(encoding="utf-8")
tag = "ui-v" + re.search(r'const historyIntroVersion = "([^"]+)"', source)[1]
core = re.search(r'const DefaultCoreVersion = "([^"]+)"', source)[1]
changelog = (root / "site/src/content/docs/changelog/ui.md").read_text(encoding="utf-8")
current, previous = re.findall(r"^### (ui-v\S+)$", changelog, re.M)[:2]


class ReleaseNotesTest(unittest.TestCase):
    def test_published_ui_matches_the_demo_and_downloads(self):
        demo = (root / "web/src/demo/releases.ts").read_text(encoding="utf-8")
        self.assertIn(f'export const uiVersion = "{current}"', demo)
        published = changelog.split("### " + current + "\n", 1)[1].split("\n### ", 1)[0]
        published_core = re.search(r'内核[^\n`]*`(v\d+\.\d+\.\d+)`', published)[1]
        self.assertIn(f'export const bundledCoreVersion = "{published_core}"', demo)
        if tag == current:
            self.assertEqual(published_core, core)
        downloads = json.loads((root / "site/src/download-versions.json").read_text(encoding="utf-8"))
        self.assertEqual(downloads["ui"], current)
        self.assertEqual(downloads["docker"], current.removeprefix("ui-v"))
        self.assertIn(f'export const cliVersion = "{downloads["cli"]}"', demo)

    def test_current_ui(self):
        result = renderer["render"](tag, source, notes, template)
        before, body = result.split("<!-- changelog-start -->")
        body, links = body.split("<!-- changelog-end -->")
        self.assertFalse(before.strip())
        self.assertNotIn("__", result)
        self.assertIn(f"/blob/{tag}/", links)
        # Until the signed tags and assets exist the site stays on the comparison base.
        if tag != current:
            self.assertNotIn(f"### {tag}\n", changelog)
        self.assertIn(f"/compare/{previous if tag == current else current}...{tag}", links)
        self.assertNotIn("完整变更", body)
        self.assertLessEqual(len(body), 2000)
        items = re.findall(r"^- \*\*\S+\*\* (.+)$", notes, re.M)
        self.assertTrue(4 <= len(items) <= 6)
        self.assertEqual(re.findall(r"^- (.+)$", body, re.M), items)
        self.assertIn(notes.strip().splitlines()[-1], body)

    def test_invalid_release_is_rejected(self):
        for version, text, layout in (
            ("dev", notes, template),
            ("ui-v0.0.0", notes, template),
            (tag, "", template),
            (tag, notes.replace("内核 `v", "内核 `v9"), template),
            (tag, notes.replace("- **", "- ", 1), template),
            (tag, notes, template.replace("<!-- changelog-start -->", "")),
            (tag, notes, template + "<!-- changelog-end -->"),
            (tag, notes + "<!-- changelog-end -->", template),
        ):
            with self.subTest(version=version), self.assertRaises(ValueError):
                renderer["render"](version, source, text, layout)

    def test_ui_prerelease_ignores_channel_prefix(self):
        workflow = (root / ".github/workflows/release-gui.yml").read_text(encoding="utf-8")
        self.assertIn('if [[ "${GITHUB_REF_NAME#ui-v}" == *-* ]]; then', workflow)

    def test_cli_uses_notes_matching_the_tag(self):
        version = core
        body = (templates / f"{version}.md").read_text(encoding="utf-8")
        self.assertTrue(3 <= len(re.findall(r"^- ", body, re.M)) <= 4)
        self.assertIn(f"/blob/{version}/", body)
        self.assertIn("..." + version, body)
        workflow = (root / ".github/workflows/release.yml").read_text(encoding="utf-8")
        self.assertIn('--notes-file ".github/release-notes/${GITHUB_REF_NAME}.md"', workflow)
        self.assertNotIn("--generate-notes", workflow)
