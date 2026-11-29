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

// UpdateVerifiableService implements [MOD-VS-MSG-2] Update Verifiable Service: it
// sets, replaces or clears the VS account of an entry together with its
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
	cfg := msg.VsAccountConfig()
	unchanged, err := ms.sameConfig(ctx, msg.VsId, &r, &cfg)
	if err != nil {
		return nil, err
	}
	if !accountChanged && unchanged {
		return &types.MsgUpdateVerifiableServiceResponse{}, nil
	}
	// [MOD-VS-MSG-2-3] Revoke VS Account Authorization when the account or the
	// configuration is cleared, else Set VS Account Authorization.
	if len(account) == 0 || len(cfg.MsgTypes) == 0 {
		view, err := r.View(ms.addressCodec, msg.VsId)
		if err != nil {
			return nil, err
		}
		if err := ms.deKeeper.RevokeVSAccountAuthorization(ctx, &view); err != nil {
			return nil, err
		}
		r.SetConfig(&detypes.VSAccountConfig{})
	} else if err := ms.configure(ctx, co.Id, msg.VsId, &r, account, &cfg); err != nil {
		return nil, err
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
	if err := ms.VerifiableServices.Set(ctx, msg.VsId, r); err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeUpdateVerifiableService).
		Uint(types.AttributeKeyVsID, msg.VsId).
		Addr(types.AttributeKeyVsAccount, account).
		Time(types.AttributeKeyNow, ctx.BlockTime())
	if group {
		if err := ev.Msg(ms.cdc, msg); err != nil {
			return nil, err
		}
	}
	ev.Emit(ctx)

	return &types.MsgUpdateVerifiableServiceResponse{}, nil
}
