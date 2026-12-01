package keeper

import (
	"context"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/de/types"
)

// HasDelegateAuthorization reports whether corporationID authorizes delegate.
func (k Keeper) HasDelegateAuthorization(ctx context.Context, corporationID uint64, delegate sdk.AccAddress) (bool, error) {
	return k.DelegateAuthorizations.Has(ctx, collections.Join(corporationID, delegate))
}

// SetDelegateAcceptedCGFVersion records that delegate accepted version of the
// governance framework of corporationID (MOD-GF-MSG-4-3).
func (k Keeper) SetDelegateAcceptedCGFVersion(ctx context.Context, corporationID uint64, delegate string, version uint32) error {
	addr, err := sdk.AccAddressFromBech32(delegate)
	if err != nil {
		return err
	}
	da, found, err := k.getDelegateAuthorization(ctx, corporationID, addr)
	if err != nil {
		return err
	}
	if !found {
		return types.ErrAuthzNotFound
	}
	da.AcceptedCgfVersion = version
	return k.setDelegateAuthorization(ctx, da)
}
