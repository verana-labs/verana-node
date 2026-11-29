package keeper

import (
	"context"
	"fmt"

	"cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// UpdateCorporation implements [MOD-CO-MSG-2]: it points the Corporation at
// another VerifiableService entry it owns. Language is immutable.
func (ms msgServer) UpdateCorporation(goCtx context.Context, msg *types.MsgUpdateCorporation) (*types.MsgUpdateCorporationResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)

	// AUTHZ-CHECK-5 (with GF-CHECK-1), then AUTHZ-CHECK-1 off the group path.
	co, group, err := ms.ResolveSigner(ctx, msg.Corporation, msg.Signer)
	if err != nil {
		return nil, err
	}
	if !group {
		if err := ms.delegationKeeper.CheckDelegateAuthorization(ctx, co.Id, msg.Signer, detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION, ctx.BlockTime()); err != nil {
			return nil, err
		}
	}
	owner, err := ms.vsKeeper.GetVerifiableServiceCorporationID(ctx, msg.VsId)
	if err != nil {
		return nil, err
	}
	if owner != co.Id {
		return nil, errors.Wrapf(types.ErrVerifiableServiceNotOwned, "verifiable service %d belongs to corporation %d", msg.VsId, owner)
	}
	if msg.VsId == co.VsId {
		return &types.MsgUpdateCorporationResponse{}, nil
	}

	former := co.VsId
	co.VsId = msg.VsId
	if err := ms.SetCorporation(ctx, co); err != nil {
		return nil, fmt.Errorf("persist corporation: %w", err)
	}

	ev := events.New(types.ModuleName, types.EventTypeUpdateCorporation).
		Uint(events.AttrCorporationID, co.Id).
		Uint(types.AttributeKeyFormerVsID, former).
		Uint(events.AttrVsID, co.VsId)
	if group {
		if err := ev.Msg(ms.cdc, msg); err != nil {
			return nil, err
		}
	}
	ev.Emit(ctx)
	return &types.MsgUpdateCorporationResponse{}, nil
}
