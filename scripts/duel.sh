#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
mkdir -p artifacts/cli
[ -x bin/battlesnake ] || GOBIN="$ROOT/bin" ./scripts/go.sh install github.com/BattlesnakeOfficial/rules/cli/battlesnake@v1.2.3
./scripts/go.sh build -buildvcs=false -trimpath -o bin/snake ./cmd/snake
# Use a reserved pair of local ports; fail rather than accidentally test another server.
python3 - <<'PY'
import socket
sockets=[]
for port in (18080,18081):
 s=socket.socket();s.bind(('127.0.0.1',port));sockets.append(s)
PY
HOST=127.0.0.1 PORT=18080 POLICY=search bin/snake > artifacts/cli/search.log 2>&1 &
FIRST=$!
HOST=127.0.0.1 PORT=18081 POLICY="${OPPONENT:-baseline}" bin/snake > artifacts/cli/opponent.log 2>&1 &
SECOND=$!
trap 'kill "$FIRST" "$SECOND" 2>/dev/null || true' EXIT INT TERM
python3 - <<'PY'
import urllib.request,time
for port in (18080,18081):
 for i in range(100):
  try:
   urllib.request.urlopen(f'http://127.0.0.1:{port}/',timeout=1).close();break
  except OSError:time.sleep(.05)
 else:raise SystemExit('server startup failed')
PY
bin/battlesnake play -W 11 -H 11 -g standard -m standard -t 500 -r "${SEED:-70001}" \
 --name Duelist --url http://127.0.0.1:18080 --name LocalBaseline --url http://127.0.0.1:18081 \
 -o artifacts/cli/game.json
