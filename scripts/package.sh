#!/bin/sh
# Export only tracked submission files; toolchains, credentials and local artifacts stay out.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
mkdir -p artifacts
if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
 echo 'Commit tracked changes before exporting a submission archive.' >&2
 exit 1
fi
git archive --format=zip --prefix=battlesnake-duel/ -o artifacts/battlesnake-duel-source.zip HEAD
printf 'Created %s/artifacts/battlesnake-duel-source.zip\n' "$ROOT"
