# Harness platform

How the runner, the configuration, the faucet and the council keys work. `README.md` covers using
them.

## Runner (`cmd/main.go`)

- **Registry.** Journey files register themselves (`journeys.Register` in an `init`). `cmd/main.go`
  registers the 27 built-in journeys, skipping an id a journey file already registered, so a file can
  take over a built-in entry.
- **Selection.** `all` takes every journey, or those of `--area`, adds the journeys whose saved results
  they reuse (`dependsOn`), removes `--skip`, sorts by id and then holds back the journeys of
  `runAfter` until their predecessors in the run are done (26 after 2, 3, 21–25, 102 and 202). `harness
  <id> ...` runs exactly the ids given, in that order.
- **Needs.** Before each journey the runner evaluates its needs against the chain and keyring at that
  moment (`lib.PlatformUnmetAll`), so a journey that changes the council or parameters affects the
  decisions after it. An unmet need skips the journey with the reason, unless `--force`.
- **Statuses.** Each journey runs in its own goroutine with a context that expires after `--timeout`;
  a panic or a returned error is `FAIL`. At the timeout the runner cancels the context and waits for the
  journey to return before it starts the next one, so two journeys never overlap; deferred restores use
  `lib.CleanupContext`, which outlives that cancellation. While a journey runs, `os.Stdout` goes through
  `lib.PlatformCapture`, which copies every line to the terminal and the journey's log and reads the
  lines `lib.Checks` prints: `✅` expectations that held, `❌` those that failed, `⚠️ ...: known
  deviation, ...` from `Checks.Known` and `✅ ... (known deviation ... no longer reproduces)`. A journey
  that printed a failed expectation is `FAIL` even when it returned no error; one that returns no error
  but printed a known deviation is `KNOWN`. Journeys keep their signature (`func(ctx, client) error`);
  nothing else is needed for the runner to count their deviations.
- **Dependencies.** A journey whose source journey ran in the same invocation and did not pass is
  skipped rather than failed.
- **Rate moves.** Journeys price deposits and fees through Get Price before the transactions that pay them,
  and set up exact amounts (one unit short of a deposit) at that price. When a journey fails and the
  `updated` time of the genesis exchange rate changed during it (a feeder on a shared network), the runner
  runs it once more and the report says so; on a local chain nothing moves that rate.
- **End of the run.** The runner has the council restore `vs_registration_deposit` when
  `lib.EnsureRegistrationDeposit` raised it during the run (`lib.RestoreRegistrationDeposit`), then deletes
  the keys the run created (`lib.PlatformPruneKeys`, see below).
- **Reports.** After each journey the runner rewrites the JSON report and the Markdown summary, so an
  interrupted run leaves its results. The exit code is 1 when a journey failed, 2 on a usage or
  configuration error (including a faucet holding nothing).

### JSON report

```json
{
  "harness": "verana-node/testharness",
  "command": "harness all --json report/report.json",
  "started": "...", "finished": "...", "duration_seconds": 1800,
  "chain": {
    "network": "local", "chain_id": "vna-testnet-1",
    "node_rpc": "http://localhost:26657", "node_rest": "http://localhost:1317", "home_dir": "/root/.verana",
    "faucet": "cooluser", "faucet_address": "verana1...", "faucet_balance": "...uvna",
    "council": {"seats": 3, "controlled": 3, "passes": true},
    "epoch_length": "2m0s", "short_epoch_max": "5m0s"
  },
  "faucet_spent": "...uvna",
  "totals": {"PASS": 27, "KNOWN": 0, "SKIP": 0, "FAIL": 0},
  "journeys": [
    {"id": 1, "area": "co", "name": "...", "needs": [], "status": "PASS", "duration_seconds": 16.2,
     "reason": "skip reason or error", "passed_checks": 9, "failed_checks": [], "known_deviations": [],
     "fixed_deviations": [], "log": "logs/journey-0001.log"}
  ]
}
```

A journey run twice because the genesis exchange rate moved carries `"retried": true`.

## Configuration (`lib/client.go`, `lib/platform_config.go`)

`lib.DefaultConfig()` reads the environment and applies the `NETWORK` presets. Without `NETWORK` the run
is `local` only when `NODE_RPC` is unset or on a loopback address; `lib.NewClient` stops on a remote
`NODE_RPC` without `NETWORK`, so a forgotten setting cannot let the `local` journeys change a shared
network. `lib.NewClient` builds the client, stops when `CHAIN_ID` differs from the node's, reads the
network gas price and signs every transaction at twice it (`lib.GasPriceMargin`: one epoch boundary can at
most double the price, NET-FEE-1, and only the required fee is deducted, NET-FEE-2), then imports the
faucet and council keys. `lib.PlatformConfig()` returns the configuration of the run,
`lib.PlatformIsLocal()` whether `NETWORK` is `local`, `lib.PlatformRESTGet(ctx, path, &out)` decodes a
REST response of the node.

## Faucet (`lib/platform_keys.go`)

1. `FAUCET_MNEMONIC`: the key is imported, or reused when the keyring already holds its address. On a
   keyring without `cooluser` it takes that name, else `faucet`.
2. `FAUCET_KEY`: a keyring name or address.
3. Otherwise `cooluser`, the local genesis account.

`lib.PlatformFund` sends from the faucet; a coin the faucet does not hold enough of comes from the
genesis `cooluser` (`lib.COOLUSER_ADDRESS`) when the keyring holds it, as for the second genesis coin
`uusdc` of journey 702. `lib.Account`, `lib.NewCorporation` and `lib.SendFunds` from
`lib.COOLUSER_ADDRESS` all fund through it, so the journeys that name `COOLUSER_ADDRESS` use the faucet
of the run. When the faucet is not `cooluser`, `NewClient` creates a `cooluser` key if the keyring has
none, and the runner tops `cooluser` up to 20 VNA (`lib.PlatformFundSigner`): journeys sign with it as
a funded account that holds no authorization. Coins a journey no longer needs (a drained corporation)
go back to the faucet of the run (`lib.PlatformFaucetAddress`), never to a well-known address.

## Keys of a run (`lib/platform_prune.go`)

`lib.Account` and `lib.NewKey` create the journeys' keys under `lib.Unique` names (several hundred per
full run) and record them. At the end of the run `lib.PlatformPruneKeys` deletes them. Off a local chain
it first sends each key's coins, less the fee, to the faucet, every transaction broadcast before any is
waited for (each key signs only its own), and keeps a key whose coins it could not send. `KEEP_KEYS=1`,
`--dry-run` or an interrupted run keep every key. The fixed keys of the earlier journeys
(`corp_a_*`, `group_*` and `ec_delegate`, `cs_group_*` and `cs_delegate`) are created once per keyring and reused.

## Council keys (`lib/platform_council.go`)

`COUNCIL_MNEMONICS` imports each mnemonic (as `council_keyN`, or reuses a key with its address). The
council journeys find their voters among the keyring's accounts (`lib.CouncilVoters`): for each council
seat, the first member of the seat corporation's group held in the keyring. `lib.PlatformCouncil`
mirrors that choice: a seat counts when that member's weight alone passes the seat corporation's
decision policy, and the run has a council when the council group's decision policy passes with the
weights of the seats counted (the group module's own `Allow`). `lib.HasCouncil()` answers that for the
client `NewClient` created.

## Local chain (`scripts/local-chain.sh`)

The container runs `scripts/setup_primary_validator.sh` of the repository (or of the checkout `NODE_REPO`
names), copied into `/opt/harness-node-scripts`. It uses tini as entrypoint, so the
image of `docker/veranad.Dockerfile` and an image without an entrypoint both work. `run` copies a
harness built for the image's architecture into the container, runs it against `localhost` with
`HOME_DIR=/root/.verana` (the genesis keys), then copies `/work/report` and the tail of the node log
out. Nothing is published on the host unless `PUBLISH` says so, so several chains can run side by side
under different `CONTAINER` names.
