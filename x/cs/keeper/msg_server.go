package keeper

import (
	"context"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

type msgServer struct {
	Keeper
}

// NewMsgServerImpl returns an implementation of the MsgServer interface
// for the provided Keeper.
func NewMsgServerImpl(keeper Keeper) types.MsgServer {
	return &msgServer{Keeper: keeper}
}

var _ types.MsgServer = msgServer{}

// authorize runs AUTHZ-CHECK-5 (with GF-CHECK-1), then AUTHZ-CHECK-1 for a
// delegate signer, and returns the resolved corporation id and whether the
// message runs on the group-proposal path.
func (ms msgServer) authorize(ctx sdk.Context, corporation, signer string, msgType detypes.MsgType) (uint64, bool, error) {
	co, group, err := ms.coKeeper.ResolveSigner(ctx, corporation, signer)
	if err != nil || group {
		return co.Id, group, err
	}
	if err := ms.delegationKeeper.CheckDelegateAuthorization(ctx, co.Id, signer, msgType, ctx.BlockTime()); err != nil {
		return 0, false, errorsmod.Wrap(err, "authorization check failed")
	}
	return co.Id, false, nil
}

// payCreationFee debits fee from the funding account of corporation coID
// [FUND-CHECK-1], counts it in the spend of a delegate signer and transfers it
// to the distribution pool. It returns the account that paid, nil when fee is 0.
func (ms msgServer) payCreationFee(ctx sdk.Context, coID uint64, group bool, signer string, fee math.Int) (sdk.AccAddress, error) {
	if fee.IsZero() {
		return nil, nil
	}
	const msgType = detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA
	totals := sdk.NewCoins(sdk.NewCoin(tdtypes.BondDenom, fee))
	payer, err := ms.delegationKeeper.ResolveDebitAccount(ctx, coID, msgType, totals)
	if err != nil {
		return nil, err
	}
	if !group {
		if err := ms.delegationKeeper.ConsumeDelegateSpend(ctx, coID, signer, msgType, ctx.BlockTime(), totals); err != nil {
			return nil, err
		}
	}
	return payer, ms.bankKeeper.SendCoinsFromAccountToModule(ctx, payer, dstypes.ModuleName, totals)
}

func (ms msgServer) emit(ctx sdk.Context, ev *events.Event, group bool, msg sdk.Msg) error {
	if err := ev.Msg(ctx, group, ms.cdc, msg); err != nil {
		return err
	}
	ev.Emit(ctx)
	return nil
}

// [MOD-CS-MSG-1] Create Credential Schema
func (ms msgServer) CreateCredentialSchema(goCtx context.Context, msg *types.MsgCreateCredentialSchema) (*types.MsgCreateCredentialSchemaResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)

	corporationID, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA)
	if err != nil {
		return nil, err
	}
	if err := ms.checkEcosystemOwnership(ctx, msg.EcosystemId, corporationID); err != nil {
		return nil, err
	}
	params := ms.GetParams(ctx)
	if uint64(len(msg.JsonSchema)) > params.CredentialSchemaSchemaMaxSize {
		return nil, errorsmod.Wrapf(types.ErrInvalidJSONSchema, "json_schema exceeds %d bytes", params.CredentialSchemaSchemaMaxSize)
	}
	ctx.GasMeter().ConsumeGas(types.JSONSchemaGasPerByte*uint64(len(msg.JsonSchema)), "json_schema validation")
	if err := types.ValidateJSONSchema(msg.JsonSchema); err != nil {
		return nil, errorsmod.Wrap(types.ErrInvalidJSONSchema, err.Error())
	}
	if err := params.ValidateAccreditationValidityPeriods(
		msg.IssuerGrantorAccreditationValidityPeriod.GetValue(),
		msg.VerifierGrantorAccreditationValidityPeriod.GetValue(),
		msg.IssuerAccreditationValidityPeriod.GetValue(),
		msg.VerifierAccreditationValidityPeriod.GetValue(),
		msg.HolderAccreditationValidityPeriod.GetValue(),
	); err != nil {
		return nil, err
	}
	if err := ms.checkVerifierCredentialSchemas(ctx, msg.VerifierCredentialSchemaIds); err != nil {
		return nil, err
	}
	var pvp time.Duration
	if msg.PresentationValidityPeriod != nil {
		pvp = *msg.PresentationValidityPeriod
	}
	if err := params.ValidatePresentationValidityPeriodMax(pvp); err != nil {
		return nil, err
	}

	// [MOD-CS-MSG-1-2-2] FUND-CHECK-1 for the native value of credential_schema_creation_fee.
	fee, err := ms.xrKeeper.CreationFee(ctx, params.CredentialSchemaCreationFee)
	if err != nil {
		return nil, err
	}

	// [MOD-CS-MSG-1-3] Execution
	payer, err := ms.payCreationFee(ctx, corporationID, group, msg.Signer, fee)
	if err != nil {
		return nil, err
	}
	id, err := ms.GetNextID(ctx, "cs")
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to generate schema ID")
	}
	vprID, err := ms.vprKeeper.VprID(ctx)
	if err != nil {
		return nil, err
	}
	jsonSchema, err := types.CanonicalizeWithID(msg.JsonSchema, vprID, id)
	if err != nil {
		return nil, errorsmod.Wrap(err, "failed to canonicalize JSON schema")
	}
	anchoring := types.CredentialAnchoring(msg.CredentialAnchoring)
	defaulted := anchoring == types.CredentialAnchoring_CREDENTIAL_ANCHORING_UNSPECIFIED
	if defaulted {
		anchoring = types.CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST
	}
	now := ctx.BlockTime()
	cs := types.CredentialSchema{
		Id:                                       id,
		EcosystemId:                              msg.EcosystemId,
		Created:                                  now,
		JsonSchema:                               jsonSchema,
		IssuerGrantorAccreditationValidityPeriod: msg.IssuerGrantorAccreditationValidityPeriod.GetValue(),
		VerifierGrantorAccreditationValidityPeriod: msg.VerifierGrantorAccreditationValidityPeriod.GetValue(),
		IssuerAccreditationValidityPeriod:          msg.IssuerAccreditationValidityPeriod.GetValue(),
		VerifierAccreditationValidityPeriod:        msg.VerifierAccreditationValidityPeriod.GetValue(),
		HolderAccreditationValidityPeriod:          msg.HolderAccreditationValidityPeriod.GetValue(),
		IssuerOnboardingMode:                       types.IssuerOnboardingMode(msg.IssuerOnboardingMode),
		VerifierOnboardingMode:                     types.VerifierOnboardingMode(msg.VerifierOnboardingMode),
		VerifierCredentialSchemaIds:                msg.VerifierCredentialSchemaIds,
		HolderOnboardingMode:                       types.HolderOnboardingMode(msg.HolderOnboardingMode),
		SubjectKind:                                types.SubjectKind(msg.SubjectKind),
		PresentationMode:                           types.PresentationMode(msg.PresentationMode),
		CredentialFormat:                           types.CredentialFormat(msg.CredentialFormat),
		CredentialAnchoring:                        anchoring,
		PresentationValidityPeriod:                 pvp,
		PricingAssetType:                           types.PricingAssetType(msg.PricingAssetType),
		PricingAsset:                               msg.PricingAsset,
		DigestAlgorithm:                            msg.DigestAlgorithm,
	}
	if err := ms.SetCredentialSchema(ctx, cs); err != nil {
		return nil, errorsmod.Wrap(err, "failed to persist credential schema")
	}

	ev := events.New(types.ModuleName, types.EventTypeCreateCredentialSchema).
		Uint(events.AttrSchemaID, id).
		Int(types.AttributeKeyCreationFee, fee).
		Addr(types.AttributeKeyFundingAccount, payer).
		Time(events.AttrNow, now).
		Str(types.AttributeKeyJSONSchema, jsonSchema)
	if defaulted {
		ev.Enum(types.AttributeKeyCredentialAnchoring, anchoring)
	}
	if err := ms.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgCreateCredentialSchemaResponse{Id: id}, nil
}

// [MOD-CS-MSG-2] Update Credential Schema
func (ms msgServer) UpdateCredentialSchema(goCtx context.Context, msg *types.MsgUpdateCredentialSchema) (*types.MsgUpdateCredentialSchemaResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)

	corporationID, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_UPDATE_CREDENTIAL_SCHEMA)
	if err != nil {
		return nil, err
	}
	r, err := ms.CredentialSchema.Get(ctx, msg.Id)
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrCredentialSchemaNotFound, "credential schema %d", msg.Id)
	}
	if err := ms.checkEcosystemOwnership(ctx, r.EcosystemId, corporationID); err != nil {
		return nil, err
	}
	params := ms.GetParams(ctx)
	if err := params.ValidateAccreditationValidityPeriods(
		msg.IssuerGrantorAccreditationValidityPeriod.GetValue(),
		msg.VerifierGrantorAccreditationValidityPeriod.GetValue(),
		msg.IssuerAccreditationValidityPeriod.GetValue(),
		msg.VerifierAccreditationValidityPeriod.GetValue(),
		msg.HolderAccreditationValidityPeriod.GetValue(),
	); err != nil {
		return nil, err
	}
	if pvp := msg.PresentationValidityPeriod; pvp != nil {
		if err := params.ValidatePresentationValidityPeriodMax(*pvp); err != nil {
			return nil, err
		}
		if err := types.ValidatePresentationValidityPeriod(r.PresentationMode, *pvp); err != nil {
			return nil, err
		}
	}
	if len(msg.VerifierCredentialSchemaIds) > 0 {
		if r.VerifierOnboardingMode != types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL {
			return nil, errorsmod.Wrap(types.ErrInvalidVerifierSchemas, "verifier_credential_schema_ids requires verifier_onboarding_mode CREDENTIAL")
		}
		if err := ms.checkVerifierCredentialSchemas(ctx, msg.VerifierCredentialSchemaIds); err != nil {
			return nil, err
		}
	}

	// [MOD-CS-MSG-2-3] Execution
	r.IssuerGrantorAccreditationValidityPeriod = msg.IssuerGrantorAccreditationValidityPeriod.GetValue()
	r.VerifierGrantorAccreditationValidityPeriod = msg.VerifierGrantorAccreditationValidityPeriod.GetValue()
	r.IssuerAccreditationValidityPeriod = msg.IssuerAccreditationValidityPeriod.GetValue()
	r.VerifierAccreditationValidityPeriod = msg.VerifierAccreditationValidityPeriod.GetValue()
	r.HolderAccreditationValidityPeriod = msg.HolderAccreditationValidityPeriod.GetValue()
	if msg.PresentationValidityPeriod != nil {
		r.PresentationValidityPeriod = uint32(*msg.PresentationValidityPeriod / time.Second)
	}
	if len(msg.VerifierCredentialSchemaIds) > 0 {
		r.VerifierCredentialSchemaIds = msg.VerifierCredentialSchemaIds
	}
	if err := ms.CredentialSchema.Set(ctx, msg.Id, r); err != nil {
		return nil, errorsmod.Wrap(err, "failed to update credential schema")
	}

	ev := events.New(types.ModuleName, types.EventTypeUpdateCredentialSchema).
		Uint(events.AttrSchemaID, msg.Id).
		Uint(types.AttributeKeyIssuerGrantorAccreditationValidityPeriod, uint64(r.IssuerGrantorAccreditationValidityPeriod)).
		Uint(types.AttributeKeyVerifierGrantorAccreditationValidityPeriod, uint64(r.VerifierGrantorAccreditationValidityPeriod)).
		Uint(types.AttributeKeyIssuerAccreditationValidityPeriod, uint64(r.IssuerAccreditationValidityPeriod)).
		Uint(types.AttributeKeyVerifierAccreditationValidityPeriod, uint64(r.VerifierAccreditationValidityPeriod)).
		Uint(types.AttributeKeyHolderAccreditationValidityPeriod, uint64(r.HolderAccreditationValidityPeriod)).
		Uint(types.AttributeKeyPresentationValidityPeriod, uint64(r.PresentationValidityPeriod)).
		Str(types.AttributeKeyVerifierCredentialSchemaIDs, joinIDs(r.VerifierCredentialSchemaIds)).
		Time(events.AttrNow, ctx.BlockTime())
	if err := ms.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgUpdateCredentialSchemaResponse{}, nil
}

// [MOD-CS-MSG-3] Archive Credential Schema
func (ms msgServer) ArchiveCredentialSchema(goCtx context.Context, msg *types.MsgArchiveCredentialSchema) (*types.MsgArchiveCredentialSchemaResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)

	corporationID, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_ARCHIVE_CREDENTIAL_SCHEMA)
	if err != nil {
		return nil, err
	}
	r, err := ms.CredentialSchema.Get(ctx, msg.Id)
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrCredentialSchemaNotFound, "credential schema %d", msg.Id)
	}
	if err := ms.checkEcosystemOwnership(ctx, r.EcosystemId, corporationID); err != nil {
		return nil, err
	}
	if msg.Archive == r.Archived {
		if r.Archived {
			return nil, errorsmod.Wrapf(types.ErrArchiveState, "credential schema %d is already archived", msg.Id)
		}
		return nil, errorsmod.Wrapf(types.ErrArchiveState, "credential schema %d is not archived", msg.Id)
	}

	r.Archived = msg.Archive
	if err := ms.CredentialSchema.Set(ctx, msg.Id, r); err != nil {
		return nil, errorsmod.Wrap(err, "failed to update credential schema")
	}

	ev := events.New(types.ModuleName, types.EventTypeArchiveCredentialSchema).
		Uint(events.AttrSchemaID, msg.Id)
	if err := ms.emit(ctx, ev, group, msg); err != nil {
		return nil, err
	}
	return &types.MsgArchiveCredentialSchemaResponse{}, nil
}
