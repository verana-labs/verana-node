# Verana Test Harness (v5)

End-to-end journeys against a running Verana v5 chain. Each journey sends the messages of one area of
the VPR v5 specification and checks what the spec requires of them: the refusal of each precondition
with its error, the events, the resulting state through the queries, and the exact amounts whenever
money moves. The harness runs against a local chain, devnet or testnet, one journey at a time or as a
suite that skips what the network cannot run, prints a summary and writes a JSON report.

The harness lives in `testharness/` of verana-node and builds as part of the node's Go module
(`github.com/verana-labs/verana-node/testharness/...`, no `go.mod` of its own), so it always runs against
the node code next to it. It needs Go 1.26.8 (the node's `go.mod`) and, for a local chain, Docker. The
commands below run from `testharness/` unless they say otherwise.

## Quick start: a local Docker chain

1. Build a node image at the repository root with `docker/veranad.Dockerfile`:

   ```bash
   docker build -f docker/veranad.Dockerfile -t verana-node:local .
   ```

   With a prebuilt binary the image builds in seconds:

   ```bash
   CGO_ENABLED=0 GOOS=linux GOARCH=$(go env GOARCH) go build -o build/veranad-linux-$(go env GOARCH) ./cmd/veranad
   docker build -f docker/veranad.Dockerfile -t verana-node:local \
     --build-arg USE_PREBUILT=true --build-arg PREBUILT_BINARY=build/veranad-linux-$(go env GOARCH) .
   ```

2. Run every journey on a fresh chain, from the repository root:

   ```bash
   testharness/scripts/local-chain.sh test
   ```

`scripts/local-chain.sh test` starts a single-validator chain in a container with the repository's
`scripts/setup_primary_validator.sh` (genesis council of three corporations held by `cooluser`,
`council_member1` and `council_member2`, 30 s ballots, the genesis exchange rate, `EPOCH_LENGTH=120s`),
waits for blocks, adds the test keys (`scripts/setup_accounts.sh`), builds the harness for the
container, runs `harness all` in it and copies the report to
`journey_results/reports/<container>-<time>/`: `report.json`, `summary.md`, `logs/journey-NNNN.log`
and the tail of the node log. It removes the chain and exits with the harness exit code. The 118
journeys take about 2 h 25 min with `EPOCH_LENGTH=120s`. To shorten a run, give each part of the ids its own
chain (`CONTAINER=hv-a scripts/local-chain.sh test 1 2 3 ...`, one container per part): the parts run in
parallel, each passing on its own fresh chain.

Step by step:

```bash
scripts/local-chain.sh up              # a fresh chain, kept running
scripts/local-chain.sh run 401 501     # some journeys
scripts/local-chain.sh run             # every journey
scripts/local-chain.sh sh 'veranad q td params'
scripts/local-chain.sh down
```

`scripts/local-chain.sh` with no argument lists its settings (`CONTAINER`, `EPOCH_LENGTH`, `PUBLISH`,
`HARNESS_HOME_DIR`, `REPORT_DIR`, ...). `NODE_REPO` points it at the scripts of another verana-node
checkout; by default it uses this repository's.

To run the harness from the host instead, publish the ports and give it the local genesis keys, which
need no `veranad` on the host:

```bash
PUBLISH=26657:26657,1317:1317 scripts/local-chain.sh up
export NETWORK=local HOME_DIR=$PWD/journey_results/keyring \
  FAUCET_MNEMONIC="pink glory help gown abstract eight nice crazy forward ketchup skill cheese" \
  COUNCIL_MNEMONICS="answer effort virtual mother muffin stadium buddy air enact luggage burger slim couch brass sight merge legend aspect clown boss august wish unknown wasp,kitchen enough rough enforce bamboo easily exchange bullet error phone please razor claim quarter bounce stereo execute path pool series invite lucky warfare next"
go run ./cmd all
```

## Configuration

Everything comes from the environment (`.env.example` lists it):

| Variable | Default | Meaning |
|---|---|---|
| `NETWORK` | `local` when `NODE_RPC` is unset or on this host | `local`, `devnet`, `testnet` or another name: presets for `NODE_RPC` and `HOME_DIR`, and whether `local` journeys run. Required when `NODE_RPC` is on another host: the harness stops rather than take a remote node for a disposable one |
| `NODE_RPC` | the preset | CometBFT RPC: `http://localhost:26657`, `http://node1.devnet.verana.network:26657`, `http://node1.testnet.verana.network:26657` |
| `NODE_REST` | port 1317 of the RPC host | REST endpoint (`lib.PlatformRESTGet`) |
| `CHAIN_ID` | the node's | expected chain id; the harness stops when the node runs another chain |
| `ADDRESS_PREFIX` | `verana` | bech32 prefix |
| `HOME_DIR` | `~/.verana` on local, `~/.verana-harness/<network>` elsewhere | keyring directory: the journeys create their accounts there |
| `KEYRING_BACKEND` | `test` | keyring backend |
| `GAS` | `auto` | gas limit of a transaction: `auto` (simulation × 1.5) or a number; the node deducts gas × network gas price (`/td/v1/gas-price`), the client declares twice that (below) |
| `FAUCET_MNEMONIC` | | the faucet, imported into the keyring |
| `FAUCET_KEY` | `cooluser` | the faucet, a keyring name or address, when `FAUCET_MNEMONIC` is unset |
| `COUNCIL_MNEMONICS` | | council member keys, comma separated, imported into the keyring; the council keys already in the keyring count too |
| `SHORT_EPOCH_MAX` | `5m` | `short-epoch` journeys run only when `epoch_length` is at most this |
| `JOURNEY_TIMEOUT` | `30m` | a journey running longer fails |
| `KEEP_KEYS` | | `1` keeps the keys the run created; by default the harness deletes them at the end of the run |

The faucet funds every account and corporation the journeys create (`lib.Account`, `lib.NewCorporation`,
and `lib.SendFunds` from `lib.COOLUSER_ADDRESS`). A coin the faucet lacks comes from the genesis
`cooluser` when the keyring holds it. Several journeys sign with `cooluser` as a funded account without
any authorization: on a keyring without one, the harness imports the faucet under that name, or creates
a `cooluser` key and funds it from the faucet. The run header shows the faucet and its balance, the
summary what it spent: about 350,000 VNA for the whole suite on a local chain.

Each run creates several hundred keys (`lib.Account` with `lib.Unique` names). At the end of the run the
harness deletes them, so the keyring does not grow from run to run; off a local chain it first sends their
coins back to the faucet and keeps the few it could not empty. `KEEP_KEYS=1` keeps them all. Coins held
by the corporations the journeys created (group policy accounts, deposits) stay where they are.

The client signs every transaction at twice the network gas price it reads at start, the most one epoch
boundary can raise it (NET-FEE-1); the node deducts only the required fee (NET-FEE-2).

## Networks

| | local | devnet / testnet |
|---|---|---|
| Faucet | genesis `cooluser` | `FAUCET_MNEMONIC` of a funded account |
| Council | genesis keys in the keyring | `COUNCIL_MNEMONICS` of council members, when you hold them |
| Keyring | `~/.verana` | `~/.verana-harness/<network>` |

The harness needs a v5 node. Against a v4 node it stops before any journey with `network gas price of
<chain>, which a v5 node serves`: on 2026-12-09 devnet (`vna-devnet-1`) and testnet (`vna-testnet-1`)
still ran v0.10.8.

A journey declares what it needs; `harness all` skips it, with the reason, when the run does not meet
it:

| Need | Met when | Journeys |
|---|---|---|
| `council` | the keyring votes for enough council seats to pass a council proposal (`lib.HasCouncil()`) | 9, 26, 36, 37, 44, 45, 46, 61, 65, 66, 210, 314, 315, 316, 318, 320, 401, 402, 403, 601, 602, 603, 702, 714, 715, 741, 746, 802, 901, 902, 903, 904, 950, 960, 1010 |
| `creation-fees` | every creation fee is positive, or `council` is met to set them | 1, 3, 4, 5, 6, 11, 14, 15, 16, 17, 30, 31, 202, 313, 501 |
| `short-epoch` | `epoch_length` ≤ `SHORT_EPOCH_MAX` | 901, 902, 903, 904 |
| `local` | `NETWORK=local` | 26 and 44 (activate network framework versions every corporation must then accept), 37, 66 and 903 (disable the genesis exchange rate), 702 and 741 (price in the genesis coin `uusdc` of the local `cooluser`, which 741 also feeds as that rate's feeder), 901 (sets the distribution parameters), 960 (adds and removes validators) |

So on devnet or testnet without council keys, the 35 `council` journeys skip, and the 15
`creation-fees` journeys too while a creation fee is 0. Journeys only add to a network:
they create their own corporations, services and ecosystems under fresh names and never assume an empty
chain. A council key lets the `council` journeys that are not `local` act on the network: they change
module parameters and restore them (also when they fail), slash and exclude their own corporations, and
create or reuse exchange rates (401 slashes its own corporation, 601 creates or reuses the EUR/uvna rate,
USD when EUR is the main currency, and moves it within `max_deviation_bps`; 602, 603 and 1010 each create
a rate between two fiat currencies that no rate pairs yet, since rates cannot be deleted). When
a creation fee (`corporation_creation_fee`, `ecosystem_creation_fee`, `credential_schema_creation_fee`,
`gf_document_creation_fee`, `digest_creation_fee`, `vs_creation_fee`) is 0, the first journey that needs it
positive has the council give every one that is 0 a value (3, 4, 2, 1, 1 and 5 minor units of the main fiat
currency) in one proposal (`lib.EnsureCreationFees`), and the runner restores the former values at the end of
the run. Run them on a shared
network only when its other users can see parameters change for a few minutes.

## Running

```text
harness list [--json]             the journeys: id, area, needs, the journeys whose results it reuses
harness all [flags]               every journey in id order, skipping those whose needs are not met
harness <id> [<id> ...] [flags]   these journeys, in this order
```

| Flag | |
|---|---|
| `--area a,b` | `all` only: the journeys of these areas, with the journeys they reuse |
| `--skip id,id` | `all` only: leave these out |
| `--json FILE` | the report: chain, faucet, council, each journey's status, time, failed checks and known deviations |
| `--markdown FILE` | the summary table in Markdown |
| `--logs DIR` | the output of each journey in `DIR/journey-NNNN.log` |
| `--timeout D` | fail a journey running longer than `D` |
| `--force` | run journeys whose needs are not met |
| `--dry-run` | show what would run or skip, and why |

Each journey ends as `PASS`, `KNOWN` (passed, with deviations of the node from the spec recorded with
`Checks.Known`), `SKIP` or `FAIL`. A journey that printed a failed check fails even if it returned no
error; one that runs past `--timeout` has its context cancelled and fails once it has stopped, so it
never overlaps the next. A journey that failed while the genesis exchange rate moved (a feeder on a
shared network) is run once more, since it priced its amounts before its transactions; the report notes
it. The exit code is 1 when a journey fails, 2 on a usage or configuration error. `make all` and
`scripts/run_all.sh` run `harness all` too.

Order: journeys 2 and 3 reuse the corporation journey 1 saved in `journey_results/`, 21 to 25 the
ecosystem of 20, 102 what 101 saved and 202 what 201 saved. `harness all` brings in those journeys
with `--area` and skips a journey whose source did not pass. Journey 26 activates a new network
governance framework version, which the corporations saved by 1, 101 and 201 never accept: `all` runs
it after 202. Run alone, `harness 2` reuses what journey 1 saved in an earlier run on the same chain.

## Journeys

`harness list` prints every registered journey (118 today). The 27 the harness started with are
described in `journey-suite.md`, the others in `docs/journeys/<area>.md`; `docs/COVERAGE.md` maps every
message and query to the journeys that exercise it, and `docs/KNOWN-DEVIATIONS.md` lists the deviations
of the node from the spec that the journeys record.

```text
ID    AREA  NEEDS                      REUSES  JOURNEY
1     co    creation-fees              -       Create Corporation (Corp A) and bootstrap delegate authorization
2     co    -                          1       Update Corporation and corporation queries
3     gf    creation-fees              1       Corporation governance framework: add documents, increase version, queries
4     co    creation-fees              -       Create Corporation with a VS account, sponsorship and Set Sponsor
5     co    creation-fees              -       Create Corporation: entry, group, framework, identifier, creation fees and event
6     co    creation-fees              -       Create Corporation: every basic and fee check refuses
7     co    -                          -       Update Corporation: delegate and proposal paths, no-op, ownership and authorization
8     co    -                          -       Get Corporation and co Params: versions, active only, preferred language
9     co    council                    -       co Update Module Parameters: council only, the creation fee and its effect
10    co    -                          -       Set Sponsor: live sponsorship only, expiry, period, switch and clear
11    co    creation-fees              -       Grant Sponsorship: checks, allowance slot, raise-only terms, remaining spend, fee allowance
12    co    -                          -       Revoke Sponsorship: delegate and proposal paths, election, allowance, refusals
13    co    -                          -       Get and List Sponsorships: keys, limits, derived active flag
14    co    creation-fees              -       Funding account: the active sponsor pays, or the corporation, or nobody
15    co    creation-fees              -       Sponsorship cycles and expiry: reset at first use, absolute end
16    co    creation-fees              -       Sponsored network fees: both allowances consumed, fallbacks, stricter cap wins
17    co    creation-fees              -       Sponsored corporation holding nothing: fee and registration fee paid by its sponsor
20    ec    -                          1       Create Ecosystem (ec-alpha) and ecosystem queries
21    ec    -                          1,20    Ecosystem governance framework: add documents
22    ec    -                          1,20    Ecosystem governance framework: increase the active version
23    ec    -                          1,20    Update Ecosystem
24    ec    -                          1,20    Archive and unarchive an ecosystem
25    ec    -                          1,20    Ecosystem and governance framework queries
26    gf    council,local              -       Governance framework acceptance by corporations and delegates
30    vs    creation-fees              -       Verifiable services and VS account authorization
31    vs    creation-fees              -       Register Verifiable Service: paths, creation fee, funding and refusals
32    vs    -                          -       Update Verifiable Service: set, adjust, move and clear the VS account configuration
33    vs    -                          -       VS account budget: spend within the cycle, refusal beyond it, reset; fee allowance
34    vs    -                          -       Rotate Verifiable Identifier: transition windows, VID reuse and refusals
35    vs    -                          -       VS queries: Params, Get Verifiable Service, List Verifiable Services
36    vs    council                    -       vs Update Module Parameters and the vs_account_fee_period of de: council only, validation and effect
37    vs    council,local              -       Register Verifiable Service refused while the genesis exchange rate is disabled
40    gf    -                          -       Governance framework documents: drafts of a corporation and an ecosystem
41    gf    -                          -       Governance framework activation: corporation and ecosystem versions, acceptance deadlines
42    gf    -                          -       Ecosystem framework acceptance: Accept Governance Framework Version and GF-CHECK-3
43    gf    -                          -       Delegate acceptance of the corporation framework: Accept Corporation Governance Framework and GF-CHECK-2
44    gf    council,local              -       Network governance framework: council drafts, activation, grace and GF-CHECK-1
45    gf    council                    -       Governance framework parameters: List and Update Module Parameters
46    gf    council                    -       Acceptance grace expiry: exits of GF-CHECK-3, VS accounts and the group path under GF-CHECK-2
60    ec    -                          -       Create Ecosystem: preconditions, state, events, shared identifier, group path
61    ec    council                    -       Create Ecosystem: creation fees, delegate spend, funding account and sponsor
62    ec    -                          -       Update Ecosystem: service entry move, transition window, no-op, ownership
63    ec    -                          -       Archive Ecosystem: toggle, preconditions, and an archived ecosystem refusing nothing
64    ec    -                          -       Get Ecosystem: nested versions, active_gf_only, preferred_language selection, params
65    ec    council                    -       Ecosystem Update Module Parameters: council only, the creation fee and its effect
66    ec    council,local              -       Create Ecosystem refused while the genesis exchange rate is disabled
101   ec    -                          -       Ecosystem delegate authorization setup: corporation and funds
102   ec    -                          101     Ecosystem operations with delegate authorization (refused, then allowed)
110   de    -                          -       AUTHZ-CHECK-5: delegable message from an unregistered corporation
201   cs    -                          -       Credential schema delegate authorization setup: corporation and funds
202   cs    creation-fees              201     Credential schema operations with delegate authorization (refused, then allowed)
203   cs    -                          -       Create Credential Schema: authorization, ownership, stored entry, canonical schema, events, group path
204   cs    -                          -       Create Credential Schema: JSON Schema validity, drafts, required fields and the size limit
205   cs    -                          -       Create Credential Schema: subject kind, presentation mode, format and anchoring rules
206   cs    -                          -       Create Credential Schema: onboarding modes, verifier schemas, pricing, digest algorithm, validity periods
207   cs    -                          -       Update Credential Schema: mutable attributes, event history, immutables, preconditions
208   cs    -                          -       Archive Credential Schema: toggle, preconditions, and what an archived schema refuses
209   cs    -                          -       Credential schema queries: Get, Render JSON Schema (REST content type), Params, no List
210   cs    council                    -       Credential Schema Update Module Parameters: council only, positive values, enforced on later messages
313   de    creation-fees              -       Delegate authorizations: spend limit, fee allowance, revoke
314   de    council                    -       Every delegable message type through a delegate: authorization, funding account, refusals
315   de    council                    -       Grant and Revoke Delegate Authorization: basic checks, execution, events and queries
316   de    council                    -       AUTHZ-CHECK-1: expiration, spend limit cycles, spend per denom, CGF acceptance
317   de    -                          -       Fee allowances of delegate authorizations: shape, payment, limits, periods, expiry, slot ownership
318   de    council                    -       Execution paths: group proposals, another corporation's group, x/authz refused
319   de    -                          -       AUTHZ-CHECK-3 and AUTHZ-CHECK-4: VS account authorization and fee grant
320   de    council                    -       FUND-CHECK through a delegate: sponsor, fallback, no funding account, credits and refunds
401   td    council                    -       Network slash, repayment and exclusion of a trust deposit
402   td    council                    -       Trust deposit parameters and the network gas price query
403   td    council                    -       Corporation exclusion, full slash and repayment through a proposal
501   di    creation-fees              -       Store and Revoke Digest, digest expiry
502   ex    -                          -       Store Digest: delegate, VS account and group paths, fee-granted VS account, sizes, idempotence
503   ex    -                          -       Revoke Digest: owner, ancestor and controller paths, authority set, anchoring of issued digests
601   xr    council                    -       Exchange rates: council, feeder, Get Price
602   xr    council                    -       Exchange rates: creation checks, state, Get Exchange Rate filters and Get Price
603   xr    council                    -       Exchange rate feeders: deviation bound, min_interval, expiry, revocation and rate expiry
701   ac    -                          -       Root accreditations, self-created entries, expiry and revocation
702   ac    council,local              -       Onboarding: start, withdraw, validate, renew
703   ac    -                          -       Trigger Resolver, participation slash and exclusion
704   ac    -                          -       Credential issuance and presentation settlement
705   ac    -                          -       Onboarding modes: the accreditation tree of every role
706   ac    -                          -       Onboarding escrow, settlement and trust units at native pricing
707   ac    -                          -       Onboarding funded and credited through sponsors
708   ac    -                          -       Onboarded entries: expiry sweep, renewals before and after expiry, successors
709   ac    -                          -       Root accreditations: creation checks, future roots, window and expiry queue
710   ac    -                          -       Self Create Accreditation: modes, windows, bounds and owner-set ends
711   ac    -                          -       Revoke Accreditation and Set Effective Until across an onboarded tree
712   ac    -                          -       Start and Renew Onboarding: each precondition refused
713   ac    -                          -       Validate Onboarding: signers, summary digest, renewal terms and bars
714   ac    council                    -       Accreditation parameters by the council; the exits of a lapsed framework acceptance
715   ac    council                    -       Accreditations of a corporation excluded by the network
716   ac    -                          -       Accreditation queries: List filters and limits, Get, Params
740   ex    -                          -       Exchange settlement in native denom: grantor branches, discounts, per-share rounding, VUA reward, budget and funding
741   ex    council,local              -       Exchange settlement priced in another coin and in fiat; service-entry references under OPEN and CREDENTIAL modes
743   ex    -                          -       Trigger Resolver: VS account, owner and ancestor paths, refusals, no bar or ecosystem acceptance check
744   ex    -                          -       Participation slash: authority, amounts, ledgers, revocations, ecosystem bar and repayment
745   ex    -                          -       Participation exclusion: deposit created and deleted, bar list maintenance, barred parties paid nothing
746   ex    council                    -       Network debt and exclusion of a corporation: exchanges, beneficiaries, VUA reward and participation slash
747   ex    -                          -       Exchange edges: sha512 digests, an entry in renewal, fee-granted VS account without fee limit, holder slashed by its issuer
801   fees  -                          -       Network fees: required fee, fee grants, gas cap, sponsor
802   net   council                    -       Network fees: gas caps of plain fee allowances, summed per message, changed by the council
901   ds    council,short-epoch,local  -       Distribution pool payout at an epoch boundary
902   ds    council,short-epoch        -       Epoch boundaries: pending tu_decay_rate applied, network gas price recomputed within its clamp
903   ds    council,short-epoch,local  -       Disabled genesis exchange rate: payout skipped and not paid later, index declines, fees continue, repayment halts
904   ds    council,short-epoch        -       Distribution pool short of the budgets: paid in order, nothing burned
950   net   council                    -       Update Module Parameters of every module through the council
960   net   council,local              -       Validators: add, remove and self-remove by council decision
1000  qry   -                          -       Queries: module parameters, council and network gas price
1001  qry   -                          -       Queries: Get Corporation
1002  qry   -                          -       Queries: Get Ecosystem
1003  qry   -                          -       Queries: Get Governance Framework Version, Get Ecosystem Acceptance
1004  qry   -                          -       Queries: Get Credential Schema, Render JSON Schema, no List
1005  qry   -                          -       Queries: List and Get Accreditations, Find Beneficiaries
1006  qry   -                          -       Queries: delegate authorizations and sponsorships
1007  qry   -                          -       Queries: Get Digest
1008  qry   -                          -       Queries: Get Trust Deposit, Get Participation Trust Deposit, Get Ecosystem Bar
1009  qry   -                          -       Queries: Get and List Verifiable Services
1010  qry   council                    -       Queries: Get Exchange Rate, Get Price

118 journeys
```

## Adding a journey

1. Write `journeys/journeyNNN_<mod>_<topic>.go` with a `RunXxxJourney(ctx, client) error` and register
   it from the same file; `cmd/main.go` needs no change:

   ```go
   func init() {
       Register(Journey{ID: 710, Area: "ac", Name: "Onboarding: renew before and after expiry", Run: RunAcRenewJourney, Needs: []string{"council"}})
   }
   ```

2. Take the id in the range of its area:

   | Area | Ids |
   |---|---|
   | co | 1–19 |
   | gf | 20–29, 40–59 |
   | ec, cs | 60–89, 101–102, 201–219 |
   | vs | 30–39, 90–99 |
   | de | 110–149, 313–339 |
   | td | 401–419 |
   | di | 501–519 |
   | xr | 601–619 |
   | ac | 701–739 |
   | exchanges | 740–769 |
   | fees | 801–819 |
   | ds | 901–919 |
   | network, council | 950–969 |
   | queries | 1000–1099 |

3. Declare its `Needs`: `council`, `creation-fees`, `short-epoch`, `local`, or none when it runs
   anywhere.
4. Make it network-agnostic: build its own fixtures with the lib (`lib.NewCorporation`,
   `lib.NewEcosystem`, `lib.NewParticipant`, `lib.Account` with `lib.Unique` names), fund through the
   lib, never assume a fresh chain or specific ids, and pass when run twice on the same chain.
5. Check the spec, not just the absence of an error: a `lib.Checks` expectation per step (happy path, a
   refusal per precondition with `lib.ErrIs`, `lib.ErrHas` or `lib.CodeIs`, the events with
   `lib.TxEvents`, the state through the queries, balances before and after with the exact amounts).
   When the node deviates from the spec, record it with `c.Known(expectation, ok, reason)`: the journey
   passes as `KNOWN` and the report lists the deviation. Return `c.Err()`.
6. Return errors instead of calling `os.Exit` or `log.Fatal`, which would end the whole run.
7. Document it in `docs/journeys/<area>.md`, and run `make check` (build, vet, gofmt, unit tests,
   shellcheck).

## CI

The node's workflows run the harness on a local chain built from the commit under test, with the
`veranad` binary of the `build-veranad` job, the image of `docker/veranad.Dockerfile` and
`scripts/local-chain.sh test` (`EPOCH_LENGTH=120s`). `.github/workflows/harness-run.yml` holds the run:
it adds `summary.md` to the job summary and uploads the report as an artifact; the report, which the
harness rewrites after every journey, is copied out of the container in a step that runs even when the
run step failed or timed out.

- `test-harness` in `ci.yml`, on every pull request and push to `main`: a smoke set of 36 journeys with
  at least one per area (about 18 minutes), report `harness-report-smoke`. The run step stops after 60
  minutes.
- `harness-full.yml`, the full suite (about 2 h 25 min; the run step stops after 210 minutes, the job
  after 240), report `harness-report-full`:
  - nightly at 02:00 UTC, against `main`;
  - on demand (`workflow_dispatch`), every journey or the areas given, with the epoch length;
  - on a pull request labelled `full-harness`, when the label is added and on every new commit.

Pull requests from forks skip the harness. `make check` in `testharness/` runs the build, vet, gofmt,
unit tests and shellcheck of the harness; `make test` at the repository root runs its unit tests with the
node's.

## Project structure

```text
cmd/main.go            runner: list, all, ids; built-in registry entries, order, needs, reports
journeys/              one file per journey, registry.go
lib/
  checks.go            expectations, events, balances, block time
  known.go             known deviations of the node from the spec
  client.go            client from the environment, paying the network gas price
  platform_*.go        networks, faucet, council keys, needs, output capture
  corporation.go       accounts, corporations, proposals, services, sponsorship
  council.go           council proposals
  ecosystem.go         ecosystems, participants, VS accounts
  fees.go              gas price, required fee, gas caps, explicit-fee transactions
  fixtures.go          schema template, saved journey results
  helpers.go           group and delegate helpers of the earlier journeys
  queries.go
  <area>_*.go          helpers of one area (ac_, co_, de_, ec_, ex_, gf_, net_, qry_, vs_, xr_), prefixed by it
scripts/
  local-chain.sh       local Docker chain: up, run, test, down
  setup_accounts.sh    test keys of the local chain
  run_all.sh           harness all
  init_chain_for_simulations.sh  local chain of the TypeScript client tests (ci.yml ts-client-tests)
docs/                  platform notes, COVERAGE.md, KNOWN-DEVIATIONS.md, docs/journeys/<area>.md
Makefile               build, list, all, local, check
```

## Troubleshooting

- **no faucet**: the keyring has no `cooluser`; set `FAUCET_MNEMONIC` or `FAUCET_KEY`.
- **insufficient fee**: the network gas price rose above twice the price the run started with (two or
  more raising epoch boundaries, or a long run); rerun the journey.
- **Failed to load journey001 results**: journeys 2–3 and 20–25 reuse journey 1; run `harness all`, or
  1 and 20 first.
- **epoch ... ends at ...**: journey 901 needs a chain started with a short `EPOCH_LENGTH`.
- **CHAIN_ID is ... but the node ... runs ...**: `NODE_RPC` points at another chain.
- **Connection refused**: check that the node answers at `NODE_RPC`.
