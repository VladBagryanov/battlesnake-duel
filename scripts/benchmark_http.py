#!/usr/bin/env python3
"""Measure complete HTTP moves against a fresh local server (stdlib only)."""
import argparse
import hashlib
import http.client
import json
import math
import os
import platform
import socket
import subprocess
import time
from pathlib import Path

p = argparse.ArgumentParser()
p.add_argument('--requests', required=True)
p.add_argument('--binary', default='bin/snake')
p.add_argument('--weights')
p.add_argument('--search-budget-ms', type=int, default=350)
p.add_argument('--count', type=int, default=200)
p.add_argument('--pin-cpu', action='store_true')
p.add_argument('--out', default='reports/latency.json')
a = p.parse_args()
requests = [json.loads(x) for x in Path(a.requests).read_text().splitlines() if x.strip()]
# Stratify by body size, then sample uniformly across the sorted corpus.
requests.sort(key=lambda r: sum(len(s['body']) for s in r['board']['snakes']))
if not requests or a.count < 1:
    raise SystemExit('Need requests and positive count')
with socket.socket() as s:
    s.bind(('127.0.0.1', 0))
    port = s.getsockname()[1]
if not 1 <= a.search_budget_ms <= 350:
    raise SystemExit('--search-budget-ms must be between 1 and 350')
env = {**os.environ, 'HOST': '127.0.0.1', 'PORT': str(port), 'GOMAXPROCS': '1', 'POLICY': 'search',
       'SEARCH_BUDGET_MS': str(a.search_budget_ms)}
env.pop('WEIGHTS_FILE', None)
if a.weights:
    env['WEIGHTS_FILE'] = str(Path(a.weights).resolve())
proc = subprocess.Popen([str(Path(a.binary).resolve())], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
try:
    affinity = None
    if a.pin_cpu:
        if not hasattr(os, 'sched_setaffinity'):
            raise SystemExit('--pin-cpu requires Linux')
        affinity = min(os.sched_getaffinity(0))
        os.sched_setaffinity(proc.pid, {affinity})
    deadline = time.monotonic() + 10
    while True:
        if proc.poll() is not None:
            raise RuntimeError('server failed to start')
        try:
            conn = http.client.HTTPConnection('127.0.0.1', port, timeout=2)
            conn.request('GET', '/')
            response = conn.getresponse()
            assert response.status == 200
            response.read()
            conn.close()
            break
        except OSError:
            if time.monotonic() > deadline:
                raise
            time.sleep(.05)
    timings, cases = [], []
    for i in range(a.count):
        req = requests[round(i * (len(requests) - 1) / max(1, a.count - 1))]
        payload = json.dumps(req).encode()
        conn = http.client.HTTPConnection('127.0.0.1', port, timeout=2)
        start = time.perf_counter_ns()
        conn.request('POST', '/move', payload, {'Content-Type': 'application/json'})
        response = conn.getresponse()
        data = response.read()
        elapsed = (time.perf_counter_ns() - start) / 1e6
        conn.close()
        assert response.status == 200, (response.status, data)
        assert json.loads(data)['move'] in ('up', 'down', 'left', 'right')
        timings.append(elapsed)
        cases.append({'turn': req['turn'], 'lengths': [len(s['body']) for s in req['board']['snakes']], 'elapsed_ms': elapsed})
    ordered = sorted(timings)
    pct = lambda q: ordered[max(0, math.ceil(q * len(ordered)) - 1)]
    report = {'platform': platform.platform(), 'cpu_affinity': affinity, 'gomaxprocs': 1,
              'search_budget_ms': a.search_budget_ms,
              'weights_sha256': hashlib.sha256(Path(a.weights).read_bytes()).hexdigest() if a.weights else None,
              'weights': json.loads(Path(a.weights).read_text()) if a.weights else 'compiled defaults',
              'binary_sha256': hashlib.sha256(Path(a.binary).read_bytes()).hexdigest(),
              'requests_sha256': hashlib.sha256(Path(a.requests).read_bytes()).hexdigest(),
              'count': a.count, 'p50_ms': pct(.50), 'p95_ms': pct(.95), 'p99_ms': pct(.99),
              'max_ms': max(timings), 'over_500ms': sum(t >= 500 for t in timings), 'cases': cases}
    Path(a.out).parent.mkdir(parents=True, exist_ok=True)
    Path(a.out).write_text(json.dumps(report, indent=2) + '\n')
    print(json.dumps({k: v for k, v in report.items() if k != 'cases'}, indent=2))
    if report['over_500ms']:
        raise SystemExit(1)
finally:
    proc.terminate()
    try:
        proc.wait(timeout=5)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait()
