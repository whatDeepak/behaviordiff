#!/bin/sh
# Builds the release files: the Linux amd64 binary in a tarball, and checksums.txt.
# usage: scripts/release.sh VERSION OUTDIR
set -eu
version=$1
mkdir -p "$2"
out=$(cd "$2" && pwd)
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -X main.version=$version" -o "$tmp/behaviordiff" ./cmd/behaviordiff
cp LICENSE "$tmp/"
tar -C "$tmp" -czf "$out/behaviordiff_linux_amd64.tar.gz" behaviordiff LICENSE
cd "$out"
sha256sum behaviordiff_linux_amd64.tar.gz >checksums.txt
