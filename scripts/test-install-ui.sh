#!/usr/bin/env bash
# Offline tests for how install-ui.sh handles a running desktop client. A small
# stand-in program plays the client, and curl serves a local fake release.
set -euo pipefail
umask 077

repository_root=$(cd "$(dirname "$0")/.." && pwd -P)
installer="$repository_root/install-ui.sh"
if [[ $(id -u) -eq 0 ]]; then
    echo "run this test as a regular user" >&2
    exit 2
fi
work=$(mktemp -d "${TMPDIR:-/tmp}/ipgw-install-ui.XXXXXX")
work=$(cd "$work" && pwd -P)
cleanup() {
    local pid
    for pid in $(cat "$work"/*/pids 2>/dev/null || true); do
        kill "$pid" 2>/dev/null || true
    done
    rm -rf "$work"
}
trap cleanup EXIT

platform=linux
archive=ipgw-gui-linux-amd64.tar.gz
if [[ $(uname -s) == Darwin ]]; then
    platform=darwin
    archive=ipgw-gui-darwin-arm64.zip
fi

mkdir -p "$work/src" "$work/old" "$work/new" "$work/release" "$work/bin"
cat >"$work/src/main.go" <<'EOF'
package main

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

var version string

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--help" {
		fmt.Println("  -show\n  -minimized")
		return
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	dir := os.Getenv("IPGW_TEST_DIR")
	write := func(name, text string) {
		file, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			panic(err)
		}
		defer file.Close()
		fmt.Fprintln(file, text)
	}
	write("pids", fmt.Sprint(os.Getpid()))
	write("log", strings.Join(append([]string{"start", version, os.Getenv("IPGW_TEST_MARK")}, os.Args[1:]...), "|"))
	<-stop
	write("log", "stop|"+version)
}
EOF
(cd "$work/src" && GOTOOLCHAIN=local GO111MODULE=off go build -ldflags "-X main.version=old" -o "$work/old/ipgw-gui" main.go)
(cd "$work/src" && GOTOOLCHAIN=local GO111MODULE=off go build -ldflags "-X main.version=new" -o "$work/new/ipgw-gui" main.go)

if [[ $platform == darwin ]]; then
    mkdir -p "$work/new/IPGW-Meta.app/Contents/MacOS"
    mv "$work/new/ipgw-gui" "$work/new/IPGW-Meta.app/Contents/MacOS/ipgw-gui"
    (cd "$work/new" && zip -qr "$work/release/$archive" IPGW-Meta.app)
else
    tar -czf "$work/release/$archive" -C "$work/new" ./ipgw-gui
fi
if command -v sha256sum >/dev/null 2>&1; then
    (cd "$work/release" && sha256sum "$archive" >SHA256SUMS)
else
    (cd "$work/release" && shasum -a 256 "$archive" >SHA256SUMS)
fi

cat >"$work/bin/curl" <<'EOF'
#!/usr/bin/env bash
set -eu
output=
url=
while (($# > 0)); do
    case "$1" in
        -o) output=$2; shift ;;
        https://*) url=$1 ;;
    esac
    shift
done
name=${url##*/}
if [[ $name != SHA256SUMS && -n ${IPGW_TEST_FAIL_DOWNLOAD:-} ]]; then
    exit 22
fi
cp "$IPGW_TEST_RELEASE/$name" "$output"
EOF
# Report a window manager without any client window, as for a tray-only client.
cat >"$work/bin/xprop" <<'EOF'
#!/usr/bin/env bash
if [[ -n ${IPGW_TEST_TRAY:-} ]]; then
    echo '_NET_CLIENT_LIST(WINDOW): window id # '
fi
EOF
cat >"$work/bin/open" <<'EOF'
#!/usr/bin/env bash
[[ $1 == -n && $3 == --args ]] || exit 1
app=$2
shift 3
"$app/Contents/MacOS/ipgw-gui" "$@" >/dev/null 2>&1 </dev/null &
EOF
chmod 700 "$work/bin/"*

# Each case runs in its own directory with its own client.
fail() {
    echo "FAIL $case_name: $1" >&2
    sed 's/^/    /' "$dir/output" "$dir/log" >&2 2>/dev/null || true
    exit 1
}
start_client() {
    mkdir -p "$(dirname "$1")"
    cp "$work/old/ipgw-gui" "$1"
    IPGW_TEST_MARK="kept value" "$@" >/dev/null 2>&1 </dev/null &
    local attempt
    for ((attempt = 0; attempt < 50; attempt++)); do
        if [[ -s $dir/log ]]; then return; fi
        sleep 0.1
    done
    fail "the old client did not start"
}
run_installer() {
    bash "$installer" --version ui-v9.9.9 --bin-dir "$dir/bin" --app-dir "$dir/Applications" "$@" \
        >"$dir/output" 2>&1 </dev/null
}
expect_log() {
    local expected attempt
    expected=$(printf '%s\n' "$@")
    for ((attempt = 0; attempt < 30; attempt++)); do
        if [[ $(cat "$dir/log" 2>/dev/null || true) == "$expected" ]]; then return; fi
        sleep 0.1
    done
    fail "expected client log: $*"
}
expect_output() {
    grep -Fq "$1" "$dir/output" || fail "expected output: $1"
}

old_started='start|old|kept value'
case_restart() {
    if [[ $platform == linux ]]; then
        start_client "$target" --minimized --config "a b.yaml"
        run_installer || fail "the installer failed"
        expect_log "$old_started|--minimized|--config|a b.yaml" 'stop|old' \
            'start|new|kept value|--show|--config|a b.yaml'
    else
        start_client "$target"
        IPGW_TEST_MARK="kept value" run_installer || fail "the installer failed"
        expect_log "$old_started" 'stop|old' 'start|new|kept value|--show'
    fi
    expect_output "Started IPGW-Meta ui-v9.9.9."
}
case_tray() {
    if [[ $platform != linux ]]; then return; fi
    export IPGW_TEST_TRAY=1
    start_client "$target" --show
    run_installer || fail "the installer failed"
    expect_log "$old_started|--show" 'stop|old' 'start|new|kept value|--minimized'
}
case_not_running() {
    run_installer || fail "the installer failed"
    [[ -x $target ]] || fail "the client was not installed"
    sleep 1
    [[ ! -e $dir/log ]] || fail "the client was started"
}
case_launch() {
    run_installer --launch || fail "the installer failed"
    expect_log 'start|new||--show'
}
case_no_launch() {
    start_client "$target"
    run_installer --no-launch || fail "the installer failed"
    expect_output "still running the previous version"
    expect_log "$old_started"
}
case_remote_shell() {
    start_client "$target"
    unset DISPLAY
    SSH_CONNECTION="192.0.2.1 1 192.0.2.2 22" run_installer || fail "the installer failed"
    expect_output "still running the previous version"
    expect_log "$old_started"
}
case_failed_download() {
    start_client "$target"
    if IPGW_TEST_FAIL_DOWNLOAD=1 run_installer; then fail "the installer succeeded"; fi
    expect_log "$old_started"
}
case_other_directory() {
    start_client "$dir/elsewhere/ipgw-gui"
    run_installer || fail "the installer failed"
    sleep 1
    expect_log "$old_started"
}

run_case() {
    case_name=$1
    dir="$work/$case_name"
    mkdir -p "$dir/home"
    target="$dir/bin/ipgw-gui"
    if [[ $platform == darwin ]]; then
        target="$dir/Applications/IPGW-Meta.app/Contents/MacOS/ipgw-gui"
    fi
    export HOME="$dir/home" XDG_DATA_HOME="$dir/home/data" XDG_CONFIG_HOME="$dir/home/config"
    export IPGW_TEST_DIR="$dir" IPGW_TEST_RELEASE="$work/release" PATH="$work/bin:$PATH" DISPLAY=:ipgw-test
    unset WAYLAND_DISPLAY SSH_CONNECTION
    "case_$case_name"
    echo "ok   $case_name"
}

jobs=()
for name in restart tray not_running launch no_launch remote_shell failed_download other_directory; do
    (trap - EXIT; run_case "$name") &
    jobs+=("$!")
done
status=0
for job in "${jobs[@]}"; do
    wait "$job" || status=1
done
exit "$status"
