package keeper

import (
	"context"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/di/types"
)

// CoAsDICorporationKeeper adapts the x/co keeper to types.CorporationKeeper.
type CoAsDICorporationKeeper struct {
	k cokeeper.Keeper
}

func NewCoAsDICorporationKeeper(k cokeeper.Keeper) types.CorporationKeeper {
	return CoAsDICorporationKeeper{k: k}
}

// ResolveSigner runs AUTHZ-CHECK-5 and reports the group-proposal path.
func (a CoAsDICorporationKeeper) ResolveSigner(ctx context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	co, group, err := a.k.ResolveSigner(ctx, corporation, signer)
	if err != nil {
		return types.CorporationView{}, false, err
	}
	return types.CorporationView{Id: co.Id, PolicyAddress: co.PolicyAddress}, group, nil
}
