package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cmttypes "github.com/cometbft/cometbft/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	svrcmd "github.com/cosmos/cosmos-sdk/server/cmd"
	sdk "github.com/cosmos/cosmos-sdk/types"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/app"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs(args)
	err := svrcmd.Execute(root, "", t.TempDir())
	return out.String(), err
}

// setJSON sets the value at path in the app state of the genesis file.
func setJSON(t *testing.T, genFile string, value any, path ...string) {
	t.Helper()
	genesis, err := genutiltypes.AppGenesisFromFile(genFile)
	require.NoError(t, err)
	var state map[string]any
	require.NoError(t, json.Unmarshal(genesis.AppState, &state))
	node := state
	for _, key := range path[:len(path)-1] {
		node = node[key].(map[string]any)
	}
	node[path[len(path)-1]] = value
	genesis.AppState, err = json.Marshal(state)
	require.NoError(t, err)
	require.NoError(t, genesis.SaveAs(genFile))
}

// editGenesis applies fn to the genesis file.
func editGenesis(t *testing.T, genFile string, fn func(*genutiltypes.AppGenesis)) {
	t.Helper()
	genesis, err := genutiltypes.AppGenesisFromFile(genFile)
	require.NoError(t, err)
	fn(genesis)
	require.NoError(t, genesis.SaveAs(genFile))
}

func blockMaxGas(t *testing.T, genFile string) int64 {
	t.Helper()
	genesis, err := genutiltypes.AppGenesisFromFile(genFile)
	require.NoError(t, err)
	return genesis.Consensus.Params.Block.MaxGas
}

func TestValidateGenesis_RunsInitChain(t *testing.T) {
	home := t.TempDir()
	genFile := filepath.Join(home, "config", "genesis.json")
	_, err := execute(t, "init", "node", "--chain-id", "validate-test", "--default-denom", "uvna", "--home", home)
	require.NoError(t, err)
	require.Equal(t, app.BlockMaxGas, blockMaxGas(t, genFile))
	editGenesis(t, genFile, func(g *genutiltypes.AppGenesis) { g.Consensus.Params.Block.MaxGas = -1 })

	// the module checks pass on the default genesis; InitChain needs a validator
	_, err = execute(t, "genesis", "validate", "--home", home)
	require.ErrorContains(t, err, "validator set is empty")

	pubkey, err := execute(t, "comet", "show-validator", "--home", home)
	require.NoError(t, err)
	var corps []string
	for i := 0; i < 3; i++ {
		member := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()
		_, err = execute(t, "genesis", "add-genesis-account", member, "1000000000000uvna", "--home", home)
		require.NoError(t, err)
		corp := fmt.Sprintf(`{"vid":"did:example:%d","language":"en","doc_url":%q,"doc_digest_sri":%q,"members":[%q],"funds":"2000000uvna"`,
			i, gftypes.DefaultNGFDocURL, gftypes.DefaultNGFDocDigestSRI, member)
		if i == 0 {
			corp += fmt.Sprintf(`,"validator":{"moniker":"node","pubkey":%s}`, strings.TrimSpace(pubkey))
		}
		corps = append(corps, corp+"}")
	}
	council := filepath.Join(home, "council.json")
	ngf := `{"language":"en","doc_url":"https://example.org/ngf.pdf","doc_digest_sri":"sha384-C0cSNAEpjLIwSGDvgzOPYZe5sHk8xzdYYOt8qFiZnw7GITb5Pr3hclfqq4YVTkLm"}`
	require.NoError(t, os.WriteFile(council, []byte(`{"network_framework":`+ngf+`,"corporations":[`+strings.Join(corps, ",")+`]}`), 0o600))
	_, err = execute(t, "genesis", "add-council", council, "--home", home)
	require.NoError(t, err)
	require.Equal(t, app.BlockMaxGas, blockMaxGas(t, genFile))
	_, err = execute(t, "genesis", "validate", "--home", home)
	require.ErrorContains(t, err, "genesis exchange rate entry is required")

	feeder := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String()
	genesis, err := genutiltypes.AppGenesisFromFile(genFile)
	require.NoError(t, err)
	now := genesis.GenesisTime.Truncate(time.Second)
	later := now.AddDate(1, 0, 0).Format(time.RFC3339)
	setJSON(t, genFile, []any{map[string]any{
		"id": "1", "base_asset_type": "FIAT", "base_asset": "USD", "quote_asset_type": "COIN", "quote_asset": "uvna",
		"rate": "1000000", "rate_scale": 0, "anchor_rate": "1000000", "anchor_epoch": "0", "validity_duration": "86400s", "expires": later, "state": true, "updated": now.Format(time.RFC3339),
	}}, "xr", "exchange_rates")
	setJSON(t, genFile, "1", "xr", "next_exchange_rate_id")
	setJSON(t, genFile, []any{map[string]any{"xr_id": "1", "feeder": feeder, "expiration": later, "min_interval": "60s", "max_deviation_bps": 1000}}, "xr", "exchange_rate_authorizations")
	_, err = execute(t, "genesis", "validate", "--home", home)
	require.ErrorContains(t, err, "is not vna_total_supply")

	// three accounts, three corporations' funds and the validator bond
	setJSON(t, genFile, fmt.Sprint(3*1_000_000_000_000+3*2_000_000+1_000_000), "td", "params", "vna_total_supply")
	out, err := execute(t, "genesis", "validate", "--home", home)
	require.NoError(t, err)
	require.Contains(t, out, "is a valid genesis file")
	require.Contains(t, out, "Validated as the first genesis of a network")
	out, err = execute(t, "validate-genesis", "--home", home)
	require.NoError(t, err)
	require.Contains(t, out, "is a valid genesis file")

	editGenesis(t, genFile, func(g *genutiltypes.AppGenesis) { g.Consensus.Params.Block.MaxGas = -1 })
	_, err = execute(t, "genesis", "validate", "--home", home)
	require.ErrorContains(t, err, "a first genesis sets consensus block max_gas above 0")
	require.NotContains(t, fmt.Sprintf("%+v", err), ".go:")
	editGenesis(t, genFile, func(g *genutiltypes.AppGenesis) { g.Consensus.Params.Block.MaxGas = app.BlockMaxGas })

	setJSON(t, genFile, "0.25", "td", "network_gas_price_native")
	_, err = execute(t, "genesis", "validate", "--home", home)
	require.ErrorContains(t, err, "whose initial_height is above 1")
	editGenesis(t, genFile, func(g *genutiltypes.AppGenesis) { g.InitialHeight = 2 })
	_, err = execute(t, "genesis", "validate", "--home", home)
	require.ErrorContains(t, err, "an exported genesis carries vpr_id")
	setJSON(t, genFile, "validate-test", "gf", "network_governance", "vpr_id")
	setJSON(t, genFile, genesis.GenesisTime.UTC().Format(time.RFC3339Nano), "td", "last_block_time")
	out, err = execute(t, "genesis", "validate", "--home", home)
	require.NoError(t, err)
	require.Contains(t, out, "Validated as an exported genesis: it carries network_gas_price_native")

	// InitChain drops an allowance that expired by the genesis time, and refuses a genesis time before the last block
	setJSON(t, genFile, []any{map[string]any{
		"granter": feeder, "grantee": sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address()).String(),
		"allowance": map[string]any{"@type": "/cosmos.feegrant.v1beta1.BasicAllowance", "spend_limit": []any{}, "expiration": now.Add(-time.Second).Format(time.RFC3339)},
	}}, "feegrant", "allowances")
	_, err = execute(t, "genesis", "validate", "--home", home)
	require.NoError(t, err)
	genesisTime := genesis.GenesisTime.UTC()
	setJSON(t, genFile, genesisTime.Add(time.Nanosecond).Format(time.RFC3339Nano), "td", "last_block_time")
	_, err = execute(t, "genesis", "validate", "--home", home)
	require.ErrorContains(t, err, "is before last_block_time")
	setJSON(t, genFile, genesisTime.Format(time.RFC3339Nano), "td", "last_block_time")
	_, err = execute(t, "genesis", "validate", "--home", home)
	require.NoError(t, err)
}

func TestGenesisCommands_WithoutGentx(t *testing.T) {
	root := NewRootCmd()
	for _, path := range [][]string{{"gentx"}, {"collect-gentxs"}, {"genesis", "gentx"}, {"genesis", "collect-gentxs"}} {
		c, _, _ := root.Find(path)
		require.NotEqual(t, path[len(path)-1], c.Name(), path)
	}
	for _, name := range []string{"add-genesis-account", "add-council", "migrate", "validate"} {
		c, _, err := root.Find([]string{"genesis", name})
		require.NoError(t, err)
		require.Equal(t, name, c.Name())
	}
}

func TestSetBlockMaxGas_KeepsAnOperatorLimit(t *testing.T) {
	for _, tc := range []struct{ set, want int64 }{{-1, app.BlockMaxGas}, {0, app.BlockMaxGas}, {50_000_000, 50_000_000}} {
		genDoc := &genutiltypes.AppGenesis{Consensus: &genutiltypes.ConsensusGenesis{Params: cmttypes.DefaultConsensusParams()}}
		genDoc.Consensus.Params.Block.MaxGas = tc.set
		setBlockMaxGas(genDoc)
		require.Equal(t, tc.want, genDoc.Consensus.Params.Block.MaxGas, "set %d", tc.set)
	}
}
