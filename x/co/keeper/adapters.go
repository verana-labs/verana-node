package keeper

import (
	"context"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"

	"github.com/verana-labs/cosmos-group"
	groupkeeper "github.com/verana-labs/cosmos-group/keeper"

	"github.com/verana-labs/verana-node/x/co/types"
	gfkeeper "github.com/verana-labs/verana-node/x/gf/keeper"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// GroupKeeperAdapter narrows the x/group keeper down to the
// types.GroupKeeper surface that MOD-CO actually uses.
type GroupKeeperAdapter struct {
	k groupkeeper.Keeper
}

func NewGroupKeeperAdapter(k groupkeeper.Keeper) types.GroupKeeper {
	return GroupKeeperAdapter{k: k}
}

func (a GroupKeeperAdapter) CreateGroupWithPolicy(ctx context.Context, req *group.MsgCreateGroupWithPolicy) (*group.MsgCreateGroupWithPolicyResponse, error) {
	return a.k.CreateGroupWithPolicy(ctx, req)
}

func (a GroupKeeperAdapter) IsGroupPolicy(ctx context.Context, address string) (bool, error) {
	_, err := a.k.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: address})
	if errorsmod.IsOf(err, sdkerrors.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// GFKeeperAdapter narrows the MOD-GF keeper down to the types.GFKeeper surface
// that MOD-CO actually uses (initial-version seed + per-corporation listing).
type GFKeeperAdapter struct {
	k gfkeeper.Keeper
}

func NewGFKeeperAdapter(k gfkeeper.Keeper) types.GFKeeper {
	return GFKeeperAdapter{k: k}
}

func (a GFKeeperAdapter) CreateInitialGFVersionForCorporation(ctx context.Context, corpID uint64, language, docURL, docDigestSRI string) (uint64, uint64, error) {
	return a.k.CreateInitialGFVersionForCorporation(ctx, corpID, language, docURL, docDigestSRI)
}

func (a GFKeeperAdapter) ListVersionsByCorporation(ctx context.Context, corpID uint64, language string, activeVersion uint32, activeOnly bool, preferredLang string) ([]gftypes.GovernanceFrameworkVersionWithDocs, error) {
	return a.k.ListVersionsByCorporation(ctx, corpID, language, activeVersion, activeOnly, preferredLang)
}

func (a GFKeeperAdapter) CheckNetworkGFAcceptance(ctx context.Context, co gftypes.CorporationView, now time.Time) error {
	return a.k.CheckNetworkGFAcceptance(ctx, co, now)
}

func (a GFKeeperAdapter) NetworkGFVersionInForce(ctx context.Context) (uint32, error) {
	return a.k.NetworkGFVersionInForce(ctx)
}
