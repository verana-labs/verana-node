package keeper

import (
	"context"
	"maps"
	"slices"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	protocolpooltypes "github.com/cosmos/cosmos-sdk/x/protocolpool/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ds/types"
)

// [MOD-DS-MSG-1] Update Module Parameters
func (k msgServer) UpdateParams(ctx context.Context, req *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if err := council.CheckSigner(k.councilAccount(), req.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	current, err := k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	params, err := current.Update(req.Params, req.Keys)
	if err != nil {
		return nil, err
	}
	if err := params.Validate(); err != nil {
		return nil, err
	}
	if err := k.validateFoundationAccount(params); err != nil {
		return nil, err
	}
	if err := k.Params.Set(ctx, params); err != nil {
		return nil, err
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	ev := events.New(types.ModuleName, types.EventTypeUpdateModuleParameters)
	if err := ev.Msg(sdkCtx, false, k.cdc, req); err != nil {
		return nil, err
	}
	ev.Emit(sdkCtx)

	return &types.MsgUpdateParamsResponse{}, nil
}

// validateFoundationAccount checks, after Params.Validate, that the foundation account can receive its payout
// and spend it: of the module accounts, only the community pool has a spend path, through the council.
func (k Keeper) validateFoundationAccount(p types.Params) error {
	addr := sdk.MustAccAddressFromBech32(p.FoundationAccount)
	if k.bank.BlockedAddr(addr) {
		return errorsmod.Wrapf(types.ErrInvalidParams, "foundation_account %s cannot receive funds", p.FoundationAccount)
	}
	perms := k.account.GetModulePermissions()
	for _, name := range slices.Sorted(maps.Keys(perms)) {
		if name != protocolpooltypes.ModuleName && perms[name].GetAddress().Equals(addr) {
			return errorsmod.Wrapf(types.ErrInvalidParams, "foundation_account %s is the %s module account, which cannot spend it", p.FoundationAccount, name)
		}
	}
	return nil
}
