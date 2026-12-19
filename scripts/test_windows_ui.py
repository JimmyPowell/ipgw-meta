"""Offline regressions for the shared Windows packaging helper."""

import json
from pathlib import Path
import re
import runpy
from tempfile import TemporaryDirectory
import unittest

helper = runpy.run_path(str(Path(__file__).with_name("build-windows-ui.py")))


class VersionTest(unittest.TestCase):
    def test_build_channels(self):
        fields = helper["version_fields"]
        source = (helper["ROOT"] / "internal/webui/version.go").read_text(encoding="utf-8")
        dev = re.search(r'const DevUIVersion = "([^"]+)"', source)[1]
        self.assertEqual(fields("dev"), (dev.split("-")[0] + ".0", dev + "-dev"))
        self.assertEqual(fields("ui-v0.2.1-beta"), ("0.2.1.0", "0.2.1-beta"))
        self.assertEqual(fields("ui-v1.12.65535"), ("1.12.65535.0", "1.12.65535"))

    def test_invalid_or_ambiguous_versions(self):
        for tag in ("", "123/merge", "v1.9.5", "ui-v1.2", "ui-v1.2.03",
                    "ui-v1.2.3.4", "ui-v65536.0.0", "ui-v1.2.3-beta -H windowsgui"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                helper["version_fields"](tag)

    def test_embedded_resources(self):
        numeric, label = "0.2.1.0", "0.2.1-beta"
        for name, package in helper["PACKAGES"].items():
            with self.subTest(name=name), TemporaryDirectory() as tmp:
                folder = Path(tmp)
                # go-winres extract keys RT_VERSION by its string table's language.
                resources = json.loads(helper["render"](package, numeric, label))
                versions = resources["RT_VERSION"]["#1"]
                versions["0409"] = versions.pop("0000")
                icon = resources["RT_GROUP_ICON"]["APP"]["0000"][0]
                self.assertTrue((package / "winres" / icon).is_file())
                resources["RT_GROUP_ICON"]["APP"]["0000"] = "app.ico"
                (folder / "app.ico").write_bytes(b"icon")

                def check():
                    (folder / "winres.json").write_text(json.dumps(resources), encoding="utf-8")
                    helper["verify"](folder, name, numeric, label)

                check()
                fields = versions["0409"]
                for block, key in [(fields["fixed"], "file_version"),
                                   (fields["fixed"], "product_version"),
                                   (fields["info"]["0409"], "FileVersion"),
                                   (fields["info"]["0409"], "ProductVersion")]:
                    original = block[key]
                    block[key] = "old"
                    with self.assertRaises(ValueError):
                        check()
                    block[key] = original
                if name == "gui":
                    manifest = resources["RT_MANIFEST"]["#1"]["0409"]
                    manifest["identity"]["version"] = "old"
                    with self.assertRaises(ValueError):
                        check()
                    manifest["identity"]["version"] = numeric
                    manifest["dpi-awareness"] = "unaware"
                    with self.assertRaises(ValueError):
                        check()
                    manifest["dpi-awareness"] = "per monitor v2"
                (folder / "app.ico").unlink()
                with self.assertRaises(ValueError):
                    check()


class ObjectTest(unittest.TestCase):
    def test_failure_and_foreign_objects(self):
        with TemporaryDirectory() as tmp:
            package = Path(tmp)
            generated = package / "resource"
            generated.write_bytes(b"new")
            target = package / helper["SYSO"]
            link = helper["link_resource"]

            with self.assertRaisesRegex(RuntimeError, "failed"):
                with link(package, generated):
                    self.assertEqual(target.read_bytes(), b"new")
                    raise RuntimeError("failed")
            self.assertFalse(target.exists())

            with link(package, generated):
                with self.assertRaises(FileExistsError), link(package, generated):
                    self.fail("parallel build reused another build's resource")
                target.unlink()
                target.write_bytes(b"foreign")
            self.assertEqual(target.read_bytes(), b"foreign")
            with self.assertRaises(FileExistsError), link(package, generated):
                self.fail("stale object was reused")
            self.assertEqual(target.read_bytes(), b"foreign")
