# Verana Blockchain

[![Project Status: Active -- The project has reached a stable, usable state and is being actively developed.](https://img.shields.io/badge/repo%20status-Active-green.svg?style=flat-square)](https://www.repostatus.org/#active)
[![GoDoc](https://img.shields.io/badge/godoc-reference-blue?style=flat-square&logo=go)](https://pkg.go.dev/github.com/verana-labs/verana-node)
[![Go Report Card](https://goreportcard.com/badge/github.com/verana-labs/verana-node?style=flat-square)](https://goreportcard.com/report/github.com/verana-labs/verana-node)
[![Version](https://img.shields.io/github/tag/verana-labs/verana.svg?style=flat-square)](https://github.com/verana-labs/verana-node/releases/latest)
[![License: AGPL-3.0](https://img.shields.io/github/license/verana-labs/verana.svg?style=flat-square)](https://github.com/verana-labs/verana-node/blob/main/LICENSE)
[![Discord](https://badgen.net/badge/icon/discord?icon=discord&label)](https://discord.com/invite/edjaFn252q)

Verana Blockchain is a Verifiable Public Registry (VPR) providing foundational infrastructure for decentralized trust ecosystems. As a sovereign Layer 1 appchain built on the Cosmos SDK, Verana enables trustless verification of credentials and services across ecosystems through a standardized trust registry framework.

Verana serves as a public registry of registries, allowing organizations to create and manage their own ecosystems with defined credential schemas, roles for issuers, verifiers, and grantors, and custom business models. The platform facilitates trust resolution, enabling applications to validate roles and permissions in real time through a standardized API.

Key capabilities:

- **Ecosystem Management**: Create and govern trust ecosystems, a public registry of registries, across trust domains
- **Corporation & Governance Framework**: Register on-chain corporations and publish versioned governance framework documents
- **Credential Schemas**: Define credential schemas with custom issuance and verification policies
- **Accreditations**: Accredit ecosystems, issuers, verifiers and grantors on a credential schema, with validator onboarding and expiry
- **Delegated Operations**: Authorize delegates to execute messages on behalf of an authority (AUTHZ-CHECK delegation)
- **Trust Deposit**: Trust units minted from deposits, with slashing, repayment and exclusion
- **Supporting Registries**: On-chain exchange-rate and content-digest primitives
- **Trust Resolution (roadmap)**: Standard API supporting the Trust Registry Query Protocol (TRQP)

Verana is designed to bridge the gap between centralized trust models and the decentralized web, enabling trustworthy digital interactions across ecosystems while preserving privacy and sovereignty.

For frontend transaction signing debugging, see the Amino sign bench notes in `ts-proto/test/README.md`.

## Modules

Verana is composed of the following Cosmos SDK modules (spec v4-rc2):

| Module | Path | Spec | Responsibility |
|--------|------|------|----------------|
| Ecosystem | `x/ec` | MOD-EC | Trust ecosystems; a registry of registries (formerly Trust Registry) |
| Corporation | `x/co` | MOD-CO | On-chain corporations that own ecosystems and govern via group policies |
| Governance Framework | `x/gf` | MOD-GF | Governance framework documents and versioning |
| Credential Schema | `x/cs` | MOD-CS | Credential schema definitions with issuance/verification policies |
| Accreditation | `x/ac` | MOD-AC | Accreditations of a verifiable service: issuer, verifier, grantor and ecosystem roles |
| Delegation | `x/de` | MOD-DE | Delegate authorizations that delegate message execution (AUTHZ-CHECK) |
| Trust Deposit | `x/td` | MOD-TD | Trust unit ledger, slashing, repayment and exclusion |
| Exchange Rate | `x/xr` | MOD-XR | Token/credit exchange-rate management |
| Digest | `x/di` | MOD-DI | Content digest registry |

## ⚠️ Devnet Status (Temporary)

> **This section is temporary.** It reflects module readiness for the current devnet
> bring-up against spec v4-rc2 and will be removed as the remaining v4-rc2 PRs merge.

All nine modules are wired into the chain, so every transaction is submittable on devnet,
except the Accreditation (`x/ac`) messages, which are not wired yet.
What differs is how far each module has been aligned with the v4-rc2 entity model:

**Built to the v4-rc2 entity model (current devnet focus)**

- **Ecosystem** (`x/ec`): create, update, and archive ecosystems; attach governance framework documents
- **Corporation** (`x/co`): create and update corporations
- **Governance Framework** (`x/gf`): add governance framework documents and promote active versions
- **Delegation** (`x/de`): grant and revoke delegate authorizations (authz bootstrap only)

**Implemented but predating v4-rc2, under active rework (use with caution)**

- **Credential Schema** (`x/cs`)
- **Accreditation** (`x/ac`): entity, expiry and queries; its messages are not wired yet
- **Trust Deposit** (`x/td`)
- **Digest** (`x/di`)
- **Exchange Rate** (`x/xr`)

These predate the v4-rc2 entity rename and are being reworked and re-journeyed
(issues #308-#316, #329). Once that lands, this section is removed and the modules fold
into the descriptions above.

## System Requirements

These system specifications have been tested and are recommended for running a Verana node:

- Quad Core or larger AMD or Intel (amd64) CPU
- 32GB RAM
- 1TB SSD/NVMe Storage
- 50MBPS+ bidirectional internet connection

While Verana can run on lower-spec hardware, you may experience reduced performance or stability issues.

## Prerequisites

- **Go 1.26.8+** ([Installation Guide](https://golang.org/doc/install))
- **Docker** (optional, for local multi-validator network)
- **jq** (optional, for JSON parsing in scripts)

## Installation

### 1. Clone the Repository

```bash
git clone https://github.com/verana-labs/verana-node.git
cd verana-node
```

### 2. Install Dependencies

```bash
# Download Go modules
go mod download

# Verify dependencies
go mod verify
```

### 3. Build and Install

```bash
# Install the veranad binary to $GOPATH/bin
make install

# Or build without installing
make build

# Verify installation
veranad version
```

The `veranad` binary will be installed to `$GOPATH/bin`. Make sure `$GOPATH/bin` is in your `PATH`.

## Development

### For Developers Modifying Protobuf Files

**Note:** The following steps are only required if you are modifying `.proto` files or contributing to the codebase. Most users can skip this section.

If you need to modify protobuf definitions or regenerate generated code:

#### Install Ignite CLI v28.10.0

```bash
# Download Ignite v28.10.0
curl https://get.ignite.com/cli@v28.10.0 | bash

# Move to a location in your PATH
sudo mv ignite /usr/local/bin/ignite
# Or on some systems:
# mv ignite ~/.local/bin/ignite

# Verify installation
ignite version
```

You should see Ignite CLI version `v28.x.y` and Cosmos SDK v0.54.x.

#### Generate Protobuf Files

After making changes to any `.proto` files:

```bash
# Generate all protobuf files (Go, Swagger, TypeScript)
make proto-all

# Or generate individually:
make proto-gen          # Generate Go protobuf files
make proto-swagger      # Generate Swagger/OpenAPI docs
make proto-ts          # Generate TypeScript proto package
make proto-clean        # Clean generated files
```

#### Generate OpenAPI Documentation

```bash
# Generate OpenAPI documentation
ignite generate openapi --clear-cache --enable-proto-vendor

# Update version in generated file
VER=$(veranad version)
FILE="./docs/static/openapi.yml"

sed -i '' -E \
  -e "s/(\"version\"[[:space:]]*:[[:space:]]*)\"version not set\"/\\1\"$VER\"/" \
  -e "s/^([[:space:]]*version[[:space:]]*:[[:space:]]*)\"?version not set\"?/\\1\"$VER\"/" \
  "$FILE"
```

## Starting the Blockchain

### Option 1: Single Validator (Quick Start)

```bash
# Initialize and start a single validator chain
./scripts/setup_primary_validator.sh
```

This script will:
- Initialize the chain with chain ID `vna-local-1`
- Create a validator account (`cooluser`)
- Fund the account with genesis tokens
- Configure gas prices and CORS
- Start the blockchain node

The chain will be accessible at:
- **RPC**: `http://localhost:26657`
- **REST API**: `http://localhost:1317`
- **gRPC**: `localhost:9090`
- **gRPC-Web**: `localhost:9091`

### Option 2: Multi-Validator Network (Docker)

For testing with multiple validators:

```bash
# Build Docker image
cd local-test
./build.sh

# Start 3-validator network
./setup-validators.sh

# Stop network
./cleanup.sh
```

See [local-test/setup-guide.md](local-test/setup-guide.md) for detailed instructions.

### Published Docker image tags

The CD workflow pushes the canonical image to `veranalabs/verana-node` on each release.
Each release gets an immutable version tag, for example `v0.10.5`.
A stable release from `main` also moves the floating tags `latest`, `v0` and `v0.10`.
A dev release from `main` also moves the floating tags `dev`, `v0-dev`, `v0.10-dev` and `v0.10.5-dev`.
A release from a `release/**` branch moves only the tags of its own line.

```bash
# Newest stable release
docker pull veranalabs/verana-node:latest

# Newest dev release from main
docker pull veranalabs/verana-node:dev
```

### Docker on Apple Silicon (M-series Macs)

The published `veranalabs/verana-node` Docker images are currently built for
`linux/amd64` only. Running them on Apple Silicon under QEMU emulation
(`platform: linux/amd64`) is known to crash with Go runtime faults every
30–60 minutes ([#20](https://github.com/verana-labs/verana-node/issues/20)).

Build a native `linux/arm64` image locally instead:

```bash
# From the repository root — builds for your host platform
make docker-build

# Equivalent direct invocation
docker build -f docker/veranad.Dockerfile -t verana-node:local .
```

The canonical Dockerfile cross-compiles, so building for another platform
never emulates the Go toolchain:

```bash
docker buildx build --platform linux/amd64 -f docker/veranad.Dockerfile -t verana-node:local-amd64 .
```

### Option 3: Manual Setup

```bash
# Initialize chain (the genesis gets consensus block max_gas 100000000)
veranad init mymoniker --chain-id vna-local-1

# Add three member keys with genesis accounts
for k in alice bob carol; do
  veranad keys add $k --keyring-backend test
  veranad genesis add-genesis-account $k 1000000000000uvna --keyring-backend test
done

# Seat the council: one corporation per key, each with the document of version 1 of its governance framework;
# alice's runs this node's validator (no gentx). network_framework is the document of version 1 of the network
# governance framework: a first genesis refuses the placeholder of the default genesis.
DOC='"doc_url":"https://example.com/gf.pdf","doc_digest_sri":"sha384-iXPlds1m5yD2uOxs8evnG1sBsKGE5piPHLFzYML8oOcrffrOHPK4XEvYugu/Qxzz"'
NGF='{"language":"en","doc_url":"https://example.com/ngf.pdf","doc_digest_sri":"sha384-C0cSNAEpjLIwSGDvgzOPYZe5sHk8xzdYYOt8qFiZnw7GITb5Pr3hclfqq4YVTkLm"}'
cat > council.json <<EOF
{"network_framework":$NGF,"corporations":[
 {"vid":"did:example:a","language":"en",$DOC,"members":["alice"],"funds":"10000000uvna",
  "validator":{"moniker":"mymoniker","pubkey":$(veranad comet show-validator)}},
 {"vid":"did:example:b","language":"en",$DOC,"members":["bob"],"funds":"10000000uvna"},
 {"vid":"did:example:c","language":"en",$DOC,"members":["carol"],"funds":"10000000uvna"}]}
EOF
# Each corporation may also set "threshold", "voting_period" and "min_execution_period" for its own policy
# (defaults: 1, the council's --voting-period, 0); it can change them later by its own proposal.
veranad genesis add-council council.json --keyring-backend test

# Seed the genesis exchange rate (fed by alice): without it no fee or deposit can be computed
python3 scripts/add_genesis_exchange_rate.py ~/.verana/config/genesis.json $(veranad keys show alice -a --keyring-backend test)

# vna_total_supply must equal the uvna supply of the genesis
python3 scripts/set_genesis_total_supply.py ~/.verana/config/genesis.json

# Run the module checks and the node's InitChain on the file
veranad genesis validate

# Start the chain
veranad start
```

## Common Make Commands

```bash
# Building
make install          # Install veranad binary
make build            # Build binary to build/ directory
make build-linux      # Build for Linux
make clean            # Clean build artifacts

Notes:
- `make build` on macOS/Linux keeps Ledger enabled when your toolchain supports it.
- `make build-linux` cross-compiles to Linux from macOS with `LEDGER_ENABLED=false` to avoid missing CGO/HID deps.
- Release binaries are produced without Ledger; build from source on Linux with `LEDGER_ENABLED=true make build` if you need Ledger support.

# Development
make lint             # Run linter
make format           # Format code
make test             # Run unit tests
make test-all         # Run all tests
make test-coverage    # Run tests with coverage

# Protobuf
make proto-all        # Generate all protobuf files
make proto-gen        # Generate Go protobuf files
make proto-swagger    # Generate Swagger docs
make proto-ts         # Generate TypeScript proto package
make proto-clean      # Clean generated files
make proto-lint       # Lint protobuf files

# Help
make help             # Show all available commands
```

## Git Hooks (Lint-Only)

To catch new lint issues without reformatting files, enable the repo hook:

```bash
git config core.hooksPath scripts/githooks
```

The hook runs `golangci-lint` with `--new-from-rev=<merge-base>` (against `origin/main`) and does not modify files. It also blocks whitespace-only diffs for any staged files. For TypeScript, it checks staged files with `eslint` or `prettier` if available.

## Testing

### Unit Tests

```bash
# Run unit tests
make test

# Run all tests (unit, ledger, race)
make test-all

# Run with coverage
make test-coverage
```

### Test Harness

The Verana test harness is a comprehensive end-to-end testing framework that validates all Verana blockchain modules and their interactions through realistic user journeys. It includes:

- **19 Journey Tests**: Complete end-to-end workflows covering trust registry creation, credential issuance, permission management, DID operations, and more
- **Automated Test Execution**: Scripts to run individual journeys or execute the full test suite sequentially

The test harness simulates real-world usage patterns, ensuring that all Verana features work correctly together. Each journey represents a complete user workflow, from account setup through complex multi-step operations.

For detailed information on running journeys, configuring the test environment, and understanding simulation results, see the **[Test Harness & Simulations Guide](testharness/README.md)**.

**Quick Start:**

```bash
# Run a specific journey
cd testharness
./scripts/setup_accounts.sh
go run cmd/main.go 1

# Run all journeys (1-19)
./scripts/run_all.sh
```

## Joining the Mainnet

Instructions for joining the Verana Mainnet will be provided prior to the network launch.

## Contributing

Contributing guidelines will be available in the repository once the project reaches its public development phase.

## License

This project is licensed under the GNU Affero General Public License v3.0 (AGPL-3.0) - see the LICENSE file for details.
