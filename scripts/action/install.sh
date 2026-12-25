#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Blair Hamilton
# SPDX-License-Identifier: Apache-2.0
#
# Installs a go-pre-commit release onto PATH for the composite actions
# (action.yml and ci/action.yml), which share it so a fix to one cannot miss
# the other (#69 and #194 were both fixes here).
#
# Usage: install.sh BINARY
#   VERSION  the release ("v4.7.3", "4.7.3") or "latest"
# BINARY is the program the caller runs, pre-commit or pre-commit-ci; it is
# checked to be in the archive and its version printed.
set -euo pipefail

binary="${1:?usage: install.sh BINARY}"

case "$RUNNER_OS" in
  Linux)   os=Linux ;;
  macOS)   os=Darwin ;;
  Windows) os=Windows ;;
  *) echo "Unsupported OS: $RUNNER_OS" >&2; exit 1 ;;
esac

case "$RUNNER_ARCH" in
  X64)   arch=x86_64 ;;
  ARM64) arch=arm64 ;;
  X86)   arch=i386 ;;
  *) echo "Unsupported architecture: $RUNNER_ARCH" >&2; exit 1 ;;
esac

ext=tar.gz
exe=
if [ "$os" = Windows ]; then ext=zip; exe=.exe; fi
archive="pre-commit_${os}_${arch}.${ext}"

if [ "$VERSION" = latest ]; then
  # Resolve "latest" to one tag, once. Fetching the archive and
  # checksums.txt through two separate latest/download redirects lets
  # them come from different releases while one is being published,
  # and the checksum check then fails a correct release (#69).
  url="$(curl -fsSLI --retry 5 --retry-all-errors -o /dev/null -w '%{url_effective}' \
    https://github.com/blairham/go-pre-commit/releases/latest)"
  tag="${url##*/}"
  case "$tag" in
    v[0-9]*) ;;
    *) echo "Could not resolve the latest release (got '$url')" >&2; exit 1 ;;
  esac
else
  case "$VERSION" in
    v*) tag="$VERSION" ;;
    *)  tag="v$VERSION" ;;
  esac
fi
echo "Installing go-pre-commit ${tag}"
base="https://github.com/blairham/go-pre-commit/releases/download/${tag}"

dir="${RUNNER_TEMP}/go-pre-commit"
mkdir -p "$dir"
cd "$dir"

curl -fsSL --retry 5 --retry-all-errors -O "${base}/${archive}"
curl -fsSL --retry 5 --retry-all-errors -O "${base}/checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
  grep " ${archive}\$" checksums.txt | sha256sum -c -
else
  grep " ${archive}\$" checksums.txt | shasum -a 256 -c -
fi

if [ "$ext" = zip ]; then
  7z x -y "$archive" >/dev/null
else
  tar -xzf "$archive"
fi

if [ ! -f "$dir/${binary}${exe}" ]; then
  # pre-commit-ci first shipped in v4.7.3.
  echo "::error::release ${tag} has no ${binary}${exe}; it ships from v4.7.3" >&2
  exit 1
fi

echo "$dir" >> "$GITHUB_PATH"
"$dir/${binary}${exe}" --version
