package keeper_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"cosmossdk.io/core/address"
	"cosmossdk.io/math"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/vs/keeper"
	module "github.com/verana-labs/verana-node/x/vs/module"
	"github.com/verana-labs/verana-node/x/vs/types"
)

type fixture struct {
	ctx          sdk.Context
	keeper       keeper.Keeper
	addressCodec address.Codec
	co           *mockCorporations
	de           *mockDelegation
	xr           *mockExchangeRate
	bank         *mockBank
	td           *mockTrustDeposit
}

func initFixture(t *testing.T) *fixture {
	t.Helper()

	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	addressCodec := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx.
		WithBlockTime(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC))

	f := &fixture{
		addressCodec: addressCodec,
		co:           &mockCorporations{byPolicy: map[string]types.CorporationView{}},
		de:           &mockDelegation{authz: map[delegateKey]bool{}, operators: map[delegateKey]bool{}, slotTaken: map[delegateKey]bool{}, allowances: map[delegateKey]sdk.Coins{}},
		xr:           &mockExchangeRate{factor: 2},
		bank:         &mockBank{},
		td:           &mockTrustDeposit{barred: map[uint64]bool{}},
	}
	f.keeper = keeper.NewKeeper(runtime.NewKVStoreService(storeKey), encCfg.Codec, addressCodec,
		authtypes.NewModuleAddress("council"), f.bank, f.de, f.xr)
	f.keeper.SetCorporationKeeper(f.co)
	f.keeper.SetTrustDepositKeeper(f.td)
	gs := types.DefaultGenesis()
	gs.Params.VsRegistrationDeposit = 50
	if err := f.keeper.InitGenesis(ctx, *gs); err != nil {
		t.Fatalf("init genesis: %v", err)
	}
	f.ctx = ctx
	return f
}

func (f *fixture) authority(t *testing.T) string {
	t.Helper()
	s, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// addr returns a deterministic account; policy addresses use 32 bytes.
func addr(seed byte, policy bool) sdk.AccAddress {
	n := 20
	if policy {
		n = 32
	}
	bz := make([]byte, n)
	for i := range bz {
		bz[i] = seed
	}
	return bz
}

// corporation registers corporation id whose policy address derives from seed.
func (f *fixture) corporation(id uint64, seed byte) string {
	policy := addr(seed, true).String()
	f.co.byPolicy[policy] = types.CorporationView{Id: id, PolicyAddress: policy}
	return policy
}

func (f *fixture) resetEvents() {
	f.ctx = f.ctx.WithEventManager(sdk.NewEventManager())
}

// event returns the attributes of the last event of type typ.
func (f *fixture) event(typ string) (map[string]string, bool) {
	var attrs map[string]string
	for _, ev := range f.ctx.EventManager().Events() {
		if ev.Type == typ {
			attrs = map[string]string{}
			for _, a := range ev.Attributes {
				attrs[a.Key] = a.Value
			}
		}
	}
	return attrs, attrs != nil
}

type mockCorporations struct {
	byPolicy map[string]types.CorporationView
}

func (m *mockCorporations) ResolveCorporationByPolicyAddress(_ context.Context, policyAddress string) (types.CorporationView, error) {
	co, ok := m.byPolicy[policyAddress]
	if !ok {
		return types.CorporationView{}, errors.New("corporation not registered")
	}
	return co, nil
}

func (m *mockCorporations) ResolveSigner(ctx context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	co, err := m.ResolveCorporationByPolicyAddress(ctx, corporation)
	return co, err == nil && signer == corporation, err
}

type delegateKey struct {
	corporationID uint64
	delegate      string
}

type consumed struct {
	corporationID uint64
	delegate      string
	msgType       detypes.MsgType
	amount        sdk.Coins
}

type debit struct {
	corporationID uint64
	msgType       detypes.MsgType
	totals        sdk.Coins
}

type mockDelegation struct {
	// sets and revokes record the VS account configuration calls.
	sets    []setCall
	revokes []detypes.VerifiableServiceView
	setErr  error
	// allowances are the fee allowance totals by corporation and account.
	allowances map[delegateKey]sdk.Coins
	authz      map[delegateKey]bool
	// operators are the interim VS operators, slotTaken the fee slots a sponsorship holds.
	operators  map[delegateKey]bool
	slotTaken  map[delegateKey]bool
	consumed   []consumed
	debits     []debit
	debitErr   error
	consumeErr error
	sponsor    sdk.AccAddress
}

type setCall struct {
	corporationID uint64
	vs            detypes.VerifiableServiceView
	cfg           detypes.VSAccountConfig
}

var errNotAuthorized = errors.New("not authorized")

func (m *mockDelegation) SetVSAccountAuthorization(_ context.Context, corporationID uint64, vs *detypes.VerifiableServiceView, cfg *detypes.VSAccountConfig) error {
	if m.setErr != nil {
		return m.setErr
	}
	m.sets = append(m.sets, setCall{corporationID, *vs, *cfg})
	return nil
}

func (m *mockDelegation) VSAccountFeeAllowance(_ context.Context, corporationID uint64, account string) (sdk.Coins, error) {
	return m.allowances[delegateKey{corporationID, account}], nil
}

func (m *mockDelegation) RevokeVSAccountAuthorization(_ context.Context, vs *detypes.VerifiableServiceView) error {
	m.revokes = append(m.revokes, *vs)
	return nil
}

func (m *mockDelegation) CheckDelegateAuthorization(_ context.Context, corporationID uint64, delegate string, _ detypes.MsgType, _ time.Time) error {
	if !m.authz[delegateKey{corporationID, delegate}] {
		return errNotAuthorized
	}
	return nil
}

func (m *mockDelegation) ConsumeDelegateSpend(_ context.Context, corporationID uint64, delegate string, msgType detypes.MsgType, _ time.Time, amount sdk.Coins) error {
	if m.consumeErr != nil {
		return m.consumeErr
	}
	m.consumed = append(m.consumed, consumed{corporationID, delegate, msgType, amount})
	return nil
}

func (m *mockDelegation) HasDelegateAuthorization(_ context.Context, corporationID uint64, delegate sdk.AccAddress) (bool, error) {
	return m.authz[delegateKey{corporationID, delegate.String()}], nil
}

func (m *mockDelegation) HasVSOperatorAuthorization(_ context.Context, corporationID uint64, account sdk.AccAddress) (bool, error) {
	return m.operators[delegateKey{corporationID, account.String()}], nil
}

func (m *mockDelegation) CheckVSAccountSlot(_ context.Context, corporationID uint64, account sdk.AccAddress) error {
	if m.slotTaken[delegateKey{corporationID, account.String()}] {
		return detypes.ErrSponsorshipSlotTaken
	}
	return nil
}

func (m *mockDelegation) ResolveDebitAccount(_ context.Context, corporationID uint64, msgType detypes.MsgType, totals sdk.Coins) (sdk.AccAddress, error) {
	if m.debitErr != nil {
		return nil, m.debitErr
	}
	m.debits = append(m.debits, debit{corporationID, msgType, totals})
	return m.sponsor, nil
}

type mockExchangeRate struct {
	factor  int64
	rateErr error
}

func (m *mockExchangeRate) GenesisRate(context.Context) (uint64, uint32, error) {
	return uint64(m.factor), 0, m.rateErr
}

func (m *mockExchangeRate) GetPrice(_ context.Context, baseType cstypes.PricingAssetType, base string, quoteType cstypes.PricingAssetType, quote string, amount math.Int) (math.Int, error) {
	if baseType != cstypes.PricingAssetType_FIAT || base != "USD" || quoteType != cstypes.PricingAssetType_COIN || quote != "uvna" {
		return math.Int{}, errors.New("unexpected pair")
	}
	return amount.MulRaw(m.factor), nil
}

type mockTrustDeposit struct {
	barred map[uint64]bool
}

func (*mockTrustDeposit) MainFiatCurrency(context.Context) string { return "USD" }

func (m *mockTrustDeposit) CorporationBarred(_ context.Context, corporationID uint64) (bool, error) {
	return m.barred[corporationID], nil
}

type send struct {
	from   sdk.AccAddress
	module string
	amount sdk.Coins
}

type mockBank struct {
	sends   []send
	sendErr error
	// spendable overrides the large default balance when set.
	spendable *math.Int
}

func (m *mockBank) SpendableCoin(_ context.Context, _ sdk.AccAddress, denom string) sdk.Coin {
	if m.spendable != nil {
		return sdk.NewCoin(denom, *m.spendable)
	}
	return sdk.NewInt64Coin(denom, 1_000_000_000)
}

func (m *mockBank) SendCoinsFromAccountToModule(_ context.Context, from sdk.AccAddress, module string, amt sdk.Coins) error {
	if m.sendErr != nil {
		return m.sendErr
	}
	m.sends = append(m.sends, send{from, module, amt})
	return nil
}
