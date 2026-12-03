# Verana TypeScript Client Tests

TypeScript tests for interacting with the Verana blockchain using generated protobuf types. These tests use the same transaction signing approach as our frontend application.

## Testing Strategy

### Overview

We use these TypeScript client tests as an **early warning system** to catch proto alignment issues immediately after proto generation. When proto files are updated, the frontend can become misaligned with the blockchain, causing hours of debugging. These tests validate that the frontend can sign and broadcast transactions correctly.

### Two-Layer Testing Approach

1. **Go Test Harness** (Comprehensive Logic Testing)
   - Tests all blockchain logic and business rules
   - Validates end-to-end workflows (10 delegate-authorization journeys)
   - Ensures the blockchain behaves correctly
   - Located in: `testharness/` directory

2. **TypeScript Client Tests** (Frontend Alignment Testing)
   - Tests transaction signing and proto alignment
   - Validates that TypeScript protobuf types work correctly
   - Ensures frontend can sign and broadcast transactions
   - Located in: `ts-proto/test/` directory (this directory)

### Why Both?

- **Go tests** ensure the blockchain logic is correct
- **TS tests** ensure the frontend can interact with the blockchain correctly
- **Different concerns**: Logic correctness vs. API compatibility

### What These Tests Cover

#### ✅ DO Test:
- **Transaction Signing**: Can we sign each message type correctly?
- **Proto Alignment**: Do the TypeScript types match the proto definitions?
- **Registry Registration**: Are all message types registered correctly?
- **Gas Calculation**: Does gas simulation work with our messages?
- **Type URLs**: Are type URLs correct and match the blockchain?
- **Message Construction**: Can we build messages using the generated types?

#### ❌ DON'T Test:
- **Business Logic**: That's what the Go test harness is for
- **Complex Workflows**: Focus on individual transaction types
- **Edge Cases**: Keep it simple - just verify transactions can be sent

### CI/CD Integration

These tests run automatically in GitHub Actions when proto files change:

```
Proto Changes
    ↓
Generate TS Types (make proto-ts)
    ↓
Run TS Client Tests (tsClientTests.yml) ← Fast feedback (5-10 min)
    ↓
Run Go Test Harness (testHarness.yml) ← Comprehensive (20-30 min)
    ↓
Merge PR
```

### Benefits

1. **Early Detection**: Catch proto alignment issues before frontend integration
2. **Fast Feedback**: TS tests run in 5-10 minutes vs. full test harness 20-30 minutes
3. **Frontend Reference**: Frontend devs can see exactly how to sign transactions
4. **Documentation**: Tests serve as living documentation for transaction signing
5. **Confidence**: Know that proto changes won't break the frontend

## Prerequisites

1. **Node.js 18+** installed
2. A running **Verana blockchain** (local or testnet)
3. The `cooluser` account funded (used by default in tests)

## Setup

```bash
# From the repository root, build the parent ts-proto package first
cd ts-proto
npm install
npm run build

# Then navigate to the test directory and install test dependencies
cd test
npm install
```

## Configuration

We configure tests using environment variables. Defaults match the frontend configuration:

| Variable | Default | Description |
|----------|---------|-------------|
| `VERANA_RPC_ENDPOINT` | `http://localhost:26657` | Tendermint RPC endpoint |
| `VERANA_LCD_ENDPOINT` | `http://localhost:1317` | LCD REST API endpoint |
| `VERANA_CHAIN_ID` | `verana` | Chain ID |
| `VERANA_ADDRESS_PREFIX` | `verana` | Bech32 address prefix |
| `VERANA_DENOM` | `uvna` | Token denomination |
| `VERANA_GAS_PRICE` | `3uvna` | Gas price (matches frontend) |
| `VERANA_GAS_LIMIT` | `300000` | Default gas limit (matches frontend) |
| `VERANA_GAS_ADJUSTMENT` | `2` | Gas adjustment multiplier (matches frontend) |
| `MNEMONIC` | `cooluser` seed phrase | Wallet mnemonic (see below) |

### Default Test Account

We use the `cooluser` account by default, which is the same account used in the Go test harness. This account is automatically funded when you initialize a local chain using `./scripts/setup_primary_validator.sh`.

**Default mnemonic (cooluser):**
```
pink glory help gown abstract eight nice crazy forward ketchup skill cheese
```

**Address:** `verana16mzeyu9l6kua2cdg9x0jk5g6e7h0kk8q6uadu4`

This account has 1,000,000,000,000,000,000,000 uvna (1 billion VNA) in genesis when using the setup scripts.

## Running Tests

### Run All Tests

```bash
# Run all TypeScript client tests sequentially
npm run test:all
```

This executes all test journeys and provides a summary report.

### Amino Parity Check

Every message the chain accepts has golden cases in `fixtures/amino-parity.json`: the protobuf bytes and the amino JSON the chain signs for them (legacy amino sign mode). `app/amino_parity_test.go` writes the golden and checks that every `Msg` service method has a case. `scripts/checkAminoParity.ts` decodes the same bytes, runs the TS amino converters, and requires identical JSON and a stable round trip.

```bash
# From ts-proto/test
npm run test:amino-parity

# After changing a message or a sample (from repo root)
UPDATE_AMINO_GOLDEN=1 go test ./app -run TestAminoParity
```

The golden is what the chain verifies: the Go test builds each transaction and takes the message from the app's legacy amino sign doc, after the tx decoder re-encoded it. The `empty` cases show the fields the chain signs even when a client leaves them out.

If a frontend gets signature failures in amino mode, compare its `toAmino` output with the golden case for that message. The rules:

- Zero values and empty lists are omitted.
- Non-nullable decimals and durations are `"0"` when unset.
- `uint64` is a string; `uint32` and enums are numbers.
- Durations are nanosecond strings, bytes are base64, and decimals are 18-digit integers.

### Run the CO/DE/EC/GF journeys

```bash
# Using the default cooluser mnemonic (recommended for local testing)
npm run test:co-ec-gf

# Using your own mnemonic
MNEMONIC="your twelve word mnemonic phrase goes here" npm run test:co-ec-gf

# With custom endpoint
VERANA_RPC_ENDPOINT="https://rpc.testnet.verana.network:443" \
MNEMONIC="your mnemonic" \
npm run test:co-ec-gf
```

## Local Testing Setup

### Quick Start (Recommended)

1. **Initialize and start a local chain** (from repo root):
   ```bash
   ./scripts/setup_primary_validator.sh
   ```
   
   This script:
   - Initializes the chain with `cooluser` as the validator
   - Funds `cooluser` with 1 billion VNA in genesis
   - Starts the blockchain node
   - Makes the `cooluser` account ready to use immediately

2. **Run the test**:
   ```bash
   cd ts-proto/test
   npm run test:co-ec-gf
   ```

The `cooluser` account is already funded, so no additional funding is needed!

### Manual Setup

If you're using a different chain setup:

1. **Start the local chain**:
   ```bash
   # From the repo root
   veranad start
   ```

2. **Fund the cooluser account** (if not already funded):
   ```bash
   # Get the cooluser address
   veranad keys show cooluser -a --keyring-backend test
   
   # Fund from another account (if needed)
   veranad tx bank send <validator-address> verana16mzeyu9l6kua2cdg9x0jk5g6e7h0kk8q6uadu4 10000000uvna \
     --chain-id verana \
     --keyring-backend test \
     --gas-prices 0.25uvna \
     --yes
   ```

3. **Run the test**:
   ```bash
   cd ts-proto/test
   npm run test:co-ec-gf
   ```

## How It Works

We use the same transaction signing approach as the frontend:

1. **Gas Simulation**: Uses `client.simulate()` to estimate gas usage. `simulate()` sets no fee granter, so for a fee-granted transaction its estimate leaves out the fee-grant draw (for a delegate's first transaction, about 74,000 gas when the corporation pays, 180,000 when its sponsor pays): simulate the signed transaction with its granter set, and keep its gas limit within the sum of `max_gas_per_msg_type` of its messages (`veranad q td gas-price`).
2. **Gas Adjustment**: Applies a 2x multiplier for safety (matches frontend)
3. **Fee Calculation**: Uses `calculateFee()` from `@cosmjs/stargate`
4. **Registry**: Custom registry with all Verana message types registered
5. **Direct Signing**: Uses `SigningStargateClient` with direct signing mode

This ensures compatibility with the frontend application and validates that the TypeScript protobuf types work correctly.

## Test Structure

```
test/
├── package.json              # Dependencies and scripts
├── tsconfig.json             # TypeScript configuration
├── JOURNEY_FLOW.md           # Detailed journey flow documentation
├── README.md                 # This file
└── src/
    ├── helpers/
    │   ├── client.ts         # CosmJS client setup utilities (matches frontend)
    │   ├── registry.ts       # Custom type registry for Verana messages
    │   ├── journeyResults.ts # IDs passed between journeys
    │   └── index.ts          # Helper exports
    └── journeys/
        ├── runAll.ts, runCoEcGf.ts                   # Run the journeys sequentially
        ├── coCreateCorporation.ts                    # CO: Create corporation
        ├── deGrantDelegateAuthorization.ts           # DE: Grant delegate authorization
        ├── deGrantCsDelegateAuthorization.ts         # DE: Grant CS delegate authorization
        ├── authzCheck5Unregistered.ts                # AUTHZ-CHECK-5 refusal
        ├── ecCreateEcosystem.ts                      # EC: Create ecosystem
        ├── ecUpdateEcosystem.ts                      # EC: Update ecosystem
        ├── ecArchiveEcosystem.ts                     # EC: Archive ecosystem
        ├── gfAddGovernanceFrameworkDocument.ts       # GF: Add GF document
        ├── gfIncreaseActiveGovernanceFrameworkVersion.ts # GF: Increase GF version
        ├── csCreateCredentialSchema.ts               # CS: Create credential schema
        ├── csUpdateCredentialSchema.ts               # CS: Update credential schema
        └── csArchiveCredentialSchema.ts              # CS: Archive credential schema
```

Runtime artifacts:
- `journey_results/*.json` are generated/overwritten by journeys to pass IDs between steps, and are gitignored.

## Using in Your Frontend

You can use these same patterns in your frontend application. The test code matches our frontend's transaction signing approach:

```typescript
import { DirectSecp256k1HdWallet } from "@cosmjs/proto-signing";
import { SigningStargateClient } from "@cosmjs/stargate";
import { createVeranaRegistry, typeUrls } from "./helpers/registry";
import Long from "long";
import { MsgCreateEcosystem } from "@verana-labs/verana-types/codec/verana/ec/v1/tx";
import { calculateFeeWithSimulation } from "./helpers/client";

// Create wallet (in browser, use Keplr or similar)
const wallet = await DirectSecp256k1HdWallet.fromMnemonic(mnemonic, {
  prefix: "verana",
});

// Create client with custom registry
const client = await SigningStargateClient.connectWithSigner(
  "http://localhost:26657",
  wallet,
  { registry: createVeranaRegistry() }
);

// Create message
const msg = {
  typeUrl: typeUrls.MsgCreateEcosystem,
  value: MsgCreateEcosystem.fromPartial({
    corporation: corporationPolicyAddress,
    signer: address, // a delegate of the corporation
    vsId: Long.fromString("7", true),
    language: "en",
    docUrl: "https://example.com/egf.pdf",
    docDigestSri: "sha384-...",
  }),
};

// Calculate fee using simulation (matches frontend)
const fee = await calculateFeeWithSimulation(
  client,
  address,
  [msg],
  "Creating Ecosystem"
);

// Sign and broadcast
const result = await client.signAndBroadcast(address, [msg], fee, "Creating Ecosystem");
```

## Integrating with Keplr (Browser)

For browser-based frontends using Keplr, see our frontend implementation in `verana-frontend/app/msg/util/sendTxDetectingMode.ts` for the complete pattern.

## Troubleshooting

### "Account not found"
The `cooluser` account hasn't been funded yet. Initialize the chain using `./scripts/setup_primary_validator.sh` which automatically funds this account.

### "Insufficient fees"
Gas simulation should handle this automatically. If you see this error, check:
- The account has sufficient balance
- The gas price is set correctly (default: `3uvna`)
- The chain is producing blocks

### "Invalid type URL"
Use the correct type URL from `typeUrls` and ensure the message is registered in the registry.

### Connection refused
Check that the blockchain node is running and accessible at the configured endpoints:
- RPC: `http://localhost:26657`
- REST: `http://localhost:1317`

### Gas simulation fails
If gas simulation fails, you can fall back to a fixed fee:
```typescript
import { getDefaultFee } from "./helpers/client";
const fee = getDefaultFee("300000"); // Use fixed 300k gas
```

## Alignment with Frontend

These tests match our frontend's transaction signing approach:

- ✅ Same gas price: `3uvna`
- ✅ Same gas adjustment: `2`
- ✅ Same gas simulation approach
- ✅ Same registry registration pattern
- ✅ Same `SigningStargateClient` usage

Our frontend uses a more manual signing flow (see `signAndBroadcastManualDirect.ts`), but both approaches use the same gas calculation and configuration, ensuring compatibility.

## Adding New Tests

To add a new transaction type test:

1. **Create a journey file** in `src/journeys/`
   - Name: `<module><MessageName>.ts`
   - Follow the pattern from `ecCreateEcosystem.ts`

2. **Add to package.json** scripts:
   ```json
   "test:<module>-<name>": "npx tsx src/journeys/<module><Name>.ts"
   ```

3. **Add to runAll.ts**:
   ```typescript
   { name: "<Module>: <Name>", script: "test:<module>-<name>" }
   ```

4. **Register in registry.ts** (if not already):
   - Add import
   - Add type URL
   - Register in `createVeranaRegistry()`

## Test Coverage

Currently tested transaction types:

| Module | Operations | Status |
|--------|-----------|--------|
| Corporation (CO) | Create | Done |
| Delegation (DE) | Grant delegate authorization (EC, CS), AUTHZ-CHECK-5 refusal | Done |
| Ecosystem (EC) | Create, Update, Archive | Done |
| Governance Framework (GF) | Add document, Increase active version | Done |
| Credential Schema (CS) | Create, Update, Archive | Done |

## Maintenance

- **Keep tests simple**: Don't over-engineer - just verify transactions work
- **Update when proto changes**: Add tests for new message types
- **Remove obsolete tests**: If a message type is deprecated, remove its test
- **Sync with Go tests**: We use the same test account and chain setup
