#!/bin/sh
# Installs behaviordiff from a GitHub release.
#
#   BEHAVIORDIFF_VERSION      a tag such as v0.1.0 (default: the latest release)
#   BEHAVIORDIFF_INSTALL_DIR  where to put it (default: ~/.local/bin)
#
# The checksum comes from the same release, so it finds a broken download, not a tampered release.
set -eu

fail() {
  echo "install: $*" >&2
  exit 1
}

# Everything is inside a function, so that half a downloaded script does nothing.
main() {
  [ "$(uname -s)" = Linux ] || fail "behaviordiff runs on Linux (or WSL2) only"
  [ "$(uname -m)" = x86_64 ] || fail "only x86_64 is released; this is $(uname -m)"
  releases=https://github.com/whatDeepak/behaviordiff/releases
  if [ -n "${BEHAVIORDIFF_VERSION:-}" ]; then
    base=$releases/download/$BEHAVIORDIFF_VERSION
  else
    base=$releases/latest/download
  fi
  base=${BEHAVIORDIFF_BASE_URL:-$base}
  dir=${BEHAVIORDIFF_INSTALL_DIR:-$HOME/.local/bin}
  file=behaviordiff_linux_amd64.tar.gz

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  curl -fsSL -o "$tmp/$file" "$base/$file" || fail "cannot download $base/$file"
  curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" || fail "cannot download $base/checksums.txt"
  (cd "$tmp" && grep " $file\$" checksums.txt | sha256sum -c - >/dev/null 2>&1) ||
    fail "checksum of $file does not match; nothing was installed"
  tar -C "$tmp" -xzf "$tmp/$file" behaviordiff
  mkdir -p "$dir"
  install -m 755 "$tmp/behaviordiff" "$dir/behaviordiff"
  echo "installed $("$dir/behaviordiff" version) to $dir/behaviordiff"
  case ":$PATH:" in
    *":$dir:"*) ;;
    *) echo "add $dir to PATH, then run: behaviordiff doctor" ;;
  esac
}

main "$@"
