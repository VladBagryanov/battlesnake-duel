#!/usr/bin/env python3
"""Summarize completed league runs, clustering paired games by seed."""
import argparse
import hashlib
import json
import math
import random
import statistics
from collections import defaultdict
from pathlib import Path


def summarize(paths):
    groups = defaultdict(list)
    manifests = []
    seen = set()
    all_results = []
    experiment = None
    for directory in paths:
        if not (directory / 'COMPLETE').exists():
            raise ValueError(f'incomplete experiment: {directory}')
        manifest = json.loads((directory / 'manifest.json').read_text())
        plan = manifest['plan']
        signature = dict(binary=manifest['binary_sha256'], engine=manifest['engine'],
                         board=manifest['board'], nodes=plan['nodes'], move_ms=plan['move_ms'],
                         max_turns=plan['max_turns'], stage=plan['stage'],
                         players=sorted(plan['players'], key=lambda p: p['name']))
        if experiment is not None and signature != experiment:
            raise ValueError('cannot pool different code, policies, budgets, stages or game rules')
        experiment = signature
        data = (directory / 'results.jsonl').read_bytes()
        rows = [json.loads(x) for x in data.splitlines()]
        if len(rows) != manifest['expected_games']:
            raise ValueError(f'unexpected game count in {directory}')
        manifests.append(dict(manifest, results_sha256=hashlib.sha256(data).hexdigest()))
        for r in rows:
            key = (*r['players'], r['seed'], r['swap'])
            if key in seen:
                raise ValueError('duplicate game across runs')
            seen.add(key)
            groups[tuple(r['players'])].append(r)
        all_results.extend(rows)
    pairs = []
    for names, rows in sorted(groups.items()):
        by_seed = defaultdict(list)
        for r in rows:
            by_seed[r['seed']].append(r)
        for seed_rows in by_seed.values():
            if len(seed_rows) != 2 or {r['swap'] for r in seed_rows} != {True, False}:
                raise ValueError('each seed must have both starting-position assignments')
        scores = [statistics.mean((r['outcome'] + 1) / 2 for r in values)
                  for _, values in sorted(by_seed.items())]
        rng = random.Random(20261128)
        boot = sorted(statistics.mean(rng.choices(scores, k=len(scores))) for _ in range(10000))
        mean = statistics.mean(scores)
        radius = math.sqrt(math.log(40) / (2 * len(scores)))
        causes = [defaultdict(int), defaultdict(int)]
        for r in rows:
            for i in range(2):
                if r['causes'][i]:
                    causes[i][r['causes'][i]] += 1
        pairs.append(dict(players=names, games=len(rows), seed_pairs=len(scores),
                          wins=sum(r['outcome'] == 1 for r in rows),
                          losses=sum(r['outcome'] == -1 for r in rows),
                          draws=sum(r['outcome'] == 0 for r in rows),
                          turn_limit_draws=sum(r['turn_limit'] for r in rows),
                          score=mean, paired_bootstrap_95=[boot[249], boot[9749]],
                          seed_hoeffding_95=[max(0, mean-radius), min(1, mean+radius)],
                          deaths=[dict(x) for x in causes],
                          over_500ms=[sum(r['over_500ms'][i] for r in rows) for i in range(2)],
                          max_move_ms=[max(r['max_move_ms'][i] for r in rows) for i in range(2)]))
    return dict(manifests=manifests, summary=pairs, results=all_results,
                uncertainty='Percentile bootstrap over seed pairs, 10000 resamples; may degenerate at 0/1. '
                            'Hoeffding bounds are conservative for independent bounded seed-pair scores. '
                            'Both are descriptive on training/validation. '
                            'Intervals do not cover opponent-family selection or domain shift to course references.',
                timing='In-process sequential choices; observed >500ms are diagnostics, not simulated HTTP timeouts.')


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('directories', nargs='+', type=Path)
    p.add_argument('--out', type=Path, required=True)
    a = p.parse_args()
    report = summarize(a.directories)
    a.out.parent.mkdir(parents=True, exist_ok=True)
    a.out.write_text(json.dumps(report, indent=2) + '\n')
    print(json.dumps(report['summary'], indent=2))


if __name__ == '__main__':
    main()
