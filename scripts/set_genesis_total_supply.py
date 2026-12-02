#!/usr/bin/env python3
"""Sets td vna_total_supply to the uvna the genesis balances hold: at the first genesis they are equal.

Usage: set_genesis_total_supply.py <genesis.json>
"""
import json
import sys

path = sys.argv[1]
with open(path) as f:
    g = json.load(f)

total = sum(int(c['amount']) for b in g['app_state']['bank']['balances'] for c in b['coins'] if c['denom'] == 'uvna')
g['app_state']['td']['params']['vna_total_supply'] = str(total)

with open(path, "w") as f:
    json.dump(g, f, indent=2)
