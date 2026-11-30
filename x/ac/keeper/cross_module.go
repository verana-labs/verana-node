package keeper

import (
	"context"

	"github.com/verana-labs/verana-node/x/ac/types"
	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
)

// coAsACCorporationKeeper adapts the MOD-CO keeper to the AUTHZ-CHECK-5 surface x/ac needs.
type coAsACCorporationKeeper struct {
	k cokeeper.Keeper
}

func NewCoAsACCorporationKeeper(k cokeeper.Keeper) types.CorporationKeeper {
	return coAsACCorporationKeeper{k: k}
}

func (a coAsACCorporationKeeper) ResolveSigner(ctx context.Context, corporation, signer string) (uint64, bool, error) {
	co, group, err := a.k.ResolveSigner(ctx, corporation, signer)
	return co.Id, group, err
}
