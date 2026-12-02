package app

import (
	"strconv"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"github.com/stretchr/testify/require"

	ackeeper "github.com/verana-labs/verana-node/x/ac/keeper"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// The root and self-created accreditation messages through the wired keepers:
// AUTHZ-CHECK-5 in x/co, AUTHZ-CHECK in x/de, the participation entries in x/td
// and the roots in x/cs.
func TestAccreditationMessages_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 77, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	corp := e.corp.String()
	vs := vskeeper.NewMsgServerImpl(a.VsKeeper)
	register := func(vid string) uint64 {
		res, err := vs.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid})
		require.NoError(t, err)
		return res.Id
	}
	rootService, issuerService := register("did:web:root.example"), register("did:web:issuer.example")
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 5, ectypes.EcosystemRecord{VsId: rootService, Language: "en", ActiveVersion: 1, Created: e.now.Unix()}))
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 11, cstypes.CredentialSchemaRecord{
		EcosystemId:            5,
		IssuerOnboardingMode:   cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		VerifierOnboardingMode: cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN,
		PricingAssetType:       cstypes.PricingAssetType_COIN, PricingAsset: "uvna",
	}))
	ms := ackeeper.NewMsgServerImpl(a.AcKeeper)

	root, err := ms.CreateRootAccreditation(ctx, &actypes.MsgCreateRootAccreditation{Corporation: corp, Signer: corp, SchemaId: 11, VsId: rootService})
	require.NoError(t, err)
	schema, err := a.CredentialschemaKeeper.GetCredentialSchemaById(ctx, 11)
	require.NoError(t, err)
	require.Equal(t, []uint64{root.Id}, schema.RootAccreditationIds)

	// The delegate path needs an authorization for Self Create Accreditation.
	delegate := e.execAddr()
	selfCreate := &actypes.MsgSelfCreateAccreditation{
		Corporation: corp, Signer: delegate.String(), Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: root.Id, VsId: issuerService, VerificationFees: 2,
	}
	_, err = ms.SelfCreateAccreditation(ctx, selfCreate)
	require.ErrorIs(t, err, detypes.ErrAuthzNotFound)
	require.NoError(t, a.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(4), delegate), detypes.DelegateAuthorization{
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION},
	}))
	issuer, err := ms.SelfCreateAccreditation(ctx, selfCreate)
	require.NoError(t, err)
	issuerParticipation := tdtypes.Participation{VsId: issuerService, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER}
	d, err := a.TrustdepositKeeper.GetParticipation(ctx, issuerParticipation)
	require.NoError(t, err)
	require.Equal(t, []uint64{issuer.Id}, d.AccreditationIds)

	until := ctx.BlockTime().Add(time.Hour).Truncate(time.Second)
	_, err = ms.SetAccreditationEffectiveUntil(ctx, &actypes.MsgSetAccreditationEffectiveUntil{Corporation: corp, Signer: corp, Id: issuer.Id, EffectiveUntil: &until})
	require.NoError(t, err)
	entry, err := a.AcKeeper.GetStoredAccreditation(ctx, issuer.Id)
	require.NoError(t, err)
	require.Equal(t, until.Unix(), entry.EffectiveUntil)

	// Revoking the last entry of a participation deletes its empty deposit.
	_, err = ms.RevokeAccreditation(ctx, &actypes.MsgRevokeAccreditation{Corporation: corp, Signer: corp, Id: issuer.Id})
	require.NoError(t, err)
	_, err = a.TrustdepositKeeper.GetParticipation(ctx, issuerParticipation)
	require.ErrorIs(t, err, tdtypes.ErrParticipationTrustDepositNotFound)

	_, err = ms.RevokeAccreditation(ctx, &actypes.MsgRevokeAccreditation{Corporation: corp, Signer: corp, Id: root.Id})
	require.NoError(t, err)
	schema, err = a.CredentialschemaKeeper.GetCredentialSchemaById(ctx, 11)
	require.NoError(t, err)
	require.Empty(t, schema.RootAccreditationIds)
}

// The controller's group ends its root, creates a successor and revokes it
// through proposals; another corporation's delegate self-creates an entry in
// a signed transaction, refused by x/gf's GF-CHECK-3 until it accepts the
// ecosystem's framework.
func TestAccreditationMessagesThroughProposalsAndSignedTxs_App(t *testing.T) {
	e := newSlashResolverEnv(t)
	a := e.app
	policy := e.controller.String()
	until := e.now.Add(time.Hour)

	setUntil := &actypes.MsgSetAccreditationEffectiveUntil{Corporation: policy, Signer: policy, Id: e.root, EffectiveUntil: &until}
	e.requireProposalMsg(t, e.execProposal(t, setUntil), actypes.EventTypeSetAccreditationEffectiveUntil, setUntil)
	create := &actypes.MsgCreateRootAccreditation{Corporation: policy, Signer: policy, SchemaId: 11, VsId: e.ctrlVS, EffectiveFrom: &until}
	attrs := e.requireProposalMsg(t, e.execProposal(t, create), actypes.EventTypeCreateRootAccreditation, create)
	successor, err := strconv.ParseUint(attrs["accreditation_id"], 10, 64)
	require.NoError(t, err)
	revoke := &actypes.MsgRevokeAccreditation{Corporation: policy, Signer: policy, Id: successor}
	e.requireProposalMsg(t, e.execProposal(t, revoke), actypes.EventTypeRevokeAccreditation, revoke)
	ctx := e.nextBlockCtx()
	schema, err := a.CredentialschemaKeeper.GetCredentialSchemaById(ctx, 11)
	require.NoError(t, err)
	require.Equal(t, []uint64{e.root}, schema.RootAccreditationIds)

	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 11, cstypes.CredentialSchemaRecord{
		EcosystemId: 3, VerifierOnboardingMode: cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN,
	}))
	require.NoError(t, a.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(4), e.opAddr()), detypes.DelegateAuthorization{
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION},
	}))
	e.finalize(t)
	self := &actypes.MsgSelfCreateAccreditation{
		Corporation: e.corp.String(), Signer: e.opAddr().String(), Role: tdtypes.AccreditationRole_VERIFIER,
		ValidatorAccreditationId: e.root, VsId: e.vsID, EffectiveUntil: &until,
	}
	res := e.finalize(t, e.signedTx(t, e.op, nil, self))[0]
	require.Equal(t, gftypes.ModuleName, res.Codespace, res.Log)
	require.Equal(t, gftypes.ErrGFNotAccepted.ABCICode(), res.Code, res.Log)

	ctx = e.nextBlockCtx()
	require.NoError(t, a.GfKeeper.EcosystemAcceptances.Set(ctx, collections.Join(uint64(3), uint64(4)), gftypes.EcosystemAcceptance{Version: 1, Accepted: e.now}))
	e.finalize(t)
	res = e.finalize(t, e.signedTx(t, e.op, nil, self))[0]
	require.Zero(t, res.Code, res.Log)
	attrs = eventAttrs(res, actypes.EventTypeSelfCreateAccreditation)
	require.Equal(t, strconv.FormatUint(e.root, 10), attrs[actypes.AttributeKeyValidatorAccreditationID])
	require.NotContains(t, attrs, "msg")
}
