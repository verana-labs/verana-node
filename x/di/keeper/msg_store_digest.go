package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/di/types"
)

// StoreDigest implements [MOD-DI-MSG-1] Store Digest.
func (ms msgServer) StoreDigest(goCtx context.Context, msg *types.MsgStoreDigest) (*types.MsgStoreDigestResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()

	// [MOD-DI-MSG-1-2-1] AUTHZ-CHECK-5, the entry and its owner, then the authorization.
	co, group, err := ms.co.ResolveSigner(ctx, msg.Corporation, msg.Signer)
	if err != nil {
		return nil, err
	}
	vs, err := ms.vs.GetVerifiableService(ctx, msg.VsId)
	if err != nil {
		return nil, err
	}
	if vs.CorporationId != co.Id {
		return nil, errorsmod.Wrapf(types.ErrNotEntryOwner, "entry %d, corporation %d", vs.Id, co.Id)
	}
	if !group {
		signer, err := sdk.AccAddressFromBech32(msg.Signer)
		if err != nil {
			return nil, err
		}
		if detypes.SameAccount(vs.VsAccount, msg.Signer) {
			err = ms.authorizeVSAccount(ctx, co, signer, nil, &vs, detypes.MsgType_MSG_TYPE_STORE_DIGEST)
		} else {
			err = ms.de.CheckDelegateAuthorization(ctx, co.Id, msg.Signer, detypes.MsgType_MSG_TYPE_STORE_DIGEST, now)
		}
		if err != nil {
			return nil, err
		}
	}
	if msg.Expires != nil && !msg.Expires.After(now) {
		return nil, errorsmod.Wrap(types.ErrInvalidExpires, "expires must be later than now")
	}

	// [MOD-DI-MSG-1-3] A no-op when a current entry exists; a due one is replaced.
	r := types.NewDigestRecord(msg.VsId, 0, now, msg.Expires)
	created, err := ms.storeDigest(ctx, msg.Digest, r)
	if err != nil || !created {
		return &types.MsgStoreDigestResponse{}, err
	}

	stored := r.Digest(msg.Digest)
	ev := events.New(types.ModuleName, types.EventTypeStoreDigest).
		Bytes(types.AttributeKeyDigest, msg.Digest).
		Uint(events.AttrVsID, msg.VsId).
		OptTime(types.AttributeKeyExpires, stored.Expires).
		Time(events.AttrNow, now)
	if err := ev.Msg(ctx, group, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)
	return &types.MsgStoreDigestResponse{}, nil
}
