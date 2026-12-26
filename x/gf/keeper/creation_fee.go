package keeper

import (
	"context"
	"errors"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// DocumentCreationFee is the native value of gf_document_creation_fee at the
// rate of the block; the rate is read only when the fee is greater than 0.
func (k Keeper) DocumentCreationFee(ctx context.Context) (math.Int, error) {
	params, err := k.Params.Get(ctx)
	if errors.Is(err, collections.ErrNotFound) {
		params = types.DefaultParams()
	} else if err != nil {
		return math.Int{}, err
	}
	return k.xrKeeper.CreationFee(ctx, params.GfDocumentCreationFee)
}

// payDocumentFee debits the creation fee of a new document [MOD-GF-MSG-1-3]
// and transfers it to the distribution pool: from the council account on the
// network path, else from the funding account of corporation coID
// [FUND-CHECK-1], counting the fee in the spend of a delegate signer. It
// returns the fee and the account that paid, nil when the fee is 0.
func (ms msgServer) payDocumentFee(ctx sdk.Context, network bool, coID uint64, group bool, signer string) (math.Int, sdk.AccAddress, error) {
	fee, err := ms.DocumentCreationFee(ctx)
	if err != nil || fee.IsZero() {
		return fee, nil, err
	}
	totals := sdk.NewCoins(sdk.NewCoin(tdtypes.BondDenom, fee))
	var payer sdk.AccAddress
	switch {
	case network:
		if payer, err = sdk.AccAddressFromBech32(ms.GetAuthority()); err != nil {
			return fee, nil, err
		}
		if spendable := ms.bankKeeper.SpendableCoin(ctx, payer, tdtypes.BondDenom); spendable.Amount.LT(fee) {
			return fee, nil, errorsmod.Wrapf(sdkerrors.ErrInsufficientFunds, "the council account can spend %s, the document costs %s", spendable, totals)
		}
	default:
		const msgType = detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT
		if payer, err = ms.delegationKeeper.ResolveDebitAccount(ctx, coID, msgType, totals); err != nil {
			return fee, nil, err
		}
		if !group {
			if err := ms.delegationKeeper.ConsumeDelegateSpend(ctx, coID, signer, msgType, ctx.BlockTime(), totals); err != nil {
				return fee, nil, err
			}
		}
	}
	return fee, payer, ms.bankKeeper.SendCoinsFromAccountToModule(ctx, payer, dstypes.ModuleName, totals)
}
