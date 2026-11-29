package keeper

import (
	"context"
	"errors"

	"cosmossdk.io/collections"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/vs/types"
)

// GetVsAccountBudget returns the VsAccountBudget of entry vsID, if any.
func (k Keeper) GetVsAccountBudget(ctx context.Context, vsID uint64) (detypes.VsAccountBudget, bool, error) {
	r, err := k.Budgets.Get(ctx, vsID)
	if errors.Is(err, collections.ErrNotFound) {
		return detypes.VsAccountBudget{}, false, nil
	}
	if err != nil {
		return detypes.VsAccountBudget{}, false, err
	}
	return r.Budget(), true, nil
}

// SetVsAccountBudget writes the VsAccountBudget of entry vsID.
func (k Keeper) SetVsAccountBudget(ctx context.Context, vsID uint64, b detypes.VsAccountBudget) error {
	return k.Budgets.Set(ctx, vsID, types.BudgetRecord(b))
}

// RemoveVsAccountBudget deletes the VsAccountBudget of entry vsID and reports whether it existed.
func (k Keeper) RemoveVsAccountBudget(ctx context.Context, vsID uint64) (bool, error) {
	found, err := k.Budgets.Has(ctx, vsID)
	if err != nil || !found {
		return false, err
	}
	return true, k.Budgets.Remove(ctx, vsID)
}
