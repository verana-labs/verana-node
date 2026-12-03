package keeper_test

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"cosmossdk.io/core/address"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/di/keeper"
	module "github.com/verana-labs/verana-node/x/di/module"
	"github.com/verana-labs/verana-node/x/di/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func addr(name string) string {
	return sdk.AccAddress(fmt.Sprintf("%-20s", name)).String()
}

// The corporations of the tests: their policy addresses resolve to their ids.
var (
	corpA, corpB, corpC, corpD = addr("corp_a"), addr("corp_b"), addr("corp_c"), addr("corp_d")
	corpE                      = addr("corp_e")
	corpIDs                    = map[string]uint64{corpA: 1, corpB: 2, corpC: 3, corpE: 4, corpD: 5}
	delegate                   = addr("delegate")
	vsAccount                  = addr("vs_account")
)

type mockCorp struct{}

func (mockCorp) ResolveSigner(_ context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	id, ok := corpIDs[corporation]
	if !ok {
		return types.CorporationView{}, false, cotypes.ErrCorporationNotRegistered
	}
	c, _ := sdk.AccAddressFromBech32(corporation)
	s, err := sdk.AccAddressFromBech32(signer)
	return types.CorporationView{Id: id, PolicyAddress: corporation}, err == nil && c.Equals(s), err
}

type daKey struct {
	corp     uint64
	delegate string
	msgType  detypes.MsgType
}

type vsCall struct {
	corp   uint64
	signer string
	perm   *detypes.AccreditationView
	vsID   uint64
	msg    detypes.MsgType
}

type mockDE struct {
	authz   map[daKey]bool
	vsCalls []vsCall
	feeErr  error
}

func (m *mockDE) CheckDelegateAuthorization(_ context.Context, corp uint64, d string, mt detypes.MsgType, _ time.Time) error {
	if !m.authz[daKey{corp, d, mt}] {
		return detypes.ErrAuthzNotFound
	}
	return nil
}

func (m *mockDE) CheckVSAccountAuthorization(_ context.Context, corp uint64, signer string, perm *detypes.AccreditationView, vs *detypes.VerifiableServiceView, mt detypes.MsgType) error {
	m.vsCalls = append(m.vsCalls, vsCall{corp, signer, perm, vs.Id, mt})
	if vs.CorporationId != corp || vs.VsAccount != signer || !slices.Contains(vs.MsgTypes, mt) {
		return detypes.ErrVSAccountNotAuthorized
	}
	return nil
}

func (m *mockDE) CheckVSAccountFeeGrant(context.Context, string, *detypes.VerifiableServiceView) error {
	return m.feeErr
}

type mockVS map[uint64]vstypes.VerifiableService

func (m mockVS) GetVerifiableService(_ context.Context, id uint64) (vstypes.VerifiableService, error) {
	vs, ok := m[id]
	if !ok {
		return vs, vstypes.ErrVerifiableServiceNotFound
	}
	return vs, nil
}

type mockTD map[tdtypes.Participation][]uint64

func (m mockTD) GetParticipation(_ context.Context, p tdtypes.Participation) (tdtypes.ParticipationTrustDeposit, error) {
	ids, ok := m[p]
	if !ok {
		return tdtypes.ParticipationTrustDeposit{}, tdtypes.ErrParticipationTrustDepositNotFound
	}
	return tdtypes.ParticipationTrustDeposit{AccreditationIds: ids}, nil
}

type mockCS map[uint64]uint64

func (m mockCS) GetCredentialSchemaById(_ sdk.Context, id uint64) (cstypes.CredentialSchema, error) {
	return cstypes.CredentialSchema{Id: id, EcosystemId: m[id]}, nil
}

type mockEC map[uint64]uint64

func (m mockEC) EcosystemCorporationID(_ context.Context, id uint64) (uint64, error) {
	return m[id], nil
}

type mockAC map[uint64]types.AccreditationContext

func (m mockAC) AccreditationContext(_ context.Context, id uint64, _ time.Time) (types.AccreditationContext, bool, error) {
	a, ok := m[id]
	return a, ok, nil
}

type fixture struct {
	ctx          sdk.Context
	storeKey     *storetypes.KVStoreKey
	keeper       keeper.Keeper
	ms           types.MsgServer
	addressCodec address.Codec
	de           *mockDE
	vs           mockVS
	td           mockTD
	cs           mockCS
	ec           mockEC
	ac           mockAC
	now          time.Time
}

func initFixture(t *testing.T) *fixture {
	t.Helper()

	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	addressCodec := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx.WithBlockTime(now)

	f := &fixture{
		ctx: ctx, storeKey: storeKey, addressCodec: addressCodec, now: now,
		de: &mockDE{authz: map[daKey]bool{}},
		// Entry 10 of corporation A has a VS account allowed to store and revoke.
		vs: mockVS{
			10: {Id: 10, CorporationId: 1, VsAccount: vsAccount, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST}},
			20: {Id: 20, CorporationId: 2, VsAccount: vsAccount, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REVOKE_DIGEST}},
			30: {Id: 30, CorporationId: 3},
			40: {Id: 40, CorporationId: 5},
		},
		td: mockTD{},
		cs: mockCS{7: 5},
		ec: mockEC{5: 4},
		ac: mockAC{},
	}
	f.keeper = keeper.NewKeeper(runtime.NewKVStoreService(storeKey), encCfg.Codec, addressCodec,
		authtypes.NewModuleAddress("council"), f.de, mockCorp{}, f.vs, f.td, f.cs, f.ec)
	f.keeper.SetAccreditationKeeper(f.ac)
	f.ms = keeper.NewMsgServerImpl(f.keeper)
	return f
}

// digest returns a sha384-sized test digest.
func digest(seed byte) []byte {
	return bytes.Repeat([]byte{seed}, 48)
}

func (f *fixture) allow(corp uint64, d string, mt detypes.MsgType) {
	f.de.authz[daKey{corp, d, mt}] = true
}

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

// eventsOf returns the attributes of the events of type typ, in order.
func eventsOf(ctx sdk.Context, typ string) []map[string]string {
	var out []map[string]string
	for _, e := range ctx.EventManager().Events() {
		if e.Type != typ {
			continue
		}
		attrs := map[string]string{}
		for _, a := range e.Attributes {
			attrs[a.Key] = a.Value
		}
		out = append(out, attrs)
	}
	return out
}
