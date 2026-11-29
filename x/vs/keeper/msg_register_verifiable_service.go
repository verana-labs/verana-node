package keeper

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	"github.com/verana-labs/verana-node/x/vs/types"
)

// RegisterVerifiableService implements [MOD-VS-MSG-1] Register Verifiable Service.
func (ms msgServer) RegisterVerifiableService(goCtx context.Context, msg *types.MsgRegisterVerifiableService) (*types.MsgRegisterVerifiableServiceResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	now := ctx.BlockTime()
	const msgType = detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE

	co, group, err := ms.authorize(ctx, msg.Corporation, msg.Signer, msgType)
	if err != nil {
		return nil, err
	}
	account, err := ms.optionalAccount(msg.VsAccount)
	if err != nil {
		return nil, err
	}
	if err := ms.checkRegistration(ctx, co, msg.Vid, account); err != nil {
		return nil, err
	}

	// [MOD-VS-MSG-1-2-2] FUND-CHECK-1 for the native value of the deposit.
	deposit, err := ms.registrationDeposit(ctx)
	if err != nil {
		return nil, err
	}
	totals := sdk.NewCoins(sdk.NewCoin(tdtypes.BondDenom, deposit))
	var payer sdk.AccAddress
	if !totals.IsZero() {
		if payer, err = ms.deKeeper.ResolveDebitAccount(ctx, co.Id, msgType, totals); err != nil {
			return nil, err
		}
	}
	// AUTHZ-CHECK-1 step 3: the deposit is the consumed amount of a delegate.
	if !group {
		if err := ms.deKeeper.ConsumeDelegateSpend(ctx, co.Id, msg.Signer, msgType, now, totals); err != nil {
			return nil, err
		}
	}

	id, err := ms.register(ctx, co.Id, payer, deposit, msg.Vid, account)
	if err != nil {
		return nil, err
	}
	if len(msg.VsAccountMsgTypes) > 0 {
		r, err := ms.getRecord(ctx, id)
		if err != nil {
			return nil, err
		}
		if err := ms.configure(ctx, co.Id, id, &r, account, msg.VsAccountConfig()); err != nil {
			return nil, err
		}
		if err := ms.VerifiableServices.Set(ctx, id, r); err != nil {
			return nil, err
		}
	}

	ev := events.New(types.ModuleName, types.EventTypeRegisterVerifiableService).
		Uint(types.AttributeKeyVsID, id).
		Str(types.AttributeKeyVid, msg.Vid).
		Uint(types.AttributeKeyCorporationID, co.Id).
		Addr(types.AttributeKeyVsAccount, account).
		Int(types.AttributeKeyDeposit, deposit).
		Time(types.AttributeKeyNow, now)
	if group {
		if err := ev.Msg(ms.cdc, msg); err != nil {
			return nil, err
		}
	}
	ev.Emit(ctx)

	return &types.MsgRegisterVerifiableServiceResponse{Id: id}, nil
}
