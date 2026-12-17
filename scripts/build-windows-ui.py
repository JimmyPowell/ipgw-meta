"""Build and inspect the amd64 Windows GUI and WebUI without running either EXE."""

import argparse
from contextlib import contextmanager
import json
import os
from pathlib import Path
import re
import subprocess
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]
PACKAGES = {"gui": ROOT / "desktop", "web": ROOT / "cmd/ipgw-web"}
WINRES = ["go", "run", "github.com/tc-hib/go-winres@v0.3.3"]
SYSO = "rsrc_windows_amd64.syso"


def version_fields(version):
    if version == "dev":
        source = (ROOT / "internal/webui/version.go").read_text(encoding="utf-8")
        match = re.search(r'^const DevUIVersion = "([^"]+)"$', source, re.MULTILINE)
        if not match:
            raise ValueError("DevUIVersion not found")
        label = match[1]
    elif version.startswith("ui-v"):
        label = version.removeprefix("ui-v")
    else:
        raise ValueError("Expected dev or ui-v<version>")

    # Each component in VS_FIXEDFILEINFO is an unsigned 16-bit integer.
    match = re.fullmatch(r"([0-9]+)\.([0-9]+)\.([0-9]+)(?:-[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)*)?", label)
    if not match or any(int(v) > 65535 or str(int(v)) != v for v in match.groups()):
        raise ValueError(f"Invalid Windows UI version: {label}")
    numeric = ".".join(match.groups()) + ".0"
    return numeric, label + "-dev" if version == "dev" else label


def render(package, numeric, label):
    template = (package / "winres/winres.json").read_text(encoding="utf-8")
    return template.replace("__NUMERIC_VERSION__", numeric).replace("__DISPLAY_VERSION__", label)


@contextmanager
def link_resource(package, generated):
    # An exclusive link prevents a second builder from overwriting the object.
    # A stale object can also have a custom name.
    existing = next(package.glob("*.syso"), None)
    if existing:
        raise FileExistsError(f"Unexpected resource object in package: {existing}")
    target = package / SYSO
    os.link(generated, target)
    try:
        yield
    finally:
        if os.path.samestat(generated.stat(), target.lstat()):
            target.unlink()


def verify(extracted, component, numeric, label):
    resources = json.loads((extracted / "winres.json").read_text(encoding="utf-8"))
    version = resources["RT_VERSION"]["#1"]["0409"]
    fixed = version["fixed"]
    info = version["info"]["0409"]
    if (fixed["file_version"], fixed["product_version"]) != (numeric, numeric):
        raise ValueError(f"{component}: incorrect numeric versions")
    if (info["FileVersion"], info["ProductVersion"]) != (label, label):
        raise ValueError(f"{component}: incorrect version strings")
    icon = extracted / resources["RT_GROUP_ICON"]["APP"]["0000"]
    if not icon.is_file() or not icon.stat().st_size:
        raise ValueError(f"{component}: missing application icon")
    if component == "gui":
        manifest = resources["RT_MANIFEST"]["#1"]["0409"]
        if manifest["identity"]["version"] != numeric or manifest["dpi-awareness"] != "per monitor v2":
            raise ValueError("gui: incorrect manifest version or DPI awareness")


def build(component, version, output):
    numeric, label = version_fields(version)
    package = PACKAGES[component]
    ldflags = f"-s -w -X main.version={version}"
    if component == "gui":
        ldflags += " -H windowsgui"

    # Run go-winres on the host, including when cross-compiling from Linux.
    host = os.environ.copy()
    host.pop("GOOS", None)
    host.pop("GOARCH", None)
    windows = dict(host, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0")
    output.mkdir(parents=True, exist_ok=True)
    with TemporaryDirectory(dir=output) as stage:
        exe = Path(stage) / f"ipgw-{component}.exe"
        # Sibling of winres/ so the original relative icon path still works.
        with TemporaryDirectory(dir=package, prefix=".ipgw-winres-") as tmp:
            obj = Path(tmp)
            config = obj / "winres.json"
            config.write_text(render(package, numeric, label), encoding="utf-8")
            subprocess.run([*WINRES, "make", "--in", config, "--out", obj / "rsrc", "--arch", "amd64"],
                           cwd=ROOT, env=host, check=True)
            with link_resource(package, obj / SYSO):
                subprocess.run(["go", "build", "-trimpath", "-ldflags", ldflags, "-o", exe, "."],
                               cwd=package, env=windows, check=True)

        extracted = Path(stage) / "check"
        subprocess.run([*WINRES, "extract", "--dir", extracted, exe], cwd=ROOT, env=host, check=True)
        verify(extracted, component, numeric, label)
        exe.replace(output / exe.name)
        print(f"{exe.name}: {label} ({numeric}) verified")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--component", choices=PACKAGES, help="Default: build both executables")
    parser.add_argument("--version", default="dev", help="dev (default) or a ui-v tag")
    parser.add_argument("--out-dir", required=True, type=Path)
    args = parser.parse_args()
    if not (ROOT / "internal/webui/dist/index.html").is_file():
        parser.error("Missing frontend. Run npm run build from web/ first.")
    for name in [args.component] if args.component else PACKAGES:
        build(name, args.version, args.out_dir.resolve())
