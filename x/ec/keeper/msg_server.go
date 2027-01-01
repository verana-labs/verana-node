package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/ec/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

type msgServer struct{ Keeper }

// NewMsgServerImpl returns an implementation of the MsgServer interface
// for the provided Keeper.
func NewMsgServerImpl(keeper Keeper) types.MsgServer { return &msgServer{Keeper: keeper} }

var _ types.MsgServer = msgServer{}

// authorize runs AUTHZ-CHECK-5 and, off the group-proposal path, AUTHZ-CHECK-1.
func (ms msgServer) authorize(ctx sdk.Context, corporation, signer string, msgType detypes.MsgType) (types.CorporationView, bool, error) {
	co, group, err := ms.coKeeper.ResolveSigner(ctx, corporation, signer)
	if err != nil || group {
		return co, group, err
	}
	if err := ms.delegationKeeper.CheckDelegateAuthorization(ctx, co.Id, signer, msgType, ctx.BlockTime()); err != nil {
		return types.CorporationView{}, false, errorsmod.Wrap(err, "authorization check failed")
	}
	return co, false, nil
}

// CreateEcosystem implements [MOD-ES-MSG-1] Create Ecosystem.
func (ms msgServer) CreateEcosystem(goCtx context.Context, msg *types.MsgCreateEcosystem) (*types.MsgCreateEcosystemResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()
	const msgType = detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM

	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, msgType)
	if err != nil {
		return nil, err
	}
	if err := ms.checkOwnedVerifiableService(ctx, msg.VsId, co.Id); err != nil {
		return nil, err
	}

	// [MOD-ES-MSG-1-2-2] FUND-CHECK-1 for the native value of ecosystem_creation_fee
	// and gf_document_creation_fee.
	ecFee, err := ms.xrKeeper.CreationFee(ctx, ms.GetParams(ctx).EcosystemCreationFee)
	if err != nil {
		return nil, err
	}
	docFee, err := ms.gfKeeper.DocumentCreationFee(ctx)
	if err != nil {
		return nil, err
	}
	fee := ecFee.Add(docFee)
	totals := sdk.NewCoins(sdk.NewCoin(tdtypes.BondDenom, fee))
	var payer sdk.AccAddress
	if !totals.IsZero() {
		if payer, err = ms.delegationKeeper.ResolveDebitAccount(ctx, co.Id, msgType, totals); err != nil {
			return nil, err
		}
	}
	// AUTHZ-CHECK-1 step 3: the fee is the consumed amount of a delegate.
	if !group {
		if err := ms.delegationKeeper.ConsumeDelegateSpend(ctx, co.Id, msg.Signer, msgType, now, totals); err != nil {
			return nil, err
		}
	}
	if !totals.IsZero() {
		if err := ms.bankKeeper.SendCoinsFromAccountToModule(ctx, payer, dstypes.ModuleName, totals); err != nil {
			return nil, err
		}
	}

	id, err := ms.GetNextID(ctx, "ec")
	if err != nil {
		return nil, err
	}
	ec := types.Ecosystem{
		Id:            id,
		VsId:          msg.VsId,
		Created:       now,
		Language:      msg.Language,
		ActiveVersion: 1,
	}
	if err := ms.setEcosystem(ctx, &ec); err != nil {
		return nil, errorsmod.Wrap(err, "persist ecosystem")
	}
	gfvID, gfdID, err := ms.gfKeeper.CreateInitialGFVersionForEcosystem(ctx, id, msg.Language, msg.DocUrl, msg.DocDigestSri)
	if err != nil {
		return nil, errorsmod.Wrap(err, "seed initial GF version")
	}

	ev := events.New(types.ModuleName, types.EventTypeCreateEcosystem).
		Uint(types.AttributeKeyEcosystemID, id).
		Uint(types.AttributeKeyGfvID, gfvID).
		Uint(types.AttributeKeyGfdID, gfdID).
		Int(types.AttributeKeyCreationFee, fee).
		Addr(types.AttributeKeyFundingAccount, payer).
		Time(types.AttributeKeyNow, now)
	if err := ev.Msg(ctx, group, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)

	return &types.MsgCreateEcosystemResponse{EcosystemId: id}, nil
}

// UpdateEcosystem implements [MOD-ES-MSG-2] Update Ecosystem.
func (ms msgServer) UpdateEcosystem(goCtx context.Context, msg *types.MsgUpdateEcosystem) (*types.MsgUpdateEcosystemResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_UPDATE_ECOSYSTEM)
	if err != nil {
		return nil, err
	}
	ec, err := ms.ownedEcosystem(ctx, msg.Id, co.Id)
	if err != nil {
		return nil, err
	}
	if err := ms.checkOwnedVerifiableService(ctx, msg.VsId, co.Id); err != nil {
		return nil, err
	}
	transition, err := ms.vsKeeper.VidRotationMaxTransition(ctx)
	if err != nil {
		return nil, err
	}
	if msg.Transition != nil {
		if *msg.Transition > transition {
			return nil, errorsmod.Wrapf(types.ErrInvalidTransition, "transition %s exceeds vid_rotation_max_transition %s", msg.Transition, transition)
		}
		transition = *msg.Transition
	}
	if ec.VsId == msg.VsId {
		return &types.MsgUpdateEcosystemResponse{}, nil
	}

	former := ec.VsId
	ec.VsId = msg.VsId
	if err := ms.setEcosystem(ctx, &ec); err != nil {
		return nil, errorsmod.Wrap(err, "persist ecosystem")
	}

	ev := events.New(types.ModuleName, types.EventTypeUpdateEcosystem).
		Uint(types.AttributeKeyEcosystemID, ec.Id).
		Uint(types.AttributeKeyFormerVsID, former).
		Uint(types.AttributeKeyVsID, ec.VsId).
		Time(types.AttributeKeyTransitionUntil, now.Add(transition)).
		Time(types.AttributeKeyNow, now)
	if err := ev.Msg(ctx, group, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)

	return &types.MsgUpdateEcosystemResponse{}, nil
}

// ArchiveEcosystem implements [MOD-ES-MSG-3] Archive Ecosystem.
func (ms msgServer) ArchiveEcosystem(goCtx context.Context, msg *types.MsgArchiveEcosystem) (*types.MsgArchiveEcosystemResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)

	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_ARCHIVE_ECOSYSTEM)
	if err != nil {
		return nil, err
	}
	ec, err := ms.ownedEcosystem(ctx, msg.Id, co.Id)
	if err != nil {
		return nil, err
	}
	if ec.Archived == msg.Archive {
		return nil, errorsmod.Wrapf(types.ErrAlreadyInTargetArchiveState, "ecosystem %d archived=%t", ec.Id, ec.Archived)
	}

	ec.Archived = msg.Archive
	if err := ms.setEcosystem(ctx, &ec); err != nil {
		return nil, errorsmod.Wrap(err, "persist ecosystem")
	}

	ev := events.New(types.ModuleName, types.EventTypeArchiveEcosystem).
		Uint(types.AttributeKeyEcosystemID, ec.Id)
	if err := ev.Msg(ctx, group, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)

	return &types.MsgArchiveEcosystemResponse{}, nil
}

// ownedEcosystem loads ecosystem id and checks that corporation coID owns it.
func (k Keeper) ownedEcosystem(ctx context.Context, id, coID uint64) (types.Ecosystem, error) {
	ec, err := k.GetEcosystem(ctx, id)
	if err != nil {
		return types.Ecosystem{}, err
	}
	owner, err := k.vsKeeper.GetVerifiableServiceCorporationID(ctx, ec.VsId)
	if err != nil {
		return types.Ecosystem{}, err
	}
	if owner != coID {
		return types.Ecosystem{}, errorsmod.Wrapf(types.ErrUnauthorizedDelegate, "ecosystem %d is controlled by corporation %d, not %d", id, owner, coID)
	}
	return ec, nil
}

// checkOwnedVerifiableService is the VID ownership check: entry vsID exists and belongs to coID.
func (k Keeper) checkOwnedVerifiableService(ctx context.Context, vsID, coID uint64) error {
	owner, err := k.vsKeeper.GetVerifiableServiceCorporationID(ctx, vsID)
	if err != nil {
		return err
	}
	if owner != coID {
		return errorsmod.Wrapf(types.ErrVerifiableServiceNotOwned, "verifiable service %d belongs to corporation %d", vsID, owner)
	}
	return nil
}
