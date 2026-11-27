#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
export GOPATH="$ROOT/.tools/gopath"
export GOCACHE="$ROOT/.tools/gocache"
export GOTOOLCHAIN=local
exec "$ROOT/.tools/go/bin/go" "$@"
