#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
VERSION=1.27.4
case "$(uname -s)-$(uname -m)" in
 Darwin-arm64) PLATFORM=darwin-arm64; SHA=91a44a2b8a716600ad94a4f143e156116620db8828086a6e3602291be9bd0bb4 ;;
 Darwin-x86_64) PLATFORM=darwin-amd64; SHA=2b799377704ef12db39bd254995d5c348c9cc8d86562ca817724390e56c38f43 ;;
 Linux-aarch64) PLATFORM=linux-arm64; SHA=3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92 ;;
 Linux-x86_64) PLATFORM=linux-amd64; SHA=7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840 ;;
 *) echo 'Unsupported OS/architecture' >&2; exit 1 ;;
esac
mkdir -p "$ROOT/.tools"
if [ ! -x "$ROOT/.tools/go/bin/go" ]; then
 ARCHIVE="$ROOT/.tools/go.tar.gz"
 curl -fL --retry 3 "https://go.dev/dl/go${VERSION}.${PLATFORM}.tar.gz" -o "$ARCHIVE"
 if command -v sha256sum >/dev/null; then ACTUAL=$(sha256sum "$ARCHIVE" | cut -d ' ' -f 1); else ACTUAL=$(shasum -a 256 "$ARCHIVE" | cut -d ' ' -f 1); fi
 [ "$ACTUAL" = "$SHA" ] || { echo 'Checksum mismatch' >&2; exit 1; }
 tar -xzf "$ARCHIVE" -C "$ROOT/.tools"
 rm "$ARCHIVE"
fi
"$ROOT/.tools/go/bin/go" version
"$ROOT/.tools/go/bin/go" version | grep -q "go${VERSION} " || { echo "Unexpected local Go version" >&2; exit 1; }
cd "$ROOT"
"$ROOT/scripts/go.sh" mod download
