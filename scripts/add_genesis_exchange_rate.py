#!/usr/bin/env python3
"""Adds the genesis exchange rate entry (XRG) to a genesis file: 1 USD cent = 1000000 uvna, fed by FEEDER.

The anchor is the rate at epoch 0, and the feeder sets min_interval and max_deviation_bps.

Usage: add_genesis_exchange_rate.py <genesis.json> <feeder address>
"""
import json
import sys

path, feeder = sys.argv[1], sys.argv[2]
with open(path) as f:
    g = json.load(f)

xr = g['app_state']['xr']
xr['exchange_rates'] = [{
    "id": "1",
    "base_asset_type": "FIAT",
    "base_asset": "USD",
    "quote_asset_type": "COIN",
    "quote_asset": "uvna",
    "rate": "1000000",
    "rate_scale": 0,
    "anchor_rate": "1000000",
    "anchor_epoch": "0",
    "validity_duration": "31536000s",
    "expires": "2100-01-01T00:00:00Z",
    "state": True,
    "updated": "2024-01-01T00:00:00Z",
}]
xr['next_exchange_rate_id'] = "1"
xr['exchange_rate_authorizations'] = [{
    "xr_id": "1",
    "feeder": feeder,
    "expiration": "2100-01-01T00:00:00Z",
    "min_interval": "60s",
    "max_deviation_bps": 1000,
}]

with open(path, "w") as f:
    json.dump(g, f, indent=2)
