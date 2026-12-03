#!/bin/bash
# Seats validator N of the local chain through a council proposal (setup_secondary_validator.sh) and follows its log.

set -e

if [ -z "$1" ]; then
    echo "Usage: $0 <validator-number> (e.g., 2 for second validator)"
    exit 1
fi

CHAIN_ID="$(jq -r .chain_id "$HOME/.verana/config/genesis.json")" \
SECONDARY_MNEMONIC="$(veranad keys mnemonic)" \
    "$(dirname "$0")/setup_secondary_validator.sh" "$1"
exec tail -f "/tmp/verana-validator$1.log"
