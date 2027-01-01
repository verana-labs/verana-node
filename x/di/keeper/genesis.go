package keeper

import (
	"context"

	"cosmossdk.io/collections"

	"github.com/verana-labs/verana-node/x/di/types"
)

// InitGenesis checks the state, stores the entries and rebuilds the expiry queue.
func (k Keeper) InitGenesis(ctx context.Context, genState types.GenesisState) error {
	if err := genState.Validate(); err != nil {
		return err
	}
	if err := k.SetParams(ctx, genState.Params); err != nil {
		return err
	}
	for i := range genState.Digests {
		d := &genState.Digests[i]
		r := d.Record()
		if err := k.Digests.Set(ctx, d.Digest, r); err != nil {
			return err
		}
		if r.Expires != 0 {
			if err := k.ExpiryQueue.Set(ctx, collections.Join(uint64(r.Expires), d.Digest)); err != nil {
				return err
			}
		}
	}
	return nil
}

// ExportGenesis returns the module's exported genesis.
func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	gs := types.DefaultGenesis()
	gs.Params = k.GetParams(ctx)
	err := k.Digests.Walk(ctx, nil, func(digest []byte, r types.DigestRecord) (bool, error) {
		gs.Digests = append(gs.Digests, r.Digest(digest))
		return false, nil
	})
	return gs, err
}
