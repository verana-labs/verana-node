package keeper

import (
	"context"

	"github.com/verana-labs/verana-node/x/ac/types"
)

// InitGenesis stores the entries and rebuilds the expiry queue. The deposits'
// accreditation_ids and the schemas' root_accreditation_ids come with their own
// modules' genesis; a summary digest takes the digest algorithm of its schema.
func (k Keeper) InitGenesis(ctx context.Context, genState types.GenesisState) error {
	// the escrow account exists from genesis, so a plain send cannot leave a base account at its address
	k.auth.GetModuleAccount(ctx, types.ModuleName)
	if err := k.Params.Set(ctx, genState.Params); err != nil {
		return err
	}
	for i := range genState.Accreditations {
		a := &genState.Accreditations[i]
		alg, err := k.digestAlgorithm(ctx, a.SchemaId, a.OnboardingSummaryDigest != "")
		if err != nil {
			return err
		}
		r, err := a.Record(k.addressCodec, alg)
		if err != nil {
			return err
		}
		if err := k.store(ctx, a.Id, nil, r); err != nil {
			return err
		}
	}
	if genState.NextAccreditationId > 0 {
		return k.NextID.Set(ctx, genState.NextAccreditationId-1)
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
	err = k.Accreditations.Walk(ctx, nil, func(id uint64, r types.AccreditationRecord) (bool, error) {
		a, err := k.view(ctx, id, &r)
		if err != nil {
			return true, err
		}
		gs.Accreditations = append(gs.Accreditations, a)
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	last, err := k.NextID.Peek(ctx)
	if err != nil {
		return nil, err
	}
	gs.NextAccreditationId = last + 1
	return gs, nil
}
