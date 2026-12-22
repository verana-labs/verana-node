package keeper

import (
	"context"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// RecordCredentialIssuance implements [MOD-AC-MSG-10].
func (ms msgServer) RecordCredentialIssuance(goCtx context.Context, msg *types.MsgRecordCredentialIssuance) (*types.MsgRecordCredentialIssuanceResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()
	const msgType = detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE

	// [MOD-AC-MSG-10-2]
	p, err := ms.exchangePayer(ctx, msg.Corporation, msg.Signer, msg.SchemaId, tdtypes.AccreditationRole_ISSUER, msg.IssuerAccreditationId, msg.IssuerVsId, msgType)
	if err != nil {
		return nil, err
	}
	if err := ms.checkCredentialDigest(ctx, &p.cs, p.vs.Id, msg); err != nil {
		return nil, err
	}
	params := ms.td.GetParams(ctx)
	vua, err := ms.vuaIssuer(ctx, msg.VuaIssuerAccreditationId, now, params.VuaRewardRate)
	if err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-10-3], [MOD-AC-MSG-10-4]
	if err := ms.settleExchange(ctx, &exchange{
		corporationID: p.co.Id, cs: &p.cs, issuer: p.entry, vua: vua, msgType: msgType, depositRate: params.TrustDepositRate, maxTrustFees: maxTrustFees(msg.MaxTrustFeesSet, msg.MaxTrustFees),
		payer: tdtypes.Participation{VsId: p.vs.Id, SchemaId: p.cs.Id, Role: tdtypes.AccreditationRole_ISSUER},
	}); err != nil {
		return nil, err
	}
	events.New(types.ModuleName, types.EventTypeCredentialIssuance).
		Str(types.AttributeKeyExchangeID, msg.ExchangeId).
		Uint(events.AttrSchemaID, msg.SchemaId).
		OptUint(types.AttributeKeyIssuerAccreditationID, optID(msg.IssuerAccreditationId)).
		OptUint(types.AttributeKeyIssuerVsID, optID(msg.IssuerVsId)).
		OptUint(types.AttributeKeyVuaIssuerAccreditationID, optID(msg.VuaIssuerAccreditationId)).
		Bytes(types.AttributeKeyCredentialDigest, msg.CredentialDigest).
		OptTime(types.AttributeKeyCredentialValidUntil, msg.CredentialValidUntil).
		Time(events.AttrNow, now).
		Emit(ctx)
	if p.cs.CredentialAnchoring == cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST {
		if err := ms.di.StoreCredentialDigest(ctx, msg.CredentialDigest, p.vs.Id, p.cs.Id, *msg.CredentialValidUntil); err != nil {
			return nil, err
		}
	}
	return &types.MsgRecordCredentialIssuanceResponse{}, nil
}

// checkCredentialDigest is the credential digest part of [MOD-AC-MSG-10-2].
func (k Keeper) checkCredentialDigest(ctx sdk.Context, cs *cstypes.CredentialSchema, vsID uint64, msg *types.MsgRecordCredentialIssuance) error {
	revocable := cs.CredentialAnchoring == cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST
	anchored := revocable || cs.CredentialAnchoring == cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST
	if anchored != (len(msg.CredentialDigest) > 0) {
		return errorsmod.Wrapf(types.ErrInvalidExchange, "credential_digest must be given if and only if schema %d anchors digests (%s)", cs.Id, cs.CredentialAnchoring)
	}
	if revocable != (msg.CredentialValidUntil != nil) {
		return errorsmod.Wrapf(types.ErrInvalidExchange, "credential_valid_until must be given if and only if schema %d anchors revocable digests", cs.Id)
	}
	if revocable && !msg.CredentialValidUntil.After(ctx.BlockTime()) {
		return errorsmod.Wrap(types.ErrInvalidExchange, "credential_valid_until must be later than the block time")
	}
	if !anchored {
		return nil
	}
	if revocable {
		anchorVS, anchorSchema, found, err := k.di.DigestAnchor(ctx, msg.CredentialDigest)
		if err != nil {
			return err
		}
		if found && (anchorVS != vsID || anchorSchema != cs.Id) {
			return errorsmod.Wrapf(types.ErrDigestAnchored, "the digest is anchored under service entry %d and schema %d", anchorVS, anchorSchema)
		}
	}
	return checkDigestSize("credential_digest", cs, msg.CredentialDigest)
}

// RecordCredentialPresentation implements [MOD-AC-MSG-16].
func (ms msgServer) RecordCredentialPresentation(goCtx context.Context, msg *types.MsgRecordCredentialPresentation) (*types.MsgRecordCredentialPresentationResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()
	const msgType = detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION

	// [MOD-AC-MSG-16-2]
	p, err := ms.exchangePayer(ctx, msg.Corporation, msg.Signer, msg.SchemaId, tdtypes.AccreditationRole_VERIFIER, msg.VerifierAccreditationId, msg.VerifierVsId, msgType)
	if err != nil {
		return nil, err
	}
	issuer, err := ms.presentedIssuer(ctx, p.cs.Id, msg.IssuerAccreditationId, msg.IssuerVsId, now)
	if err != nil {
		return nil, err
	}
	if p.cs.PresentationValidityPeriod > 0 && len(msg.PresentationDigest) == 0 {
		return nil, errorsmod.Wrapf(types.ErrInvalidExchange, "schema %d requires a presentation_digest", p.cs.Id)
	}
	if len(msg.PresentationDigest) > 0 {
		if err := checkDigestSize("presentation_digest", &p.cs, msg.PresentationDigest); err != nil {
			return nil, err
		}
	}
	params := ms.td.GetParams(ctx)
	vua, err := ms.vuaIssuer(ctx, msg.VuaIssuerAccreditationId, now, params.VuaRewardRate)
	if err != nil {
		return nil, err
	}

	// [MOD-AC-MSG-16-3], [MOD-AC-MSG-16-4]
	if err := ms.settleExchange(ctx, &exchange{
		corporationID: p.co.Id, cs: &p.cs, verification: true, issuer: issuer, verifier: p.entry, vua: vua, msgType: msgType, depositRate: params.TrustDepositRate, maxTrustFees: maxTrustFees(msg.MaxTrustFeesSet, msg.MaxTrustFees),
		payer: tdtypes.Participation{VsId: p.vs.Id, SchemaId: p.cs.Id, Role: tdtypes.AccreditationRole_VERIFIER},
	}); err != nil {
		return nil, err
	}
	events.New(types.ModuleName, types.EventTypeCredentialPresentation).
		Str(types.AttributeKeyExchangeID, msg.ExchangeId).
		Uint(events.AttrSchemaID, msg.SchemaId).
		OptUint(types.AttributeKeyVerifierAccreditationID, optID(msg.VerifierAccreditationId)).
		OptUint(types.AttributeKeyVerifierVsID, optID(msg.VerifierVsId)).
		OptUint(types.AttributeKeyIssuerAccreditationID, optID(msg.IssuerAccreditationId)).
		OptUint(types.AttributeKeyIssuerVsID, optID(msg.IssuerVsId)).
		OptUint(types.AttributeKeyVuaIssuerAccreditationID, optID(msg.VuaIssuerAccreditationId)).
		Bytes(types.AttributeKeyPresentationDigest, msg.PresentationDigest).
		Time(events.AttrNow, now).
		Emit(ctx)
	return &types.MsgRecordCredentialPresentationResponse{}, nil
}

// presentedIssuer is the issuer reference of [MOD-AC-MSG-16-2]: an ISSUER entry
// that became effective, or nil for a service entry whose participation holds
// no active entry.
func (k Keeper) presentedIssuer(ctx sdk.Context, schemaID, accreditationID, vsID uint64, now time.Time) (*entry, error) {
	if accreditationID == 0 {
		return nil, k.checkServiceReference(ctx, vsID, schemaID, tdtypes.AccreditationRole_ISSUER, now)
	}
	e, err := k.referencedEntry(ctx, accreditationID, schemaID, tdtypes.AccreditationRole_ISSUER, now)
	if err != nil {
		return nil, err
	}
	if !effective(&e.r, now) {
		return nil, errorsmod.Wrapf(types.ErrNotEffective, "issuer accreditation %d", accreditationID)
	}
	return e, nil
}

func checkDigestSize(field string, cs *cstypes.CredentialSchema, digest []byte) error {
	if err := types.CheckDigestSize(cs.DigestAlgorithm, digest); err != nil {
		return errorsmod.Wrapf(types.ErrInvalidExchange, "%s: %s", field, err)
	}
	return nil
}

func maxTrustFees(set bool, value uint64) *math.Int {
	if !set {
		return nil
	}
	limit := math.NewIntFromUint64(value)
	return &limit
}

func optID(id uint64) *uint64 {
	if id == 0 {
		return nil
	}
	return &id
}
