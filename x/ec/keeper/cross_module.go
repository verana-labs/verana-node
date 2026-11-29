package keeper

import (
	"context"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// EcAsGFEcosystemKeeper adapts the MOD-ES keeper to gftypes.EcosystemKeeper,
// supplying MOD-GF with the surface it needs for ecosystem-targeted GF
// operations: GetEcosystemView (read shape including CorporationID for
// subject-controller checks) and SetEcosystemActiveVersion (called from
// MOD-GF MSG-2 to bump ec.active_version after IncreaseActiveGFVersion).
//
// Replaces the interim TRAsEcosystemKeeper which returned CorporationID=0;
// EC natively has the uint64 FK so the controller check now functions.
type EcAsGFEcosystemKeeper struct {
	k Keeper
}

func NewEcAsGFEcosystemKeeper(k Keeper) gftypes.EcosystemKeeper { return EcAsGFEcosystemKeeper{k: k} }

func (a EcAsGFEcosystemKeeper) GetEcosystemView(ctx context.Context, ecosystemID uint64) (gftypes.EcosystemView, bool) {
	ec, err := a.k.GetEcosystem(ctx, ecosystemID)
	if err != nil {
		return gftypes.EcosystemView{}, false
	}
	corporationID, err := a.k.vsKeeper.GetVerifiableServiceCorporationID(ctx, ec.VsId)
	if err != nil {
		return gftypes.EcosystemView{}, false
	}
	return gftypes.EcosystemView{
		Id:            ec.Id,
		CorporationID: corporationID,
		Language:      ec.Language,
		ActiveVersion: ec.ActiveVersion,
	}, true
}

func (a EcAsGFEcosystemKeeper) SetEcosystemActiveVersion(ctx context.Context, ecosystemID uint64, newVersion uint32) error {
	ec, err := a.k.GetEcosystem(ctx, ecosystemID)
	if err != nil {
		return err
	}
	ec.ActiveVersion = newVersion
	return a.k.setEcosystem(ctx, &ec)
}

// CoAsECCorporationKeeper adapts x/co keeper to ectypes.CorporationKeeper
// for MOD-ES AUTHZ-CHECK-5. The ectypes.CorporationView shape matches the
// gftypes.CorporationView shape; this adapter exists purely to bridge the
// two distinct types.
type CoAsECCorporationKeeper struct {
	k cokeeper.Keeper
}

func NewCoAsECCorporationKeeper(k cokeeper.Keeper) types.CorporationKeeper {
	return CoAsECCorporationKeeper{k: k}
}

func (a CoAsECCorporationKeeper) ResolveCorporationByPolicyAddress(ctx context.Context, policyAddress string) (types.CorporationView, error) {
	co, err := a.k.ResolveCorporationByPolicyAddress(ctx, policyAddress)
	if err != nil {
		return types.CorporationView{}, err
	}
	return types.CorporationView{
		Id:            co.Id,
		PolicyAddress: co.PolicyAddress,
		Language:      co.Language,
		ActiveVersion: co.ActiveVersion,
	}, nil
}

// ResolveSigner backs the group-proposal path.
func (a CoAsECCorporationKeeper) ResolveSigner(ctx context.Context, corporation, signer string) (types.CorporationView, bool, error) {
	co, group, err := a.k.ResolveSigner(ctx, corporation, signer)
	if err != nil {
		return types.CorporationView{}, false, err
	}
	return types.CorporationView{
		Id:            co.Id,
		PolicyAddress: co.PolicyAddress,
		Language:      co.Language,
		ActiveVersion: co.ActiveVersion,
	}, group, nil
}

func (a CoAsECCorporationKeeper) GetByID(ctx context.Context, corporationID uint64) (types.CorporationView, bool) {
	co, err := a.k.Corporation.Get(ctx, corporationID)
	if err != nil {
		return types.CorporationView{}, false
	}
	return types.CorporationView{
		Id:            co.Id,
		PolicyAddress: co.PolicyAddress,
		Language:      co.Language,
		ActiveVersion: co.ActiveVersion,
	}, true
}
