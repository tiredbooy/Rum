#!/bin/sh
# Install Rum.
# curl -fsSL https://raw.githubusercontent.com/tiredbooy/Rum/master/install.sh | sh
#
# Finished steps are remembered. Run the same command again to resume.
# Progress: ${XDG_STATE_HOME:-~/.local/state}/rum/curl-install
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
      echo "Finished steps are kept. Run the same command to resume."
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

state_root="${XDG_STATE_HOME:-$HOME/.local/state}/rum/curl-install"
mkdir -p "$state_root/ok" "$state_root/cache"

say() { printf '%s\n' "$*"; }

stamp() {
  printf '%s  %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" >> "$state_root/log"
  say "state  $*"
}

die() {
  printf '%s\n' "$*" > "$state_root/last-error"
  printf 'rum install: %s\n' "$*" >&2
  printf 'rum install: saved progress in %s\n' "$state_root" >&2
  printf 'rum install: run the same command to resume\n' >&2
  exit 1
}

need() {
  command -v "$1" >/dev/null 2>&1 || die "missing $1. $2"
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

# Download to $2, continuing a partial file. A finished file is left as it is.
fetch() {
  url="$1"
  out="$2"
  if [ -s "$out" ]; then
    return 0
  fi
  part="$out.partial"
  header=$(auth || true)
  n=0
  ok=0
  while [ "$n" -lt 3 ]; do
    if [ -n "$header" ]; then
      curl -fL --retry 5 --retry-delay 2 --retry-connrefused -C - -H "$header" -o "$part" "$url" && ok=1
    else
      curl -fL --retry 5 --retry-delay 2 --retry-connrefused -C - -o "$part" "$url" && ok=1
    fi
    [ "$ok" -eq 1 ] && break
    n=$((n + 1))
    stamp "retry    $n $(basename "$out")"
    sleep 2
  done
  [ "$ok" -eq 1 ] || return 1
  mv "$part" "$out"
}

as_root() {
  if [ "$(id -u)" -eq 0 ]; then
    "$@"
  elif command -v sudo >/dev/null 2>&1; then
    sudo "$@"
  else
    return 1
  fi
}

deb_installed() {
  dpkg-query -W -f '${Status}' "$1" 2>/dev/null | grep -q 'install ok installed'
}

rpm_installed() {
  rpm -q "$1" >/dev/null 2>&1
}

pac_installed() {
  pacman -Q "$1" >/dev/null 2>&1
}

# Install only what is missing. Never refresh mirrors or reinstall a package
# that is already on the machine. Stdin is closed so a prompt cannot block.
linux_packages() {
  if command -v apt-get >/dev/null 2>&1; then
    gtk=0
    webkit=0
    base=0
    if deb_installed libgtk-3-0t64 || deb_installed libgtk-3-0; then
      gtk=1
    fi
    if deb_installed libwebkit2gtk-4.1-0; then
      webkit=1
    fi
    if deb_installed ca-certificates && deb_installed curl; then
      base=1
    fi
    if [ "$gtk" -eq 1 ] && [ "$webkit" -eq 1 ] && [ "$base" -eq 1 ]; then
      stamp "packages  kept"
      return 0
    fi
    stamp "packages  installing"
    as_root apt-get update < /dev/null || die "apt-get update failed"
    as_root apt-get install -y libgtk-3-0t64 libwebkit2gtk-4.1-0 libsoup-3.0-0 ca-certificates curl < /dev/null \
      || as_root apt-get install -y libgtk-3-0 libwebkit2gtk-4.1-0 ca-certificates curl < /dev/null \
      || die "could not install WebKit"
    as_root apt-get install -y libfuse2t64 < /dev/null \
      || as_root apt-get install -y libfuse2 < /dev/null \
      || stamp "packages  fuse missing"
    stamp "packages  installed"
    return 0
  fi
  if command -v dnf >/dev/null 2>&1; then
    missing=""
    for pkg in gtk3 webkit2gtk4.1 fuse ca-certificates curl; do
      rpm_installed "$pkg" || missing="$missing $pkg"
    done
    if [ -z "$missing" ]; then
      stamp "packages  kept"
      return 0
    fi
    stamp "packages  installing$missing"
    as_root dnf install -y $missing < /dev/null || die "dnf could not install WebKit"
    stamp "packages  installed"
    return 0
  fi
  if command -v pacman >/dev/null 2>&1; then
    missing=""
    for pkg in gtk3 webkit2gtk-4.1 fuse2 ca-certificates curl; do
      pac_installed "$pkg" || missing="$missing $pkg"
    done
    if [ -z "$missing" ]; then
      stamp "packages  kept"
      return 0
    fi
    stamp "packages  installing$missing"
    # No -Sy: a dead mirror must not block packages that are already known.
    as_root pacman -S --needed --noconfirm --disable-download-timeout $missing < /dev/null \
      || die "pacman could not install:$missing"
    stamp "packages  installed"
    return 0
  fi
  stamp "packages  no package manager"
  say "Install WebKitGTK 4.1 yourself, then run this again."
}

path_hint() {
  case ":$PATH:" in
    *":$prefix/bin:"*) ;;
    *) say "add $prefix/bin to PATH" ;;
  esac
}

checksum_ok() {
  name="$1"
  line=""
  if [ ! -s "$cache/SHA256SUMS" ] || [ ! -s "$cache/$name" ]; then
    return 1
  fi
  line=$(grep "  ${name}$" "$cache/SHA256SUMS" || true)
  [ -n "$line" ] || return 1
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s\n' "$line" | (cd "$cache" && sha256sum -c --status -)
  elif command -v shasum >/dev/null 2>&1; then
    printf '%s\n' "$line" | (cd "$cache" && shasum -a 256 -c - >/dev/null)
  else
    return 0
  fi
}

grab() {
  name="$1"
  url="https://github.com/${repo}/releases/download/v${version}/${name}"
  if checksum_ok "$name"; then
    stamp "download  kept $name"
    return 0
  fi
  rm -f "$cache/$name"
  stamp "download  $name"
  fetch "$url" "$cache/$name" || die "could not download $name"
  if [ -s "$cache/SHA256SUMS" ]; then
    checksum_ok "$name" || {
      rm -f "$cache/$name" "$cache/$name.partial"
      die "checksum did not match for $name"
    }
    stamp "checksum  ok $name"
  else
    stamp "checksum  none $name"
  fi
}

resolve_version() {
  version="${version#v}"
  if [ "$version" != "latest" ]; then
    printf '%s\n' "$version" > "$state_root/ok/version"
    stamp "release   $version"
    return 0
  fi
  meta="$state_root/release.json"
  rm -f "$meta" "$meta.partial"
  if fetch "https://api.github.com/repos/${repo}/releases/latest" "$meta"; then
    tag=$(sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' "$meta" | head -1)
    if [ -n "$tag" ]; then
      version="${tag#v}"
      printf '%s\n' "$version" > "$state_root/ok/version"
      stamp "release   $version"
      return 0
    fi
  fi
  rm -f "$meta"
  if [ -s "$state_root/ok/version" ]; then
    version=$(cat "$state_root/ok/version")
    stamp "release   saved $version"
    return 0
  fi
  die "could not read the latest release"
}

install_file() {
  src="$1"
  dest="$2"
  label="$3"
  mkdir -p "$(dirname "$dest")"
  if [ -f "$dest" ] && cmp -s "$src" "$dest"; then
    chmod 755 "$dest"
    stamp "$label  kept $dest"
    return 0
  fi
  if [ -f "$dest" ]; then
    stamp "$label  replacing $dest"
    rm -f "$dest.previous"
    mv "$dest" "$dest.previous" 2>/dev/null || rm -f "$dest"
  fi
  cp "$src" "$dest"
  chmod 755 "$dest"
  rm -f "$dest.previous"
  stamp "$label  installed $dest"
}

note_existing() {
  prev=""
  if [ -s "$state_root/ok/installed-version" ]; then
    prev=$(cat "$state_root/ok/installed-version")
  fi
  if [ -n "$prev" ] && [ "$prev" = "$version" ]; then
    stamp "install   already $version"
    return 0
  fi
  if [ -n "$prev" ]; then
    stamp "install   $prev -> $version"
    return 0
  fi
  if [ -e "$prefix/bin/rum" ] || [ -e "$prefix/bin/Rum" ] || [ -e "$prefix/bin/rum.exe" ]; then
    stamp "install   replacing the copy already here"
  fi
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
  install_file "$cache/$name" "$dest" "cli"
  path_hint
}

write_menu() {
  menu="$HOME/.local/share/applications"
  mkdir -p "$menu"
  cat > "$menu/rum.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Rum
Comment=Fast download manager
Exec=$prefix/bin/Rum %U
Icon=rum
Terminal=false
Categories=Network;FileTransfer;
StartupWMClass=Rum
EOF
  stamp "menu      $menu/rum.desktop"
}

install_launcher_icon() {
  src="$prefix/bin/Rum"
  [ -x "$src" ] || return 0
  icon_root="$HOME/.local/share/icons/hicolor"
  icon_dir="$icon_root/512x512/apps"
  mkdir -p "$icon_dir"
  if [ ! -f "$icon_root/index.theme" ]; then
    cat > "$icon_root/index.theme" <<'EOF'
[Icon Theme]
Name=Hicolor
Comment=Fallback
Directories=512x512/apps

[512x512/apps]
Size=512
Type=Fixed
EOF
  fi
  scratch=$(mktemp -d)
  if (cd "$scratch" && "$src" --appimage-extract >/dev/null 2>&1) && [ -f "$scratch/squashfs-root/rum.png" ]; then
    cp "$scratch/squashfs-root/rum.png" "$icon_dir/rum.png"
    stamp "icon      $icon_dir/rum.png"
  else
    stamp "icon      missing"
  fi
  rm -rf "$scratch"
  if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -f -t "$icon_root" >/dev/null 2>&1 || true
  fi
}

install_desktop() {
  case "$os/$arch" in
    linux/amd64)
      name="Rum-${version}-x86_64.AppImage"
      grab "$name"
      install_file "$cache/$name" "$prefix/bin/Rum" "window"
      path_hint
      install_launcher_icon
      write_menu
      ;;
    windows/amd64)
      name="Rum-Setup-${version}.exe"
      grab "$name"
      install_file "$cache/$name" "$prefix/Rum-Setup-${version}.exe" "window"
      say "run $prefix/Rum-Setup-${version}.exe to add the window"
      ;;
    darwin/*)
      name="Rum-${version}-macOS-unsigned.dmg"
      grab "$name"
      if [ -d "/Applications/Rum.app" ] || [ -d "$HOME/Applications/Rum.app" ]; then
        stamp "window    kept Rum.app"
      else
        if [ -w /Applications ]; then
          apps="/Applications"
        else
          apps="$HOME/Applications"
        fi
        mkdir -p "$apps" "$cache/mnt"
        hdiutil attach -nobrowse -mountpoint "$cache/mnt" "$cache/$name" >/dev/null
        rm -rf "$apps/Rum.app"
        cp -R "$cache/mnt/Rum.app" "$apps/Rum.app"
        hdiutil detach "$cache/mnt" >/dev/null || true
        rmdir "$cache/mnt" 2>/dev/null || true
        if command -v xattr >/dev/null 2>&1; then
          xattr -dr com.apple.quarantine "$apps/Rum.app" || true
        fi
        stamp "window    installed $apps/Rum.app"
      fi
      ;;
    *)
      if [ "$want_cli" -eq 1 ]; then
        stamp "window    none for $os/$arch"
        return 0
      fi
      die "no window package for $os/$arch. Build it with: sh install.sh --from-source --desktop"
      ;;
  esac
}

load_sums() {
  sums="https://github.com/${repo}/releases/download/v${version}/SHA256SUMS"
  if [ -s "$cache/SHA256SUMS" ]; then
    stamp "checksums kept"
    return 0
  fi
  if fetch "$sums" "$cache/SHA256SUMS"; then
    stamp "checksums downloaded"
    return 0
  fi
  rm -f "$cache/SHA256SUMS" "$cache/SHA256SUMS.partial"
  stamp "checksums missing"
}

checkout() {
  here=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
  if [ -f "$here/installers/gui/install-linux.sh" ]; then
    printf '%s\n' "$here"
    return 0
  fi
  need git "install git to build from source"
  dir="$state_root/src"
  if [ ! -f "$dir/Rum/installers/gui/install-linux.sh" ]; then
    mkdir -p "$dir"
    stamp "source    cloning"
    git clone --depth 1 "https://github.com/${repo}.git" "$dir/Rum" || die "could not clone $repo"
  else
    stamp "source    kept checkout"
  fi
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

if [ -s "$state_root/last-error" ]; then
  say "state  last     $(cat "$state_root/last-error")"
fi
say "state  dir      $state_root"

os=$(os_name)
arch=$(arch_name)
stamp "machine   $os/$arch"

if [ "$from_source" -eq 1 ]; then
  build_source
  rm -f "$state_root/last-error"
  stamp "done      source"
  exit 0
fi

need curl "install curl"
if [ "$want_desktop" -eq 1 ] && [ "$os" = "linux" ] && [ "$arch" = "amd64" ]; then
  linux_packages
fi

resolve_version
cache="$state_root/cache/$version"
mkdir -p "$cache"
load_sums
note_existing

if [ "$want_cli" -eq 1 ]; then
  install_cli
fi
if [ "$want_desktop" -eq 1 ]; then
  install_desktop
fi

printf '%s\n' "$version" > "$state_root/ok/installed-version"
rm -f "$state_root/last-error"
stamp "done      $version"
