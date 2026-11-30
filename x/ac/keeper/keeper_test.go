package keeper_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/address"
	"cosmossdk.io/math"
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
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

var testNow = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

type fixture struct {
	ctx          sdk.Context
	keeper       keeper.Keeper
	addressCodec address.Codec
	td           *mockTrustDeposit
	cs           *mockSchemas
	vs           mockServices
	ob           *onboardingMocks
}

func initFixture(t *testing.T) *fixture {
	t.Helper()

	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	addressCodec := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx.
		WithBlockTime(testNow)

	f := &fixture{
		addressCodec: addressCodec,
		td:           newMockTrustDeposit(),
		cs:           &mockSchemas{algorithms: map[uint64]string{}, roots: map[uint64][]uint64{}, schemas: map[uint64]cstypes.CredentialSchema{}},
		vs:           mockServices{1: 10, 2: 20, 3: 30},
		ob:           newOnboardingMocks(),
	}
	o := f.ob
	f.keeper = keeper.NewKeeper(runtime.NewKVStoreService(storeKey), encCfg.Codec, addressCodec,
		authtypes.NewModuleAddress("council"), f.td, f.cs, &mockVS{mockServices: f.vs, accounts: o.vsAccounts},
		o, o, o, o, o, o, o)
	require.NoError(t, f.keeper.InitGenesis(ctx, *types.DefaultGenesis()))
	f.ctx = ctx
	return f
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
	require.NoError(t, f.keeper.ExpiryQueue.Walk(f.ctx, nil, func(k collections.Pair[int64, uint64]) (bool, error) {
		out = append(out, [2]uint64{uint64(k.K1()), k.K2()})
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
	ids      map[tdtypes.Participation][]uint64
	barredP  map[tdtypes.Participation]bool
	barredCo map[uint64]bool
	bars     map[[2]uint64]bool
	mints    []mint
	params   tdtypes.Params
}

type mint struct {
	p      tdtypes.Participation
	source sdk.AccAddress
	amount math.Int
}

func newMockTrustDeposit() *mockTrustDeposit {
	return &mockTrustDeposit{
		ids: map[tdtypes.Participation][]uint64{}, barredP: map[tdtypes.Participation]bool{},
		barredCo: map[uint64]bool{}, bars: map[[2]uint64]bool{},
		params: tdtypes.Params{TrustDepositRate: math.LegacyMustNewDecFromStr("0.2"), VuaRewardRate: math.LegacyMustNewDecFromStr("0.1")},
	}
}

func (m *mockTrustDeposit) GetParticipation(_ context.Context, p tdtypes.Participation) (tdtypes.ParticipationTrustDeposit, error) {
	ids, ok := m.ids[p]
	if !ok {
		return tdtypes.ParticipationTrustDeposit{}, tdtypes.ErrParticipationTrustDepositNotFound
	}
	return tdtypes.ParticipationTrustDeposit{VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role, AccreditationIds: ids}, nil
}

func (m *mockTrustDeposit) CheckEcosystemBar(_ context.Context, ecosystemID, corporationID uint64) error {
	if m.bars[[2]uint64{ecosystemID, corporationID}] {
		return tdtypes.ErrEcosystemBarred
	}
	return nil
}

func (m *mockTrustDeposit) MintTrustUnits(_ sdk.Context, p tdtypes.Participation, source sdk.AccAddress, amount math.Int) (math.LegacyDec, math.LegacyDec, error) {
	m.mints = append(m.mints, mint{p, source, amount})
	return math.LegacyZeroDec(), math.LegacyZeroDec(), nil
}

func (m *mockTrustDeposit) GetParams(context.Context) tdtypes.Params { return m.params }

func (m *mockTrustDeposit) AddParticipationAccreditation(_ context.Context, p tdtypes.Participation, id uint64) error {
	m.ids[p] = append(m.ids[p], id)
	return nil
}

func (m *mockTrustDeposit) RemoveParticipationAccreditation(_ context.Context, p tdtypes.Participation, id uint64) error {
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
func (m *mockTrustDeposit) WalkServiceParticipations(_ context.Context, vsID uint64, fn func(tdtypes.ParticipationTrustDeposit) (bool, error)) error {
	var ps []tdtypes.Participation
	for p := range m.ids {
		if p.VsId == vsID {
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
	return cstypes.CredentialSchema{Id: id, DigestAlgorithm: alg}, nil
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

// mockServices maps a service entry to its corporation.
type mockServices map[uint64]uint64

func (m mockServices) GetVerifiableServiceCorporationID(_ context.Context, vsID uint64) (uint64, error) {
	return m[vsID], nil
}
