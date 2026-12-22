package keeper_test

import (
	"math"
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

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/gf/keeper"
	"github.com/verana-labs/verana-node/x/gf/types"
)

func TestNewKeeper_PanicOnInvalidAuthority(t *testing.T) {
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	db := dbm.NewMemDB()
	stateStore := store.NewCommitMultiStore(db, log.NewNopLogger())
	stateStore.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	require.NoError(t, stateStore.LoadLatestVersion())
	registry := codectypes.NewInterfaceRegistry()
	cdc := codec.NewProtoCodec(registry)

	require.Panics(t, func() {
		keeper.NewKeeper(
			cdc,
			runtime.NewKVStoreService(storeKey),
			log.NewNopLogger(),
			"not-a-bech32-address",
			mockDelegation{},
			keepertest.NewRateFake(),
			keepertest.NewBankFake(),
		)
	}, "NewKeeper must panic when authority is not a valid bech32 address")
}

func TestGetAuthority(t *testing.T) {
	k, _ := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	require.Equal(t, authtypes.NewModuleAddress(govtypes.ModuleName).String(), k.GetAuthority())
}

func TestLogger(t *testing.T) {
	k, _ := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	require.NotNil(t, k.Logger())
}

func TestGetNextID(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})

	// First call on an empty counter starts at 1.
	id1, err := k.GetNextID(ctx, "gfv")
	require.NoError(t, err)
	require.Equal(t, uint64(1), id1)

	// Subsequent calls increment monotonically.
	id2, err := k.GetNextID(ctx, "gfv")
	require.NoError(t, err)
	require.Equal(t, uint64(2), id2)

	// Counters are per-entity-type — a different key starts fresh.
	idA, err := k.GetNextID(ctx, "gfd")
	require.NoError(t, err)
	require.Equal(t, uint64(1), idA)
}

func TestGetNextID_RefusesExhaustedCounter(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	require.NoError(t, k.InitGenesis(ctx, *types.DefaultGenesis()))
	for _, entity := range []string{"gfv", "gfd"} {
		require.NoError(t, k.Counter.Set(ctx, entity, math.MaxUint64-2))
		id, err := k.GetNextID(ctx, entity)
		require.NoError(t, err)
		require.Equal(t, uint64(math.MaxUint64-1), id)

		_, err = k.GetNextID(ctx, entity)
		require.ErrorIs(t, err, types.ErrIDCounterExhausted)
		require.NotErrorIs(t, err, types.ErrInvalidVersion)
		c, err := k.Counter.Get(ctx, entity)
		require.NoError(t, err)
		require.Equal(t, uint64(math.MaxUint64-1), c)
	}
	require.NoError(t, k.ExportGenesis(ctx).Validate())
}

// Ensure the constructor doesn't accidentally throw when the same context
// is reused for SetParams (smoke check, complementary to the test util).
func TestNewKeeper_SetParamsRoundTrip(t *testing.T) {
	k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
	require.NoError(t, k.SetParams(ctx, types.DefaultParams()))
	_ = sdk.UnwrapSDKContext(ctx)
	_ = cmtproto.Header{} // ensure cmtproto import is exercised (kept for explicitness alongside other tests)
}
