#!/usr/bin/env bash
# Local v5 chain in Docker for the harness: one validator, the genesis council (cooluser,
# council_member1, council_member2, 30s ballots) and the genesis exchange rate, as
# scripts/setup_primary_validator.sh of this repository seats them.
#
#   scripts/local-chain.sh up               start a fresh chain, wait for blocks, add the test keys
#   scripts/local-chain.sh run [ARGS...]    run the harness in the container (default: all) and collect the report
#   scripts/local-chain.sh test [ARGS...]   up, run, down: exits with the harness exit code
#   scripts/local-chain.sh sh 'COMMAND'     run a command in the container
#   scripts/local-chain.sh height | logs | down
#
# Environment:
#   VERANA_IMAGE      image holding veranad, bash, python3, curl, jq and tini (default verana-node:local),
#                     e.g. docker build -f docker/veranad.Dockerfile -t verana-node:local . at the repository root
#   NODE_REPO         verana-node checkout whose scripts/ start the chain (default this repository)
#   CONTAINER         container name (default verana-harness-local)
#   EPOCH_LENGTH      epoch length (default 120s, so journey 901 reaches a boundary; set it empty for the node default)
#   PUBLISH           ports to publish, e.g. 26657:26657,1317:1317 to run the harness from the host (default none)
#   CHAIN_MEMORY      docker --memory limit (default none)
#   HARNESS_BIN       a linux harness binary to use instead of building one from this checkout
#   HARNESS_HOME_DIR  keyring the harness uses in the container (default /root/.verana, the genesis keys)
#   REPORT_DIR        where run copies the report (default journey_results/reports/<container>-<UTC time>)
#   KEEP_CHAIN=1      test leaves the chain running
#   Passed to the harness when set: FAUCET_MNEMONIC FAUCET_KEY COUNCIL_MNEMONICS SHORT_EPOCH_MAX JOURNEY_TIMEOUT GAS
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NODE_REPO="${NODE_REPO:-$(cd "$ROOT/.." && pwd)}"
IMAGE="${VERANA_IMAGE:-verana-node:local}"
C="${CONTAINER:-verana-harness-local}"
EPOCH="${EPOCH_LENGTH-120s}"
NODE_SCRIPTS=/opt/harness-node-scripts

log() { echo "[local-chain] $*" >&2; }
die() { log "$*"; exit 2; }

height() {
  docker exec "$C" sh -c 'curl -s localhost:26657/status | jq -r .result.sync_info.latest_block_height' 2>/dev/null || echo 0
}

up() {
  docker image inspect "$IMAGE" >/dev/null 2>&1 || die "image $IMAGE not found: build one with docker/veranad.Dockerfile and set VERANA_IMAGE"
  for f in setup_primary_validator.sh add_genesis_exchange_rate.py set_genesis_total_supply.py; do
    [ -f "$NODE_REPO/scripts/$f" ] || die "$NODE_REPO/scripts/$f not found: NODE_REPO must be a verana-node checkout"
  done
  local setup="$NODE_SCRIPTS/setup_primary_validator.sh"
  docker rm -f "$C" >/dev/null 2>&1 || true
  local args=(--name "$C" --label verana-harness=1 --entrypoint /usr/bin/tini -e "SETUP=$setup")
  [ -n "$EPOCH" ] && args+=(-e "EPOCH_LENGTH=$EPOCH")
  [ -n "${CHAIN_MEMORY:-}" ] && args+=(--memory "$CHAIN_MEMORY")
  if [ -n "${PUBLISH:-}" ]; then
    for p in ${PUBLISH//,/ }; do args+=(-p "$p"); done
  fi
  docker create "${args[@]}" "$IMAGE" -- bash -c 'mkdir -p /work && bash "$SETUP" > /root/setup.log 2>&1' >/dev/null
  docker cp -q "$NODE_REPO/scripts/." "$C:$NODE_SCRIPTS"
  docker start "$C" >/dev/null
  log "started $C from $IMAGE${EPOCH:+ with EPOCH_LENGTH=$EPOCH}, waiting for blocks"
  local h=0
  for _ in $(seq 1 180); do
    h=$(height)
    [[ "$h" =~ ^[0-9]+$ ]] && [ "$h" -ge 2 ] && break
    sleep 1
  done
  if ! [[ "$h" =~ ^[0-9]+$ ]] || [ "$h" -lt 2 ]; then
    log "the chain did not start; tail of /root/setup.log:"
    docker exec "$C" tail -n 40 /root/setup.log >&2 || true
    exit 1
  fi
  docker cp -q "$ROOT/scripts/setup_accounts.sh" "$C:/work/setup_accounts.sh"
  docker exec "$C" bash /work/setup_accounts.sh >/dev/null
  log "$C is up at height $h ($(docker exec "$C" sh -c 'curl -s localhost:26657/status | jq -r .result.node_info.network'))"
}

harness_bin() {
  if [ -n "${HARNESS_BIN:-}" ]; then
    echo "$HARNESS_BIN"
    return
  fi
  local arch out
  arch=$(docker image inspect -f '{{.Architecture}}' "$IMAGE")
  out="$(mktemp -d)/harness"
  log "building the harness for linux/$arch"
  (cd "$ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -o "$out" ./cmd)
  echo "$out"
}

run_harness() {
  docker inspect "$C" >/dev/null 2>&1 || die "no container $C: run up first"
  local bin
  bin=$(harness_bin)
  docker cp -q "$bin" "$C:/usr/local/bin/harness"
  [ -n "${HARNESS_BIN:-}" ] || rm -rf "$(dirname "$bin")"
  local args=("$@")
  [ ${#args[@]} -gt 0 ] || args=(all)
  local envs=(-e NETWORK=local -e NODE_RPC=http://localhost:26657 -e NODE_REST=http://localhost:1317 -e "HOME_DIR=${HARNESS_HOME_DIR:-/root/.verana}")
  for v in FAUCET_MNEMONIC FAUCET_KEY COUNCIL_MNEMONICS SHORT_EPOCH_MAX JOURNEY_TIMEOUT GAS; do
    [ -n "${!v:-}" ] && envs+=(-e "$v")
  done
  docker exec "$C" sh -c 'rm -rf /work/report && mkdir -p /work/report'
  log "harness ${args[*]}"
  set +e
  docker exec -w /work "${envs[@]}" "$C" harness "${args[@]}" \
    --json /work/report/report.json --markdown /work/report/summary.md --logs /work/report/logs
  local rc=$?
  set -e
  local dest="${REPORT_DIR:-$ROOT/journey_results/reports/$C-$(date -u +%Y%m%dT%H%M%SZ)}"
  mkdir -p "$dest"
  docker cp -q "$C:/work/report/." "$dest/"
  docker exec "$C" tail -n 2000 /root/setup.log > "$dest/node-tail.log" 2>/dev/null || true
  log "report in $dest (harness exit code $rc)"
  return $rc
}

cmd="${1:-}"
[ $# -gt 0 ] && shift
case "$cmd" in
  up) up ;;
  run) run_harness "$@" ;;
  test)
    up
    rc=0
    run_harness "$@" || rc=$?
    [ "${KEEP_CHAIN:-}" = 1 ] || docker rm -f "$C" >/dev/null
    exit $rc
    ;;
  sh) docker exec -i -w /work "$C" bash -c "$*" ;;
  height) height ;;
  logs) docker exec "$C" tail -n "${1:-100}" /root/setup.log ;;
  down) docker rm -f "$C" >/dev/null && log "removed $C" ;;
  *) sed -n '2,24p' "$0" | sed 's/^# \{0,1\}//'; exit 2 ;;
esac
