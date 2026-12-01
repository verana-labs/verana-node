package keeper

import (
	"context"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
)

// CoAsTDCorporationKeeper adapts the concrete x/co keeper to
// tdtypes.CorporationKeeper. It routes AUTHZ-CHECK-5 through the canonical
// cokeeper.ResolveCorporationByPolicyAddress, so an unregistered corporation account aborts
// with ErrCorporationNotRegistered (referencing MOD-CO-MSG-1).
type CoAsTDCorporationKeeper struct {
	k cokeeper.Keeper
}

func NewCoAsTDCorporationKeeper(k cokeeper.Keeper) types.CorporationKeeper {
	return CoAsTDCorporationKeeper{k: k}
}

func (a CoAsTDCorporationKeeper) ResolveCorporationByPolicyAddress(ctx context.Context, policyAddress string) (types.CorporationView, error) {
	co, err := a.k.ResolveCorporationByPolicyAddress(ctx, policyAddress)
	if err != nil {
		return types.CorporationView{}, err
	}
	return types.CorporationView{Id: co.Id, PolicyAddress: co.PolicyAddress}, nil
}

// ResolveSigner backs the group-proposal path.
func (a CoAsTDCorporationKeeper) ResolveSigner(ctx context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	co, group, err := a.k.ResolveSigner(ctx, corporation, signer)
	if err != nil {
		return types.CorporationView{}, false, err
	}
	return types.CorporationView{Id: co.Id, PolicyAddress: co.PolicyAddress}, group, nil
}

func (a CoAsTDCorporationKeeper) GetCorporationByPolicyAddress(ctx context.Context, policyAddress string) (types.CorporationView, error) {
	co, err := a.k.GetCorporationByPolicyAddress(ctx, policyAddress)
	if err != nil {
		return types.CorporationView{}, err
	}
	return types.CorporationView{Id: co.Id, PolicyAddress: co.PolicyAddress}, nil
}
