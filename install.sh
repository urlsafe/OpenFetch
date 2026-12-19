#!/bin/sh
# OpenFetch installer: builds the binary and installs user-level assets.
# Usage: ./install.sh [--uninstall]
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
BIN_DIR="${BIN_DIR:-$HOME/.local/bin}"
BIN="$BIN_DIR/openfetch"
CFG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/openfetch"
DATA_DIR="${XDG_DATA_HOME:-$HOME/.local/share}"
APP_DIR="$DATA_DIR/openfetch"
DESKTOP_DIR="$DATA_DIR/applications"
ICON_DIR="$DATA_DIR/icons/hicolor/256x256/apps"
MAN_DIR="${MAN_DIR:-$DATA_DIR/man/man1}"
BASH_COMP_DIR="$DATA_DIR/bash-completion/completions"
FISH_COMP_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/fish/completions"

copy_missing() {
  # copy_missing SRC DST: copies only if DST does not exist yet.
  src="$1"; dst="$2"
  if [ -e "$dst" ]; then
    return 0
  fi
  mkdir -p "$(dirname -- "$dst")"
  cp -R "$src" "$dst"
}

install_files() {
  echo "==> Building OpenFetch"
  mkdir -p "$ROOT/bin"
  (cd "$ROOT" && go build -trimpath -ldflags "-s -w" -o bin/openfetch .)

  echo "==> Installing binary to $BIN"
  mkdir -p "$BIN_DIR"
  install -m 0755 "$ROOT/bin/openfetch" "$BIN"

  echo "==> Installing themes, plugins and demo media into $CFG_DIR"
  mkdir -p "$CFG_DIR/themes" "$CFG_DIR/plugins" "$APP_DIR/demo"
  for f in "$ROOT"/themes/*.json; do
    [ -f "$f" ] || continue
    copy_missing "$f" "$CFG_DIR/themes/$(basename -- "$f")"
  done
  for d in "$ROOT"/plugins/*/; do
    [ -d "$d" ] || continue
    name=$(basename -- "$d")
    mkdir -p "$CFG_DIR/plugins/$name"
    for f in "$d"*; do
      [ -f "$f" ] || continue
      copy_missing "$f" "$CFG_DIR/plugins/$name/$(basename -- "$f")"
    done
    chmod +x "$CFG_DIR/plugins/$name"/*.sh 2>/dev/null || true
  done
  for f in "$ROOT"/assets/demo/*; do
    [ -f "$f" ] || continue
    copy_missing "$f" "$APP_DIR/demo/$(basename -- "$f")"
  done

  echo "==> Installing icon, desktop entry, man page and completions"
  mkdir -p "$DESKTOP_DIR" "$ICON_DIR" "$MAN_DIR"
  install -m 0644 "$ROOT/packaging/openfetch.png" "$ICON_DIR/openfetch.png"
  install -m 0644 "$ROOT/packaging/openfetch.1" "$MAN_DIR/openfetch.1"
  sed "s|@EXEC@|$BIN|g" "$ROOT/packaging/openfetch.desktop" > "$DESKTOP_DIR/openfetch.desktop"
  chmod 0644 "$DESKTOP_DIR/openfetch.desktop"
  copy_missing "$ROOT/completions/openfetch.bash" "$BASH_COMP_DIR/openfetch"
  copy_missing "$ROOT/completions/openfetch.fish" "$FISH_COMP_DIR/openfetch.fish"

  # Refresh desktop / man caches when the tools are available (never fatal).
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$DESKTOP_DIR" >/dev/null 2>&1 || true
  fi
  if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -q -t "$DATA_DIR/icons/hicolor" >/dev/null 2>&1 || true
  fi
  if command -v mandb >/dev/null 2>&1; then
    mandb -q "$MAN_DIR" >/dev/null 2>&1 || true
  fi

  echo
  echo "OpenFetch installed!"
  echo "  binary : $BIN"
  echo "  config : $CFG_DIR"
  echo "  demo   : $APP_DIR/demo"
  echo "  desktop: $DESKTOP_DIR/openfetch.desktop"
  echo
  case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *) echo "Note: $BIN_DIR is not in your PATH yet. Add it with:"
       echo "  export PATH=\"$BIN_DIR:\$PATH\"" ;;
  esac
  echo "Run 'openfetch' to start. Try: openfetch --image $APP_DIR/demo/aurora.jpg --zen"
}

uninstall_files() {
  echo "==> Removing OpenFetch ($BIN)"
  rm -f "$BIN"
  rm -f "$DESKTOP_DIR/openfetch.desktop" "$ICON_DIR/openfetch.png" "$MAN_DIR/openfetch.1"
  rm -f "$BASH_COMP_DIR/openfetch" "$FISH_COMP_DIR/openfetch.fish"
  rm -rf "$APP_DIR"
  echo "Removed binary, desktop entry, icon, man page, completions and demo media."
  echo "Your settings and plugins in $CFG_DIR were kept; delete them manually if desired."
}

case "${1:-}" in
  --uninstall|-u)
    uninstall_files
    ;;
  --help|-h)
    echo "Usage: ./install.sh [--uninstall]"
    echo "Environment: BIN_DIR, XDG_CONFIG_HOME, XDG_DATA_HOME, MAN_DIR"
    ;;
  "")
    install_files
    ;;
  *)
    echo "Unknown option: $1 (try --help)" >&2
    exit 2
    ;;
esac
