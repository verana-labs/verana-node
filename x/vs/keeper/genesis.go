package keeper

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/vs/types"
)

// InitGenesis initializes the module's state from a provided genesis state.
func (k Keeper) InitGenesis(ctx context.Context, genState types.GenesisState) error {
	if err := genState.Validate(); err != nil {
		return err
	}
	if err := k.Params.Set(ctx, genState.Params); err != nil {
		return err
	}
	for i := range genState.VerifiableServices {
		vs := &genState.VerifiableServices[i]
		r, err := vs.Record(k.addressCodec)
		if err != nil {
			return err
		}
		if err := k.VerifiableServices.Set(ctx, vs.Id, r); err != nil {
			return err
		}
		if err := k.ByVid.Set(ctx, vidKey(vs.Vid), vs.Id); err != nil {
			return err
		}
		if len(r.VsAccount) > 0 {
			if err := k.ByVsAccount.Set(ctx, collections.Join(sdk.AccAddress(r.VsAccount), vs.Id)); err != nil {
				return err
			}
		}
	}
	for i := range genState.VsAccountBudgets {
		b := &genState.VsAccountBudgets[i]
		if err := k.Budgets.Set(ctx, b.VsId, b.Record()); err != nil {
			return err
		}
	}
	if err := k.checkVsAccounts(ctx, genState.VerifiableServices); err != nil {
		return err
	}
	if genState.NextVerifiableServiceId > 0 {
		return k.NextID.Set(ctx, genState.NextVerifiableServiceId-1)
	}
	return nil
}

// ExportGenesis returns the module's exported genesis.
func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	params, err := k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	gs := &types.GenesisState{Params: params}
	err = k.VerifiableServices.Walk(ctx, nil, func(id uint64, r types.VerifiableServiceRecord) (bool, error) {
		vs, err := r.VerifiableService(k.addressCodec, id)
		if err != nil {
			return true, err
		}
		gs.VerifiableServices = append(gs.VerifiableServices, vs)
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	err = k.Budgets.Walk(ctx, nil, func(id uint64, r types.VsAccountBudgetRecord) (bool, error) {
		gs.VsAccountBudgets = append(gs.VsAccountBudgets, r.VsAccountBudget(id))
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	last, err := k.NextID.Peek(ctx)
	if err != nil {
		return nil, err
	}
	gs.NextVerifiableServiceId = last + 1
	return gs, nil
}

// checkVsAccounts checks the imported entries against MOD-DE, which x/vs follows
// in genesis order: no VS account is a delegate or a VS operator of its
// corporation, a configured one passes the fee slot check of [MOD-DE-MSG-5-2],
// and the fee allowance of every VS account totals the contributions of its
// entries [MOD-DE-MSG-5-5].
func (k Keeper) checkVsAccounts(ctx context.Context, entries []types.VerifiableService) error {
	type slot struct {
		corporationID uint64
		account       string
	}
	sums := make(map[slot]sdk.Coins)
	configured := make(map[slot]bool)
	var slots []slot
	for i := range entries {
		vs := &entries[i]
		if vs.VsAccount == "" {
			continue
		}
		account := sdk.MustAccAddressFromBech32(vs.VsAccount)
		s := slot{vs.CorporationId, account.String()}
		if _, ok := sums[s]; !ok {
			slots = append(slots, s)
			sums[s] = sdk.NewCoins()
		}
		sums[s] = sums[s].Add(vs.FeeSpendLimit...)
		configured[s] = configured[s] || len(vs.MsgTypes) > 0
	}
	slices.SortFunc(slots, func(a, b slot) int {
		return cmp.Or(cmp.Compare(a.corporationID, b.corporationID), strings.Compare(a.account, b.account))
	})
	for _, s := range slots {
		account := sdk.MustAccAddressFromBech32(s.account)
		delegated, err := k.deKeeper.HasDelegateAuthorization(ctx, s.corporationID, account)
		if err != nil {
			return err
		}
		if delegated {
			return errorsmod.Wrapf(types.ErrInvalidVerifiableService, "%s is both a VS account and a delegate of corporation %d", s.account, s.corporationID)
		}
		operator, err := k.deKeeper.HasVSOperatorAuthorization(ctx, s.corporationID, account)
		if err != nil {
			return err
		}
		if operator {
			return errorsmod.Wrapf(types.ErrInvalidVerifiableService, "%s is both a VS account and a VS operator of corporation %d", s.account, s.corporationID)
		}
		if configured[s] {
			if err := k.deKeeper.CheckVSAccountSlot(ctx, s.corporationID, account); err != nil {
				return errorsmod.Wrapf(err, "VS account %s of corporation %d", s.account, s.corporationID)
			}
		}
		total, err := k.deKeeper.VSAccountFeeAllowance(ctx, s.corporationID, s.account)
		if err != nil {
			return err
		}
		if !total.Equal(sums[s]) {
			return errorsmod.Wrapf(types.ErrInvalidVerifiableService,
				"the fee allowance of corporation %d to %s is %s, its entries contribute %s", s.corporationID, s.account, total, sums[s])
		}
	}
	return nil
}
