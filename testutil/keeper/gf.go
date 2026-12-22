package keeper

import (
	"testing"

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

	"github.com/verana-labs/verana-node/x/gf/keeper"
	"github.com/verana-labs/verana-node/x/gf/types"
)

// GfKeeperWithDelegation returns a GF keeper wired with caller-supplied
// delegation, ecosystem, and corporation keepers (so tests can simulate
// AUTHZ-CHECK-1 outcomes and subject lookups).
func GfKeeperWithDelegation(
	t testing.TB,
	del types.DelegationKeeper,
	eco types.EcosystemKeeper,
	corp types.CorporationKeeper,
) (keeper.Keeper, sdk.Context) {
	bank := NewBankFake()
	bank.Unlimited = true
	return GfKeeperWithFees(t, del, eco, corp, NewRateFake(), bank)
}

// GfKeeperWithFees is GfKeeperWithDelegation with caller-supplied pricing and bank keepers.
func GfKeeperWithFees(
	t testing.TB,
	del types.DelegationKeeper,
	eco types.EcosystemKeeper,
	corp types.CorporationKeeper,
	xr types.ExchangeRateKeeper,
	bank types.BankKeeper,
) (keeper.Keeper, sdk.Context) {
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	db := dbm.NewMemDB()
	stateStore := store.NewCommitMultiStore(db, log.NewNopLogger())
	stateStore.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	require.NoError(t, stateStore.LoadLatestVersion())

	registry := codectypes.NewInterfaceRegistry()
	cdc := codec.NewProtoCodec(registry)
	authority := authtypes.NewModuleAddress(govtypes.ModuleName)

	k := keeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(storeKey),
		log.NewNopLogger(),
		authority.String(),
		del,
		xr,
		bank,
	)
	k.SetEcosystemKeeper(eco)
	k.SetCorporationKeeper(corp)
	ctx := sdk.NewContext(stateStore, cmtproto.Header{ChainID: "vna-test-1"}, false, log.NewNopLogger())
	if err := k.SetParams(ctx, types.DefaultParams()); err != nil {
		panic(err)
	}
	return k, ctx
}
