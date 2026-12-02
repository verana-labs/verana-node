#!/usr/bin/env bash

set -euo pipefail

log() {
  echo "$(date '+%Y-%m-%d %H:%M:%S') - $1"
}

if [[ "${OSTYPE:-}" == "darwin"* ]]; then
  sed_inplace() { sed -i '' "$@"; }
else
  sed_inplace() { sed -i "$@"; }
fi

VALIDATOR_NUM="${1:-2}"

BINARY="${BINARY:-veranad}"
CHAIN_ID="${CHAIN_ID:-${VERANA_CHAIN_ID:-vna-testnet-1}}"
PRIMARY_HOME="${PRIMARY_HOME:-$HOME/.verana}"
PRIMARY_RPC="${PRIMARY_RPC:-tcp://127.0.0.1:26657}"
PRIMARY_HTTP_RPC="${PRIMARY_HTTP_RPC:-http://127.0.0.1:26657}"

SECONDARY_HOME="${SECONDARY_HOME:-$HOME/.verana${VALIDATOR_NUM}}"
VALIDATOR_NAME="${VALIDATOR_NAME:-validator${VALIDATOR_NUM}}"
MONIKER="${MONIKER:-validator${VALIDATOR_NUM}}"

PORT_OFFSET=$(( (VALIDATOR_NUM - 1) * 100 ))
SECONDARY_P2P_PORT="${SECONDARY_P2P_PORT:-$((26656 + PORT_OFFSET))}"
SECONDARY_RPC_PORT="${SECONDARY_RPC_PORT:-$((26657 + PORT_OFFSET))}"
SECONDARY_API_PORT="${SECONDARY_API_PORT:-$((1317 + PORT_OFFSET))}"
SECONDARY_GRPC_PORT="${SECONDARY_GRPC_PORT:-$((9090 + PORT_OFFSET))}"
SECONDARY_GRPC_WEB_PORT="${SECONDARY_GRPC_WEB_PORT:-$((9091 + PORT_OFFSET))}"

FUND_AMOUNT="${FUND_AMOUNT:-1500000000uvna}"
TX_FEES="${TX_FEES:-800000uvna}"
SECONDARY_LOG_PATH="${SECONDARY_LOG_PATH:-/tmp/verana-validator${VALIDATOR_NUM}.log}"

SECONDARY_MNEMONIC="${SECONDARY_MNEMONIC:-real spring program old collect circle scout survey earth wall north town become lottery response submit shallow garage bird wedding dial loop original melody}"

wait_for_rpc() {
  local endpoint="$1"
  local attempts="${2:-120}"

  for i in $(seq 1 "$attempts"); do
    if curl -fsS "${endpoint}/status" >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  return 1
}

validator_count() {
  curl -fsS "${PRIMARY_HTTP_RPC}/validators" | tr -d '\n' | awk '{print gsub(/"address"/, "&")}'
}

wait_for_validator_set_size() {
  local expected="$1"
  local attempts="${2:-120}"

  for i in $(seq 1 "$attempts"); do
    local count
    count="$(validator_count || echo 0)"
    if [[ "${count:-0}" -ge "$expected" ]]; then
      log "Validator set size is ${count} (expected >= ${expected})"
      return 0
    fi
    sleep 2
  done
  return 1
}

send_funds_with_retry() {
  local to_address="$1"
  local max_attempts=5

  for attempt in $(seq 1 "$max_attempts"); do
    if "$BINARY" tx bank send \
      cooluser \
      "$to_address" \
      "$FUND_AMOUNT" \
      --chain-id "$CHAIN_ID" \
      --keyring-backend test \
      --home "$PRIMARY_HOME" \
      --node "$PRIMARY_RPC" \
      --fees "$TX_FEES" \
      --gas 800000 \
      --gas-adjustment 1.3 \
      -y >/tmp/secondary-validator-fund.log 2>&1; then
      return 0
    fi

    log "Funding tx failed (attempt ${attempt}/${max_attempts}), retrying..."
    sleep 3
  done

  return 1
}

# tx_wait runs "veranad tx" with the keyring of home, waits for the block and prints the committed tx as JSON.
tx_wait() {
  local home="$1" hash out
  shift
  hash="$("$BINARY" tx "$@" --keyring-backend test --home "$home" --node "$PRIMARY_RPC" --chain-id "$CHAIN_ID" \
    --fees "$TX_FEES" --gas 1000000 -y -o json -b sync | jq -r .txhash)"
  for _ in $(seq 1 30); do
    sleep 1
    out="$("$BINARY" q tx "$hash" --node "$PRIMARY_RPC" -o json 2>/dev/null)" || continue
    if [[ "$(echo "$out" | jq -r .code)" != "0" ]]; then
      echo "$out" | jq -r .raw_log >&2
      return 1
    fi
    echo "$out"
    return 0
  done
  echo "tx ${hash} was not committed" >&2
  return 1
}

# council_seat_of prints the council seat, a corporation policy address, whose group has the member.
council_seat_of() {
  local seats
  seats="$("$BINARY" q poa council --node "$PRIMARY_RPC" -o json | jq -c .members)"
  "$BINARY" q group groups-by-member "$1" --node "$PRIMARY_RPC" -o json |
    jq -r --argjson seats "$seats" '[(.groups // [])[].admin | select(. as $a | $seats | index($a))][0] // empty'
}

# as_corporation has member key of the keyring in home execute the messages of a JSON array through its corporation corp.
as_corporation() {
  local home="$1" key="$2" corp="$3" messages="$4" member file
  member="$("$BINARY" keys show "$key" -a --keyring-backend test --home "$home")"
  file="$SECONDARY_HOME/proposal-${key}.json"
  jq -n --arg corp "$corp" --arg member "$member" --argjson messages "$messages" \
    '{group_policy_address: $corp, proposers: [$member], title: "council act", summary: "executed by the corporation", metadata: "", messages: $messages}' > "$file"
  tx_wait "$home" group submit-proposal "$file" --exec try --from "$key"
}

log "Bootstrapping secondary validator ${VALIDATOR_NUM}..."
log "Chain ID: ${CHAIN_ID}"
log "Primary RPC: ${PRIMARY_HTTP_RPC}"
log "Secondary home: ${SECONDARY_HOME}"

if ! wait_for_rpc "$PRIMARY_HTTP_RPC" 120; then
  log "Error: primary RPC did not become ready at ${PRIMARY_HTTP_RPC}"
  exit 1
fi

log "Preparing secondary home..."
rm -rf "$SECONDARY_HOME"
"$BINARY" init "$MONIKER" --chain-id "$CHAIN_ID" --home "$SECONDARY_HOME" >/tmp/secondary-validator-init.log 2>&1

if ! "$BINARY" keys show "$VALIDATOR_NAME" --keyring-backend test --home "$SECONDARY_HOME" >/dev/null 2>&1; then
  echo "$SECONDARY_MNEMONIC" | "$BINARY" keys add "$VALIDATOR_NAME" --recover --keyring-backend test --home "$SECONDARY_HOME" >/tmp/secondary-validator-key.log 2>&1
fi

SECONDARY_ADDRESS="$("$BINARY" keys show "$VALIDATOR_NAME" -a --keyring-backend test --home "$SECONDARY_HOME")"
PRIMARY_NODE_ID="$("$BINARY" tendermint show-node-id --home "$PRIMARY_HOME")"

cp "$PRIMARY_HOME/config/genesis.json" "$SECONDARY_HOME/config/genesis.json"

APP_TOML_PATH="$SECONDARY_HOME/config/app.toml"
CONFIG_TOML_PATH="$SECONDARY_HOME/config/config.toml"

sed_inplace "s/:1317/:${SECONDARY_API_PORT}/" "$APP_TOML_PATH"
sed_inplace "s/:9090/:${SECONDARY_GRPC_PORT}/" "$APP_TOML_PATH"
sed_inplace "s/:9091/:${SECONDARY_GRPC_WEB_PORT}/" "$APP_TOML_PATH"
sed_inplace 's|^address = "tcp://localhost:|address = "tcp://0.0.0.0:|' "$APP_TOML_PATH"
sed_inplace 's|^address = "localhost:|address = "0.0.0.0:|' "$APP_TOML_PATH"

sed_inplace "s/:26656/:${SECONDARY_P2P_PORT}/" "$CONFIG_TOML_PATH"
sed_inplace "s/:26657/:${SECONDARY_RPC_PORT}/" "$CONFIG_TOML_PATH"
sed_inplace "s/:6060/:$((6060 + PORT_OFFSET))/" "$CONFIG_TOML_PATH"
sed_inplace 's|^laddr = "tcp://127.0.0.1:|laddr = "tcp://0.0.0.0:|' "$CONFIG_TOML_PATH"
sed_inplace 's/^timeout_commit = "5s"/timeout_commit = "1s"/' "$CONFIG_TOML_PATH"
sed_inplace 's/^allow_duplicate_ip = false/allow_duplicate_ip = true/' "$CONFIG_TOML_PATH"
sed_inplace "s|^persistent_peers = \".*\"|persistent_peers = \"${PRIMARY_NODE_ID}@127.0.0.1:26656\"|" "$CONFIG_TOML_PATH"

sed_inplace 's/enable = false/enable = true/' "$APP_TOML_PATH"
sed_inplace 's/swagger = false/swagger = true/' "$APP_TOML_PATH"
sed_inplace 's/enabled-unsafe-cors = false/enabled-unsafe-cors = true/' "$APP_TOML_PATH"
sed_inplace 's/cors_allowed_origins = \[\]/cors_allowed_origins = \["*"\]/' "$CONFIG_TOML_PATH"

# The validator is operated by its own corporation, which the council admits and seats by proposal.
CORPORATION="$("$BINARY" q group groups-by-member "$SECONDARY_ADDRESS" --node "$PRIMARY_RPC" -o json 2>/dev/null | jq -r '(.groups // [])[0].admin // empty')"
if [[ -z "$CORPORATION" ]]; then
  log "Funding secondary validator address ${SECONDARY_ADDRESS}..."
  if ! send_funds_with_retry "$SECONDARY_ADDRESS"; then
    log "Error: failed to fund secondary validator after retries."
    cat /tmp/secondary-validator-fund.log || true
    exit 1
  fi
  sleep 3
  log "Creating the corporation of ${MONIKER}..."
  CORPORATION="$(tx_wait "$SECONDARY_HOME" co create-corporation --from "$VALIDATOR_NAME" \
    --members "{\"address\":\"${SECONDARY_ADDRESS}\",\"weight\":\"1\"}" \
    --decision-policy '{"@type":"/cosmos.group.v1.ThresholdDecisionPolicy","threshold":"1","windows":{"voting_period":"60s","min_execution_period":"0s"}}' \
    --language en --vid "did:example:${MONIKER}" --ngf-version 1 \
    --doc-url "https://example.com/corporation-governance-framework.pdf" \
    --doc-digest-sri "sha384-iXPlds1m5yD2uOxs8evnG1sBsKGE5piPHLFzYML8oOcrffrOHPK4XEvYugu/Qxzz" |
    jq -r '.events[] | select(.type=="create_corporation") | .attributes[] | select(.key=="policy_address") | .value')"
  # the operator bonds the validator from the corporation's account
  tx_wait "$SECONDARY_HOME" bank send "$VALIDATOR_NAME" "$CORPORATION" 1000000uvna >/dev/null
fi
OPERATOR_ADDRESS="$("$BINARY" debug addr "$CORPORATION" | awk '/Bech32 Val/ {print $3}')"
log "Corporation ${CORPORATION} operates ${OPERATOR_ADDRESS}."

if "$BINARY" query staking validator "$OPERATOR_ADDRESS" --node "$PRIMARY_RPC" >/dev/null 2>&1; then
  log "Validator ${OPERATOR_ADDRESS} already seated on-chain."
else
  COUNCIL="$("$BINARY" query poa council --node "$PRIMARY_RPC" -o json)"
  COOLUSER_SEAT="$(council_seat_of "$("$BINARY" keys show cooluser -a --keyring-backend test --home "$PRIMARY_HOME")")"
  SEATING="$(jq -n --arg council "$(echo "$COUNCIL" | jq -r .authority)" --arg group "$(echo "$COUNCIL" | jq -r .group_id)" \
    --arg proposer "$COOLUSER_SEAT" --arg corp "$CORPORATION" --arg moniker "$MONIKER" \
    --argjson pubkey "$("$BINARY" tendermint show-validator --home "$SECONDARY_HOME")" '[{
      "@type": "/cosmos.group.v1.MsgSubmitProposal", group_policy_address: $council, proposers: [$proposer], metadata: "",
      title: ("Seat " + $moniker), summary: ("Admit the corporation " + $corp + " to the council and seat its validator"),
      messages: [
        {"@type": "/cosmos.group.v1.MsgUpdateGroupMembers", admin: $council, group_id: $group,
         member_updates: [{address: $corp, weight: "1", metadata: $moniker}]},
        {"@type": "/verana.poa.v1.MsgAddValidator", authority: $council, validator_address: $corp,
         description: {moniker: $moniker, identity: "", website: "", security_contact: "", details: ""}, pubkey: $pubkey}]}]')"
  log "Submitting the seating proposal through cooluser's corporation..."
  PROPOSAL_ID="$(as_corporation "$PRIMARY_HOME" cooluser "$COOLUSER_SEAT" "$SEATING" |
    jq -r '[.events[] | select(.type=="cosmos.group.v1.EventSubmitProposal") | .attributes[] | select(.key=="proposal_id") | .value | gsub("\""; "") | tonumber] | max')"
  log "Voting yes on council proposal ${PROPOSAL_ID} through every seat with a member key in ${PRIMARY_HOME} or \$HOME/.verana*..."
  VOTED=""
  for home in "$PRIMARY_HOME" "$HOME"/.verana?*; do
    [[ -d "$home/keyring-test" ]] || continue
    for voter in $("$BINARY" keys list --list-names --keyring-backend test --home "$home"); do
      seat="$(council_seat_of "$("$BINARY" keys show "$voter" -a --keyring-backend test --home "$home")")"
      [[ -n "$seat" && "$VOTED" != *"$seat"* ]] || continue
      as_corporation "$home" "$voter" "$seat" "[{\"@type\":\"/cosmos.group.v1.MsgVote\",\"proposal_id\":\"${PROPOSAL_ID}\",\"voter\":\"${seat}\",\"option\":\"VOTE_OPTION_YES\",\"metadata\":\"\"}]" >/dev/null
      VOTED="$VOTED $seat"
    done
  done
  YES="$(wc -w <<<"$VOTED" | tr -d ' ')"
  SEATS="$(echo "$COUNCIL" | jq '.members | length')"
  PERCENTAGE="$("$BINARY" q group group-policy-info "$(echo "$COUNCIL" | jq -r .authority)" --node "$PRIMARY_RPC" -o json | jq -r '[.. | .percentage? // empty][0] // empty')"
  if awk -v y="$YES" -v s="$SEATS" -v p="$PERCENTAGE" 'BEGIN { exit !(p != "" && y / s < p) }'; then
    log "Error: only ${YES} of the ${SEATS} council seats have a member key here and voted yes; proposal ${PROPOSAL_ID} needs ${PERCENTAGE} of them. Have the other seats vote yes, then run: ${BINARY} tx group exec ${PROPOSAL_ID}"
    exit 1
  fi
  for attempt in $(seq 1 20); do
    tx_wait "$PRIMARY_HOME" group exec "$PROPOSAL_ID" --from cooluser >/dev/null || true
    if "$BINARY" query staking validator "$OPERATOR_ADDRESS" --node "$PRIMARY_RPC" >/dev/null 2>&1; then break; fi
    sleep 3
  done
  if ! "$BINARY" query staking validator "$OPERATOR_ADDRESS" --node "$PRIMARY_RPC" >/dev/null 2>&1; then
    log "Error: proposal ${PROPOSAL_ID} did not seat ${OPERATOR_ADDRESS} after ${YES} of ${SEATS} yes votes: $("$BINARY" q group proposal "$PROPOSAL_ID" --node "$PRIMARY_RPC" -o json 2>&1 | jq -c '.proposal | {status, executor_result, voting_period_end}' 2>/dev/null)"
    exit 1
  fi
fi

log "Starting secondary validator process..."
nohup "$BINARY" start --home "$SECONDARY_HOME" > "$SECONDARY_LOG_PATH" 2>&1 &
SECONDARY_PID=$!
echo "$SECONDARY_PID" > "/tmp/verana-validator${VALIDATOR_NUM}.pid"

sleep 2
if ! kill -0 "$SECONDARY_PID" >/dev/null 2>&1; then
  log "Error: secondary validator process did not stay alive."
  tail -n 200 "$SECONDARY_LOG_PATH" || true
  exit 1
fi

if ! wait_for_rpc "http://127.0.0.1:${SECONDARY_RPC_PORT}" 60; then
  log "Error: secondary RPC did not become ready on port ${SECONDARY_RPC_PORT}."
  tail -n 200 "$SECONDARY_LOG_PATH" || true
  exit 1
fi

if ! wait_for_validator_set_size 2 120; then
  log "Error: validator set did not reach 2 validators."
  tail -n 200 "$SECONDARY_LOG_PATH" || true
  exit 1
fi

log "Secondary validator bootstrap complete."
