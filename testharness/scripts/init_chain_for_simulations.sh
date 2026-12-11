#!/bin/bash
# scripts/init_chain_for_simulations.sh
# 
# This script initializes a fresh Verana blockchain chain for simulations and client tests.
# It sets up:
# - A council of 3 corporations (one per key: cooluser, council_member1, council_member2), 30s ballot, no min execution delay
# - All necessary configuration for running simulations

set -e

# Function to log messages
log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') - $1"
}

# Use sed -i.bak for portable in-place editing (works on both macOS and Linux)
sedi() { sed -i.bak "$@" && rm -f "${@: -1}.bak"; }

# Variables
CHAIN_ID="vna-testnet-1"
MONIKER="validator1"
BINARY="veranad"
HOME_DIR="$HOME/.verana"
GENESIS_JSON_PATH="$HOME_DIR/config/genesis.json"
APP_TOML_PATH="$HOME_DIR/config/app.toml"
CONFIG_TOML_PATH="$HOME_DIR/config/config.toml"
VALIDATOR_NAME="cooluser"
VALIDATOR_AMOUNT="1000000000000000000uvna"
SEED_PHRASE_COOLUSER="pink glory help gown abstract eight nice crazy forward ketchup skill cheese"
SEED_PHRASE_COUNCIL_MEMBER1="answer effort virtual mother muffin stadium buddy air enact luggage burger slim couch brass sight merge legend aspect clown boss august wish unknown wasp"
SEED_PHRASE_COUNCIL_MEMBER2="kitchen enough rough enforce bamboo easily exchange bullet error phone please razor claim quarter bounce stereo execute path pool series invite lucky warfare next"
# Local document of version 1 of each genesis corporation's governance framework
CGF_DOC='"doc_url":"https://example.com/corporation-governance-framework.pdf","doc_digest_sri":"sha384-iXPlds1m5yD2uOxs8evnG1sBsKGE5piPHLFzYML8oOcrffrOHPK4XEvYugu/Qxzz"'
# Local document of version 1 of the network governance framework; a first genesis refuses the default placeholder
NGF_DOC='{"language":"en","doc_url":"https://example.com/local-network-governance-framework.pdf","doc_digest_sri":"sha384-C0cSNAEpjLIwSGDvgzOPYZe5sHk8xzdYYOt8qFiZnw7GITb5Pr3hclfqq4YVTkLm"}'

# Default ports for primary validator
P2P_PORT="26656"
RPC_PORT="26657"
API_PORT="1317"
GRPC_PORT="9090"
GRPC_WEB_PORT="9091"

log "Starting Primary Validator setup for simulations..."

# Initialize the chain
log "Initializing the chain..."
$BINARY init $MONIKER --chain-id $CHAIN_ID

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

# Replace all occurrences of "stake" with "uvna" in genesis.json
log "Replacing 'stake' with 'uvna' in genesis.json..."
sedi 's/stake/uvna/g' "$GENESIS_JSON_PATH"

# Council members (vote only; cooluser is the seated validator)
log "Adding council member keys and genesis accounts..."
echo "$SEED_PHRASE_COUNCIL_MEMBER1" | $BINARY keys add council_member1 --recover --keyring-backend test
echo "$SEED_PHRASE_COUNCIL_MEMBER2" | $BINARY keys add council_member2 --recover --keyring-backend test
$BINARY add-genesis-account council_member1 1000000000000uvna --keyring-backend test
$BINARY add-genesis-account council_member2 1000000000000uvna --keyring-backend test

# Seat the council: one corporation per key, cooluser's runs this node; short windows for simulations.
# A 60 s unbonding time suits throwaway local chains only, and the evidence window must not outlast it.
log "Seating the council of corporations in genesis..."
COUNCIL_FILE="$HOME_DIR/config/council.json"
PUBKEY=$($BINARY comet show-validator)
cat > "$COUNCIL_FILE" <<EOF
{"network_framework":$NGF_DOC,"corporations":[
 {"vid":"did:example:council-1","language":"en",$CGF_DOC,"members":["$VALIDATOR_NAME"],"funds":"10000000uvna","validator":{"moniker":"$MONIKER","pubkey":$PUBKEY}},
 {"vid":"did:example:council-2","language":"en",$CGF_DOC,"members":["council_member1"],"funds":"10000000uvna"},
 {"vid":"did:example:council-3","language":"en",$CGF_DOC,"members":["council_member2"],"funds":"10000000uvna"}]}
EOF
# Genesis exchange rate (XRG), fed by the validator key: without it no fee can be computed.
python3 "$(dirname "$0")/../../scripts/add_genesis_exchange_rate.py" "$GENESIS_JSON_PATH" "$($BINARY keys show $VALIDATOR_NAME -a --keyring-backend test)"

$BINARY genesis add-council "$COUNCIL_FILE" \
    --voting-period 30s \
    --min-execution-period 0s \
    --unbonding-time 60s \
    --evidence-max-age-duration 60s \
    --evidence-max-age-num-blocks 10 \
    --keyring-backend test

if [ $? -ne 0 ]; then
    log "Error: Failed to seat the council."
    exit 1
fi
# At the first genesis vna_total_supply is the uvna supply.
python3 "$(dirname "$0")/../../scripts/set_genesis_total_supply.py" "$GENESIS_JSON_PATH"
$BINARY genesis validate

# Configure ports in app.toml
sedi "s/:1317/:$API_PORT/" "$APP_TOML_PATH"
sedi "s/:9090/:$GRPC_PORT/" "$APP_TOML_PATH"
sedi "s/:9091/:$GRPC_WEB_PORT/" "$APP_TOML_PATH"

# Configure ports in config.toml
sedi "s/:26656/:$P2P_PORT/" "$CONFIG_TOML_PATH"
sedi "s/:26657/:$RPC_PORT/" "$CONFIG_TOML_PATH"

# Enable API and CORS
log "Updating API and CORS settings..."
sedi 's/enable = false/enable = true/' "$APP_TOML_PATH"
sedi 's/swagger = false/swagger = true/' "$APP_TOML_PATH"
sedi 's/enabled-unsafe-cors = false/enabled-unsafe-cors = true/' "$APP_TOML_PATH"
sedi 's/cors_allowed_origins = \[\]/cors_allowed_origins = \["*"\]/' "$CONFIG_TOML_PATH"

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

# Print simulation configuration summary
log "=========================================="
log "Simulation Configuration Summary"
log "=========================================="
log "Council: corporations of cooluser, council_member1, council_member2 (2 of 3 to pass)"
log "Ballot: 30s, min execution: 0s"
log ""
log "The chain starts below; then run the TS client tests: cd ts-proto/test && npm run test:co-ec-gf"
log "=========================================="

# Start the chain
log "Starting the Primary Validator..."
$BINARY start

log "Primary Validator setup complete. If you encounter any issues, please check the logs above."

