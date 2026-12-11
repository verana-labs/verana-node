package keeper

import (
	"context"
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/poa/types"
)

// InitGenesis runs after staking: every held record carries exactly one hold and every other record none.
func (k Keeper) InitGenesis(ctx context.Context, gs types.GenesisState) error {
	if err := gs.Validate(); err != nil {
		return err
	}
	held := make(map[string]bool, len(gs.Holds))
	for _, h := range gs.Holds {
		valAddr, err := k.staking.ValidatorAddressCodec().StringToBytes(h.ValidatorAddress)
		if err != nil {
			return err
		}
		v, err := k.staking.GetValidator(ctx, valAddr)
		if err != nil {
			return fmt.Errorf("held validator %s: %w", h.ValidatorAddress, err)
		}
		if !v.IsUnbonding() || !v.DelegatorShares.IsZero() || v.UnbondingOnHoldRefCount != 1 {
			return fmt.Errorf("held validator %s must be unbonding with no shares and one hold", h.ValidatorAddress)
		}
		if err := k.Holds.Set(ctx, valAddr, types.ValidatorHold{LastHeight: h.LastHeight, LastTime: h.LastTime}); err != nil {
			return err
		}
		held[string(valAddr)] = true
	}
	validators, err := k.staking.GetAllValidators(ctx)
	if err != nil {
		return err
	}
	for _, v := range validators {
		valAddr, err := k.staking.ValidatorAddressCodec().StringToBytes(v.OperatorAddress)
		if err != nil {
			return err
		}
		if v.UnbondingOnHoldRefCount != 0 && !held[string(valAddr)] {
			return fmt.Errorf("validator %s is on hold without a poa hold", v.OperatorAddress)
		}
	}
	return nil
}

func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	gs := types.DefaultGenesis()
	err := k.Holds.Walk(ctx, nil, func(valAddr sdk.ValAddress, h types.ValidatorHold) (bool, error) {
		s, err := k.staking.ValidatorAddressCodec().BytesToString(valAddr)
		if err != nil {
			return true, err
		}
		gs.Holds = append(gs.Holds, types.GenesisValidatorHold{ValidatorAddress: s, LastHeight: h.LastHeight, LastTime: h.LastTime})
		return false, nil
	})
	return gs, err
}
