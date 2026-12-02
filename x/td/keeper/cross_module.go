package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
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
	return a.k.Corporations.Has(ctx, id)
}

// noVerifiableServiceKeeper is the pre-wiring default until SetVerifiableServiceKeeper
// wires x/vs: every lookup aborts.
type noVerifiableServiceKeeper struct{}

func (noVerifiableServiceKeeper) GetVerifiableServiceCorporationID(_ context.Context, vsID uint64) (uint64, error) {
	return 0, errorsmod.Wrapf(vstypes.ErrVerifiableServiceNotFound, "VerifiableService[%d]", vsID)
}
