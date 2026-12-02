package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
)

// CoAsTDCorporationKeeper adapts the concrete x/co keeper to
// tdtypes.CorporationKeeper. It routes AUTHZ-CHECK-5 through the canonical
// cokeeper.ResolveSigner, so an unregistered corporation account aborts with
// ErrCorporationNotRegistered (referencing MOD-CO-MSG-1).
type CoAsTDCorporationKeeper struct {
	k cokeeper.Keeper
}

func NewCoAsTDCorporationKeeper(k cokeeper.Keeper) types.CorporationKeeper {
	return CoAsTDCorporationKeeper{k: k}
}

// ResolveSigner backs the group-proposal path.
func (a CoAsTDCorporationKeeper) ResolveSigner(ctx context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	co, group, err := a.k.ResolveSigner(ctx, corporation, signer)
	if err != nil {
		return types.CorporationView{}, false, err
	}
	return types.CorporationView{Id: co.Id, PolicyAddress: co.PolicyAddress}, group, nil
}

func (a CoAsTDCorporationKeeper) HasCorporation(ctx context.Context, id uint64) (bool, error) {
	return a.k.Corporation.Has(ctx, id)
}

// noVerifiableServiceKeeper stands for x/vs until its service entries exist:
// no VerifiableService entry exists, so every lookup aborts as the spec requires.
type noVerifiableServiceKeeper struct{}

func (noVerifiableServiceKeeper) GetVerifiableServiceCorporationID(_ context.Context, vsID uint64) (uint64, error) {
	return 0, errorsmod.Wrapf(types.ErrVerifiableServiceNotFound, "VerifiableService[%d]", vsID)
}
