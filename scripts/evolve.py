#!/usr/bin/env python3
"""Bounded local evolution against frozen search opponents; standard library only."""
import argparse
import concurrent.futures
import hashlib
import json
import math
import random
import signal
import subprocess
import threading
import time
from pathlib import Path


BASE = dict(space=2, territory=3, length=18, food=5, mobility=12, trap=90)
BALANCED = dict(BASE, territory=6, length=36, food=8)
SPACE = dict(BASE, space=8, trap=150)
ARCHIVE = [dict(name='published-v2', weights=BASE),
           dict(name='balanced-v2', weights=BALANCED),
           dict(name='space-v2', weights=SPACE)]


def save(path, value):
    path.write_text(json.dumps(value, indent=2) + '\n')


def summarize(directory):
    if not (directory / 'COMPLETE').exists():
        raise RuntimeError(f'incomplete experiment: {directory}')
    rows = [json.loads(x) for x in (directory / 'results.jsonl').read_text().splitlines()]
    expected = json.loads((directory / 'manifest.json').read_text())['expected_games']
    if len(rows) != expected:
        raise RuntimeError(f'{len(rows)} results, expected {expected}')
    scores = {}
    for r in rows:
        v = scores.setdefault(r['players'][1], dict(wins=0, draws=0, losses=0, games=0))
        v[{1: 'wins', 0: 'draws', -1: 'losses'}[r['outcome']]] += 1
        v['games'] += 1
    for v in scores.values():
        v['score'] = (v['wins'] + .5 * v['draws']) / v['games']
    return dict(score=sum(v['score'] for v in scores.values()) / len(scores), opponents=scores)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--binary', default='bin/league')
    p.add_argument('--out', default='artifacts/evolution')
    p.add_argument('--workers', type=int, default=2)
    p.add_argument('--nodes', type=int, default=2000)
    p.add_argument('--generations', type=int, default=2)
    p.add_argument('--minutes', type=float, default=45)
    p.add_argument('--resume', action='store_true', help='reuse completed trials after interruption; same protocol and binary required')
    a = p.parse_args()
    if not 1 <= a.workers <= 4 or not 0 <= a.generations <= 3 or a.nodes < 1 or not 0 < a.minutes <= 45:
        p.error('workers=1..4, generations=0..3, nodes>0, minutes=0..45')
    root = Path(a.out)
    if not a.resume:
        root.mkdir(parents=True, exist_ok=False)
    binary = Path(a.binary).resolve()
    protocol = dict(train_seeds=list(range(82001, 82005)), validation_seeds=list(range(83001, 83009)),
                    test_seeds=list(range(84001, 84033)), mutation_seed=20261128, archive=ARCHIVE,
                    nodes=a.nodes, max_turns=500, workers=a.workers, generations=a.generations,
                    minutes=a.minutes, binary_sha256=hashlib.sha256(binary.read_bytes()).hexdigest(),
                    selection='Mean score (win=1, draw=.5) across opponents; ties retain earlier candidate. '
                              'Top three and original v2 enter validation against three frozen styles. '
                              'Final seeds are never used here. At most 20 unique training candidates.',
                    scope='Handcrafted search evaluation tuning, not neural RL. No course references used.')
    spent = 0
    if a.resume:
        if json.loads((root / 'protocol.json').read_text()) != protocol:
            raise RuntimeError('resume requires identical protocol and binary')
        marker = root / 'INTERRUPTED'
        if not marker.exists() or (root / 'COMPLETE').exists():
            raise RuntimeError('resume requires an interrupted, incomplete run')
        spent = max(0, marker.stat().st_mtime - (root / 'protocol.json').stat().st_mtime)
    else:
        save(root / 'protocol.json', protocol)
    deadline = time.monotonic() + 60 * a.minutes - spent
    history = []
    cancelled = threading.Event()
    live = set()
    process_lock = threading.Lock()

    def interrupt(signum, frame):
        cancelled.set()
        with process_lock:
            for process in live:
                process.terminate()
        (root / 'INTERRUPTED').write_text('Interrupted; complete trials retained, no candidate promoted.\n')
        raise KeyboardInterrupt

    signal.signal(signal.SIGTERM, interrupt)
    signal.signal(signal.SIGINT, interrupt)

    def evaluate(candidate, stage):
        if cancelled.is_set():
            raise InterruptedError('experiment cancelled')
        opponents = ARCHIVE[:2] if stage == 'train' else ARCHIVE
        plan = dict(stage=stage, nodes=a.nodes, move_ms=0, max_turns=500,
                    players=[candidate] + opponents,
                    pairs=[[candidate['name'], o['name']] for o in opponents],
                    seeds=protocol[stage + '_seeds'])
        plan_path = root / f"{stage}-{candidate['name']}.json"
        directory = root / f"{stage}-{candidate['name']}"
        if a.resume and (directory / 'COMPLETE').exists():
            if json.loads(plan_path.read_text()) != plan:
                raise RuntimeError('saved plan does not match resumed candidate')
            return dict(candidate, stage=stage, **summarize(directory))
        if directory.exists():
            directory.rename(directory.with_name(directory.name + f'-interrupted-{time.time_ns()}'))
        save(plan_path, plan)
        with (root / f"{stage}-{candidate['name']}.log").open('w') as log:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise TimeoutError('experiment time budget exhausted')
            with process_lock:
                if cancelled.is_set():
                    raise InterruptedError('experiment cancelled')
                process = subprocess.Popen([str(binary), '-plan', str(plan_path), '-out', str(directory)],
                                           stdout=log, stderr=subprocess.STDOUT)
                live.add(process)
            try:
                status = process.wait(timeout=remaining)
                if status:
                    raise subprocess.CalledProcessError(status, process.args)
            except BaseException:
                cancelled.set()
                with process_lock:
                    for running in live:
                        if running.poll() is None:
                            running.terminate()
                raise
            finally:
                if process.poll() is None:
                    process.kill()
                process.wait()
                with process_lock:
                    live.discard(process)
        result = dict(candidate, stage=stage, **summarize(directory))
        print(json.dumps(result), flush=True)
        return result

    initial = [BASE, BALANCED, dict(BASE, temporal=True), dict(BALANCED, temporal=True),
               dict(BASE, temporal=True, length=54, food=12), dict(SPACE, temporal=True),
               dict(BASE, length=54, food=12), SPACE]
    population = [dict(name=f'c{i:02}', weights=w) for i, w in enumerate(initial)]
    seen = {json.dumps(w, sort_keys=True) for w in initial}
    rng = random.Random(protocol['mutation_seed'])
    try:
        with concurrent.futures.ThreadPoolExecutor(max_workers=a.workers) as pool:
            for generation in range(a.generations + 1):
                # map preserves candidate order, so scheduling cannot change selection.
                history.extend(pool.map(lambda c: evaluate(c, 'train'), population))
                save(root / 'training.json', history)
                if generation == a.generations:
                    break
                parents = sorted(history, key=lambda h: -h['score'])[:3]
                population = []
                while len(population) < 4:
                    w = dict(rng.choice(parents)['weights'])
                    for key in rng.sample(list(BASE), rng.choice([1, 2])):
                        w[key] = round(min(1000, max(.1, w[key] * math.exp(rng.gauss(0, .5)))), 4)
                    signature = json.dumps(w, sort_keys=True)
                    if signature in seen:
                        continue
                    seen.add(signature)
                    population.append(dict(name=f'c{len(history) + len(population):02}', weights=w))
            finalists = sorted(history, key=lambda h: -h['score'])[:3]
            if all(h['name'] != 'c00' for h in finalists):
                finalists.append(history[0])
            finalists.sort(key=lambda h: int(h['name'][1:]))
            validation = list(pool.map(lambda c: evaluate(dict(name=c['name'], weights=c['weights']), 'validation'), finalists))
        save(root / 'validation.json', validation)
        winner = max(validation, key=lambda h: h['score'])
        save(root / 'candidate.json', winner)
        save(root / 'weights.json', winner['weights'])
        (root / 'COMPLETE').write_text('training and validation complete; independent test still required\n')
        print('Selected for held-out test:', winner['name'], flush=True)
    except (subprocess.TimeoutExpired, TimeoutError):
        save(root / 'training.json', history)
        (root / 'INCOMPLETE').write_text('Time budget exhausted. No candidate promoted.\n')
        raise
    except (KeyboardInterrupt, InterruptedError, subprocess.CalledProcessError):
        save(root / 'training.json', history)
        (root / 'INTERRUPTED').write_text('Interrupted; complete trials retained, no candidate promoted.\n')
        raise SystemExit('Interrupted; complete trials retained. Use --resume with the same protocol.')


if __name__ == '__main__':
    main()
