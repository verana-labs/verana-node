package keeper_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/address"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	feegrant "github.com/cosmos/cosmos-sdk/x/feegrant"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	"github.com/verana-labs/verana-node/x/de/keeper"
	module "github.com/verana-labs/verana-node/x/de/module"
	"github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// mockCorpKeeper backs AUTHZ-CHECK-5 in MOD-DE tests. It resolves any signing
// account by default (permissive); add an address to unregistered to exercise
// the ErrCorporationNotRegistered abort path. Every id exists unless listed in
// missing; sponsors holds the elections.
type mockCorpKeeper struct {
	unregistered map[string]bool
	missing      map[uint64]bool
	sponsors     map[uint64]uint64
}

func newMockCorpKeeper() *mockCorpKeeper {
	return &mockCorpKeeper{unregistered: map[string]bool{}, missing: map[uint64]bool{}, sponsors: map[uint64]uint64{}}
}

func (m *mockCorpKeeper) ResolveCorporationByPolicyAddress(_ context.Context, addr string) (types.CorporationView, error) {
	if m.unregistered[addr] {
		return types.CorporationView{}, cotypes.ErrCorporationNotRegistered
	}
	return types.CorporationView{Id: 1, PolicyAddress: addr, SponsorCorporationId: m.sponsors[1]}, nil
}

func (m *mockCorpKeeper) ResolveSigner(ctx context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	v, err := m.ResolveCorporationByPolicyAddress(ctx, corporation)
	return v, err == nil && signer == corporation, err
}

func (m *mockCorpKeeper) ResolveCorporationByID(_ context.Context, id uint64) (types.CorporationView, error) {
	if m.missing[id] {
		return types.CorporationView{}, collections.ErrNotFound
	}
	return types.CorporationView{Id: id, PolicyAddress: corpPolicyAddr(id), SponsorCorporationId: m.sponsors[id]}, nil
}

func (m *mockCorpKeeper) GetCorporationByPolicyAddress(ctx context.Context, addr string) (types.CorporationView, bool, error) {
	bz, err := sdk.AccAddressFromBech32(addr)
	if err != nil {
		return types.CorporationView{}, false, err
	}
	var id uint64
	// The policy address index holds the canonical spelling only.
	if _, err := fmt.Sscanf(string(bz), "corp_policy_%08d", &id); err != nil || m.missing[id] || addr != corpPolicyAddr(id) {
		return types.CorporationView{}, false, nil
	}
	co, err := m.ResolveCorporationByID(ctx, id)
	return co, true, err
}

func (m *mockCorpKeeper) ClearSponsor(_ context.Context, corporationID, sponsorID uint64) (bool, error) {
	if m.sponsors[corporationID] != sponsorID {
		return false, nil
	}
	delete(m.sponsors, corporationID)
	return true, nil
}

// testMaxGasURLs stands for the keys of max_gas_per_msg_type.
var testMaxGasURLs = []string{"/verana.ec.v1.MsgCreateEcosystem", "/cosmos.group.v1.MsgVote"}

type stubNetworkFee []string

func (s stubNetworkFee) MaxGasMsgTypeURLs(context.Context) ([]string, error) { return s, nil }

// memBank is an in-memory spendable balance per account.
type memBank map[string]sdk.Coins

func (m memBank) SpendableCoin(_ context.Context, addr sdk.AccAddress, denom string) sdk.Coin {
	return sdk.NewCoin(denom, m[addr.String()].AmountOf(denom))
}

// corpPolicyAddr is the deterministic policy_address of corporation id in tests.
func corpPolicyAddr(id uint64) string {
	return sdk.AccAddress([]byte(fmt.Sprintf("corp_policy_%08d", id))).String()
}

// memFeegrantKeeper is an in-memory x/feegrant keeper with the SDK's rules:
// a grant cannot overwrite an existing one, revoke and get fail when absent.
// Allowances are stored by pointer, so Accept mutates them in place like
// UseGrantedFees does.
type memFeegrantKeeper struct {
	grants map[string]feegrant.FeeAllowanceI
	// getErr fails every read; onGrant runs before each grant.
	getErr  error
	onGrant func() error
}

func newMemFeegrantKeeper() *memFeegrantKeeper {
	return &memFeegrantKeeper{grants: map[string]feegrant.FeeAllowanceI{}}
}

func feegrantKey(granter, grantee sdk.AccAddress) string {
	return granter.String() + "/" + grantee.String()
}

func (m *memFeegrantKeeper) GrantAllowance(ctx context.Context, granter, grantee sdk.AccAddress, allowance feegrant.FeeAllowanceI) error {
	if m.onGrant != nil {
		if err := m.onGrant(); err != nil {
			return err
		}
	}
	if f, _ := m.GetAllowance(ctx, granter, grantee); f != nil {
		return fmt.Errorf("fee allowance already exists")
	}
	m.grants[feegrantKey(granter, grantee)] = allowance
	return nil
}

func (m *memFeegrantKeeper) RevokeAllowance(_ context.Context, granter, grantee sdk.AccAddress) error {
	if _, ok := m.grants[feegrantKey(granter, grantee)]; !ok {
		return fmt.Errorf("%w: fee-grant", collections.ErrNotFound)
	}
	delete(m.grants, feegrantKey(granter, grantee))
	return nil
}

func (m *memFeegrantKeeper) GetAllowance(_ context.Context, granter, grantee sdk.AccAddress) (feegrant.FeeAllowanceI, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	a, ok := m.grants[feegrantKey(granter, grantee)]
	if !ok {
		return nil, fmt.Errorf("%w: fee-grant", collections.ErrNotFound)
	}
	return a, nil
}

// mockParticipantKeeper backs AUTHZ-CHECK-3 step 1 and the MOD-DE-MSG-5-5 scan
// in MOD-DE tests. Every id is an active participant unless overridden in
// views, or listed in missing.
type mockParticipantKeeper struct {
	views   map[uint64]types.ParticipantView
	missing map[uint64]bool
}

func newMockParticipantKeeper() *mockParticipantKeeper {
	return &mockParticipantKeeper{views: map[uint64]types.ParticipantView{}, missing: map[uint64]bool{}}
}

func (m *mockParticipantKeeper) ViewParticipant(_ context.Context, id uint64) (types.ParticipantView, bool) {
	if m.missing[id] {
		return types.ParticipantView{}, false
	}
	if v, ok := m.views[id]; ok {
		return v, true
	}
	return types.ParticipantView{Active: true}, true
}

// mockGFKeeper backs GF-CHECK-2 in MOD-DE tests. It passes unless err is set.
type mockGFKeeper struct {
	err       error
	calls     int
	gotCorpID uint64
	gotAuthz  *types.DelegateAuthorization
	gotNow    time.Time
}

func (m *mockGFKeeper) CheckDelegateCGFAcceptance(_ context.Context, corporationID uint64, authz *types.DelegateAuthorization, now time.Time) error {
	m.calls++
	m.gotCorpID, m.gotAuthz, m.gotNow = corporationID, authz, now
	return m.err
}

type fixture struct {
	ctx          context.Context
	keeper       keeper.Keeper
	addressCodec address.Codec
	corpKeeper   *mockCorpKeeper
	participants *mockParticipantKeeper
	feegrants    *memFeegrantKeeper
	gf           *mockGFKeeper
	budgets      map[uint64]types.VsAccountBudget
	bank         memBank
	vs           *mockVsKeeper
}

func initFixture(t *testing.T) *fixture {
	t.Helper()

	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	addressCodec := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)

	storeService := runtime.NewKVStoreService(storeKey)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx

	authority := authtypes.NewModuleAddress("council")

	bank := memBank{}
	k := keeper.NewKeeper(
		storeService,
		encCfg.Codec,
		addressCodec,
		authority,
		bank,
	)

	// AUTHZ-CHECK-5: wire a permissive corporation keeper (the app wires the real
	// MOD-CO keeper post-construction via the depinject cycle break).
	corpKeeper := newMockCorpKeeper()
	k.SetCorporationKeeper(corpKeeper)
	participants := newMockParticipantKeeper()
	k.SetParticipantKeeper(participants)
	feegrants := newMemFeegrantKeeper()
	k.SetFeegrantKeeper(feegrants)
	gf := &mockGFKeeper{}
	k.SetGovernanceFrameworkKeeper(gf)
	k.SetNetworkFeeKeeper(stubNetworkFee(testMaxGasURLs))
	budgets := map[uint64]types.VsAccountBudget{}
	vs := &mockVsKeeper{period: vstypes.DefaultVsAccountFeePeriod, budgets: budgets, accounts: map[string]uint64{}}
	k.SetVerifiableServiceKeeper(vs)

	return &fixture{
		ctx:          ctx,
		keeper:       k,
		addressCodec: addressCodec,
		corpKeeper:   corpKeeper,
		participants: participants,
		feegrants:    feegrants,
		gf:           gf,
		budgets:      budgets,
		bank:         bank,
		vs:           vs,
	}
}

type mockVsKeeper struct {
	period   time.Duration
	budgets  map[uint64]types.VsAccountBudget
	accounts map[string]uint64
}

func (m *mockVsKeeper) VsAccountFeePeriod(context.Context) (time.Duration, error) {
	return m.period, nil
}

func (m *mockVsKeeper) GetVsAccountBudget(_ context.Context, vsID uint64) (types.VsAccountBudget, bool, error) {
	b, ok := m.budgets[vsID]
	return b, ok, nil
}

func (m *mockVsKeeper) SetVsAccountBudget(_ context.Context, vsID uint64, b types.VsAccountBudget) error {
	m.budgets[vsID] = b
	return nil
}

func (m *mockVsKeeper) RemoveVsAccountBudget(_ context.Context, vsID uint64) (bool, error) {
	_, ok := m.budgets[vsID]
	delete(m.budgets, vsID)
	return ok, nil
}

func (m *mockVsKeeper) VsAccountCorporation(_ context.Context, account sdk.AccAddress) (uint64, bool, error) {
	corp, ok := m.accounts[account.String()]
	return corp, ok, nil
}
