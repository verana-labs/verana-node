package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/log/v2"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/server"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	feegrantkeeper "github.com/cosmos/cosmos-sdk/x/feegrant/keeper"
	ibctransfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	"github.com/stretchr/testify/require"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	ppkeeper "github.com/verana-labs/verana-node/x/pp/keeper"
	pptypes "github.com/verana-labs/verana-node/x/pp/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func feegrantTestApp(t *testing.T) (*App, sdk.Context) {
	t.Helper()
	appOptions := make(simtestutil.AppOptionsMap, 0)
	appOptions[flags.FlagHome] = DefaultNodeHome
	appOptions[server.FlagInvCheckPeriod] = uint(0)
	a, err := New(log.NewNopLogger(), dbm.NewMemDB(), true, appOptions)
	require.NoError(t, err)
	ctx := a.NewContextLegacy(true, cmtproto.Header{Height: 10, Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}).WithIsCheckTx(false)
	require.NoError(t, a.VsKeeper.Params.Set(ctx, vstypes.DefaultParams()))
	require.NoError(t, a.GfKeeper.InitGenesis(ctx, *gftypes.DefaultGenesis()))
	return a, ctx
}

func testAllowances(t *testing.T, now time.Time) map[string]feegrant.FeeAllowanceI {
	t.Helper()
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
	exp := now.Add(time.Hour)
	inner := map[string]feegrant.FeeAllowanceI{
		"periodic":        &feegrant.PeriodicAllowance{Period: 24 * time.Hour, PeriodSpendLimit: limit, PeriodCanSpend: limit, PeriodReset: now.Add(24 * time.Hour)},
		"basic_expiring":  &feegrant.BasicAllowance{SpendLimit: limit, Expiration: &exp},
		"basic_unlimited": &feegrant.BasicAllowance{},
	}
	out := map[string]feegrant.FeeAllowanceI{}
	for name, a := range inner {
		allowed, err := feegrant.NewAllowedMsgAllowance(a, []string{sdk.MsgTypeURL(&pptypes.MsgCreateOrUpdateParticipantSession{})})
		require.NoError(t, err)
		out[name] = allowed
	}
	return out
}

func requireRevoked(t *testing.T, ctx sdk.Context, fk feegrantkeeper.Keeper, granter, grantee sdk.AccAddress, allowance feegrant.FeeAllowanceI) {
	t.Helper()
	_, err := fk.GetAllowance(ctx, granter, grantee)
	require.ErrorIs(t, err, collections.ErrNotFound)
	exp, err := allowance.ExpiresAt()
	require.NoError(t, err)
	if exp != nil {
		has, err := fk.FeeAllowanceQueue.Has(ctx, collections.Join3(*exp, grantee, granter))
		require.NoError(t, err)
		require.False(t, has)
	}
}

func TestDeFeegrantAdapter_RevokeSelfGrant(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	p := sdk.AccAddress([]byte("corp_policy_________"))
	adapter := newDeFeegrantAdapter(a.FeeGrantKeeper)

	for name, allowance := range testAllowances(t, ctx.BlockTime()) {
		t.Run(name, func(t *testing.T) {
			c, _ := ctx.CacheContext()
			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(c, p, p, allowance))

			c = c.WithEventManager(sdk.NewEventManager())
			require.NoError(t, adapter.RevokeAllowance(c, p, p))
			requireRevoked(t, c, a.FeeGrantKeeper, p, p, allowance)
			require.Equal(t, sdk.Events{sdk.NewEvent(feegrant.EventTypeRevokeFeeGrant,
				sdk.NewAttribute(feegrant.AttributeKeyGranter, p.String()),
				sdk.NewAttribute(feegrant.AttributeKeyGrantee, p.String()),
			)}, c.EventManager().Events())

			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(c, p, p, allowance))
		})
	}
}

func TestDeFeegrantAdapter_RevokeMatchesMsgServer(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	granter := sdk.AccAddress([]byte("corp_policy_________"))
	grantee := sdk.AccAddress([]byte("delegate____________"))
	adapter := newDeFeegrantAdapter(a.FeeGrantKeeper)
	msgServer := feegrantkeeper.NewMsgServerImpl(a.FeeGrantKeeper)

	for name, allowance := range testAllowances(t, ctx.BlockTime()) {
		t.Run(name, func(t *testing.T) {
			base, _ := ctx.CacheContext()
			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(base, granter, grantee, allowance))

			viaMsg, _ := base.CacheContext()
			viaMsg = viaMsg.WithGasMeter(storetypes.NewInfiniteGasMeter()).WithEventManager(sdk.NewEventManager())
			_, err := msgServer.RevokeAllowance(viaMsg, &feegrant.MsgRevokeAllowance{Granter: granter.String(), Grantee: grantee.String()})
			require.NoError(t, err)

			viaAdapter, _ := base.CacheContext()
			viaAdapter = viaAdapter.WithGasMeter(storetypes.NewInfiniteGasMeter()).WithEventManager(sdk.NewEventManager())
			require.NoError(t, adapter.RevokeAllowance(viaAdapter, granter, grantee))

			require.Equal(t, viaMsg.GasMeter().GasConsumed(), viaAdapter.GasMeter().GasConsumed())
			require.Equal(t, viaMsg.EventManager().Events(), viaAdapter.EventManager().Events())
			requireRevoked(t, viaMsg, a.FeeGrantKeeper, granter, grantee, allowance)
			requireRevoked(t, viaAdapter, a.FeeGrantKeeper, granter, grantee, allowance)
		})
	}
}

func TestDeFeegrantAdapter_RevokeNotFound(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	p := sdk.AccAddress([]byte("corp_policy_________"))
	o := sdk.AccAddress([]byte("delegate____________"))
	adapter := newDeFeegrantAdapter(a.FeeGrantKeeper)

	require.ErrorIs(t, adapter.RevokeAllowance(ctx, p, o), collections.ErrNotFound)
	require.ErrorIs(t, adapter.RevokeAllowance(ctx, p, p), collections.ErrNotFound)
}

type selfGrantEnv struct {
	a        *App
	ctx      sdk.Context
	pE, pX   sdk.AccAddress
	opE, opX sdk.AccAddress
	rootID   uint64
	pps      pptypes.MsgServer
	des      detypes.MsgServer
}

// newSelfGrantEnv sets up an ecosystem corporation E with an OPEN-mode schema
// and a root participant, and a corporation X with a delegate for MSG-14.
func newSelfGrantEnv(t *testing.T) selfGrantEnv {
	t.Helper()
	a, ctx := feegrantTestApp(t)
	e := selfGrantEnv{
		a: a, ctx: ctx,
		pE:  sdk.AccAddress([]byte("policy_ecosystem_E__")),
		pX:  sdk.AccAddress([]byte("policy_corp_X_______")),
		opE: sdk.AccAddress([]byte("delegate_E__________")),
		opX: sdk.AccAddress([]byte("delegate_X__________")),
		pps: ppkeeper.NewMsgServerImpl(a.ParticipantKeeper),
		des: dekeeper.NewMsgServerImpl(a.DeKeeper),
	}
	for id, addr := range map[uint64]sdk.AccAddress{1: e.pE, 2: e.pX} {
		require.NoError(t, a.CoKeeper.Corporation.Set(ctx, id, cotypes.Corporation{Id: id, PolicyAddress: addr.String(), Did: "did:example:corp" + string(rune('a'+id)), ActiveVersion: 1, AcceptedNgfVersion: 1}))
		require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, addr.String(), id))
	}
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 1, cstypes.CredentialSchema{
		Id: 1, EcosystemId: 1, IssuerOnboardingMode: cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		PricingAssetType: cstypes.PricingAssetType_COIN, PricingAsset: "uvna",
	}))
	from := ctx.BlockTime().Add(-time.Hour)
	rootID, err := a.ParticipantKeeper.CreateParticipant(ctx, pptypes.Participant{
		Role: pptypes.ParticipantRole_ECOSYSTEM, SchemaId: 1, CorporationId: 1, Did: "did:example:root",
		EffectiveFrom: &from, OpState: pptypes.OnboardingState_VALIDATED,
	})
	require.NoError(t, err)
	e.rootID = rootID

	_, err = e.des.GrantDelegateAuthorization(ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: e.pX.String(), Signer: e.pX.String(), Grantee: e.opX.String(),
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION, detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL},
	})
	require.NoError(t, err)
	_, err = e.des.GrantDelegateAuthorization(ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: e.pE.String(), Signer: e.pE.String(), Grantee: e.opE.String(),
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION},
	})
	require.NoError(t, err)
	require.NoError(t, a.DeKeeper.SetDelegateAcceptedCGFVersion(ctx, 2, e.opX.String(), 1))
	require.NoError(t, a.DeKeeper.SetDelegateAcceptedCGFVersion(ctx, 1, e.opE.String(), 1))
	return e
}

// seedSelfVSOA stores p for X with X's own policy address as vs_operator and a
// fee-granting record, the state the handlers accepted before refusing it.
func (e selfGrantEnv) seedSelfVSOA(t *testing.T, p pptypes.Participant) uint64 {
	t.Helper()
	return e.seedVSOA(t, p, e.pX.String())
}

// seedVSOA stores p for X with a fee-granting record for op.
func (e selfGrantEnv) seedVSOA(t *testing.T, p pptypes.Participant, op string) uint64 {
	t.Helper()
	X, de := op, e.a.DeKeeper
	p.CorporationId, p.VsOperator = 2, X
	id, err := e.a.ParticipantKeeper.CreateParticipant(e.ctx, p)
	require.NoError(t, err)
	n, err := de.VSOASeq.Next(e.ctx)
	require.NoError(t, err)
	require.NoError(t, de.VSOperatorAuthorizations.Set(e.ctx, n+1, detypes.VSOperatorAuthorization{
		Id: n + 1, CorporationId: 2, VsOperator: X,
		Records: []detypes.ParticipantAuthorizationRecord{{
			ParticipantId: id, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE},
			WithFeegrant: true, FeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 1)),
		}},
	}))
	require.NoError(t, de.VSOAByCorpOp.Set(e.ctx, collections.Join(uint64(2), X), n+1))
	require.NoError(t, de.VSOACorpByOperator.Set(e.ctx, X, 2))
	require.NoError(t, de.VSOAByParticipant.Set(e.ctx, id, n+1))
	require.NoError(t, de.SyncVSOperatorAuthorization(e.ctx, id))
	return id
}

// selfCreate seeds an active ISSUER of X whose vs_operator is X's own policy address.
func (e selfGrantEnv) selfCreate(t *testing.T, effectiveUntil *time.Time) uint64 {
	t.Helper()
	now := e.ctx.BlockTime()
	id := e.seedSelfVSOA(t, pptypes.Participant{
		Role: pptypes.ParticipantRole_ISSUER, SchemaId: 1, ValidatorParticipantId: e.rootID, Did: "did:example:issuerx",
		Created: &now, Modified: &now, EffectiveFrom: &now, EffectiveUntil: effectiveUntil,
		OpState: pptypes.OnboardingState_VALIDATED, OpLastStateChange: &now,
	})
	_, err := e.a.FeeGrantKeeper.GetAllowance(e.ctx, e.pX, e.pX)
	require.NoError(t, err)
	return id
}

func (e selfGrantEnv) requireNoSelfGrant(t *testing.T, ctx sdk.Context) {
	t.Helper()
	_, err := e.a.FeeGrantKeeper.GetAllowance(ctx, e.pX, e.pX)
	require.ErrorIs(t, err, collections.ErrNotFound)
	has, err := e.a.DeKeeper.FeeGrants.Has(ctx, collections.Join(uint64(2), e.pX.String()))
	require.NoError(t, err)
	require.False(t, has)
}

func TestSelfFeeGrant_RevokeParticipant(t *testing.T) {
	e := newSelfGrantEnv(t)
	id := e.selfCreate(t, nil)

	msg := &pptypes.MsgRevokeParticipant{Corporation: e.pE.String(), Signer: e.opE.String(), Id: id}
	_, err := e.a.MsgServiceRouter().Handler(msg)(e.ctx, msg)
	require.NoError(t, err)

	p, err := e.a.ParticipantKeeper.GetParticipantByID(e.ctx, id)
	require.NoError(t, err)
	require.NotNil(t, p.Revoked)
	e.requireNoSelfGrant(t, e.ctx)
	has, err := e.a.DeKeeper.VSOAByParticipant.Has(e.ctx, id)
	require.NoError(t, err)
	require.False(t, has)
}

func TestSelfFeeGrant_DelegateAuthorization(t *testing.T) {
	e := newSelfGrantEnv(t)
	X, de := e.pX.String(), e.a.DeKeeper
	msgTypes := []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}

	// Stored before the handler refused the corporation as its own grantee.
	n, err := de.DelegateAuthorizationSeq.Next(e.ctx)
	require.NoError(t, err)
	require.NoError(t, de.DelegateAuthorizations.Set(e.ctx, n+1, detypes.DelegateAuthorization{Id: n + 1, CorporationId: 2, Delegate: X, MsgTypes: msgTypes}))
	require.NoError(t, de.DelegateAuthorizationByCorpDelegate.Set(e.ctx, collections.Join(uint64(2), X), n+1))
	require.NoError(t, de.GrantFeeAllowance(e.ctx, 2, X, msgTypes, nil, sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), nil))
	_, err = e.a.FeeGrantKeeper.GetAllowance(e.ctx, e.pX, e.pX)
	require.NoError(t, err)

	_, err = e.des.GrantDelegateAuthorization(e.ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: X, Signer: X, Grantee: X, MsgTypes: msgTypes})
	require.ErrorIs(t, err, detypes.ErrOwnPolicyAddress)

	_, err = e.des.RevokeDelegateAuthorization(e.ctx, &detypes.MsgRevokeDelegateAuthorization{Corporation: X, Signer: X, Grantee: X})
	require.NoError(t, err)
	e.requireNoSelfGrant(t, e.ctx)
}

// Each call is stopped by a different check: participant handler, module call,
// delegate authorization handler.
func TestSelfFeeGrant_Refused(t *testing.T) {
	e := newSelfGrantEnv(t)
	X := e.pX.String()
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))

	_, err := e.pps.SelfCreateParticipant(e.ctx, &pptypes.MsgSelfCreateParticipant{
		Corporation: X, Signer: e.opX.String(), Role: pptypes.ParticipantRole_ISSUER,
		ValidatorParticipantId: e.rootID, Did: "did:example:issuerx", VsOperator: X,
	})
	require.ErrorIs(t, err, detypes.ErrOwnPolicyAddress)

	err = e.a.DeKeeper.GrantVSOperatorAuthorization(e.ctx, 2, X, detypes.ParticipantAuthorizationRecord{
		ParticipantId: 99, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE},
		WithFeegrant: true, FeeSpendLimit: limit,
	})
	require.ErrorIs(t, err, detypes.ErrOwnPolicyAddress)

	_, err = e.des.GrantDelegateAuthorization(e.ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: X, Signer: X, Grantee: X, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM},
		WithFeegrant: true, FeegrantSpendLimit: limit,
	})
	require.ErrorIs(t, err, detypes.ErrOwnPolicyAddress)

	e.requireNoSelfGrant(t, e.ctx)
}

func TestDeFeegrantAdapter_RevokeExpiredSelfGrant(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	p := sdk.AccAddress([]byte("corp_policy_________"))
	adapter := newDeFeegrantAdapter(a.FeeGrantKeeper)

	for name, revokeAt := range map[string]time.Duration{"at_expiration": 0, "after_expiration": time.Hour} {
		t.Run(name, func(t *testing.T) {
			c, _ := ctx.CacheContext()
			exp := c.BlockTime()
			allowance := &feegrant.BasicAllowance{SpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), Expiration: &exp}
			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(c, p, p, allowance))

			c = c.WithBlockTime(exp.Add(revokeAt))
			require.NoError(t, adapter.RevokeAllowance(c, p, p))
			requireRevoked(t, c, a.FeeGrantKeeper, p, p, allowance)
			require.NoError(t, a.FeeGrantKeeper.RemoveExpiredAllowances(c, 100))
		})
	}
}

func TestSelfFeeGrant_SetEffectiveUntil(t *testing.T) {
	e := newSelfGrantEnv(t)
	id := e.selfCreate(t, nil)

	until := e.ctx.BlockTime().Add(48 * time.Hour)
	_, err := e.pps.SetParticipantEffectiveUntil(e.ctx, &pptypes.MsgSetParticipantEffectiveUntil{Corporation: e.pX.String(), Signer: e.opX.String(), Id: id, EffectiveUntil: &until})
	require.NoError(t, err)

	_, err = e.a.FeeGrantKeeper.GetAllowance(e.ctx, e.pX, e.pX)
	require.NoError(t, err)
	has, err := e.a.DeKeeper.WindowEndQueue.Has(e.ctx, collections.Join(until, id))
	require.NoError(t, err)
	require.True(t, has)
}

func TestSelfFeeGrant_WindowEnd(t *testing.T) {
	e := newSelfGrantEnv(t)
	until := e.ctx.BlockTime().Add(time.Hour)
	e.selfCreate(t, &until)

	ctx := e.ctx.WithBlockTime(until.Add(time.Second))
	require.NoError(t, e.a.DeKeeper.EndBlock(ctx))
	e.requireNoSelfGrant(t, ctx)
}

func TestSelfFeeGrant_ValidatedEntry(t *testing.T) {
	e := newSelfGrantEnv(t)
	a, ctx := e.a, e.ctx
	require.NoError(t, a.TrustdepositKeeper.SetParams(ctx, tdtypes.DefaultParams()))
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 2, cstypes.CredentialSchema{
		Id: 2, EcosystemId: 1, IssuerOnboardingMode: cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
		IssuerValidationValidityPeriod: 365, PricingAssetType: cstypes.PricingAssetType_COIN, PricingAsset: "uvna",
	}))
	from := ctx.BlockTime().Add(-time.Hour)
	rootID, err := a.ParticipantKeeper.CreateParticipant(ctx, pptypes.Participant{
		Role: pptypes.ParticipantRole_ECOSYSTEM, SchemaId: 2, CorporationId: 1, Did: "did:example:root2",
		EffectiveFrom: &from, OpState: pptypes.OnboardingState_VALIDATED, ValidationFees: 1000,
	})
	require.NoError(t, err)
	fund := sdk.NewCoins(sdk.NewInt64Coin("uvna", 1_000_000))
	require.NoError(t, a.BankKeeper.MintCoins(ctx, ibctransfertypes.ModuleName, fund))
	require.NoError(t, a.BankKeeper.SendCoinsFromModuleToAccount(ctx, ibctransfertypes.ModuleName, e.pX, fund))

	_, err = e.des.GrantDelegateAuthorization(ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: e.pX.String(), Signer: e.pX.String(), Grantee: e.opX.String(),
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING},
	})
	require.NoError(t, err)
	_, err = e.des.GrantDelegateAuthorization(ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: e.pE.String(), Signer: e.pE.String(), Grantee: e.opE.String(),
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT},
	})
	require.NoError(t, err)

	now := ctx.BlockTime()
	id := e.seedSelfVSOA(t, pptypes.Participant{
		Role: pptypes.ParticipantRole_ISSUER, SchemaId: 2, ValidatorParticipantId: rootID, Did: "did:example:issuerx2",
		Created: &now, Modified: &now, OpState: pptypes.OnboardingState_PENDING, OpLastStateChange: &now,
	})
	validate := &pptypes.MsgSetParticipantOPToValidated{Corporation: e.pE.String(), Signer: e.opE.String(), Id: id}
	_, err = e.pps.SetParticipantOPToValidated(ctx, validate)
	require.NoError(t, err)
	_, err = a.FeeGrantKeeper.GetAllowance(ctx, e.pX, e.pX)
	require.NoError(t, err)

	_, err = e.pps.RenewParticipantOP(ctx, &pptypes.MsgRenewParticipantOP{Corporation: e.pX.String(), Signer: e.opX.String(), Id: id})
	require.NoError(t, err)
	_, err = e.pps.SetParticipantOPToValidated(ctx, validate)
	require.NoError(t, err)
	_, err = a.FeeGrantKeeper.GetAllowance(ctx, e.pX, e.pX)
	require.NoError(t, err)

	p, err := a.ParticipantKeeper.GetParticipantByID(ctx, id)
	require.NoError(t, err)
	require.Positive(t, p.Deposit)
	_, err = e.pps.SlashParticipantTrustDeposit(ctx, &pptypes.MsgSlashParticipantTrustDeposit{Corporation: e.pE.String(), Signer: e.opE.String(), Id: id, Amount: p.Deposit, Reason: "test"})
	require.NoError(t, err)
	e.requireNoSelfGrant(t, ctx)
}

func TestSelfFeeGrant_Genesis(t *testing.T) {
	e := newSelfGrantEnv(t)
	e.selfCreate(t, nil)

	fgGen, err := e.a.FeeGrantKeeper.ExportGenesis(e.ctx)
	require.NoError(t, err)
	require.NoError(t, feegrant.ValidateGenesis(*fgGen))
	deGen, err := e.a.DeKeeper.ExportGenesis(e.ctx)
	require.NoError(t, err)
	require.NoError(t, deGen.Validate())

	a2, ctx2 := feegrantTestApp(t)
	require.NoError(t, a2.FeeGrantKeeper.InitGenesis(ctx2, fgGen))
	_, err = a2.FeeGrantKeeper.GetAllowance(ctx2, e.pX, e.pX)
	require.NoError(t, err)
	require.NoError(t, newDeFeegrantAdapter(a2.FeeGrantKeeper).RevokeAllowance(ctx2, e.pX, e.pX))
	_, err = a2.FeeGrantKeeper.GetAllowance(ctx2, e.pX, e.pX)
	require.ErrorIs(t, err, collections.ErrNotFound)
}

// Grant Fee Allowance on the real x/feegrant keeper: grant, expiry and pruning,
// a new grant, and a slot holding an allowance the corporation granted itself.
func TestDeFeeAllowance_SlotOwnership(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	p := sdk.AccAddress([]byte("policy_corp_X_______"))
	g := sdk.AccAddress([]byte("delegate_X__________"))
	m := sdk.AccAddress([]byte("member_X____________"))
	require.NoError(t, a.CoKeeper.Corporation.Set(ctx, 2, cotypes.Corporation{Id: 2, PolicyAddress: p.String(), Did: "did:example:corpx"}))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, p.String(), 2))
	de := a.DeKeeper
	mts := []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))

	exp := ctx.BlockTime().Add(time.Hour)
	require.NoError(t, de.GrantFeeAllowance(ctx, 2, g.String(), mts, &exp, limit, nil))
	_, err := a.FeeGrantKeeper.GetAllowance(ctx, p, g)
	require.NoError(t, err)

	later := ctx.WithBlockTime(exp)
	require.NoError(t, a.FeeGrantKeeper.RemoveExpiredAllowances(later, 200))
	_, err = a.FeeGrantKeeper.GetAllowance(later, p, g)
	require.ErrorIs(t, err, collections.ErrNotFound)
	next := exp.Add(time.Hour)
	require.NoError(t, de.GrantFeeAllowance(later, 2, g.String(), mts, &next, limit, nil))
	got, err := a.FeeGrantKeeper.GetAllowance(later, p, g)
	require.NoError(t, err)
	gotExp, err := got.ExpiresAt()
	require.NoError(t, err)
	require.True(t, gotExp.Equal(next))

	require.NoError(t, a.FeeGrantKeeper.GrantAllowance(later, p, m, &feegrant.BasicAllowance{SpendLimit: limit}))
	err = de.GrantFeeAllowance(later, 2, m.String(), mts, nil, limit, nil)
	require.ErrorIs(t, err, detypes.ErrFeeAllowanceNotOwned)
	require.ErrorContains(t, err, "granter "+p.String()+", grantee "+m.String())
	require.NoError(t, de.RevokeFeeAllowance(later, 2, m.String()))
	own, err := a.FeeGrantKeeper.GetAllowance(later, p, m)
	require.NoError(t, err)
	require.Equal(t, &feegrant.BasicAllowance{SpendLimit: limit}, own)
}

// The validator's transaction aborts with the module's error, naming the slot,
// when the applicant corporation's own allowance holds its VS operator's slot.
func TestSelfFeeGrant_ValidateWithForeignAllowance(t *testing.T) {
	e := newSelfGrantEnv(t)
	a, ctx := e.a, e.ctx
	require.NoError(t, a.TrustdepositKeeper.SetParams(ctx, tdtypes.DefaultParams()))
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 2, cstypes.CredentialSchema{
		Id: 2, EcosystemId: 1, IssuerOnboardingMode: cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
		IssuerValidationValidityPeriod: 365, PricingAssetType: cstypes.PricingAssetType_COIN, PricingAsset: "uvna",
	}))
	from := ctx.BlockTime().Add(-time.Hour)
	rootID, err := a.ParticipantKeeper.CreateParticipant(ctx, pptypes.Participant{
		Role: pptypes.ParticipantRole_ECOSYSTEM, SchemaId: 2, CorporationId: 1, Did: "did:example:root2",
		EffectiveFrom: &from, OpState: pptypes.OnboardingState_VALIDATED,
	})
	require.NoError(t, err)
	_, err = e.des.GrantDelegateAuthorization(ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: e.pE.String(), Signer: e.pE.String(), Grantee: e.opE.String(),
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING},
	})
	require.NoError(t, err)

	op := sdk.AccAddress([]byte("vs_operator_X_______"))
	now := ctx.BlockTime()
	id := e.seedVSOA(t, pptypes.Participant{
		Role: pptypes.ParticipantRole_ISSUER, SchemaId: 2, ValidatorParticipantId: rootID, Did: "did:example:issuerx3",
		Created: &now, Modified: &now, OpState: pptypes.OnboardingState_PENDING, OpLastStateChange: &now,
	}, op.String())
	own := &feegrant.BasicAllowance{}
	require.NoError(t, a.FeeGrantKeeper.GrantAllowance(ctx, e.pX, op, own))

	_, err = e.pps.SetParticipantOPToValidated(ctx, &pptypes.MsgSetParticipantOPToValidated{Corporation: e.pE.String(), Signer: e.opE.String(), Id: id})
	require.ErrorIs(t, err, detypes.ErrFeeAllowanceNotOwned)
	require.ErrorContains(t, err, "granter "+e.pX.String()+", grantee "+op.String())
	codespace, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, detypes.ModuleName, codespace)
	require.Equal(t, detypes.ErrFeeAllowanceNotOwned.ABCICode(), code)
	got, err := a.FeeGrantKeeper.GetAllowance(ctx, e.pX, op)
	require.NoError(t, err)
	require.Equal(t, own, got)
}

// failingGrants is the adapter with a GrantAllowance that runs fail first.
type failingGrants struct {
	deFeegrantAdapter
	fail func() error
}

func (f failingGrants) GrantAllowance(ctx context.Context, granter, grantee sdk.AccAddress, allowance feegrant.FeeAllowanceI) error {
	if err := f.fail(); err != nil {
		return err
	}
	return f.deFeegrantAdapter.GrantAllowance(ctx, granter, grantee, allowance)
}

// A window-end recompute that fails or panics after revoking the old allowance
// leaves the x/feegrant slot and the entry as they were.
func TestDeEndBlock_FailedRecomputeKeepsAllowance(t *testing.T) {
	for name, fail := range map[string]func() error{
		"error": func() error { return errors.New("grant failed") },
		"panic": func() error { panic("grant panicked") },
	} {
		t.Run(name, func(t *testing.T) {
			e := newSelfGrantEnv(t)
			a, ctx := e.a, e.ctx
			op := sdk.AccAddress([]byte("vs_operator_X_______"))
			now := ctx.BlockTime()
			past, until := now.Add(-time.Hour), now.Add(time.Hour)
			for i, fee := range []int64{5, 3} {
				end := until.Add(time.Duration(i) * time.Hour)
				id, err := a.ParticipantKeeper.CreateParticipant(ctx, pptypes.Participant{
					Role: pptypes.ParticipantRole_ISSUER, SchemaId: 1, CorporationId: 2, ValidatorParticipantId: e.rootID,
					Did: fmt.Sprintf("did:example:issuer-end-%d", i), Created: &now, Modified: &now,
					EffectiveFrom: &past, EffectiveUntil: &end, OpState: pptypes.OnboardingState_VALIDATED,
				})
				require.NoError(t, err)
				require.NoError(t, a.DeKeeper.GrantVSOperatorAuthorization(ctx, 2, op.String(), detypes.ParticipantAuthorizationRecord{
					ParticipantId: id, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE},
					WithFeegrant: true, FeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", fee)),
				}))
			}
			before, err := a.FeeGrantKeeper.GetAllowance(ctx, e.pX, op)
			require.NoError(t, err)

			a.DeKeeper.SetFeegrantKeeper(failingGrants{newDeFeegrantAdapter(a.FeeGrantKeeper), fail})
			due := ctx.WithBlockTime(until).WithEventManager(sdk.NewEventManager())
			require.NoError(t, a.DeKeeper.EndBlock(due))

			after, err := a.FeeGrantKeeper.GetAllowance(due, e.pX, op)
			require.NoError(t, err)
			require.Equal(t, before, after)
			fg, err := a.DeKeeper.FeeGrants.Get(due, collections.Join(uint64(2), op.String()))
			require.NoError(t, err)
			require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 8)), fg.SpendLimit)
			require.Empty(t, due.EventManager().Events())
		})
	}
}
