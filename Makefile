GO := ./scripts/go.sh
.PHONY: setup build test run duel eval tune evolve bench
setup:
	./scripts/setup.sh
build:
	$(GO) build -buildvcs=false -trimpath -o bin/snake ./cmd/snake
	$(GO) build -buildvcs=false -trimpath -o bin/arena ./cmd/arena
	$(GO) build -buildvcs=false -trimpath -o bin/league ./cmd/league
test:
	$(GO) test ./... -count=1
	$(GO) vet ./...
run: build
	./bin/snake
duel:
	./scripts/duel.sh
eval: build
	./bin/arena -seed 10001 -pairs 32 -nodes 3000 -out artifacts/eval
tune: build
	./bin/arena -mode tune -seed 2001 -pairs 2 -nodes 2000 -opponents greedy,space,baseline -candidates 12 -out artifacts/tuning
evolve: build
	python3 scripts/evolve.py --out artifacts/evolution --workers 2 --nodes 2000 --generations 2
bench: build
	python3 scripts/benchmark_http.py --requests artifacts/eval/requests.jsonl --out reports/latency.json
