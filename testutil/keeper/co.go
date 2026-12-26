package keeper

import (
	"context"
	"testing"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/log/v2"
	"cosmossdk.io/math"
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
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// CoKeeper returns a MOD-CO keeper wired with caller-supplied delegation,
// group, and GF keepers (so tests can simulate AUTHZ-CHECK-1 outcomes, x/group
// creation results, and downstream GF interactions).
func CoKeeper(
	t testing.TB,
	del types.DelegationKeeper,
	grp types.GroupKeeper,
	gf types.GFKeeper,
) (keeper.Keeper, sdk.Context) {
	return CoKeeperWithVS(t, del, grp, gf, NewVerifiableServiceFake())
}

// CoKeeperWithVS is CoKeeper with a caller-supplied MOD-VS keeper.
func CoKeeperWithVS(
	t testing.TB,
	del types.DelegationKeeper,
	grp types.GroupKeeper,
	gf types.GFKeeper,
	vs types.VerifiableServiceKeeper,
) (keeper.Keeper, sdk.Context) {
	bank := NewBankFake()
	bank.Unlimited = true
	return CoKeeperWithFees(t, del, grp, gf, vs, NewRateFake(), bank)
}

// CoKeeperWithFees is CoKeeperWithVS with caller-supplied pricing and bank keepers.
func CoKeeperWithFees(
	t testing.TB,
	del types.DelegationKeeper,
	grp types.GroupKeeper,
	gf types.GFKeeper,
	vs types.VerifiableServiceKeeper,
	xr types.ExchangeRateKeeper,
	bank types.BankKeeper,
) (keeper.Keeper, sdk.Context) {
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	db := dbm.NewMemDB()
	stateStore := store.NewCommitMultiStore(db, log.NewNopLogger())
	stateStore.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	require.NoError(t, stateStore.LoadLatestVersion())

	registry := codectypes.NewInterfaceRegistry()
	group.RegisterInterfaces(registry)
	cdc := codec.NewProtoCodec(registry)
	authority := authtypes.NewModuleAddress(govtypes.ModuleName)

	k := keeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(storeKey),
		log.NewNopLogger(),
		authority.String(),
		del,
		grp,
		gf,
		vs,
		xr,
		bank,
	)
	ctx := sdk.NewContext(stateStore, cmtproto.Header{}, false, log.NewNopLogger())
	require.NoError(t, k.SetParams(ctx, types.DefaultParams()))
	return k, ctx
}

// VerifiableServiceFake registers MOD-VS entries in memory: ids from 1, owner
// by id, and a fixed deposit.
type VerifiableServiceFake struct {
	Owners  map[uint64]uint64
	Vids    map[uint64]string
	Payers  map[uint64]sdk.AccAddress
	Configs map[uint64]detypes.VSAccountConfig
	// Fee is what the fake prices vs_creation_fee at, FeeErr fails it, Fees counts the pricings.
	Fee math.Int
	// Paid is the fee each entry was registered with.
	Paid map[uint64]math.Int
	// CheckErr fails CheckCorporationRegistration, Err RegisterForCorporation.
	CheckErr error
	FeeErr   error
	Err      error
	Checks   int
	Fees     int
}

func NewVerifiableServiceFake() *VerifiableServiceFake {
	return &VerifiableServiceFake{Owners: map[uint64]uint64{}, Vids: map[uint64]string{}, Payers: map[uint64]sdk.AccAddress{}, Configs: map[uint64]detypes.VSAccountConfig{}, Fee: math.ZeroInt(), Paid: map[uint64]math.Int{}}
}

func (f *VerifiableServiceFake) CheckCorporationRegistration(context.Context, string, string) error {
	f.Checks++
	return f.CheckErr
}

func (f *VerifiableServiceFake) RegistrationFee(context.Context) (math.Int, error) {
	f.Fees++
	return f.Fee, f.FeeErr
}

// RegisterForCorporation refuses the new policy as VS account, in any spelling, as x/vs does.
func (f *VerifiableServiceFake) RegisterForCorporation(_ context.Context, co vstypes.CorporationView, payer sdk.AccAddress, vid, vsAccount string, fee math.Int) (uint64, error) {
	if f.Err != nil {
		return 0, f.Err
	}
	if vsAccount != "" && sdk.MustAccAddressFromBech32(vsAccount).Equals(sdk.MustAccAddressFromBech32(co.PolicyAddress)) {
		return 0, vstypes.ErrInvalidVsAccount
	}
	id := uint64(len(f.Owners) + 1)
	f.Owners[id], f.Vids[id], f.Payers[id], f.Paid[id] = co.Id, vid, payer, fee
	return id, nil
}

func (f *VerifiableServiceFake) GetVerifiableServiceCorporationID(_ context.Context, vsID uint64) (uint64, error) {
	owner, ok := f.Owners[vsID]
	if !ok {
		return 0, errorsmod.Wrapf(vstypes.ErrVerifiableServiceNotFound, "VerifiableService[%d]", vsID)
	}
	return owner, nil
}

func (f *VerifiableServiceFake) ConfigureForCorporation(_ context.Context, corporationID, vsID uint64, cfg detypes.VSAccountConfig) error {
	if f.Owners[vsID] != corporationID {
		return errorsmod.Wrapf(vstypes.ErrVerifiableServiceNotFound, "VerifiableService[%d]", vsID)
	}
	f.Configs[vsID] = cfg
	return nil
}
