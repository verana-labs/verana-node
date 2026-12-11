#!/bin/bash

set -e

# Function to log messages
log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') - $1"
}

# Variables
CHAIN_ID="vna-local-1"
MONIKER="testdev"
BINARY="veranad"
HOME_DIR="$HOME/.verana"
GENESIS_JSON_PATH="$HOME_DIR/config/genesis.json"
APP_TOML_PATH="$HOME_DIR/config/app.toml"
CONFIG_TOML_PATH="$HOME_DIR/config/config.toml"
VALIDATOR_NAME="cooluser"
VALIDATOR_AMOUNT="1000000000000000000uvna"
# Local document of version 1 of each genesis corporation's governance framework
CGF_DOC='"doc_url":"https://example.com/corporation-governance-framework.pdf","doc_digest_sri":"sha384-iXPlds1m5yD2uOxs8evnG1sBsKGE5piPHLFzYML8oOcrffrOHPK4XEvYugu/Qxzz"'
# Local document of version 1 of the network governance framework; a first genesis refuses the default placeholder
NGF_DOC='{"language":"en","doc_url":"https://example.com/local-network-governance-framework.pdf","doc_digest_sri":"sha384-C0cSNAEpjLIwSGDvgzOPYZe5sHk8xzdYYOt8qFiZnw7GITb5Pr3hclfqq4YVTkLm"}'

log "Starting Verana blockchain setup..."

# Initialize the chain
log "Initializing the chain..."
$BINARY init $MONIKER --chain-id $CHAIN_ID --default-denom uvna
if [ $? -ne 0 ]; then
    log "Error: Failed to initialize the chain."
    exit 1
fi

# Add a validator key
log "Adding validator key..."
$BINARY keys add $VALIDATOR_NAME --keyring-backend test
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

# Two more keys, so the council has the three corporations genesis requires
for key in council_member1 council_member2; do
    $BINARY keys add $key --keyring-backend test
    $BINARY add-genesis-account $key 1000000000000uvna --keyring-backend test
done

# Seat the council: one corporation per key, the validator key's runs this node; short windows (overridable).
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
python3 "$(dirname "$0")/add_genesis_exchange_rate.py" "$GENESIS_JSON_PATH" "$($BINARY keys show $VALIDATOR_NAME -a --keyring-backend test)"

$BINARY genesis add-council "$COUNCIL_FILE" \
    --voting-period "${COUNCIL_VOTING_PERIOD:-30s}" \
    --min-execution-period "${COUNCIL_MIN_EXECUTION_PERIOD:-10s}" \
    --unbonding-time "${COUNCIL_UNBONDING_TIME:-60s}" \
    --evidence-max-age-duration "${COUNCIL_UNBONDING_TIME:-60s}" \
    --evidence-max-age-num-blocks 10 \
    --keyring-backend test
if [ $? -ne 0 ]; then
    log "Error: Failed to seat the council."
    exit 1
fi
# At the first genesis vna_total_supply is the uvna supply.
python3 "$(dirname "$0")/set_genesis_total_supply.py" "$GENESIS_JSON_PATH"
$BINARY genesis validate

# Validate genesis file
log "Validating genesis file..."
$BINARY validate-genesis
if [ $? -ne 0 ]; then
    log "Error: Genesis file validation failed."
    exit 1
fi

# Update app.toml
log "Updating app.toml..."
sed -i '' 's/enable = false/enable = true/' "$APP_TOML_PATH"
sed -i '' 's/swagger = false/swagger = true/' "$APP_TOML_PATH"
sed -i '' 's/enabled-unsafe-cors = false/enabled-unsafe-cors = true/' "$APP_TOML_PATH"
if [ $? -ne 0 ]; then
    log "Error: Failed to update app.toml."
    exit 1
fi

# Update config.toml CORS settings
log "Updating CORS settings in config.toml..."
sed -i '' 's/cors_allowed_origins = \[\]/cors_allowed_origins = \["*"\]/' "$CONFIG_TOML_PATH"
if [ $? -ne 0 ]; then
    log "Error: Failed to update CORS settings in config.toml."
    exit 1
fi

# Start the chain
log "Starting the Verana blockchain..."
$BINARY start

log "Setup complete. If you encounter any issues, please check the logs above."