package keeper

import (
	"bytes"
	"context"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/vs/types"
)

// UpdateVerifiableService implements [MOD-VS-MSG-2] Update Verifiable Service
// without a VS account configuration: it sets vs_account and clears the
// configuration.
func (ms msgServer) UpdateVerifiableService(goCtx context.Context, msg *types.MsgUpdateVerifiableService) (*types.MsgUpdateVerifiableServiceResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)

	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE)
	if err != nil {
		return nil, err
	}
	r, err := ms.ownedRecord(ctx, msg.VsId, co.Id)
	if err != nil {
		return nil, err
	}
	account, err := ms.optionalAccount(msg.VsAccount)
	if err != nil {
		return nil, err
	}
	if len(account) > 0 {
		if err := ms.checkVsAccount(ctx, co, account); err != nil {
			return nil, err
		}
	}

	accountChanged := !bytes.Equal(r.VsAccount, account)
	if !accountChanged && len(r.MsgTypes) == 0 && r.Period == 0 && len(r.FeeSpendLimit) == 0 {
		return &types.MsgUpdateVerifiableServiceResponse{}, nil
	}
	if accountChanged {
		if len(r.VsAccount) > 0 {
			if err := ms.ByVsAccount.Remove(ctx, collections.Join(sdk.AccAddress(r.VsAccount), msg.VsId)); err != nil {
				return nil, err
			}
		}
		if len(account) > 0 {
			if err := ms.ByVsAccount.Set(ctx, collections.Join(account, msg.VsId)); err != nil {
				return nil, err
			}
		}
	}
	r.VsAccount = account
	r.MsgTypes = nil
	r.Period = 0
	r.FeeSpendLimit = nil
	if err := ms.VerifiableServices.Set(ctx, msg.VsId, r); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeUpdateVerifiableService).
		Uint(types.AttributeKeyVsID, msg.VsId).
		Str(types.AttributeKeyVsAccount, msg.VsAccount).
		Time(types.AttributeKeyNow, ctx.BlockTime())
	if group {
		if err := ev.Msg(ms.cdc, msg); err != nil {
			return nil, err
		}
	}
	ev.Emit(ctx)

	return &types.MsgUpdateVerifiableServiceResponse{}, nil
}
