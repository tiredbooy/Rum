#!/bin/sh
# Install Rum.
# curl -fsSL https://raw.githubusercontent.com/tiredbooy/Rum/master/install.sh | sh
set -eu

repo="${RUM_REPO:-tiredbooy/Rum}"
version="${RUM_VERSION:-latest}"
prefix="${RUM_PREFIX:-$HOME/.local}"
from_source=0
want_cli=0
want_desktop=0
chose=0

while [ $# -gt 0 ]; do
  case "$1" in
    --from-source) from_source=1 ;;
    --prefix) prefix="$2"; shift ;;
    --version) version="$2"; shift ;;
    --cli) want_cli=1; chose=1 ;;
    --desktop) want_desktop=1; chose=1 ;;
    -h|--help)
      echo "Usage: install.sh [--from-source] [--prefix DIR] [--version TAG] [--cli] [--desktop]"
      echo "With no mode flag, installs the window and the rum command."
      exit 0
      ;;
    *) echo "unknown argument: $1" >&2; exit 1 ;;
  esac
  shift
done

if [ "$chose" -eq 0 ]; then
  want_cli=1
  want_desktop=1
fi

say() { printf '%s\n' "$*"; }
die() { printf 'rum install: %s\n' "$*" >&2; exit 1; }

need() {
  command -v "$1" >/dev/null 2>&1 || die "missing $1. $2"
}

retry() {
  n=0
  while [ "$n" -lt 3 ]; do
    if "$@"; then
      return 0
    fi
    n=$((n + 1))
    say "retry $n: $*"
    sleep 2
  done
  return 1
}

os_name() {
  kernel=$(uname -s 2>/dev/null || echo unknown)
  case "$kernel" in
    Linux) echo linux ;;
    Darwin) echo darwin ;;
    MINGW*|MSYS*|CYGWIN*) echo windows ;;
    *) die "unsupported system: $kernel" ;;
  esac
}

arch_name() {
  machine=$(uname -m 2>/dev/null || echo unknown)
  case "$machine" in
    x86_64|amd64) echo amd64 ;;
    aarch64|arm64) echo arm64 ;;
    *) die "unsupported processor: $machine" ;;
  esac
}

auth() {
  if [ -n "${GITHUB_TOKEN:-}" ]; then
    printf 'Authorization: Bearer %s\n' "$GITHUB_TOKEN"
  elif [ -n "${GH_TOKEN:-}" ]; then
    printf 'Authorization: Bearer %s\n' "$GH_TOKEN"
  fi
}

fetch() {
  url="$1"
  out="$2"
  header=$(auth || true)
  if [ -n "$header" ]; then
    retry curl -fsSL --retry 5 --retry-delay 2 --retry-connrefused -H "$header" -o "$out" "$url"
  else
    retry curl -fsSL --retry 5 --retry-delay 2 --retry-connrefused -o "$out" "$url"
  fi
}

as_root() {
  if [ "$(id -u)" -eq 0 ]; then
    "$@"
  elif command -v sudo >/dev/null 2>&1; then
    sudo "$@"
  else
    die "need sudo to install WebKit. Run as a user with sudo, or install libgtk-3-0 and libwebkit2gtk-4.1-0 yourself."
  fi
}

linux_packages() {
  if command -v apt-get >/dev/null 2>&1; then
    say "installing WebKit and GTK"
    as_root apt-get update
    as_root apt-get install -y libgtk-3-0t64 libwebkit2gtk-4.1-0 libsoup-3.0-0 ca-certificates curl \
      || as_root apt-get install -y libgtk-3-0 libwebkit2gtk-4.1-0 ca-certificates curl
    as_root apt-get install -y libfuse2t64 \
      || as_root apt-get install -y libfuse2 \
      || say "AppImage may need FUSE (libfuse2)."
    return 0
  fi
  if command -v dnf >/dev/null 2>&1; then
    as_root dnf install -y gtk3 webkit2gtk4.1 fuse ca-certificates curl || die "dnf could not install WebKit"
    return 0
  fi
  if command -v pacman >/dev/null 2>&1; then
    as_root pacman -Sy --noconfirm gtk3 webkit2gtk-4.1 fuse2 ca-certificates curl || die "pacman could not install WebKit"
    return 0
  fi
  say "could not detect a package manager. Install WebKitGTK 4.1 yourself, then re-run."
}

path_hint() {
  case ":$PATH:" in
    *":$prefix/bin:"*) ;;
    *) say "add $prefix/bin to PATH" ;;
  esac
}

install_file() {
  src="$1"
  dest="$2"
  mkdir -p "$(dirname "$dest")"
  cp "$src" "$dest"
  chmod 755 "$dest"
  say "installed $dest"
}

verify() {
  name="$1"
  if [ ! -f "$work/SHA256SUMS" ]; then
    say "no checksum file. $name was not verified."
    return 0
  fi
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$work" && grep "  ${name}$" SHA256SUMS | sha256sum -c -) || die "checksum did not match for $name"
  elif command -v shasum >/dev/null 2>&1; then
    (cd "$work" && grep "  ${name}$" SHA256SUMS | shasum -a 256 -c -) || die "checksum did not match for $name"
  else
    say "no sha256 tool. $name was not verified."
  fi
}

grab() {
  name="$1"
  url="https://github.com/${repo}/releases/download/v${version}/${name}"
  say "downloading $name"
  fetch "$url" "$work/$name" || die "could not download $name"
  verify "$name"
}

resolve_version() {
  version="${version#v}"
  if [ "$version" != "latest" ]; then
    return 0
  fi
  meta="$work/release.json"
  fetch "https://api.github.com/repos/${repo}/releases/latest" "$meta" || die "could not read the latest release"
  tag=$(sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' "$meta" | head -1)
  [ -n "$tag" ] || die "could not read the release version"
  version="${tag#v}"
}

install_cli() {
  name="rum-${os}-${arch}"
  if [ "$os" = "windows" ]; then
    name="${name}.exe"
    dest="$prefix/bin/rum.exe"
  else
    dest="$prefix/bin/rum"
  fi
  grab "$name"
  install_file "$work/$name" "$dest"
  path_hint
}

install_desktop() {
  case "$os/$arch" in
    linux/amd64)
      name="Rum-${version}-x86_64.AppImage"
      grab "$name"
      install_file "$work/$name" "$prefix/bin/Rum"
      path_hint
      menu="$HOME/.local/share/applications"
      mkdir -p "$menu"
      cat > "$menu/rum.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Rum
Comment=Fast download manager
Exec=$prefix/bin/Rum %U
Terminal=false
Categories=Network;FileTransfer;
StartupWMClass=Rum
EOF
      say "menu entry $menu/rum.desktop"
      ;;
    windows/amd64)
      name="Rum-Setup-${version}.exe"
      grab "$name"
      install_file "$work/$name" "$prefix/Rum-Setup-${version}.exe"
      say "run $prefix/Rum-Setup-${version}.exe to add the window"
      ;;
    darwin/*)
      name="Rum-${version}-macOS-unsigned.dmg"
      grab "$name"
      if [ -w /Applications ]; then
        apps="/Applications"
      else
        apps="$HOME/Applications"
      fi
      mkdir -p "$apps" "$work/mnt"
      hdiutil attach -nobrowse -mountpoint "$work/mnt" "$work/$name" >/dev/null
      rm -rf "$apps/Rum.app"
      cp -R "$work/mnt/Rum.app" "$apps/Rum.app"
      hdiutil detach "$work/mnt" >/dev/null || true
      if command -v xattr >/dev/null 2>&1; then
        xattr -dr com.apple.quarantine "$apps/Rum.app" || true
      fi
      say "installed $apps/Rum.app"
      ;;
    *)
      if [ "$want_cli" -eq 1 ]; then
        say "no window package for $os/$arch. The rum command is installed."
        return 0
      fi
      die "no window package for $os/$arch. Build it with: sh install.sh --from-source --desktop"
      ;;
  esac
}

checkout() {
  here=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
  if [ -f "$here/installers/gui/install-linux.sh" ]; then
    printf '%s\n' "$here"
    return 0
  fi
  need git "install git to build from source"
  dir=$(mktemp -d)
  say "cloning $repo"
  git clone --depth 1 "https://github.com/${repo}.git" "$dir/Rum" || die "could not clone $repo"
  printf '%s\n' "$dir/Rum"
}

build_source() {
  root=$(checkout)
  need bash "install bash to build from source"
  yesflag="--yes"
  if [ "$want_desktop" -eq 1 ]; then
    case "$os" in
      linux) bash "$root/installers/gui/install-linux.sh" "$yesflag" --prefix "$prefix" ;;
      darwin) bash "$root/installers/gui/install-macos.sh" "$yesflag" --prefix "$prefix" ;;
      windows) die "on Windows, build from a checkout: installers/gui/install-windows.ps1" ;;
    esac
  fi
  if [ "$want_cli" -eq 1 ]; then
    case "$os" in
      linux) bash "$root/installers/cli/install-linux.sh" "$yesflag" --prefix "$prefix" ;;
      darwin) bash "$root/installers/cli/install-macos.sh" "$yesflag" --prefix "$prefix" ;;
      windows) die "on Windows, build from a checkout: installers/cli/install-windows.ps1" ;;
    esac
  fi
}

os=$(os_name)
arch=$(arch_name)
say "rum for $os/$arch"

if [ "$from_source" -eq 1 ]; then
  build_source
  exit 0
fi

need curl "install curl"
if [ "$want_desktop" -eq 1 ] && [ "$os" = "linux" ] && [ "$arch" = "amd64" ]; then
  linux_packages
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM
resolve_version
say "release $version"
sums="https://github.com/${repo}/releases/download/v${version}/SHA256SUMS"
fetch "$sums" "$work/SHA256SUMS" || say "no checksum file. Files will not be verified."

if [ "$want_cli" -eq 1 ]; then
  install_cli
fi
if [ "$want_desktop" -eq 1 ]; then
  install_desktop
fi
