package keeper

import (
	"context"
	"fmt"
	"sort"
	"time"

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

	// Accounts are keyed in their canonical spelling, as the runtime writes them.
	for _, fg := range genState.FeeGrants {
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

	var maxVSOAID uint64
	for _, vsoa := range genState.VsOperatorAuthorizations {
		vsOperator, err := sdk.AccAddressFromBech32(vsoa.VsOperator)
		if err != nil {
			return fmt.Errorf("invalid vs_operator: %w", err)
		}
		vsoa.VsOperator = vsOperator.String()
		if err := k.VSOperatorAuthorizations.Set(ctx, vsoa.Id, vsoa); err != nil {
			return fmt.Errorf("failed to set vs operator authorization: %w", err)
		}
		if err := k.VSOAByCorpOp.Set(ctx, collections.Join(vsoa.CorporationId, vsoa.VsOperator), vsoa.Id); err != nil {
			return fmt.Errorf("failed to set vs operator authorization index: %w", err)
		}
		if err := k.VSOACorpByOperator.Set(ctx, vsoa.VsOperator, vsoa.CorporationId); err != nil {
			return fmt.Errorf("failed to set vs_operator index: %w", err)
		}
		for _, rec := range vsoa.Records {
			if err := k.VSOAByParticipant.Set(ctx, rec.ParticipantId, vsoa.Id); err != nil {
				return fmt.Errorf("failed to set participant index: %w", err)
			}
		}
		if vsoa.Id > maxVSOAID {
			maxVSOAID = vsoa.Id
		}
	}
	vsoaSeq := genState.VsoaSeq
	if maxVSOAID > vsoaSeq {
		vsoaSeq = maxVSOAID
	}
	if err := k.VSOASeq.Set(ctx, vsoaSeq); err != nil {
		return fmt.Errorf("failed to seed vs operator authorization sequence: %w", err)
	}

	for _, e := range genState.WindowEndQueue {
		if err := k.WindowEndQueue.Set(ctx, collections.Join(e.WindowEnd, e.ParticipantId)); err != nil {
			return fmt.Errorf("failed to set window-end queue entry: %w", err)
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
	var err error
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

	// VS operator authorizations (keyed by id).
	vsoaList := []types.VSOperatorAuthorization{}
	if err := k.VSOperatorAuthorizations.Walk(ctx, nil, func(_ uint64, val types.VSOperatorAuthorization) (bool, error) {
		vsoaList = append(vsoaList, val)
		return false, nil
	}); err != nil {
		return nil, fmt.Errorf("failed to export vs operator authorizations: %w", err)
	}
	sort.Slice(vsoaList, func(i, j int) bool { return vsoaList[i].Id < vsoaList[j].Id })
	genesis.VsOperatorAuthorizations = vsoaList

	if genesis.VsoaSeq, err = k.VSOASeq.Peek(ctx); err != nil {
		return nil, err
	}

	queue := []types.WindowEndQueueEntry{}
	if err := k.WindowEndQueue.Walk(ctx, nil, func(key collections.Pair[time.Time, uint64]) (bool, error) {
		queue = append(queue, types.WindowEndQueueEntry{WindowEnd: key.K1(), ParticipantId: key.K2()})
		return false, nil
	}); err != nil {
		return nil, fmt.Errorf("failed to export window-end queue: %w", err)
	}
	genesis.WindowEndQueue = queue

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
