#!/usr/bin/env python3
"""Fetch public Arena game evidence; never uses account credentials."""
import argparse
import concurrent.futures
import gzip
import json
import math
import time
import urllib.request
from pathlib import Path


def get_json(url):
    with urllib.request.urlopen(url, timeout=20) as response:
        return json.load(response)


def collect(game_id, directory, wait):
    base = f'https://arena.battlesnake.com/api/games/{game_id}'
    deadline = time.monotonic() + wait
    while True:
        info = get_json(base)
        status = info['Game']['Status']
        frame = info.get('LastFrame') or {}
        if status not in ('running', 'waiting', 'queued') or time.monotonic() >= deadline:
            break
        time.sleep(min(10, max(0, deadline - time.monotonic())))
    summary = {'id': game_id, 'url': f'https://arena.battlesnake.com/games/{game_id}',
               'status': status, 'turn': frame.get('Turn'),
               'snakes': [{k: s.get(k) for k in ('ID', 'Name', 'Health', 'Death', 'Latency', 'Error')}
                          for s in frame.get('Snakes', [])]}
    if status not in ('complete', 'completed', 'finished'):
        return summary
    frames = []
    while True:
        page = get_json(f'{base}/frames?offset={len(frames)}&limit=1000')['Frames']
        if not page:
            break
        frames.extend(page)
    directory.mkdir(parents=True, exist_ok=True)
    with gzip.open(directory / f'{game_id}.json.gz', 'wt') as target:
        json.dump({'info': info, 'frames': frames}, target)
    for snake in summary['snakes']:
        moves = [s for f in frames if f.get('Turn', 0) > 0 for s in f['Snakes']
                 if s['ID'] == snake['ID'] and
                 (s.get('Death') is None or s['Death'].get('Turn') == f['Turn'])]
        times = sorted(float(s.get('Latency') or 0) for s in moves)
        snake.update({'moves': len(moves), 'errors': sum(bool(s.get('Error')) for s in moves),
                      'over_500ms': sum(t >= 500 for t in times),
                      'p95_ms': times[max(0, math.ceil(.95 * len(times)) - 1)] if times else None,
                      'max_ms': max(times) if times else None,
                      'error_examples': list(dict.fromkeys(s['Error'] for s in moves if s.get('Error')))[:5]})
    alive = [s for s in summary['snakes'] if s['Death'] is None]
    summary['winner'] = alive[0]['Name'] if len(alive) == 1 else None
    (directory / f'{game_id}.summary.json').write_text(json.dumps(summary, indent=2) + '\n')
    return summary


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('game_id', nargs='+')
    p.add_argument('--out', type=Path, default=Path('artifacts/online'))
    p.add_argument('--wait', type=float, default=0)
    args = p.parse_args()
    deadline = time.monotonic() + min(50, max(0, args.wait))
    while True:
        with concurrent.futures.ThreadPoolExecutor(max_workers=min(3, len(args.game_id))) as pool:
            results = list(pool.map(lambda gid: collect(gid, args.out, 0), args.game_id))
        if any(r['status'] not in ('running', 'waiting', 'queued') for r in results) or time.monotonic() >= deadline:
            break
        time.sleep(min(10, max(0, deadline - time.monotonic())))
    for result in results:
        print(json.dumps(result), flush=True)
