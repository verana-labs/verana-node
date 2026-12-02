package keeper

import (
	"context"
	"testing"
	"time"

	"cosmossdk.io/collections"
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

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	"github.com/verana-labs/verana-node/x/td/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// MockTDCorporationKeeper backs AUTHZ-CHECK-5 in MOD-TD tests. It resolves any
// signing account by default (permissive) so pre-existing positive-path tests
// pass; add an address to Unregistered to exercise the
// ErrCorporationNotRegistered abort path.
type MockTDCorporationKeeper struct {
	Unregistered map[string]bool
	// Missing lists the corporation ids HasCorporation reports absent.
	Missing map[uint64]bool
	// Resolved lists the accounts that went through AUTHZ-CHECK-5.
	Resolved []string
	ids      map[string]uint64
	nextID   uint64
}

func NewMockTDCorporationKeeper() *MockTDCorporationKeeper {
	return &MockTDCorporationKeeper{Unregistered: map[string]bool{}, ids: map[string]uint64{}, nextID: 1}
}

// IDFor returns the stable corporation_id assigned to addr (assigning a fresh
// id on first use). Trust deposits are keyed by corporation_id, so tests use
// this to look up records by the same id the keeper resolves internally.
func (m *MockTDCorporationKeeper) IDFor(addr string) uint64 {
	if m.ids == nil {
		m.ids = map[string]uint64{}
	}
	if id, ok := m.ids[addr]; ok {
		return id
	}
	if m.nextID == 0 {
		m.nextID = 1
	}
	id := m.nextID
	m.ids[addr] = id
	m.nextID++
	return id
}

func (m *MockTDCorporationKeeper) ResolveSigner(_ context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	m.Resolved = append(m.Resolved, corporation)
	if m.Unregistered[corporation] {
		return types.CorporationView{}, false, cotypes.ErrCorporationNotRegistered
	}
	return types.CorporationView{Id: m.IDFor(corporation), PolicyAddress: corporation}, signer == corporation, nil
}

func (m *MockTDCorporationKeeper) HasCorporation(_ context.Context, id uint64) (bool, error) {
	return !m.Missing[id], nil
}

// MockTDBankKeeper records the transfers to module accounts; Err makes them fail.
type MockTDBankKeeper struct {
	Sends []TDSend
	Err   error
}

// TDSend is one transfer recorded by MockTDBankKeeper.
type TDSend struct {
	From   sdk.AccAddress
	Module string
	Coins  sdk.Coins
}

func (m *MockTDBankKeeper) SendCoinsFromAccountToModule(_ context.Context, from sdk.AccAddress, module string, amt sdk.Coins) error {
	if m.Err != nil {
		return m.Err
	}
	m.Sends = append(m.Sends, TDSend{From: from, Module: module, Coins: amt})
	return nil
}

// MockTDSchemaKeeper maps schema ids to their ecosystem ids.
type MockTDSchemaKeeper struct {
	Ecosystems map[uint64]uint64
}

func (m *MockTDSchemaKeeper) GetCredentialSchemaById(_ sdk.Context, id uint64) (cstypes.CredentialSchema, error) {
	e, ok := m.Ecosystems[id]
	if !ok {
		return cstypes.CredentialSchema{}, collections.ErrNotFound
	}
	return cstypes.CredentialSchema{Id: id, EcosystemId: e}, nil
}

// MockTDServiceKeeper maps service entries to the corporations that own them.
type MockTDServiceKeeper struct {
	Owners map[uint64]uint64
}

func (m *MockTDServiceKeeper) GetVerifiableServiceCorporationID(_ context.Context, vsID uint64) (uint64, error) {
	c, ok := m.Owners[vsID]
	if !ok {
		return 0, errorsmod.Wrapf(vstypes.ErrVerifiableServiceNotFound, "VerifiableService[%d]", vsID)
	}
	return c, nil
}

// TDMocks are the external keepers of a MOD-TD test keeper.
type TDMocks struct {
	Bank         *MockTDBankKeeper
	Delegation   *MockDelegationKeeper
	Corporation  *MockTDCorporationKeeper
	ExchangeRate *MockGenesisRateKeeper
	Distribution *MockDistributionKeeper
	Schema       *MockTDSchemaKeeper
	Service      *MockTDServiceKeeper
}

func newTDMocks() *TDMocks {
	return &TDMocks{
		Bank:         &MockTDBankKeeper{},
		Delegation:   &MockDelegationKeeper{},
		Corporation:  NewMockTDCorporationKeeper(),
		ExchangeRate: &MockGenesisRateKeeper{Rate: 1, Scale: 0},
		Distribution: &MockDistributionKeeper{},
		Schema:       &MockTDSchemaKeeper{Ecosystems: map[uint64]uint64{}},
		Service:      &MockTDServiceKeeper{Owners: map[uint64]uint64{}},
	}
}

// TestNetworkGasPriceNative is the gas price the test keeper starts with.
var TestNetworkGasPriceNative = math.LegacyMustNewDecFromStr("0.25")

// MockGenesisRateKeeper serves the genesis exchange rate entry; Err makes it unavailable, LastErr makes it missing.
type MockGenesisRateKeeper struct {
	Rate    uint64
	Scale   uint32
	Err     error
	LastErr error
}

func (m *MockGenesisRateKeeper) GenesisRate(context.Context) (uint64, uint32, error) {
	return m.Rate, m.Scale, m.Err
}

// LastGenesisRate serves the stored rate whatever Err says.
func (m *MockGenesisRateKeeper) LastGenesisRate(context.Context) (uint64, uint32, error) {
	return m.Rate, m.Scale, m.LastErr
}

// MockDistributionKeeper records the epochs paid out; OnPayout runs inside each call.
type MockDistributionKeeper struct {
	Epochs   []uint64
	OnPayout func(ctx context.Context, epoch uint64) error
}

func (m *MockDistributionKeeper) PayoutEpoch(ctx context.Context, epoch uint64) error {
	m.Epochs = append(m.Epochs, epoch)
	if m.OnPayout != nil {
		return m.OnPayout(ctx, epoch)
	}
	return nil
}

func newTrustdepositKeeper(t testing.TB, m *TDMocks) (keeper.Keeper, sdk.Context) {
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
		m.Bank,
		m.Delegation,
		m.Corporation,
		m.ExchangeRate,
		m.Distribution,
	)
	k.SetCredentialSchemaKeeper(m.Schema)
	k.SetVerifiableServiceKeeper(m.Service)

	ctx := sdk.NewContext(stateStore, cmtproto.Header{Time: time.Unix(1_700_000_000, 0).UTC()}, false, log.NewNopLogger())
	require.NoError(t, k.SetParams(ctx, types.DefaultParams()))
	require.NoError(t, k.TuPegValue.Set(ctx, types.DefaultTuPegValueGenesis))
	require.NoError(t, k.EpochOrigin.Set(ctx, ctx.BlockTime().Unix()))
	require.NoError(t, k.NetworkGasPriceNative.Set(ctx, TestNetworkGasPriceNative))

	return k, ctx
}

func TrustdepositKeeper(t testing.TB) (keeper.Keeper, sdk.Context) {
	return newTrustdepositKeeper(t, newTDMocks())
}

// TrustdepositKeeperWithMocks exposes every external keeper of MOD-TD.
func TrustdepositKeeperWithMocks(t testing.TB) (keeper.Keeper, sdk.Context, *TDMocks) {
	m := newTDMocks()
	k, ctx := newTrustdepositKeeper(t, m)
	return k, ctx, m
}

// TrustdepositKeeperWithIndex exposes the exchange rate and distribution mocks of the trust unit index.
func TrustdepositKeeperWithIndex(t testing.TB) (keeper.Keeper, sdk.Context, *MockGenesisRateKeeper, *MockDistributionKeeper) {
	m := newTDMocks()
	m.ExchangeRate = &MockGenesisRateKeeper{}
	k, ctx := newTrustdepositKeeper(t, m)
	return k, ctx, m.ExchangeRate, m.Distribution
}
