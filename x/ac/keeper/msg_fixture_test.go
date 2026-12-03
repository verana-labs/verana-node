package keeper_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	errorsmod "cosmossdk.io/errors"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/keeper"
	module "github.com/verana-labs/verana-node/x/ac/module"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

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

// msgDelegation authorizes a delegate per message type.
type msgDelegation struct {
	*mockDelegation
	allowed map[string]bool
	last    detypes.MsgType
}

func (m *msgDelegation) CheckDelegateAuthorization(_ context.Context, coID uint64, delegate string, mt detypes.MsgType, _ time.Time) error {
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
	return errorsmod.Wrapf(gftypes.ErrGFNotAccepted, "corporation %d, ecosystem %d", corporationID, ecosystemID)
}

const (
	ecoID      = 5
	schemaID   = 7
	controller = 10 // controls ecosystem 5, owns service 1
	member     = 20 // owns services 2 and 4
	other      = 30 // owns service 3
)

var delegateFor = sdk.AccAddress("delegate_for________").String()

type msgFixture struct {
	ctx    sdk.Context
	k      keeper.Keeper
	ms     types.MsgServer
	td     *mockTrustDeposit
	cs     *msgSchemas
	de     *msgDelegation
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
		td: &mockTrustDeposit{
			ids: map[tdtypes.Participation][]uint64{}, barredP: map[tdtypes.Participation]bool{}, barredCo: map[uint64]bool{},
			ecosystemBars: map[[2]uint64]bool{},
		},
		cs:   &msgSchemas{mockSchemas: &mockSchemas{algorithms: map[uint64]string{}, roots: map[uint64][]uint64{}}, full: map[uint64]cstypes.CredentialSchema{}},
		de:   &msgDelegation{mockDelegation: &mockDelegation{}, allowed: map[string]bool{}},
		gf:   mockGF{{ecoID, member}: true},
		bank: &mockBank{},
	}
	f.cs.full[schemaID] = cstypes.CredentialSchema{
		Id: schemaID, EcosystemId: ecoID,
		IssuerOnboardingMode:   cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		VerifierOnboardingMode: cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL,
		PricingAssetType:       cstypes.PricingAssetType_COIN, PricingAsset: "uatom",
	}
	vs := &mockServices{owners: map[uint64]uint64{1: controller, 2: member, 3: other, 4: member}}
	f.k = keeper.NewKeeper(runtime.NewKVStoreService(storeKey), encCfg.Codec, ac,
		authtypes.NewModuleAddress("council"), f.td, f.cs, vs, mockCorporations{}, f.de, mockEcosystems{ecoID: controller}, f.bank, &mockAccounts{}, f.gf, nil, nil)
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
		Corporation: corpAddr(controller), Signer: corpAddr(controller), SchemaId: schemaID, VsId: 1,
		EffectiveFrom: from, EffectiveUntil: until,
	})
	require.NoError(t, err)
	return res.Id
}

// selfCreate self-creates an entry of corporation member through its group.
func (f *msgFixture) selfCreate(role tdtypes.AccreditationRole, validator, vsID uint64, from, until *time.Time) (uint64, error) {
	res, err := f.ms.SelfCreateAccreditation(f.ctx, &types.MsgSelfCreateAccreditation{
		Corporation: corpAddr(member), Signer: corpAddr(member), Role: role,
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

// A delegate's message executed inside a proposal carries msg, as the group path does.
func TestAccreditationDelegateInAProposalCarriesTheMsg(t *testing.T) {
	cases := []struct {
		typ string
		run func(t *testing.T, f *msgFixture) error
	}{
		{types.EventTypeCreateRootAccreditation, func(t *testing.T, f *msgFixture) error {
			f.allow(controller, detypes.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION)
			_, err := f.ms.CreateRootAccreditation(f.ctx, &types.MsgCreateRootAccreditation{Corporation: corpAddr(controller), Signer: delegateFor, SchemaId: schemaID, VsId: 1})
			return err
		}},
		{types.EventTypeSelfCreateAccreditation, func(t *testing.T, f *msgFixture) error {
			root := f.root(t, nil, nil)
			f.allow(member, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
			_, err := f.ms.SelfCreateAccreditation(f.ctx, &types.MsgSelfCreateAccreditation{
				Corporation: corpAddr(member), Signer: delegateFor, Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: root, VsId: 2,
			})
			return err
		}},
		{types.EventTypeSetAccreditationEffectiveUntil, func(t *testing.T, f *msgFixture) error {
			root := f.root(t, nil, nil)
			f.allow(controller, detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL)
			_, err := f.ms.SetAccreditationEffectiveUntil(f.ctx, &types.MsgSetAccreditationEffectiveUntil{Corporation: corpAddr(controller), Signer: delegateFor, Id: root, EffectiveUntil: at(time.Hour)})
			return err
		}},
		{types.EventTypeRevokeAccreditation, func(t *testing.T, f *msgFixture) error {
			root := f.root(t, nil, nil)
			f.allow(controller, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION)
			_, err := f.ms.RevokeAccreditation(f.ctx, &types.MsgRevokeAccreditation{Corporation: corpAddr(controller), Signer: delegateFor, Id: root})
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			f := initMsgFixture(t)
			f.ctx = events.WithProposal(f.ctx)
			require.NoError(t, tc.run(t, f))
			require.Contains(t, lastEvent(f.ctx, tc.typ)["msg"], `"signer":"`+delegateFor+`"`)
		})
	}
}
