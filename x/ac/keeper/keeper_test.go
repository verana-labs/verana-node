package keeper_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/address"
	corestore "cosmossdk.io/core/store"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/codec"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/keeper"
	module "github.com/verana-labs/verana-node/x/ac/module"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

var testNow = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

type fixture struct {
	ctx          sdk.Context
	storeKey     *storetypes.KVStoreKey
	keeper       keeper.Keeper
	addressCodec address.Codec
	td           *mockTrustDeposit
	cs           *mockSchemas
	vs           *mockServices
	co           *mockCorporations
	de           *mockDelegation
	ec           mockEcosystems
	bank         *mockBank
	ob           *onboardingMocks
	di           *mockDigests
	storeService corestore.KVStoreService
	cdc          codec.Codec
	auth         *mockAccounts
}

func initFixture(t *testing.T) *fixture {
	t.Helper()

	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	addressCodec := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx.
		WithBlockTime(testNow)

	f := &fixture{
		storeKey:     storeKey,
		addressCodec: addressCodec,
		td: &mockTrustDeposit{
			ids: map[tdtypes.Participation][]uint64{}, barredP: map[tdtypes.Participation]bool{}, barredCo: map[uint64]bool{},
			deposits: map[tdtypes.Participation]tdtypes.ParticipationTrustDeposit{}, networkDebt: map[uint64]bool{},
			ecosystemBars: map[[2]uint64]bool{},
			params:        tdtypes.Params{TrustDepositRate: math.LegacyMustNewDecFromStr("0.2"), VuaRewardRate: math.LegacyMustNewDecFromStr("0.1")},
		},
		cs: &mockSchemas{
			algorithms: map[uint64]string{}, roots: map[uint64][]uint64{}, ecosystems: map[uint64]uint64{}, coinDenoms: map[uint64]string{},
			schemas: map[uint64]cstypes.CredentialSchema{},
		},
		vs:           &mockServices{owners: map[uint64]uint64{1: 10, 2: 20, 3: 30}, accounts: map[uint64]string{}},
		co:           &mockCorporations{},
		de:           &mockDelegation{delegates: map[uint64]map[string]bool{}},
		ec:           mockEcosystems{},
		bank:         &mockBank{},
		auth:         &mockAccounts{},
		ob:           newOnboardingMocks(),
		di:           &mockDigests{anchors: map[string][2]uint64{}},
		storeService: runtime.NewKVStoreService(storeKey),
		cdc:          encCfg.Codec,
	}
	f.keeper = keeper.NewKeeper(f.storeService, f.cdc, addressCodec,
		authtypes.NewModuleAddress("council"), f.td, f.cs, f.vs, f.co, f.de, f.ec, f.bank, f.auth, mockGF{}, f.ob, f.di)
	require.NoError(t, f.keeper.InitGenesis(ctx, *types.DefaultGenesis()))
	f.ctx = ctx
	return f
}

// useOnboardingMocks rebuilds the keeper over the same store with the
// onboarding mocks behind every keeper but td and cs.
func (f *fixture) useOnboardingMocks() {
	o := f.ob
	f.keeper = keeper.NewKeeper(f.storeService, f.cdc, f.addressCodec, authtypes.NewModuleAddress("council"),
		f.td, f.cs, &mockVS{mockServices: f.vs, accounts: o.vsAccounts}, o, o, o, o, o, o, o, f.di)
}

func (f *fixture) authority(t *testing.T) string {
	t.Helper()
	s, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)
	return s
}

func (f *fixture) add(t *testing.T, r types.AccreditationRecord) uint64 {
	t.Helper()
	id, err := f.keeper.AddAccreditation(f.ctx, r)
	require.NoError(t, err)
	return id
}

func (f *fixture) queue(t *testing.T) [][2]uint64 {
	t.Helper()
	var out [][2]uint64
	require.NoError(t, f.keeper.ExpiryQueue.Walk(f.ctx, nil, func(k collections.Pair[uint64, uint64]) (bool, error) {
		out = append(out, [2]uint64{k.K1(), k.K2()})
		return false, nil
	}))
	return out
}

func unixAt(d time.Duration) int64 { return testNow.Add(d).Unix() }

// validated returns a VALIDATED entry effective from an hour ago.
func validated(vsID, schemaID uint64, role tdtypes.AccreditationRole, until int64) types.AccreditationRecord {
	return types.AccreditationRecord{
		SchemaId: schemaID, Role: role, VsId: vsID,
		Created: unixAt(-2 * time.Hour), OnboardingLastStateChange: unixAt(-2 * time.Hour),
		EffectiveFrom: unixAt(-time.Hour), EffectiveUntil: until,
		OnboardingState: types.OnboardingState_VALIDATED,
	}
}

type mockTrustDeposit struct {
	ids           map[tdtypes.Participation][]uint64
	barredP       map[tdtypes.Participation]bool
	barredCo      map[uint64]bool
	deposits      map[tdtypes.Participation]tdtypes.ParticipationTrustDeposit
	networkDebt   map[uint64]bool
	ecosystemBars map[[2]uint64]bool
	barErr        error
	slashes       []slashCall
	exclusions    []tdtypes.ParticipationTrustDeposit
	mints         []mint
	params        tdtypes.Params
	paramReads    int
	panicOn       tdtypes.Participation
}

type mint struct {
	p      tdtypes.Participation
	source sdk.AccAddress
	amount math.Int
}

type slashCall struct {
	p                    tdtypes.Participation
	tuAmount, fiatAmount math.LegacyDec
	exclude              bool
}

func (m *mockTrustDeposit) GetParticipation(_ context.Context, p tdtypes.Participation) (tdtypes.ParticipationTrustDeposit, error) {
	d, ok := m.deposits[p]
	if !ok && len(m.ids[p]) == 0 {
		return d, tdtypes.ErrParticipationTrustDepositNotFound
	}
	d.VsId, d.SchemaId, d.Role, d.AccreditationIds = p.VsId, p.SchemaId, p.Role, slices.Clone(m.ids[p])
	return d, nil
}

func (m *mockTrustDeposit) OpenNetworkDebt(_ context.Context, id uint64) (bool, error) {
	return m.networkDebt[id], nil
}

func (m *mockTrustDeposit) CheckEcosystemBar(_ context.Context, ecosystemID, corporationID uint64) error {
	if m.barErr != nil {
		return m.barErr
	}
	if m.ecosystemBars[[2]uint64{ecosystemID, corporationID}] {
		return tdtypes.ErrEcosystemBarred
	}
	return nil
}

func (m *mockTrustDeposit) RecordEcosystemSlash(_ sdk.Context, p tdtypes.Participation, tuAmount, fiatAmount math.LegacyDec, exclude bool) (*tdtypes.BarChange, error) {
	m.slashes = append(m.slashes, slashCall{p, tuAmount, fiatAmount, exclude})
	return &tdtypes.BarChange{EcosystemID: 7, CorporationID: 10, Added: true}, nil
}

func (m *mockTrustDeposit) SetParticipationExclusion(_ sdk.Context, p tdtypes.Participation, excluded bool) (*tdtypes.BarChange, error) {
	m.exclusions = append(m.exclusions, tdtypes.ParticipationTrustDeposit{VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role, Excluded: excluded})
	return &tdtypes.BarChange{EcosystemID: 7, CorporationID: 10, Added: excluded}, nil
}

func (m *mockTrustDeposit) MintTrustUnits(_ sdk.Context, p tdtypes.Participation, source sdk.AccAddress, amount math.Int) (math.LegacyDec, math.LegacyDec, error) {
	m.mints = append(m.mints, mint{p, source, amount})
	return math.LegacyZeroDec(), math.LegacyZeroDec(), nil
}

func (m *mockTrustDeposit) GetParams(context.Context) tdtypes.Params {
	m.paramReads++
	return m.params
}

func (m *mockTrustDeposit) AddParticipationAccreditation(_ context.Context, p tdtypes.Participation, id uint64) error {
	m.ids[p] = append(m.ids[p], id)
	return nil
}

func (m *mockTrustDeposit) RemoveParticipationAccreditation(_ context.Context, p tdtypes.Participation, id uint64) error {
	if p == m.panicOn {
		panic(tdtypes.ErrParticipationTrustDepositNotFound.Wrap("boom"))
	}
	i := slices.Index(m.ids[p], id)
	if i < 0 {
		return tdtypes.ErrParticipationTrustDepositNotFound
	}
	m.ids[p] = slices.Delete(m.ids[p], i, i+1)
	if len(m.ids[p]) == 0 {
		delete(m.ids, p)
	}
	return nil
}

func (m *mockTrustDeposit) CorporationBarred(_ context.Context, id uint64) (bool, error) {
	return m.barredCo[id], nil
}

func (m *mockTrustDeposit) ParticipationBarred(_ context.Context, p tdtypes.Participation) (bool, error) {
	return m.barredP[p], nil
}

// WalkServiceParticipations walks in key order, as the store does.
func (m *mockTrustDeposit) WalkServiceParticipations(_ context.Context, vsID, schemaID uint64, fn func(tdtypes.ParticipationTrustDeposit) (bool, error)) error {
	var ps []tdtypes.Participation
	for p := range m.ids {
		if p.VsId == vsID && (schemaID == 0 || p.SchemaId == schemaID) {
			ps = append(ps, p)
		}
	}
	slices.SortFunc(ps, func(a, b tdtypes.Participation) int {
		if a.SchemaId != b.SchemaId {
			return int(a.SchemaId) - int(b.SchemaId)
		}
		return int(a.Role) - int(b.Role)
	})
	for _, p := range ps {
		stop, err := fn(tdtypes.ParticipationTrustDeposit{VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role, AccreditationIds: m.ids[p]})
		if stop || err != nil {
			return err
		}
	}
	return nil
}

type mockSchemas struct {
	algorithms map[uint64]string
	roots      map[uint64][]uint64
	ecosystems map[uint64]uint64
	coinDenoms map[uint64]string
	schemas    map[uint64]cstypes.CredentialSchema
}

func (m *mockSchemas) GetCredentialSchemaById(_ sdk.Context, id uint64) (cstypes.CredentialSchema, error) {
	if cs, ok := m.schemas[id]; ok {
		return cs, nil
	}
	alg, ok := m.algorithms[id]
	if !ok {
		return cstypes.CredentialSchema{}, cstypes.ErrCredentialSchemaNotFound
	}
	cs := cstypes.CredentialSchema{Id: id, DigestAlgorithm: alg, EcosystemId: m.ecosystems[id]}
	if denom, ok := m.coinDenoms[id]; ok {
		cs.PricingAssetType, cs.PricingAsset = cstypes.PricingAssetType_COIN, denom
	}
	return cs, nil
}

func (m *mockSchemas) AddRootAccreditation(_ context.Context, schemaID, id uint64) error {
	m.roots[schemaID] = append(m.roots[schemaID], id)
	return nil
}

func (m *mockSchemas) RemoveRootAccreditation(_ context.Context, schemaID, id uint64) error {
	i := slices.Index(m.roots[schemaID], id)
	if i < 0 {
		return cstypes.ErrCredentialSchemaNotFound
	}
	m.roots[schemaID] = slices.Delete(m.roots[schemaID], i, i+1)
	return nil
}

// mockServices maps a service entry to its corporation and its VS account.
type mockServices struct {
	owners   map[uint64]uint64
	accounts map[uint64]string
}

func (m *mockServices) GetVerifiableServiceCorporationID(_ context.Context, vsID uint64) (uint64, error) {
	co, ok := m.owners[vsID]
	if !ok {
		return 0, vstypes.ErrVerifiableServiceNotFound
	}
	return co, nil
}

func (m *mockServices) GetVerifiableService(_ context.Context, id uint64) (vstypes.VerifiableService, error) {
	co, ok := m.owners[id]
	if !ok {
		return vstypes.VerifiableService{}, vstypes.ErrVerifiableServiceNotFound
	}
	vs := vstypes.VerifiableService{Id: id, CorporationId: co, Vid: fmt.Sprintf("did:example:service%d", id), VsAccount: m.accounts[id]}
	if vs.VsAccount != "" {
		period := time.Hour
		vs.MsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}
		vs.Period, vs.FeeSpendLimit = &period, sdk.NewCoins(sdk.NewInt64Coin("uvna", 5))
	}
	return vs, nil
}

// mockCorporations resolves the policy address "corpN" bech32 of authtypes.NewModuleAddress("corpN") to N.
type mockCorporations struct{}

func corpAddr(id uint64) string {
	return authtypes.NewModuleAddress(fmt.Sprintf("corp%d", id)).String()
}

func (mockCorporations) ResolveSigner(_ context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	for id := uint64(1); id <= 50; id++ {
		if corpAddr(id) == corporation {
			return types.CorporationView{Id: id}, signer == corporation, nil
		}
	}
	return types.CorporationView{}, false, errors.New("corporation not registered")
}

// mockDelegation authorizes the delegates listed per corporation and records the message types and VS entries it checked.
type mockDelegation struct {
	delegates   map[uint64]map[string]bool
	checked     []detypes.MsgType
	vsChecked   []detypes.VerifiableServiceView
	delegateErr error
	feeGrantErr error
}

func (m *mockDelegation) grant(corporationID uint64, delegate string) {
	if m.delegates[corporationID] == nil {
		m.delegates[corporationID] = map[string]bool{}
	}
	m.delegates[corporationID][delegate] = true
}

func (m *mockDelegation) CheckDelegateAuthorization(_ context.Context, corporationID uint64, delegate string, mt detypes.MsgType, _ time.Time) error {
	m.checked = append(m.checked, mt)
	if m.delegateErr != nil {
		return m.delegateErr
	}
	if !m.delegates[corporationID][delegate] {
		return errorsmod.Wrapf(detypes.ErrAuthzNotFound, "delegate %s", delegate)
	}
	return nil
}

func (m *mockDelegation) CheckVSAccountAuthorization(_ context.Context, corporationID uint64, signer string, perm *detypes.AccreditationView, vs *detypes.VerifiableServiceView, mt detypes.MsgType) error {
	m.vsChecked = append(m.vsChecked, *vs)
	if perm != nil && !perm.Active || vs.CorporationId != corporationID || !detypes.SameAccount(vs.VsAccount, signer) || !slices.Contains(vs.MsgTypes, mt) {
		return errorsmod.Wrapf(detypes.ErrVSAccountNotAuthorized, "%s", signer)
	}
	return nil
}

func (m *mockDelegation) ConsumeVSAccountSpend(context.Context, uint64, sdk.Coins) error {
	return nil
}

func (m *mockDelegation) CheckVSAccountFeeGrant(context.Context, string, *detypes.VerifiableServiceView) error {
	return m.feeGrantErr
}

// mockEcosystems maps an ecosystem to its controller.
type mockEcosystems map[uint64]uint64

func (m mockEcosystems) EcosystemCorporationID(_ context.Context, id uint64) (uint64, error) {
	co, ok := m[id]
	if !ok {
		return 0, errors.New("ecosystem not found")
	}
	return co, nil
}

// mockBank records the escrow refunds.
type sendCall struct {
	to  sdk.AccAddress
	amt sdk.Coins
}

type mockBank struct{ sent []sendCall }

func (m *mockBank) SendCoins(context.Context, sdk.AccAddress, sdk.AccAddress, sdk.Coins) error {
	return errors.New("unexpected transfer")
}

func (m *mockBank) SendCoinsFromModuleToAccount(_ context.Context, module string, to sdk.AccAddress, amt sdk.Coins) error {
	if module != types.ModuleName {
		return errors.New("unexpected module " + module)
	}
	m.sent = append(m.sent, sendCall{to: to, amt: amt})
	return nil
}

type mockAccounts struct{ created []string }

func (m *mockAccounts) GetModuleAccount(_ context.Context, name string) sdk.ModuleAccountI {
	m.created = append(m.created, name)
	return authtypes.NewEmptyModuleAccount(name)
}
