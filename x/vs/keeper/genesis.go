package keeper

import (
	"context"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/vs/types"
)

// InitGenesis initializes the module's state from a provided genesis state.
func (k Keeper) InitGenesis(ctx context.Context, genState types.GenesisState) error {
	if err := k.Params.Set(ctx, genState.Params); err != nil {
		return err
	}
	for i := range genState.VerifiableServices {
		vs := &genState.VerifiableServices[i]
		r, err := vs.Record(k.addressCodec)
		if err != nil {
			return err
		}
		if err := k.VerifiableServices.Set(ctx, vs.Id, r); err != nil {
			return err
		}
		if err := k.ByVid.Set(ctx, vidKey(vs.Vid), vs.Id); err != nil {
			return err
		}
		if len(r.VsAccount) > 0 {
			if err := k.ByVsAccount.Set(ctx, collections.Join(sdk.AccAddress(r.VsAccount), vs.Id)); err != nil {
				return err
			}
		}
	}
	for i := range genState.VsAccountBudgets {
		b := &genState.VsAccountBudgets[i]
		if err := k.Budgets.Set(ctx, b.VsId, b.Record()); err != nil {
			return err
		}
	}
	if genState.NextVerifiableServiceId > 0 {
		return k.NextID.Set(ctx, genState.NextVerifiableServiceId-1)
	}
	return nil
}

// ExportGenesis returns the module's exported genesis.
func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	params, err := k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	gs := &types.GenesisState{Params: params}
	err = k.VerifiableServices.Walk(ctx, nil, func(id uint64, r types.VerifiableServiceRecord) (bool, error) {
		vs, err := r.VerifiableService(k.addressCodec, id)
		if err != nil {
			return true, err
		}
		gs.VerifiableServices = append(gs.VerifiableServices, vs)
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	err = k.Budgets.Walk(ctx, nil, func(id uint64, r types.VsAccountBudgetRecord) (bool, error) {
		gs.VsAccountBudgets = append(gs.VsAccountBudgets, r.VsAccountBudget(id))
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	last, err := k.NextID.Peek(ctx)
	if err != nil {
		return nil, err
	}
	gs.NextVerifiableServiceId = last + 1
	return gs, nil
}
