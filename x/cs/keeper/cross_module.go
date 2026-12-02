package keeper

import (
	"context"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/cs/types"
)

// CoAsCSCorporationKeeper adapts x/co keeper to cstypes.CorporationKeeper.
// MOD-CS only needs Id + PolicyAddress for its ownership-chain check.
type CoAsCSCorporationKeeper struct {
	k cokeeper.Keeper
}

func NewCoAsCSCorporationKeeper(k cokeeper.Keeper) types.CorporationKeeper {
	return CoAsCSCorporationKeeper{k: k}
}

// ResolveSigner backs the group-proposal path.
func (a CoAsCSCorporationKeeper) ResolveSigner(ctx context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	co, group, err := a.k.ResolveSigner(ctx, corporation, signer)
	if err != nil {
		return types.CorporationView{}, false, err
	}
	return types.CorporationView{Id: co.Id, PolicyAddress: co.PolicyAddress}, group, nil
}
