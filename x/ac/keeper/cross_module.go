package keeper

import (
	"context"

	"github.com/verana-labs/verana-node/x/ac/types"
	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
)

// CoAsACCorporationKeeper adapts the corporation module to the accreditation module.
type CoAsACCorporationKeeper struct {
	k cokeeper.Keeper
}

func NewCoAsACCorporationKeeper(k cokeeper.Keeper) types.CorporationKeeper {
	return CoAsACCorporationKeeper{k: k}
}

// ResolveSigner backs [AUTHZ-CHECK-5] and the group-proposal path.
func (a CoAsACCorporationKeeper) ResolveSigner(ctx context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	co, group, err := a.k.ResolveSigner(ctx, corporation, signer)
	if err != nil {
		return types.CorporationView{}, false, err
	}
	return types.CorporationView{Id: co.Id, PolicyAddress: co.PolicyAddress}, group, nil
}
