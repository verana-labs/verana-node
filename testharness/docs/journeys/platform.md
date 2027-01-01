# Platform (h10)

The platform owns no journey id. It runs the journeys: the registry entries of the 27 built-in
journeys, the runner (`harness list | all | <id> ...`), the configuration of local, devnet and testnet
runs, the faucet and council keys, the local Docker chain and the CI workflow. `docs/platform.md`
explains how they work, `README.md` how to use them.

## Registry entries of the built-in journeys

`cmd/main.go` registers them unless a journey file registers the same id. Messages and checks of each
are in `journey-suite.md`.

| ID | Area | Name | Needs | Reuses |
|---|---|---|---|---|
| 1 | co | Create Corporation (Corp A) and bootstrap delegate authorization | creation-fees | |
| 2 | co | Update Corporation and corporation queries | | 1 |
| 3 | gf | Corporation governance framework: add documents, increase version, queries | creation-fees | 1 |
| 4 | co | Create Corporation with a VS account, sponsorship and Set Sponsor | creation-fees | |
| 20 | ec | Create Ecosystem (ec-alpha) and ecosystem queries | | 1 |
| 21 | ec | Ecosystem governance framework: add documents | | 1, 20 |
| 22 | ec | Ecosystem governance framework: increase the active version | | 1, 20 |
| 23 | ec | Update Ecosystem | | 1, 20 |
| 24 | ec | Archive and unarchive an ecosystem | | 1, 20 |
| 25 | ec | Ecosystem and governance framework queries | | 1, 20 |
| 26 | gf | Governance framework acceptance by corporations and delegates | council, local | runs after 2, 3, 21–25, 102, 202 |
| 30 | vs | Verifiable services and VS account authorization | creation-fees | |
| 101 | ec | Ecosystem delegate authorization setup: corporation and funds | | |
| 102 | ec | Ecosystem operations with delegate authorization (refused, then allowed) | | 101 |
| 110 | de | AUTHZ-CHECK-5: delegable message from an unregistered corporation | | |
| 201 | cs | Credential schema delegate authorization setup: corporation and funds | | |
| 202 | cs | Credential schema operations with delegate authorization (refused, then allowed) | creation-fees | 201 |
| 313 | de | Delegate authorizations: spend limit, fee allowance, revoke | creation-fees | |
| 401 | td | Network slash, repayment and exclusion of a trust deposit | council | |
| 501 | di | Store and Revoke Digest, digest expiry | creation-fees | |
| 601 | xr | Exchange rates: council, feeder, Get Price | council | |
| 701 | ac | Root accreditations, self-created entries, expiry and revocation | | |
| 702 | ac | Onboarding: start, withdraw, validate, renew | council, local | |
| 703 | ac | Trigger Resolver, participation slash and exclusion | | |
| 704 | ac | Credential issuance and presentation settlement | | |
| 801 | fees | Network fees: required fee, fee grants, gas cap, sponsor | | |
| 901 | ds | Distribution pool payout at an epoch boundary | council, short-epoch, local | |

Why these needs:

- `council`: 26, 401, 601, 702 and 901 pass council proposals (`lib.CouncilAct`).
- `creation-fees`: 1, 3, 4, 30, 202, 313 and 501 call `lib.EnsureCreationFees`, a council proposal that gives
  every creation fee that is 0 a value (all are 0 by default); the runner restores the former values at the
  end of the run. The co and vs journeys 5, 6, 11, 14, 15, 16, 17 and 31 declare the same need.
- `local`: 26 activates a network governance framework version with a 30 s grace, after which every
  corporation of the network that did not accept it is refused; 901 sets the distribution parameters,
  foundation account included, and does not restore them; 702 needs the genesis coin `uusdc` of the
  local `cooluser`.
- `short-epoch`: 901 waits for epoch boundaries; it refuses an epoch ending more than 10 minutes out,
  and the runner skips it above `SHORT_EPOCH_MAX` (5 minutes by default) so a run never waits for more
  than a few short epochs.

## Queries and messages the platform sends

No VPR message of its own: it funds accounts with `bank` `MsgSend` from the faucet, and reads
`poa` Council, `group` GroupPolicyInfo and GroupMembers (council keys), `td` Params and Get Network Gas
Price (fees, epoch length), the Params of `co`, `ec`, `cs`, `gf`, `di` and `vs` (creation fees) and `bank` Balance.

## Verification

All on 2026-12-09, node main 7f38c1e (kit image `liveaudit:main`, chain setup copied from the node
checkout with `NODE_REPO`), one container `hv-h10`, `EPOCH_LENGTH=120s`. Outputs in `logs/`.

| Run | What | Result |
|---|---|---|
| `logs/static-checks.txt` | `go build ./...`, `go vet ./...`, `gofmt -l .`, `go test ./...` (capture test: `Checks.Known` lines counted as known deviations, fixed ones apart), shellcheck of the scripts, actionlint of the workflow | all clean |
| `logs/harness-list.txt` | `harness list`, `harness list --json`, no chain needed | 27 journeys with area, needs and reuses |
| `logs/all-fresh-chain/` | `scripts/local-chain.sh test all` on a fresh chain | PASS 27, KNOWN 0, SKIP 0, FAIL 0 in 19m50s, exit code 0; faucet spent 42,018,156,264 uvna |
| `logs/faucet-alt/` | on that chain, a new key funded with 50,000 VNA by cooluser, its mnemonic as `FAUCET_MNEMONIC`, `run 1 4` | both PASS; the harness imported the key as `faucet`; it paid 3,330,476,068 uvna, the report's `faucet_spent`; cooluser's balance did not move |
| `logs/all-second-run/` | `scripts/local-chain.sh run all` again on that chain | PASS 27, KNOWN 0, SKIP 0, FAIL 0 in 18m9s, exit code 0 |
| `logs/all-no-council/` | a fresh chain; the harness keyring (`HARNESS_HOME_DIR=/root/nocouncil`) holds only a funded key that has no council seat, given as `FAUCET_MNEMONIC` and imported as `cooluser`; `run all` | PASS 19, SKIP 8, FAIL 0 in 8m43s, exit code 0: 26, 401, 601, 702 and 901 skipped for council keys (0 of 3 seats), 4, 30 and 313 for `vs_registration_deposit` 0; the others pass with a zero deposit |
| `logs/selection-dry-runs.txt` | `--area`, `--skip`, explicit ids, `--area` with ids | `--area gf` brings in 1 for 3, `--area ec` brings in 1 for 20–25; `--skip` and explicit order kept; `--area` with ids refused (exit 2) |
| `logs/network-presets.txt` | `NETWORK=devnet` and `testnet` dry runs against the real endpoints; `CHAIN_ID` mismatch; unknown network; bad arguments | exit 2 with the reason each time: devnet and testnet run v0.10.8, which serves no network gas price |

Dry runs inside the chain container (no transaction) checked the council detection: the genesis keys
vote for 3 of 3 seats; an empty keyring given the genesis `cooluser` as `FAUCET_MNEMONIC` and the two
council members as `COUNCIL_MNEMONICS` (imported as `council_key1`, `council_key2`) also votes for 3 of
3; a keyring holding one council member votes for 1 of 3, and 401 and 901 skip with that reason;
`NETWORK=devnet` against the local node skips 26, 702 and 901 as `local`.

No built-in journey records a known deviation, so no run shows `KNOWN`; the capture test
(`lib/platform_capture_test.go`) shows the runner counting the lines `Checks.Known` prints.

## Not covered

- The image of `docker/veranad.Dockerfile` was not built here (disk and time): the runs used the kit
  image built from node main 7f38c1e, which holds the same tools (`tini` at `/usr/bin/tini`, bash,
  python3, curl, jq), with the chain scripts copied from the node checkout as `NODE_REPO` does in CI.
- The workflows were not run on GitHub.
- No run on devnet or testnet: both run v0.10.8 (v4), which the v5 harness cannot drive.

`scripts/create_test_accounts.sh`, which nothing called, was removed. `scripts/init_chain_for_simulations.sh`
stays: the TypeScript client tests of `ci.yml` start their chain with it.
