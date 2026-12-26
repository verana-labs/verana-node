package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/di/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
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
	var vsAccount bool
	if !group {
		signer, err := sdk.AccAddressFromBech32(msg.Signer)
		if err != nil {
			return nil, err
		}
		if vsAccount = detypes.SameAccount(vs.VsAccount, msg.Signer); vsAccount {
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

	// [MOD-DI-MSG-1-3] A no-op when a current entry exists, which pays no fee;
	// a due one is replaced.
	exists, err := ms.hasCurrentDigest(ctx, msg.Digest)
	if err != nil {
		return nil, err
	}
	if exists {
		return &types.MsgStoreDigestResponse{}, nil
	}
	fee, err := ms.xr.CreationFee(ctx, ms.GetParams(ctx).DigestCreationFee)
	if err != nil {
		return nil, err
	}
	payer, err := ms.payCreationFee(ctx, co.Id, vs.Id, msg.Signer, group, vsAccount, fee)
	if err != nil {
		return nil, err
	}
	r := types.NewDigestRecord(msg.VsId, 0, now, msg.Expires)
	created, err := ms.storeDigest(ctx, msg.Digest, r)
	if err != nil || !created {
		return &types.MsgStoreDigestResponse{}, err
	}

	stored := r.Digest(msg.Digest)
	ev := events.New(types.ModuleName, types.EventTypeStoreDigest).
		Bytes(types.AttributeKeyDigest, msg.Digest).
		Uint(events.AttrVsID, msg.VsId).
		Int(types.AttributeKeyCreationFee, fee).
		Addr(types.AttributeKeyFundingAccount, payer).
		OptTime(types.AttributeKeyExpires, stored.Expires).
		Time(events.AttrNow, now)
	if err := ev.Msg(ctx, group, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(ctx)
	return &types.MsgStoreDigestResponse{}, nil
}

// payCreationFee debits fee from the funding account of corporation coID
// [FUND-CHECK-1], counts it in the spend of the delegate or of the budget of
// the VS account that signs, and transfers it to the distribution pool. It
// returns the account that paid, nil when fee is 0.
func (ms msgServer) payCreationFee(ctx sdk.Context, coID, vsID uint64, signer string, group, vsAccount bool, fee math.Int) (sdk.AccAddress, error) {
	if fee.IsZero() {
		return nil, nil
	}
	const msgType = detypes.MsgType_MSG_TYPE_STORE_DIGEST
	totals := sdk.NewCoins(sdk.NewCoin(tdtypes.BondDenom, fee))
	payer, err := ms.de.ResolveDebitAccount(ctx, coID, msgType, totals)
	if err != nil {
		return nil, err
	}
	switch {
	case group:
	case vsAccount:
		err = ms.de.ConsumeVSAccountSpend(ctx, vsID, totals)
	default:
		err = ms.de.ConsumeDelegateSpend(ctx, coID, signer, msgType, ctx.BlockTime(), totals)
	}
	if err != nil {
		return nil, err
	}
	return payer, ms.bk.SendCoinsFromAccountToModule(ctx, payer, dstypes.ModuleName, totals)
}
