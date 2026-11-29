set -e

# Function to log messages
log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') - $1"
}

# Variables
CHAIN_ID="vna-testnet-1"
MONIKER="validator1"
BINARY="veranad"
HOME_DIR="$HOME/.verana"
GENESIS_JSON_PATH="$HOME_DIR/config/genesis.json"
APP_TOML_PATH="$HOME_DIR/config/app.toml"
CONFIG_TOML_PATH="$HOME_DIR/config/config.toml"
VALIDATOR_NAME="cooluser"
VALIDATOR_AMOUNT="1000000000000000000000uvna"
SEED_PHRASE_COOLUSER="pink glory help gown abstract eight nice crazy forward ketchup skill cheese"
SEED_PHRASE_COUNCIL_MEMBER1="answer effort virtual mother muffin stadium buddy air enact luggage burger slim couch brass sight merge legend aspect clown boss august wish unknown wasp"
SEED_PHRASE_COUNCIL_MEMBER2="kitchen enough rough enforce bamboo easily exchange bullet error phone please razor claim quarter bounce stereo execute path pool series invite lucky warfare next"

# Default ports for primary validator
P2P_PORT="26656"
RPC_PORT="26657"
API_PORT="1317"
GRPC_PORT="9090"
GRPC_WEB_PORT="9091"

log "Starting Primary Validator setup..."

# Initialize the chain with uvna as default denom
log "Initializing the chain..."
$BINARY init $MONIKER --chain-id $CHAIN_ID --default-denom uvna
if [ $? -ne 0 ]; then
    log "Error: Failed to initialize the chain."
    exit 1
fi

# Add a validator key
log "Adding validator key..."
echo "$SEED_PHRASE_COOLUSER" | $BINARY keys add $VALIDATOR_NAME --recover --keyring-backend test
if [ $? -ne 0 ]; then
    log "Error: Failed to add validator key."
    exit 1
fi

# Add genesis account
log "Adding genesis account..."
$BINARY add-genesis-account $VALIDATOR_NAME $VALIDATOR_AMOUNT --keyring-backend test
if [ $? -ne 0 ]; then
    log "Error: Failed to add genesis account."
    exit 1
fi

# Replace remaining "stake" references BEFORE seating the council
# Use Python for reliable cross-platform editing
log "Replacing 'stake' with 'uvna' in genesis.json..."
FEEDER=$($BINARY keys show $VALIDATOR_NAME -a --keyring-backend test) python3 - <<'PYEOF'
import json, os

home = os.path.expanduser("~")
genesis_path = os.path.join(home, ".verana", "config", "genesis.json")

with open(genesis_path) as f:
    content = f.read()

# Replace any remaining "stake" denom references
content = content.replace('"stake"', '"uvna"')

with open(genesis_path, "w") as f:
    f.write(content)

with open(genesis_path) as f:
    g = json.load(f)

# Genesis exchange rate (XRG): 1 USD cent = 1000000 uvna, fed by the validator key.
g['app_state']['xr']['exchange_rates'] = [{
    "id": "1",
    "base_asset_type": "FIAT",
    "base_asset": "USD",
    "quote_asset_type": "COIN",
    "quote_asset": "uvna",
    "rate": "1000000",
    "rate_scale": 0,
    "validity_duration": "31536000s",
    "expires": "2100-01-01T00:00:00Z",
    "state": True,
    "updated": "2024-01-01T00:00:00Z",
}]
g['app_state']['xr']['next_exchange_rate_id'] = "1"
g['app_state']['xr']['exchange_rate_authorizations'] = [{
    "xr_id": "1",
    "feeder": os.environ["FEEDER"],
    "expiration": "2100-01-01T00:00:00Z",
    "max_deviation_bps": 1000,
}]

with open(genesis_path, "w") as f:
    json.dump(g, f, indent=2)
PYEOF

# Council members (vote only; the primary validator is the seated validator)
log "Adding council member keys and genesis accounts..."
echo "$SEED_PHRASE_COUNCIL_MEMBER1" | $BINARY keys add council_member1 --recover --keyring-backend test
echo "$SEED_PHRASE_COUNCIL_MEMBER2" | $BINARY keys add council_member2 --recover --keyring-backend test
$BINARY add-genesis-account council_member1 1000000000000uvna --keyring-backend test
$BINARY add-genesis-account council_member2 1000000000000uvna --keyring-backend test

# Seat the council: one corporation per key, the first runs this node; each holds funds for a later validator bond.
# Windows are short for devnet and overridable.
log "Seating the council of corporations in genesis..."
COUNCIL_FILE="$HOME_DIR/config/council.json"
SEATS="$VALIDATOR_NAME council_member1 council_member2${COUNCIL_MEMBERS:+ ${COUNCIL_MEMBERS//,/ }}"
PUBKEY=$($BINARY comet show-validator)
{
    echo '{"corporations":['
    i=0
    for key in $SEATS; do
        i=$((i + 1))
        [ $i -gt 1 ] && echo ','
        if [ $i -eq 1 ]; then
            echo "{\"vid\":\"did:example:council-$i\",\"language\":\"en\",\"members\":[\"$key\"],\"funds\":\"10000000uvna\",\"validator\":{\"moniker\":\"$MONIKER\",\"pubkey\":$PUBKEY}}"
        else
            echo "{\"vid\":\"did:example:council-$i\",\"language\":\"en\",\"members\":[\"$key\"],\"funds\":\"10000000uvna\"}"
        fi
    done
    echo ']}'
} > "$COUNCIL_FILE"
$BINARY genesis add-council "$COUNCIL_FILE" \
    --voting-period "${COUNCIL_VOTING_PERIOD:-30s}" \
    --min-execution-period "${COUNCIL_MIN_EXECUTION_PERIOD:-10s}" \
    --unbonding-time "${COUNCIL_UNBONDING_TIME:-60s}" \
    --keyring-backend test > "$HOME_DIR/config/council.txt"
if [ $? -ne 0 ]; then
    log "Error: Failed to seat the council."
    exit 1
fi
cat "$HOME_DIR/config/council.txt"

# Configure app.toml and config.toml using Python for reliable cross-platform editing
log "Updating app.toml and config.toml..."
python3 - <<PYEOF
import os

home = os.path.expanduser("~")
app_toml = os.path.join(home, ".verana", "config", "app.toml")
config_toml = os.path.join(home, ".verana", "config", "config.toml")

with open(app_toml) as f:
    c = f.read()
c = c.replace('minimum-gas-prices = ""', 'minimum-gas-prices = "0.25uvna"')
c = c.replace('enable = false', 'enable = true')
c = c.replace('swagger = false', 'swagger = true')
c = c.replace('enabled-unsafe-cors = false', 'enabled-unsafe-cors = true')
c = c.replace(':1317', ':${API_PORT}')
c = c.replace(':9090', ':${GRPC_PORT}')
c = c.replace(':9091', ':${GRPC_WEB_PORT}')
c = c.replace('address = "tcp://localhost:', 'address = "tcp://0.0.0.0:')
c = c.replace('address = "localhost:', 'address = "0.0.0.0:')
with open(app_toml, 'w') as f:
    f.write(c)

with open(config_toml) as f:
    c = f.read()
c = c.replace('cors_allowed_origins = []', 'cors_allowed_origins = ["*"]')
c = c.replace(':26656', ':${P2P_PORT}')
c = c.replace(':26657', ':${RPC_PORT}')
c = c.replace('laddr = "tcp://127.0.0.1:', 'laddr = "tcp://0.0.0.0:')
# 1s blocks instead of the default 5s (safe for a single-node dev chain).
c = c.replace('timeout_commit = "5s"', 'timeout_commit = "1s"')
with open(config_toml, 'w') as f:
    f.write(c)
PYEOF

# Validate genesis file
log "Validating genesis file..."
$BINARY validate-genesis

# Save the genesis file for other validators
cp $GENESIS_JSON_PATH $HOME/genesis.json
log "Genesis file saved to $HOME/genesis.json"

# Get validator node ID
NODE_ID=$($BINARY tendermint show-node-id)
log "Primary Validator Node ID: $NODE_ID"
echo "Node ID: $NODE_ID" > $HOME/primary_validator_info.txt
echo "P2P Address: localhost:$P2P_PORT" >> $HOME/primary_validator_info.txt

# Start the chain
log "Starting the Primary Validator..."
$BINARY start

log "Primary Validator setup complete. If you encounter any issues, please check the logs above."
