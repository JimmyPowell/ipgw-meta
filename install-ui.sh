#!/usr/bin/env bash
set -euo pipefail
umask 022

REPO="UnbalancedCat/ipgw-meta"
COMPONENT="gui"
VERSION="${IPGW_UI_VERSION:-}"
BIN_DIR_EXPLICIT=0
if [[ -n "${IPGW_UI_BIN_DIR:-}" ]]; then
  BIN_DIR_EXPLICIT=1
fi
BIN_DIR="${IPGW_UI_BIN_DIR:-$HOME/.local/bin}"
APP_DIR="${IPGW_UI_APP_DIR:-$HOME/Applications}"
UNINSTALL=0
PURGE_UI_DATA=0
INSTALLED_BIN=0
LAUNCH="auto"

usage() {
  cat <<'EOF'
IPGW-Meta GUI / WebUI Installer & Uninstaller (macOS & Linux)

Usage:
  install-ui.sh [--component gui|web|all] [--version ui-vX.Y.Z[-beta.N]]
                [--bin-dir DIR] [--app-dir DIR] [--launch|--no-launch]
  install-ui.sh --uninstall [--component gui|web|all] [--purge-ui-data]

Options:
  --component      gui (default), web, or all
  --version        UI release tag (e.g. ui-v0.1.0-beta.3); defaults to latest ui-v* release
  --bin-dir        Directory for executables (default: ~/.local/bin)
  --app-dir        macOS Applications directory for IPGW-Meta.app (default: ~/Applications)
  --launch         Open the desktop client after installing, even if it was not running
  --no-launch      Never start or restart the desktop client
                   (default: restart it only if it was running in this desktop session)
  --uninstall      Uninstall installed GUI/WebUI binaries, shortcuts, and autostart entries
  --purge-ui-data  With --uninstall: also remove webui-state.json & logs (preserves config.yaml & keyring)
  --help           Show this help message
EOF
}

require_arg() {
  if (($# < 2)) || [[ -z "${2:-}" ]]; then
    echo "Option $1 requires a value" >&2
    exit 2
  fi
}

while (($# > 0)); do
  case "$1" in
    --component)
      require_arg "$@"
      COMPONENT="$2"
      shift 2
      ;;
    --version)
      require_arg "$@"
      VERSION="$2"
      shift 2
      ;;
    --bin-dir)
      require_arg "$@"
      BIN_DIR="$2"
      BIN_DIR_EXPLICIT=1
      shift 2
      ;;
    --app-dir)
      require_arg "$@"
      APP_DIR="$2"
      shift 2
      ;;
    --launch)
      LAUNCH="always"
      shift
      ;;
    --no-launch)
      LAUNCH="never"
      shift
      ;;
    --uninstall)
      UNINSTALL=1
      shift
      ;;
    --purge-ui-data)
      PURGE_UI_DATA=1
      shift
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

case "$COMPONENT" in
  gui|web|all) ;;
  *)
    echo "Invalid --component '$COMPONENT' (expected: gui, web, or all)" >&2
    exit 2
    ;;
esac

OS_RAW="$(uname -s)"
ARCH_RAW="$(uname -m)"
case "$OS_RAW" in
  Darwin) GOOS="darwin" ;;
  Linux)  GOOS="linux" ;;
  *)
    echo "Unsupported OS: $OS_RAW" >&2
    exit 2
    ;;
esac

run_privileged() {
  if [[ "${EUID:-$(id -u)}" -eq 0 ]]; then
    "$@"
  elif command -v sudo >/dev/null 2>&1; then
    sudo "$@"
  else
    echo "Root privileges (or sudo) are required to run: $*" >&2
    echo "Re-run as root, install sudo, or pass --bin-dir ~/.local/bin to use the user-level tarball." >&2
    exit 1
  fi
}

if ((UNINSTALL == 1)); then
  echo "Uninstalling IPGW-Meta UI (component: ${COMPONENT})..."
  if [[ "$COMPONENT" == "gui" || "$COMPONENT" == "all" ]]; then
    pkill -x ipgw-gui >/dev/null 2>&1 || true
    if [[ "$GOOS" == "darwin" ]]; then
      rm -rf "${APP_DIR}/IPGW-Meta.app"
      rm -f "$HOME/Library/LaunchAgents/io.github.unbalancedcat.ipgw-meta.plist"
      echo "Removed ${APP_DIR}/IPGW-Meta.app and LaunchAgent."
    else
      DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
      CFG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
      if command -v dpkg >/dev/null 2>&1 && dpkg -s ipgw-gui >/dev/null 2>&1; then
        run_privileged env DEBIAN_FRONTEND=noninteractive apt-get remove -y ipgw-gui
        echo "Removed ipgw-gui Debian package."
      fi
      rm -f "${BIN_DIR}/ipgw-gui" "${BIN_DIR}/ipgw-gui.old"
      rm -f "${DATA_HOME}/applications/ipgw-meta.desktop"
      rm -f "${DATA_HOME}/icons/hicolor/256x256/apps/ipgw-meta.png"
      rm -f "${CFG_HOME}/autostart/ipgw-meta.desktop"
      if command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database "${DATA_HOME}/applications" >/dev/null 2>&1 || true
      fi
      echo "Removed user-level ipgw-gui files, desktop entry, icon, and autostart."
    fi
  fi
  if [[ "$COMPONENT" == "web" || "$COMPONENT" == "all" ]]; then
    pkill -x ipgw-web >/dev/null 2>&1 || true
    rm -f "${BIN_DIR}/ipgw-web" "${BIN_DIR}/ipgw-web.old"
    echo "Removed ${BIN_DIR}/ipgw-web."
  fi
  if ((PURGE_UI_DATA == 1)); then
    if [[ "$GOOS" == "darwin" ]]; then
      CFG_DIR="$HOME/Library/Application Support/ipgw-meta"
    else
      CFG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/ipgw-meta"
    fi
    rm -f "${CFG_DIR}/webui-state.json"
    rm -rf "${CFG_DIR}/logs"
    echo "Purged webui-state.json and logs (shared config.yaml & system keyring preserved)."
  else
    echo "Preserved user configuration (config.yaml, webui-state.json, logs, and system keyring)."
  fi
  echo "IPGW-Meta UI uninstall complete."
  exit 0
fi

for cmd in curl tar; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "Required command not found: $cmd" >&2
    exit 2
  fi
done

case "$ARCH_RAW" in
  x86_64|amd64)  GOARCH="amd64" ;;
  arm64|aarch64) GOARCH="arm64" ;;
  *)
    echo "Unsupported architecture: $ARCH_RAW" >&2
    exit 2
    ;;
esac

if [[ -z "$VERSION" ]]; then
  echo "Resolving latest IPGW-Meta UI release (ui-v*)..."
  RELEASES_JSON="$(curl -fsSL --proto '=https' --tlsv1.2 \
    -H "Accept: application/vnd.github+json" \
    "https://api.github.com/repos/${REPO}/releases?per_page=30")"
  # Avoid `head -n 1` closing the pipe early under `set -o pipefail` (SIGPIPE 141 on large JSON).
  VERSION="$(printf '%s\n' "$RELEASES_JSON" | grep -Eo '"tag_name"[[:space:]]*:[[:space:]]*"ui-v[^"]+"' | sed -E 's/.*"([^"]+)"/\1/' | sed -n '1p' || true)"
  if [[ -z "$VERSION" ]]; then
    echo "Failed to resolve latest ui-v* release. Pass --version explicitly." >&2
    exit 1
  fi
fi

if [[ ! "$VERSION" =~ ^ui-v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.]+)?$ ]]; then
  echo "Invalid UI release tag: $VERSION (expected ui-vX.Y.Z)" >&2
  exit 2
fi

BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
TMP_DIR="$(mktemp -d 2>/dev/null || mktemp -d -t ipgw-ui)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "Downloading SHA256SUMS for ${VERSION}..."
curl -fsSL --proto '=https' --tlsv1.2 "${BASE_URL}/SHA256SUMS" -o "${TMP_DIR}/SHA256SUMS"

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    echo "Neither sha256sum nor shasum found" >&2
    exit 2
  fi
}

has_checksum_asset() {
  local archive="$1"
  [[ -n "$(awk -v f="$archive" '$2 == f || $2 == "*" f {print $1; exit}' "${TMP_DIR}/SHA256SUMS")" ]]
}

download_and_verify() {
  local archive="$1"
  local dest="${TMP_DIR}/${archive}"
  local expected
  expected="$(awk -v f="$archive" '$2 == f || $2 == "*" f {print $1; exit}' "${TMP_DIR}/SHA256SUMS")"
  if [[ -z "$expected" ]]; then
    echo "Archive '${archive}' not found in SHA256SUMS for ${VERSION}" >&2
    exit 1
  fi
  echo "Downloading ${archive}..."
  curl -fL --proto '=https' --tlsv1.2 --progress-bar "${BASE_URL}/${archive}" -o "$dest"
  local actual
  actual="$(sha256_file "$dest")"
  if [[ "$actual" != "$expected" ]]; then
    echo "SHA256 mismatch for ${archive}: expected ${expected}, got ${actual}" >&2
    exit 1
  fi
  echo "Verified SHA256 for ${archive}."
}

# State of the desktop client before the update. The old client keeps running
# until the new version is in place, so a failed or canceled update leaves it usable.
GUI_PIDS=()
GUI_ENV=()
GUI_ARGS=()
GUI_WINDOW="--show"
GUI_DIR="$HOME"

is_gui_process() {
  if [[ "$GOOS" == "darwin" ]]; then
    [[ "$(ps -o comm= -p "$1" 2>/dev/null)" == */ipgw-gui ]]
  else
    [[ "$(cat "/proc/$1/comm" 2>/dev/null)" == "ipgw-gui" ]]
  fi
}

# Read one variable from the environment of the running client.
gui_env_value() {
  local entry
  for entry in ${GUI_ENV[@]+"${GUI_ENV[@]}"}; do
    if [[ "$entry" == "$1="* ]]; then
      printf '%s' "${entry#*=}"
      return
    fi
  done
}

# Tray-only clients have no managed window. Only X11 can answer this. Otherwise
# assume the window was open, because the user is running the update by hand.
gui_window_open() {
  local pid="$1" display clients id
  display="$(gui_env_value DISPLAY)"
  if [[ -z "$display" || -n "$(gui_env_value WAYLAND_DISPLAY)" ]] || ! command -v xprop >/dev/null 2>&1; then
    return 0
  fi
  clients="$(xprop -display "$display" -root _NET_CLIENT_LIST 2>/dev/null || true)"
  if [[ "$clients" != "_NET_CLIENT_LIST(WINDOW)"* ]]; then
    return 0
  fi
  for id in $(printf '%s\n' "$clients" | grep -Eo '0x[0-9a-fA-F]+' || true); do
    if [[ "$(xprop -display "$display" -id "$id" _NET_WM_PID 2>/dev/null || true)" == *" = $pid" ]]; then
      return 0
    fi
  done
  return 1
}

# Remember clients of this user that run from one of the given paths. Other
# users and copies in other directories are left alone.
remember_running_gui() {
  local pid path target entry skip=0
  if [[ "${EUID:-$(id -u)}" -eq 0 ]]; then
    return 0
  fi
  for pid in $(pgrep -u "$(id -u)" -x ipgw-gui 2>/dev/null || true); do
    if [[ "$GOOS" == "darwin" ]]; then
      path="$(ps -o comm= -p "$pid" 2>/dev/null || true)"
    else
      path="$(readlink "/proc/$pid/exe" 2>/dev/null || true)"
      path="${path% (deleted)}"
    fi
    for target in "$@"; do
      if [[ "$GOOS" == "linux" ]]; then
        target="$(readlink -f "$target" 2>/dev/null || printf '%s' "$target")"
      fi
      if [[ -n "$path" && "$path" == "$target" ]]; then
        GUI_PIDS+=("$pid")
        break
      fi
    done
  done
  if ((${#GUI_PIDS[@]} == 0)) || [[ "$GOOS" != "linux" ]]; then
    return 0
  fi

  # Reuse the client's own environment, directory and options, not the terminal's.
  pid="${GUI_PIDS[0]}"
  GUI_DIR="$(readlink "/proc/$pid/cwd" 2>/dev/null || printf '%s' "$HOME")"
  while IFS= read -r -d '' entry; do
    GUI_ENV+=("$entry")
  done < <(cat "/proc/$pid/environ" 2>/dev/null || true)
  while IFS= read -r -d '' entry; do
    case "$skip:$entry" in
      1:*) skip=0 ;;
      0:-show|0:--show|0:-show=*|0:--show=*|0:-minimized|0:--minimized|0:-minimized=*|0:--minimized=*) ;;
      0:-wait-pid|0:--wait-pid) skip=1 ;;
      0:-wait-pid=*|0:--wait-pid=*) ;;
      *) GUI_ARGS+=("$entry") ;;
    esac
  done < <(tail -z -n +2 "/proc/$pid/cmdline" 2>/dev/null || true)
  if ! gui_window_open "$pid"; then
    GUI_WINDOW="--minimized"
  fi
}

# The client may run on the desktop while this script runs over SSH.
in_gui_session() {
  local name value
  if [[ "$GOOS" == "darwin" ]]; then
    [[ -z "${SSH_CONNECTION:-}" ]]
    return
  fi
  for name in WAYLAND_DISPLAY DISPLAY; do
    value="${!name:-}"
    if [[ -n "$value" ]] && { ((${#GUI_ENV[@]} == 0)) || [[ "$value" == "$(gui_env_value "$name")" ]]; }; then
      return 0
    fi
  done
  return 1
}

# Switch to the client's environment. Exporting keeps the values out of the
# command line, which other users can read.
use_gui_env() {
  local entry
  if ((${#GUI_ENV[@]} == 0)); then
    return 0
  fi
  for entry in $(compgen -e); do
    unset "$entry" 2>/dev/null || true
  done
  for entry in "${GUI_ENV[@]}"; do
    # Startup tokens belong to the previous launch.
    case "$entry" in DESKTOP_STARTUP_ID=*|XDG_ACTIVATION_TOKEN=*) continue ;; esac
    if [[ "${entry%%=*}" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then
      export "${entry?}" 2>/dev/null || true
    fi
  done
}

start_gui() {
  local program="$1" help_text attempt
  local command=("$program")
  if [[ "$GOOS" == "darwin" ]]; then
    open -n "$program" --args "$GUI_WINDOW"
    return
  fi
  # Older releases selected with --version may not know these options.
  help_text="$("$program" --help 2>&1 || true)"
  if [[ "$help_text" == *"-${GUI_WINDOW#--}"* ]]; then
    command+=("$GUI_WINDOW")
  fi
  command+=(${GUI_ARGS[@]+"${GUI_ARGS[@]}"})
  # A new session keeps the client running after the terminal closes.
  if command -v setsid >/dev/null 2>&1; then
    command=("$(command -v setsid)" "${command[@]}")
  fi
  command=("$(command -v nohup)" "${command[@]}")
  (use_gui_env && { cd "$GUI_DIR" || cd "$HOME"; } && exec "${command[@]}") </dev/null >/dev/null 2>&1 &
  local child=$!
  for ((attempt = 0; attempt < 15; attempt++)); do
    sleep 0.2
    kill -0 "$child" 2>/dev/null || return 1
  done
}

# Replace the remembered client with the installed version. Problems here do
# not undo a completed installation, so they are reported without failing.
restart_gui() {
  local program="$1" pid attempt
  local running=()
  for pid in ${GUI_PIDS[@]+"${GUI_PIDS[@]}"}; do
    if is_gui_process "$pid"; then
      running+=("$pid")
    fi
  done
  if [[ "${EUID:-$(id -u)}" -eq 0 ]]; then
    if [[ "$LAUNCH" == "always" ]] || pgrep -x ipgw-gui >/dev/null 2>&1; then
      echo "The desktop client is not started as root. Open or restart it as the desktop user to use ${VERSION}."
    fi
    return 0
  fi
  if ((${#running[@]} == 0)) && [[ "$LAUNCH" != "always" ]]; then
    return 0
  fi
  if [[ "$LAUNCH" == "never" ]] || { [[ "$LAUNCH" == "auto" ]] && ! in_gui_session; }; then
    echo "IPGW-Meta is still running the previous version. Quit and reopen it on the desktop to use ${VERSION}."
    return 0
  fi
  if ((${#running[@]} == 0)) && ! in_gui_session; then
    echo "No desktop session found, so IPGW-Meta was not started. Open it from the desktop."
    return 0
  fi

  if ((${#running[@]} > 0)); then
    echo "Restarting IPGW-Meta..."
    kill -TERM "${running[@]}" 2>/dev/null || true
    for ((attempt = 0; attempt < 50; attempt++)); do
      pid=""
      for pid in "${running[@]}"; do
        if is_gui_process "$pid"; then break; fi
        pid=""
      done
      if [[ -z "$pid" ]]; then break; fi
      sleep 0.2
    done
    if [[ -n "$pid" ]]; then
      echo "The previous version has not exited. Quit it from the tray menu, then reopen IPGW-Meta." >&2
      return 0
    fi
  fi
  if start_gui "$program"; then
    echo "Started IPGW-Meta ${VERSION}."
  else
    echo "IPGW-Meta was installed but could not be started. Open it from the application menu." >&2
  fi
}

install_gui() {
  if [[ "$GOOS" == "darwin" ]]; then
    if [[ "$GOARCH" != "arm64" ]]; then
      echo "macOS Desktop GUI prebuilt package currently targets arm64 (Apple Silicon)." >&2
      exit 1
    fi
    if ! command -v unzip >/dev/null 2>&1; then
      echo "unzip is required on macOS" >&2
      exit 2
    fi
    local archive="ipgw-gui-darwin-arm64.zip"
    remember_running_gui "${APP_DIR}/IPGW-Meta.app/Contents/MacOS/ipgw-gui"
    download_and_verify "$archive"
    mkdir -p "$TMP_DIR/gui" "$APP_DIR"
    unzip -qo "${TMP_DIR}/${archive}" -d "$TMP_DIR/gui"
    rm -rf "${APP_DIR}/IPGW-Meta.app"
    mv "$TMP_DIR/gui/IPGW-Meta.app" "${APP_DIR}/IPGW-Meta.app"
    if command -v xattr >/dev/null 2>&1; then
      xattr -dr com.apple.quarantine "${APP_DIR}/IPGW-Meta.app" >/dev/null 2>&1 || true
    fi
    echo "Installed IPGW-Meta.app to ${APP_DIR}/IPGW-Meta.app"
    echo "Launch with: open \"${APP_DIR}/IPGW-Meta.app\""
    restart_gui "${APP_DIR}/IPGW-Meta.app"
  else
    if [[ "$GOARCH" != "amd64" ]]; then
      echo "Linux Desktop GUI prebuilt package currently targets amd64." >&2
      exit 1
    fi
    local data_home="${XDG_DATA_HOME:-$HOME/.local/share}"
    local cfg_home="${XDG_CONFIG_HOME:-$HOME/.config}"
    local deb_archive="ipgw-gui-linux-amd64.deb"

    if command -v dpkg >/dev/null 2>&1 && command -v apt-get >/dev/null 2>&1 && \
       ((BIN_DIR_EXPLICIT == 0)) && has_checksum_asset "$deb_archive"; then
      # A user-level copy counts as well because the package replaces it below.
      remember_running_gui /usr/bin/ipgw-gui "${BIN_DIR}/ipgw-gui"
      download_and_verify "$deb_archive"
      echo "Installing ${deb_archive} via apt-get (includes runtime dependencies & AppArmor profile)..."
      run_privileged env DEBIAN_FRONTEND=noninteractive apt-get install -y "${TMP_DIR}/${deb_archive}"

      # Remove stale user-level install/desktop entry that would shadow /usr/share/applications/ipgw-meta.desktop.
      local cleaned_legacy=0
      if [[ -e "${BIN_DIR}/ipgw-gui" || -e "${BIN_DIR}/ipgw-gui.old" ]]; then
        rm -f "${BIN_DIR}/ipgw-gui" "${BIN_DIR}/ipgw-gui.old"
        cleaned_legacy=1
      fi
      if [[ -e "${data_home}/applications/ipgw-meta.desktop" ]]; then
        rm -f "${data_home}/applications/ipgw-meta.desktop"
        cleaned_legacy=1
      fi
      if [[ -e "${data_home}/icons/hicolor/256x256/apps/ipgw-meta.png" ]]; then
        rm -f "${data_home}/icons/hicolor/256x256/apps/ipgw-meta.png"
        cleaned_legacy=1
      fi
      if ((cleaned_legacy == 1)); then
        if command -v update-desktop-database >/dev/null 2>&1; then
          update-desktop-database "${data_home}/applications" >/dev/null 2>&1 || true
        fi
        if command -v gtk-update-icon-cache >/dev/null 2>&1; then
          gtk-update-icon-cache -f -t "${data_home}/icons/hicolor" >/dev/null 2>&1 || true
        fi
        echo "Cleaned up legacy user-level ipgw-gui files & desktop entry so the system package is used."
      fi

      local autostart_file="${cfg_home}/autostart/ipgw-meta.desktop"
      if [[ -f "$autostart_file" ]] && grep -Eq '^Exec=.*ipgw-gui' "$autostart_file" && \
         ! grep -Eq '^Exec="?/usr/bin/ipgw-gui"?([[:space:]]|$)' "$autostart_file"; then
        awk 'BEGIN{OFS="="} /^Exec=/{print "Exec", "\"/usr/bin/ipgw-gui\""; next} {print}' \
          "$autostart_file" > "${TMP_DIR}/autostart.desktop"
        install -m 0644 "${TMP_DIR}/autostart.desktop" "$autostart_file"
        echo "Updated autostart entry ${autostart_file} to launch /usr/bin/ipgw-gui."
      fi
      echo "Installed ipgw-gui package to /usr/bin/ipgw-gui (with desktop entry, icon & AppArmor profile)."
      restart_gui /usr/bin/ipgw-gui
    else
      local archive="ipgw-gui-linux-amd64.tar.gz"
      remember_running_gui "${BIN_DIR}/ipgw-gui"
      download_and_verify "$archive"
      mkdir -p "$TMP_DIR/gui" "$BIN_DIR" \
        "${data_home}/applications" \
        "${data_home}/icons/hicolor/256x256/apps"
      tar -xzf "${TMP_DIR}/${archive}" -C "$TMP_DIR/gui"
      install -m 0755 "$TMP_DIR/gui/ipgw-gui" "${BIN_DIR}/ipgw-gui"
      if [[ -f "$TMP_DIR/gui/ipgw-meta.png" ]]; then
        install -m 0644 "$TMP_DIR/gui/ipgw-meta.png" "${data_home}/icons/hicolor/256x256/apps/ipgw-meta.png"
      fi
      if [[ -f "$TMP_DIR/gui/ipgw-meta.desktop" ]]; then
        tr -d '\r' < "$TMP_DIR/gui/ipgw-meta.desktop" \
          | awk -v exec_bin="${BIN_DIR}/ipgw-gui" 'BEGIN{OFS="="} /^Exec=/{print "Exec", exec_bin; next} {print}' \
          > "${data_home}/applications/ipgw-meta.desktop"
        chmod 0644 "${data_home}/applications/ipgw-meta.desktop"
      fi
      if command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database "${data_home}/applications" >/dev/null 2>&1 || true
      fi
      if command -v gtk-update-icon-cache >/dev/null 2>&1; then
        gtk-update-icon-cache -f -t "${data_home}/icons/hicolor" >/dev/null 2>&1 || true
      fi
      INSTALLED_BIN=1
      echo "Installed ipgw-gui to ${BIN_DIR}/ipgw-gui (with desktop entry & icon)"
      if [[ -r /proc/sys/kernel/apparmor_restrict_unprivileged_userns ]] && \
         [[ "$(cat /proc/sys/kernel/apparmor_restrict_unprivileged_userns 2>/dev/null || true)" == "1" ]]; then
        echo ""
        echo "Warning: AppArmor unprivileged userns restriction is enabled on this system (Ubuntu 24.04+)." >&2
        echo "User-level binaries under ${BIN_DIR} may fail to start WebKitGTK's bwrap sandbox." >&2
        echo "Re-run install-ui.sh without --bin-dir to install the .deb package with an AppArmor profile." >&2
      fi
      restart_gui "${BIN_DIR}/ipgw-gui"
    fi
  fi
}

install_web() {
  local archive="ipgw-web-${GOOS}-${GOARCH}.tar.gz"
  download_and_verify "$archive"
  mkdir -p "$TMP_DIR/web" "$BIN_DIR"
  tar -xzf "${TMP_DIR}/${archive}" -C "$TMP_DIR/web"
  install -m 0755 "$TMP_DIR/web/ipgw-web" "${BIN_DIR}/ipgw-web"
  echo "Installed ipgw-web to ${BIN_DIR}/ipgw-web"
}

if [[ "$COMPONENT" == "gui" || "$COMPONENT" == "all" ]]; then
  install_gui
fi
if [[ "$COMPONENT" == "web" || "$COMPONENT" == "all" ]]; then
  install_web
  INSTALLED_BIN=1
fi

if ((INSTALLED_BIN == 1)); then
  case ":${PATH}:" in
    *":${BIN_DIR}:"*) ;;
    *)
      echo ""
      echo "Tip: add ${BIN_DIR} to your PATH to run installed commands directly:"
      echo "  export PATH=\"${BIN_DIR}:\$PATH\""
      ;;
  esac
fi
