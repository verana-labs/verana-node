package keeper

import (
	"context"

	"github.com/verana-labs/verana-node/x/di/types"
)

// GetParams returns the module parameters, the defaults while none are stored.
func (k Keeper) GetParams(ctx context.Context) types.Params {
	p, err := k.Params.Get(ctx)
	if err != nil {
		return types.DefaultParams()
	}
	return p
}

// SetParams stores the module parameters.
func (k Keeper) SetParams(ctx context.Context, p types.Params) error {
	return k.Params.Set(ctx, p)
}
