package keeper_test

import (
	"context"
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
	groupkeeper "github.com/verana-labs/cosmos-group/keeper"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	cotypes "github.com/verana-labs/verana-node/x/co/types"

	"github.com/verana-labs/verana-node/x/co/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gfkeeper "github.com/verana-labs/verana-node/x/gf/keeper"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// minimal stub keepers for building a real gfkeeper.Keeper instance.
type adapterStubDel struct{}

func (adapterStubDel) CheckDelegateAuthorization(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time) error {
	return nil
}

func (adapterStubDel) ConsumeDelegateSpend(_ context.Context, _ uint64, _ string, _ detypes.MsgType, _ time.Time, _ sdk.Coins) error {
	return nil
}

func (adapterStubDel) ResolveDebitAccount(_ context.Context, _ uint64, _ detypes.MsgType, _ sdk.Coins) (sdk.AccAddress, error) {
	return nil, nil
}

func (adapterStubDel) HasDelegateAuthorization(_ context.Context, _ uint64, _ sdk.AccAddress) (bool, error) {
	return true, nil
}

func (adapterStubDel) SetDelegateAcceptedCGFVersion(_ context.Context, _ uint64, _ string, _ uint32) error {
	return nil
}

type adapterStubEco struct{}

func (adapterStubEco) GetEcosystemView(_ context.Context, _ uint64) (gftypes.EcosystemView, bool, error) {
	return gftypes.EcosystemView{}, false, nil
}
func (adapterStubEco) SetEcosystemActiveVersion(_ context.Context, _ uint64, _ uint32, _ time.Time) error {
	return nil
}

func newGFKeeperForAdapter(t *testing.T) (gfkeeper.Keeper, sdk.Context) {
	t.Helper()
	storeKey := storetypes.NewKVStoreKey(gftypes.StoreKey)
	db := dbm.NewMemDB()
	stateStore := store.NewCommitMultiStore(db, log.NewNopLogger())
	stateStore.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	require.NoError(t, stateStore.LoadLatestVersion())

	cdc := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
	authority := authtypes.NewModuleAddress(govtypes.ModuleName).String()
	gfk := gfkeeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(storeKey),
		log.NewNopLogger(),
		authority,
		adapterStubDel{},
		keepertest.NewRateFake(),
		keepertest.NewBankFake(),
	)
	gfk.SetEcosystemKeeper(adapterStubEco{})
	ctx := sdk.NewContext(stateStore, cmtproto.Header{}, false, log.NewNopLogger())
	return gfk, ctx
}

// TestGroupKeeperAdapter_ImplementsInterface verifies the SDK group keeper
// adapter satisfies the MOD-CO interface. We don't run real x/group methods
// here (they need the full SDK store wiring); the contract test is that
// depinject can resolve types.GroupKeeper from the SDK keeper.
func TestGroupKeeperAdapter_ImplementsInterface(t *testing.T) {
	var sdkK groupkeeper.Keeper
	var iface cotypes.GroupKeeper = keeper.NewGroupKeeperAdapter(sdkK)
	require.NotNil(t, iface)
}

func TestGFKeeperAdapter_PassThrough(t *testing.T) {
	gfk, ctx := newGFKeeperForAdapter(t)
	a := keeper.NewGFKeeperAdapter(gfk)

	// Seed an initial GF version for corporation_id=42.
	gfvID, _, err := a.CreateInitialGFVersionForCorporation(ctx, 42, "en", "https://x.example/c.pdf", "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb")
	require.NoError(t, err)

	versions, err := a.ListVersionsByCorporation(ctx, 42, "en", 1, false, "")
	require.NoError(t, err)
	require.Len(t, versions, 1)
	require.Equal(t, gfvID, versions[0].Id)
	require.Equal(t, uint32(1), versions[0].Version)
	require.Equal(t, uint64(42), versions[0].CorporationId)

	versions, err = a.ListVersionsByCorporation(ctx, 42, "en", 99, true, "")
	require.NoError(t, err)
	require.Empty(t, versions)

	_, err = a.ListVersionsByCorporation(ctx, 0, "en", 1, false, "")
	require.Error(t, err)
}
