package ecosystem_test

import (
	"fmt"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/runtime"
	"github.com/cosmos/cosmos-sdk/store/v2"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ec/keeper"
	ecosystem "github.com/verana-labs/verana-node/x/ec/module"
	"github.com/verana-labs/verana-node/x/ec/types"
)

func newKeeper(t *testing.T) (keeper.Keeper, sdk.Context) {
	t.Helper()
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	db := dbm.NewMemDB()
	stateStore := store.NewCommitMultiStore(db, log.NewNopLogger())
	stateStore.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	require.NoError(t, stateStore.LoadLatestVersion())
	registry := codectypes.NewInterfaceRegistry()
	cdc := codec.NewProtoCodec(registry)
	authority := authtypes.NewModuleAddress(govtypes.ModuleName).String()
	k := keeper.NewKeeper(cdc, runtime.NewKVStoreService(storeKey), log.NewNopLogger(), authority, nil, nil, nil, nil, nil, nil)
	ctx := sdk.NewContext(stateStore, cmtproto.Header{}, false, log.NewNopLogger())
	return k, ctx
}

// TestGenesis_RoundTrip pins that InitGenesis + ExportGenesis is lossless
// for the EC module post-rename: only Ecosystem rows + the "ec" counter
// (GFV/GFD live in x/gf and MUST NOT appear here).
func TestGenesis_RoundTrip(t *testing.T) {
	k, ctx := newKeeper(t)

	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	deadline := now.Add(30 * 24 * time.Hour)
	gs := &types.GenesisState{
		Params: types.DefaultParams(),
		Ecosystems: []types.Ecosystem{
			{Id: 1, VsId: 3, Created: now, Language: "en", ActiveVersion: 1},
			{Id: 2, VsId: 3, Created: now, Language: "en", ActiveVersion: 2, Archived: true, AcceptanceDeadline: &deadline},
		},
		Counters: []types.Counter{{EntityType: "ec", Value: 2}},
	}
	require.NoError(t, gs.Validate())

	ecosystem.InitGenesis(ctx, k, *gs)

	got := ecosystem.ExportGenesis(ctx, k)
	require.Equal(t, gs.Params, got.Params)
	require.Len(t, got.Ecosystems, 2)
	require.Equal(t, gs.Ecosystems[0], got.Ecosystems[0])
	require.Equal(t, gs.Ecosystems[1], got.Ecosystems[1])
	require.Len(t, got.Counters, 1)
	require.Equal(t, "ec", got.Counters[0].EntityType)
	require.Equal(t, uint64(2), got.Counters[0].Value)
}

func TestInitGenesis_RefusesInvalidState(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	epoch := time.Unix(0, 0).UTC()
	for _, tc := range []struct {
		desc string
		edit func(*types.GenesisState)
		want string
	}{
		{"sub-second created", func(gs *types.GenesisState) { gs.Ecosystems[0].Created = now.Add(500 * time.Millisecond) }, "created must be set in whole seconds"},
		{"deadline at the Unix epoch", func(gs *types.GenesisState) { gs.Ecosystems[0].AcceptanceDeadline = &epoch }, "acceptance_deadline must be after the Unix epoch"},
		{"vs_id 0", func(gs *types.GenesisState) { gs.Ecosystems[0].VsId = 0 }, "vs_id must be > 0"},
		{"duplicate id", func(gs *types.GenesisState) { gs.Ecosystems[1].Id = 1 }, "duplicate ecosystem id 1"},
		{"counter below an id", func(gs *types.GenesisState) { gs.Counters[0].Value = 1 }, "ec counter (1) is less than max ecosystem id (2)"},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			k, ctx := newKeeper(t)
			gs := types.GenesisState{
				Params: types.DefaultParams(),
				Ecosystems: []types.Ecosystem{
					{Id: 1, VsId: 3, Created: now, Language: "en", ActiveVersion: 1},
					{Id: 2, VsId: 3, Created: now, Language: "en", ActiveVersion: 1},
				},
				Counters: []types.Counter{{EntityType: "ec", Value: 2}},
			}
			tc.edit(&gs)
			defer func() { require.Contains(t, fmt.Sprint(recover()), tc.want) }()
			ecosystem.InitGenesis(ctx, k, gs)
		})
	}
}
