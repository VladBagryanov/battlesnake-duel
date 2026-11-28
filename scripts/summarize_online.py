#!/usr/bin/env python3
"""Summarize saved Arena games, keeping pilot and timeout effects explicit."""
import argparse
import json
from pathlib import Path

p = argparse.ArgumentParser(description=__doc__)
p.add_argument('--directory', type=Path, default=Path('artifacts/online'))
p.add_argument('--out', type=Path, default=Path('artifacts/online/summary.json'))
a = p.parse_args()
protocol = json.loads((a.directory / 'protocol.json').read_text())
pilot_ids = set(protocol['pilot_350ms'])
groups = {}
pilots = []
for path in sorted(a.directory.glob('*.summary.json')):
    game = json.loads(path.read_text())
    ours, = [s for s in game['snakes'] if s['Name'].startswith('Bagryanov Duel Test')]
    other, = [s for s in game['snakes'] if not s['Name'].startswith('Bagryanov Duel Test')]
    result = 'draws' if game['winner'] is None else ('wins' if game['winner'] == ours['Name'] else 'losses')
    record = {'id': game['id'], 'url': game['url'], 'opponent': other['Name'],
              'result': result, 'turns': game['turn'], 'our_errors': ours['errors'],
              'opponent_errors': other['errors'], 'our_death': ours['Death'],
              'opponent_death': other['Death'],
              'our_terminal_error': ours['Error'], 'opponent_terminal_error': other['Error']}
    if game['id'] in pilot_ids:
        pilots.append(record)
        continue
    group = groups.setdefault(other['Name'], {'wins': 0, 'losses': 0, 'draws': 0,
        'clean': {'wins': 0, 'losses': 0, 'draws': 0},
        'our_errors': 0, 'opponent_errors': 0, 'games': []})
    group[result] += 1
    group['our_errors'] += ours['errors']
    group['opponent_errors'] += other['errors']
    if not ours['errors'] and not other['errors']:
        group['clean'][result] += 1
    group['games'].append(record)
report = {'protocol': protocol, 'pilot': pilots, 'opponents': groups,
          'clean_definition': 'Neither participant has any move request error in the full replay.'}
a.out.parent.mkdir(parents=True, exist_ok=True)
a.out.write_text(json.dumps(report, indent=2) + '\n')
print(json.dumps({k: {x: y for x, y in v.items() if x != 'games'} for k, v in groups.items()}, indent=2))
