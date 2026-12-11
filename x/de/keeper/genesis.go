package keeper

import (
	"context"
	"fmt"
	"sort"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/de/types"
)

// InitGenesis initializes the module's state from a provided genesis state.
func (k Keeper) InitGenesis(ctx context.Context, genState types.GenesisState) error {
	for _, da := range genState.DelegateAuthorizations {
		if err := k.setDelegateAuthorization(ctx, da); err != nil {
			return fmt.Errorf("failed to set delegate authorization: %w", err)
		}
	}

	now := sdk.UnwrapSDKContext(ctx).BlockTime()
	// Accounts are keyed in their canonical spelling, as the runtime writes them.
	for _, fg := range genState.FeeGrants {
		// Its allowance ends at expiration and is not imported past it.
		if fg.Period == nil && fg.Expiration != nil && !fg.Expiration.After(now) {
			continue
		}
		grantee, err := sdk.AccAddressFromBech32(fg.Grantee)
		if err != nil {
			return fmt.Errorf("invalid fee grant grantee: %w", err)
		}
		fg.Grantee = grantee.String()
		key := collections.Join(fg.GrantorCorporationId, fg.Grantee)
		if err := k.FeeGrants.Set(ctx, key, fg); err != nil {
			return fmt.Errorf("failed to set fee grant: %w", err)
		}
	}

	for _, s := range genState.Sponsorships {
		if err := s.Validate(); err != nil {
			return fmt.Errorf("sponsorship (%d, %d): %w", s.SponsorCorporationId, s.SponsoredCorporationId, err)
		}
		if err := k.Sponsorships.Set(ctx, collections.Join(s.SponsorCorporationId, s.SponsoredCorporationId), s); err != nil {
			return fmt.Errorf("failed to set sponsorship: %w", err)
		}
	}

	return nil
}

// ExportGenesis returns the module's exported genesis.
func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	genesis := types.DefaultGenesis()

	daList := []types.DelegateAuthorization{}
	if err := k.DelegateAuthorizations.Walk(ctx, nil, func(key collections.Pair[uint64, sdk.AccAddress], val types.DelegateAuthorization) (bool, error) {
		withKey(&val, key.K1(), key.K2())
		daList = append(daList, val)
		return false, nil
	}); err != nil {
		return nil, fmt.Errorf("failed to export delegate authorizations: %w", err)
	}
	genesis.DelegateAuthorizations = daList

	// Fee grants (composite key).
	fgList := []types.FeeGrant{}
	if err := k.FeeGrants.Walk(ctx, nil, func(_ collections.Pair[uint64, string], val types.FeeGrant) (bool, error) {
		fgList = append(fgList, val)
		return false, nil
	}); err != nil {
		return nil, fmt.Errorf("failed to export fee grants: %w", err)
	}
	sort.Slice(fgList, func(i, j int) bool {
		if fgList[i].GrantorCorporationId != fgList[j].GrantorCorporationId {
			return fgList[i].GrantorCorporationId < fgList[j].GrantorCorporationId
		}
		return fgList[i].Grantee < fgList[j].Grantee
	})
	genesis.FeeGrants = fgList

	sponsorships := []types.Sponsorship{}
	if err := k.Sponsorships.Walk(ctx, nil, func(_ collections.Pair[uint64, uint64], s types.Sponsorship) (bool, error) {
		sponsorships = append(sponsorships, s)
		return false, nil
	}); err != nil {
		return nil, fmt.Errorf("failed to export sponsorships: %w", err)
	}
	genesis.Sponsorships = sponsorships

	return genesis, nil
}
