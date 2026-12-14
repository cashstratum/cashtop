#!/bin/sh
# cashtop: a terminal dashboard for CashStratum and CKPool mining pools.
# https://github.com/cashstratum/cashtop | https://cashstratum.com
#
# Copyright 2026 Shirleyson Kaisser
#
# This program is free software; you can redistribute it and/or modify it
# under the terms of the GNU General Public License as published by the Free
# Software Foundation; either version 3 of the License, or (at your option)
# any later version.  See LICENSE for more details.
#
# Installs the cashtop binary for Linux or macOS (amd64 or arm64).
#
#   curl -fsSL https://raw.githubusercontent.com/cashstratum/cashtop/main/install.sh | sh
#
# Environment:
#   CASHTOP_VERSION  release tag to install, for example v2.0.0 (default: latest)
#   CASHTOP_BIN_DIR  install directory (default: /usr/local/bin if writable,
#                    else with sudo, else ~/.local/bin)

set -eu

REPO="cashstratum/cashtop"

say() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

fetch() {
  # fetch URL DEST
  if have curl; then
    curl -fsSL "$1" -o "$2"
  elif have wget; then
    wget -q -O "$2" "$1"
  else
    die "curl or wget is required"
  fi
}

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) die "unsupported OS: $(uname -s) (Linux and macOS only)" ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac

have tar || die "tar is required"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

tag="${CASHTOP_VERSION:-}"
if [ -z "$tag" ]; then
  fetch "https://api.github.com/repos/$REPO/releases/latest" "$tmp/latest.json"
  tag="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$tmp/latest.json" | head -n 1)"
  [ -n "$tag" ] || die "could not resolve the latest release"
fi
case "$tag" in v*) ;; *) tag="v$tag" ;; esac
version="${tag#v}"

archive="cashtop_${version}_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/download/$tag"

say "Installing cashtop $tag ($os/$arch)"
fetch "$base/$archive" "$tmp/$archive" || die "download failed: $base/$archive"
fetch "$base/checksums.txt" "$tmp/checksums.txt" || die "download failed: $base/checksums.txt"

want="$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")"
[ -n "$want" ] || die "no checksum listed for $archive"
if have sha256sum; then
  got="$(sha256sum "$tmp/$archive" | awk '{ print $1 }')"
elif have shasum; then
  got="$(shasum -a 256 "$tmp/$archive" | awk '{ print $1 }')"
else
  die "sha256sum or shasum is required to verify the download"
fi
[ "$want" = "$got" ] || die "checksum mismatch for $archive"
say "Checksum verified"

tar -xzf "$tmp/$archive" -C "$tmp" cashtop || die "archive does not contain cashtop"

use_sudo=""
dir="${CASHTOP_BIN_DIR:-}"
if [ -z "$dir" ]; then
  if [ -w /usr/local/bin ]; then
    dir=/usr/local/bin
  elif have sudo && [ -d /usr/local/bin ] && sudo -n true 2>/dev/null; then
    dir=/usr/local/bin
    use_sudo=sudo
  else
    dir="$HOME/.local/bin"
  fi
fi

if [ -n "$use_sudo" ]; then
  $use_sudo install -m 0755 "$tmp/cashtop" "$dir/cashtop"
else
  mkdir -p "$dir"
  install -m 0755 "$tmp/cashtop" "$dir/cashtop"
fi

say "Installed $dir/cashtop"
case ":$PATH:" in
  *":$dir:"*) ;;
  *) say "Note: $dir is not on your PATH. Add it to your shell profile." ;;
esac

cat <<NEXT

Next steps:
  cashtop --demo=showcase   try it without a pool
  cashtop                   open your pool (first run asks for your logs folder)
  cashtop index             keep the cache warm so cashtop opens instantly
                            (systemd units: https://github.com/$REPO/tree/main/packaging/systemd)
NEXT
