package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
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
	if err := ms.checkVidFree(ctx, msg.Vid); err != nil {
		return nil, err
	}
	barred, err := ms.tdRef.K.CorporationBarred(ctx, co.Id)
	if err != nil {
		return nil, err
	}
	if barred {
		return nil, errorsmod.Wrapf(types.ErrCorporationBarred, "corporation %d has an unrepaid slash or is excluded", co.Id)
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

	var cfg *detypes.VSAccountConfig
	if len(msg.VsAccountMsgTypes) > 0 {
		c := msg.VsAccountConfig()
		cfg = &c
	}
	id, err := ms.register(ctx, co.Id, payer, deposit, msg.Vid, account, cfg)
	if err != nil {
		return nil, err
	}

	ev := events.New(types.ModuleName, types.EventTypeRegisterVerifiableService).
		Uint(types.AttributeKeyVsID, id).
		Str(types.AttributeKeyVid, msg.Vid).
		Uint(types.AttributeKeyCorporationID, co.Id).
		Addr(types.AttributeKeyVsAccount, account).
		Int(types.AttributeKeyDeposit, deposit).
		Addr(types.AttributeKeyFundingAccount, payer).
		Time(types.AttributeKeyNow, now)
	if err := ev.Msg(ctx, group, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)

	return &types.MsgRegisterVerifiableServiceResponse{Id: id}, nil
}
