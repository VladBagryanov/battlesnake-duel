#!/usr/bin/env python3
"""Independent test of one frozen finalist; never selects or mutates weights."""
import argparse
import concurrent.futures
import json
import signal
import subprocess
import threading
from pathlib import Path

from evolve import ARCHIVE, SPACE, save
from league_report import summarize


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--candidate', type=Path, required=True)
    p.add_argument('--binary', type=Path, default=Path('bin/league'))
    p.add_argument('--out', type=Path, required=True)
    p.add_argument('--workers', type=int, default=2)
    p.add_argument('--nodes', type=int, default=2000)
    a = p.parse_args()
    if not 1 <= a.workers <= 4 or a.nodes < 1:
        p.error('workers=1..4 and nodes>0 required')
    candidate = json.loads(a.candidate.read_text())
    player = dict(name='finalist', weights=candidate['weights'])
    opponents = ARCHIVE + [dict(name='temporal-space', weights=dict(SPACE, temporal=True))]
    a.out.mkdir(parents=True, exist_ok=False)
    cancelled = threading.Event()
    live = set()
    process_lock = threading.Lock()

    def interrupt(signum, frame):
        cancelled.set()
        with process_lock:
            for process in live:
                process.terminate()
        (a.out / 'INTERRUPTED').write_text('Interrupted; no complete test result.\n')
        raise KeyboardInterrupt

    signal.signal(signal.SIGTERM, interrupt)
    signal.signal(signal.SIGINT, interrupt)
    save(a.out / 'protocol.json', dict(candidate=candidate, nodes=a.nodes, workers=a.workers,
         seeds=list(range(84001, 84033)), opponents=opponents,
         promotion_gate='Score vs published-v2 >= .60 and paired bootstrap lower bound > .50; '
                        'score vs each of balanced-v2 and space-v2 >= .50. '
                        'Temporal-space is an additional held-out style challenge, reported separately. '
                        'No tuning or selection using these results. Timing verification remains separate.'))

    def run(index):
        if cancelled.is_set():
            raise InterruptedError('test cancelled')
        opponent = opponents[index]
        plan = dict(stage='test', nodes=a.nodes, move_ms=0, max_turns=500,
                    players=[player] + opponents,
                    pairs=[[player['name'], opponent['name']]], seeds=list(range(84001, 84033)))
        plan_path = a.out / f'plan-{index}.json'
        directory = a.out / f'run-{index}'
        save(plan_path, plan)
        with (a.out / f'run-{index}.log').open('w') as log:
            with process_lock:
                if cancelled.is_set():
                    raise InterruptedError('test cancelled')
                process = subprocess.Popen([str(a.binary.resolve()), '-plan', str(plan_path), '-out', str(directory), '-replays'],
                                           stdout=log, stderr=subprocess.STDOUT)
                live.add(process)
            try:
                status = process.wait()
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
        print(opponent['name'], 'complete', flush=True)
        return directory

    with concurrent.futures.ThreadPoolExecutor(max_workers=a.workers) as pool:
        directories = list(pool.map(run, range(len(opponents))))
    report = summarize(directories)
    by_opponent = {r['players'][1]: r for r in report['summary']}
    base = by_opponent['published-v2']
    report['strength_gate_passed'] = (base['score'] >= .6 and base['paired_bootstrap_95'][0] > .5
                                     and all(by_opponent[n]['score'] >= .5 for n in ['balanced-v2', 'space-v2']))
    save(a.out / 'report.json', report)
    (a.out / 'COMPLETE').write_text('independent test complete\n')
    print(json.dumps({'strength_gate_passed': report['strength_gate_passed'], 'summary': report['summary']}, indent=2))


if __name__ == '__main__':
    main()
