package keeper_test

import (
	"context"
	"fmt"
	"testing"
	"time"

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
)

func (m *mockTrustDeposit) GetParticipation(_ context.Context, p tdtypes.Participation) (tdtypes.ParticipationTrustDeposit, error) {
	ids, ok := m.ids[p]
	if !ok {
		return tdtypes.ParticipationTrustDeposit{}, tdtypes.ErrParticipationTrustDepositNotFound
	}
	return tdtypes.ParticipationTrustDeposit{VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role, AccreditationIds: ids}, nil
}

func (m *mockTrustDeposit) CheckEcosystemBar(context.Context, uint64, uint64) error { return nil }

// msgTD adds ecosystem bars to the trust deposit mock.
type msgTD struct {
	*mockTrustDeposit
	bars map[[2]uint64]bool
}

func (m *msgTD) CheckEcosystemBar(_ context.Context, ecosystemID, corporationID uint64) error {
	if m.bars[[2]uint64{ecosystemID, corporationID}] {
		return tdtypes.ErrEcosystemBarred
	}
	return nil
}

// msgSchemas serves full schemas; root ids live in the embedded mock.
type msgSchemas struct {
	*mockSchemas
	full map[uint64]cstypes.CredentialSchema
}

func (m *msgSchemas) GetCredentialSchemaById(_ sdk.Context, id uint64) (cstypes.CredentialSchema, error) {
	cs, ok := m.full[id]
	if !ok {
		return cs, cstypes.ErrCredentialSchemaNotFound
	}
	cs.RootAccreditationIds = m.roots[id]
	return cs, nil
}

type mockCorporations map[string]uint64

func (m mockCorporations) ResolveSigner(_ context.Context, corporation, signer string) (uint64, bool, error) {
	id, ok := m[corporation]
	if !ok {
		return 0, false, fmt.Errorf("corporation %s not registered", corporation)
	}
	return id, signer == corporation, nil
}

type mockDelegation struct {
	allowed map[string]bool
	last    detypes.MsgType
}

func (m *mockDelegation) CheckDelegateAuthorization(_ context.Context, coID uint64, delegate string, mt detypes.MsgType, _ time.Time) error {
	m.last = mt
	if !m.allowed[fmt.Sprintf("%d/%s/%d", coID, delegate, mt)] {
		return detypes.ErrAuthzNotFound
	}
	return nil
}

type mockGF map[[2]uint64]bool

func (m mockGF) CheckEcosystemGFAcceptance(_ context.Context, ecosystemID, corporationID uint64, _ time.Time) error {
	if m[[2]uint64{ecosystemID, corporationID}] {
		return nil
	}
	return fmt.Errorf("corporation %d must accept the governance framework of ecosystem %d", corporationID, ecosystemID)
}

type mockEcosystems map[uint64]uint64

func (m mockEcosystems) EcosystemCorporationID(_ context.Context, id uint64) (uint64, error) {
	return m[id], nil
}

type mockBank struct{ sent []sdk.Coins }

func (m *mockBank) SendCoinsFromModuleToAccount(_ context.Context, module string, _ sdk.AccAddress, amt sdk.Coins) error {
	if module != types.ModuleName {
		return fmt.Errorf("unexpected module %s", module)
	}
	m.sent = append(m.sent, amt)
	return nil
}

const (
	ecoID       = 5
	schemaID    = 7
	controller  = 10 // controls ecosystem 5, owns service 1
	member      = 20 // owns services 2 and 4
	other       = 30 // owns service 3
	delegateFor = "verana1delegate"
)

// corp returns the policy address of corporation id.
func corp(id uint64) string { return sdk.AccAddress(fmt.Sprintf("corporation-%011d", id)).String() }

type msgFixture struct {
	ctx    sdk.Context
	k      keeper.Keeper
	ms     types.MsgServer
	td     *msgTD
	cs     *msgSchemas
	de     *mockDelegation
	gf     mockGF
	bank   *mockBank
	schema *cstypes.CredentialSchema
}

func initMsgFixture(t *testing.T) *msgFixture {
	t.Helper()
	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	ac := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx.
		WithBlockTime(testNow).WithEventManager(sdk.NewEventManager())

	f := &msgFixture{
		td:   &msgTD{mockTrustDeposit: &mockTrustDeposit{ids: map[tdtypes.Participation][]uint64{}, barredP: map[tdtypes.Participation]bool{}, barredCo: map[uint64]bool{}}, bars: map[[2]uint64]bool{}},
		cs:   &msgSchemas{mockSchemas: &mockSchemas{algorithms: map[uint64]string{}, roots: map[uint64][]uint64{}}, full: map[uint64]cstypes.CredentialSchema{}},
		de:   &mockDelegation{allowed: map[string]bool{}},
		gf:   mockGF{{ecoID, member}: true},
		bank: &mockBank{},
	}
	f.cs.full[schemaID] = cstypes.CredentialSchema{
		Id: schemaID, EcosystemId: ecoID,
		IssuerOnboardingMode:   cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		VerifierOnboardingMode: cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL,
		PricingAssetType:       cstypes.PricingAssetType_COIN, PricingAsset: "uatom",
	}
	f.k = keeper.NewKeeper(runtime.NewKVStoreService(storeKey), encCfg.Codec, ac,
		authtypes.NewModuleAddress("council"), f.td, f.cs, mockServices{1: controller, 2: member, 3: other, 4: member})
	f.k.SetMsgKeepers(keeper.MsgKeepers{
		Corporation: mockCorporations{corp(controller): controller, corp(member): member, corp(other): other},
		Delegation:  f.de,
		GF:          f.gf,
		Ecosystem:   mockEcosystems{ecoID: controller},
		Bank:        f.bank,
	})
	require.NoError(t, f.k.InitGenesis(ctx, *types.DefaultGenesis()))
	f.ctx = ctx
	f.ms = keeper.NewMsgServerImpl(f.k)
	return f
}

// allow grants delegateFor the message type for corporation coID.
func (f *msgFixture) allow(coID uint64, mt detypes.MsgType) {
	f.de.allowed[fmt.Sprintf("%d/%s/%d", coID, delegateFor, mt)] = true
}

func at(d time.Duration) *time.Time {
	t := testNow.Add(d)
	return &t
}

// root creates a root of the schema through the controller's group, effective [from, until).
func (f *msgFixture) root(t *testing.T, from, until *time.Time) uint64 {
	t.Helper()
	res, err := f.ms.CreateRootAccreditation(f.ctx, &types.MsgCreateRootAccreditation{
		Corporation: corp(controller), Signer: corp(controller), SchemaId: schemaID, VsId: 1,
		EffectiveFrom: from, EffectiveUntil: until,
	})
	require.NoError(t, err)
	return res.Id
}

// selfCreate self-creates an entry of corporation member through its group.
func (f *msgFixture) selfCreate(role tdtypes.AccreditationRole, validator, vsID uint64, from, until *time.Time) (uint64, error) {
	res, err := f.ms.SelfCreateAccreditation(f.ctx, &types.MsgSelfCreateAccreditation{
		Corporation: corp(member), Signer: corp(member), Role: role,
		ValidatorAccreditationId: validator, VsId: vsID, EffectiveFrom: from, EffectiveUntil: until,
	})
	if err != nil {
		return 0, err
	}
	return res.Id, nil
}

// lastEvent returns the attributes of the last event of type typ.
func lastEvent(ctx sdk.Context, typ string) map[string]string {
	var out map[string]string
	for _, e := range ctx.EventManager().Events() {
		if e.Type != typ {
			continue
		}
		out = map[string]string{}
		for _, a := range e.Attributes {
			out[a.Key] = a.Value
		}
	}
	return out
}
