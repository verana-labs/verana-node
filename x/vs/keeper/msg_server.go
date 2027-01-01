package keeper

import (
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	"github.com/verana-labs/verana-node/x/vs/types"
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
// delegate signer, and reports whether signer is on the group-proposal path.
func (ms msgServer) authorize(ctx sdk.Context, corporation, signer string, msgType detypes.MsgType) (types.CorporationView, bool, error) {
	co, group, err := ms.corpRef.K.ResolveSigner(ctx, corporation, signer)
	if err != nil || group {
		return co, group, err
	}
	if err := ms.deKeeper.CheckDelegateAuthorization(ctx, co.Id, signer, msgType, ctx.BlockTime()); err != nil {
		return types.CorporationView{}, false, err
	}
	return co, false, nil
}

// resolveCreationFee runs the fee checks of the methods that charge
// vs_creation_fee: FUND-CHECK-1 for co, and AUTHZ-CHECK-1 step 3 for a
// delegate. It returns the fee and the account that pays it, nil when it is 0.
func (ms msgServer) resolveCreationFee(ctx sdk.Context, coID uint64, signer string, group bool, msgType detypes.MsgType) (math.Int, sdk.AccAddress, error) {
	fee, err := ms.RegistrationFee(ctx)
	if err != nil {
		return fee, nil, err
	}
	totals := sdk.NewCoins(sdk.NewCoin(tdtypes.BondDenom, fee))
	var payer sdk.AccAddress
	if !totals.IsZero() {
		if payer, err = ms.deKeeper.ResolveDebitAccount(ctx, coID, msgType, totals); err != nil {
			return fee, nil, err
		}
	}
	if !group {
		if err := ms.deKeeper.ConsumeDelegateSpend(ctx, coID, signer, msgType, ctx.BlockTime(), totals); err != nil {
			return fee, nil, err
		}
	}
	return fee, payer, nil
}
