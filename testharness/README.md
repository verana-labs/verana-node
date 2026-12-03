# Verana Test Harness

End-to-end journeys against a running Verana chain, one per v5 message group: corporations and
sponsorship, governance framework acceptance, ecosystems, verifiable services and VS accounts,
credential schemas, delegate authorizations, trust deposits, accreditations and onboarding, credential
exchanges, digests, exchange rates, network fees and the epoch payout. `journey-suite.md` describes
what each journey verifies.

## Prerequisites

- Go 1.26.8 (go.mod)
- A running Verana node; for the epoch payout journey (901), started with a short epoch:
  `EPOCH_LENGTH=120s ./scripts/setup_primary_validator.sh`
- The test accounts: `./scripts/setup_accounts.sh` (from `testharness/`)

## Configuration

```bash
export ADDRESS_PREFIX="verana"
export HOME_DIR="~/.verana"
export NODE_RPC="http://localhost:26657"
export GAS="auto"  # or a fixed gas limit, e.g. "500000"
```

Every transaction pays the exact required fee: the client reads `network_gas_price_native` from the
gas price query (`/td/v1/gas-price`) and signs `fee = gas_limit × price`.

## Usage

```bash
go run cmd/main.go 801   # one journey
./scripts/run_all.sh     # every journey, in order
```

## Journeys

| ID | Journey |
|----|---------|
| 1 | Create Corporation (Corp A) + bootstrap delegate authorization |
| 2 | Update Corporation + CO queries |
| 3 | Corporation governance framework: add document, increase version, queries |
| 4 | Create Corporation with a VS account, sponsorship and Set Sponsor |
| 20–25 | Create, update and archive an ecosystem, its governance framework, queries |
| 26 | Governance framework acceptance by corporations and delegates |
| 30 | Verifiable services and VS account authorization |
| 101–102 | Ecosystem operations with delegate authorization |
| 110 | AUTHZ-CHECK-5: delegable message from an unregistered corporation |
| 201–202 | Credential schema operations with delegate authorization |
| 313 | Delegate authorizations: spend limit, fee allowance, revoke |
| 401 | Network slash, repayment and exclusion of a trust deposit |
| 501 | Store and Revoke Digest, digest expiry |
| 601 | Exchange rates: council, feeder, Get Price |
| 701 | Root accreditations, self-created entries, expiry and revocation |
| 702 | Onboarding: start, withdraw, validate, renew |
| 703 | Trigger Resolver, participation slash and exclusion |
| 704 | Credential issuance and presentation settlement |
| 801 | Network fees: required fee, fee grants, gas cap, sponsor |
| 901 | Distribution pool payout at an epoch boundary |

Journeys 2–3 and 20–25 reuse what 1 and 20 saved in `journey_results/`, 102 what 101 saved, 202 what
201 saved; the others build their own corporations with the fixtures in `lib/corporation.go` and
`lib/ecosystem.go`. Journey 26 activates a new network governance framework version: on a chain where it
has run, journeys 2, 3, 21–25, 102 and 202 fail when rerun alone, since the corporations they reuse
never accepted that version.

## Project Structure

```
testharness/
├── cmd/main.go          # journey dispatch
├── journeys/            # one file per journey
├── lib/
│   ├── checks.go        # expectations, events, balances, block time
│   ├── client.go        # client paying the network gas price
│   ├── corporation.go   # accounts, corporations, proposals, services, sponsorship
│   ├── council.go       # council proposals
│   ├── ecosystem.go     # ecosystems, participants, VS accounts
│   ├── fees.go          # gas price, required fee, gas caps, explicit-fee transactions
│   ├── fixtures.go      # schema template, saved journey results
│   ├── helpers.go       # group and delegate helpers of the earlier journeys
│   └── queries.go
└── scripts/             # accounts, run_all.sh
```

## Troubleshooting

- **insufficient fee**: the network gas price changed at an epoch boundary between signing and
  execution; rerun the journey.
- **epoch ... ends at ...**: journey 901 needs a chain started with a short `EPOCH_LENGTH`.
- **Connection refused**: check that the node answers at `NODE_RPC`.
