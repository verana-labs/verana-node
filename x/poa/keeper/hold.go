package keeper

import (
	"context"
	"errors"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	consensustypes "github.com/cosmos/cosmos-sdk/x/consensus/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/poa/types"
)

// hold keeps the record of a validator whose last block in a validator set is lastHeight; it works on the
// record, not on an unbonding id, since staking genesis does not restore the unbonding id index.
func (k Keeper) hold(ctx context.Context, v stakingtypes.Validator, lastHeight int64) error {
	valAddr, err := k.staking.ValidatorAddressCodec().StringToBytes(v.OperatorAddress)
	if err != nil {
		return err
	}
	held, err := k.Holds.Has(ctx, valAddr)
	if err != nil {
		return err
	}
	if !held {
		v.UnbondingOnHoldRefCount++
		if err := k.staking.SetValidator(ctx, v); err != nil {
			return err
		}
	}
	h := types.ValidatorHold{LastHeight: lastHeight}
	if err := k.Holds.Set(ctx, valAddr, h); err != nil {
		return err
	}
	emitHold(ctx, types.EventTypeHoldValidatorRecord, valAddr, h)
	return nil
}

// release lets staking complete the record's unbonding and delete it once mature.
func (k Keeper) release(ctx context.Context, valAddr sdk.ValAddress) error {
	h, err := k.Holds.Get(ctx, valAddr)
	if errors.Is(err, collections.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	v, err := k.staking.GetValidator(ctx, valAddr)
	switch {
	case errors.Is(err, stakingtypes.ErrNoValidatorFound):
	case err != nil:
		return err
	case v.UnbondingOnHoldRefCount > 0:
		v.UnbondingOnHoldRefCount--
		if err := k.staking.SetValidator(ctx, v); err != nil {
			return err
		}
	}
	if err := k.Holds.Remove(ctx, valAddr); err != nil {
		return err
	}
	emitHold(ctx, types.EventTypeReleaseValidatorRecord, valAddr, h)
	return nil
}

func emitHold(ctx context.Context, eventType string, valAddr sdk.ValAddress, h types.ValidatorHold) {
	events.New(types.ModuleName, eventType).
		Addr(types.AttributeKeyValidator, sdk.AccAddress(valAddr)).
		Uint(types.AttributeKeyLastHeight, uint64(h.LastHeight)).
		OptTime(types.AttributeKeyLastTime, h.LastTime).
		Emit(sdk.UnwrapSDKContext(ctx))
}

// holdIfEmpty holds an unbonding record that has no shares left, which staking deletes at maturity.
func (k Keeper) holdIfEmpty(ctx context.Context, valAddr sdk.ValAddress) error {
	v, err := k.staking.GetValidator(ctx, valAddr)
	if errors.Is(err, stakingtypes.ErrNoValidatorFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !v.IsUnbonding() || !v.DelegatorShares.IsZero() {
		return nil
	}
	// the set change of this block applies two blocks later
	return k.hold(ctx, v, sdk.UnwrapSDKContext(ctx).BlockHeight()+1)
}

// EndBlocker releases each hold once CometBFT can no longer admit evidence from its last height.
func (k Keeper) EndBlocker(ctx context.Context) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	height, now := sdkCtx.BlockHeight(), sdkCtx.BlockTime()
	// stored params are the ones CometBFT checks evidence against from the next block
	var evidence *cmtproto.EvidenceParams
	res, err := k.consensus.Params(ctx, &consensustypes.QueryParamsRequest{})
	switch {
	case err == nil:
		evidence = res.Params.Evidence
	case !errors.Is(err, collections.ErrNotFound):
		return err
	}
	var stamp, free []sdk.ValAddress
	err = k.Holds.Walk(ctx, nil, func(valAddr sdk.ValAddress, h types.ValidatorHold) (bool, error) {
		switch {
		case h.LastTime == nil:
			if height >= h.LastHeight {
				stamp = append(stamp, valAddr)
			}
		case evidence != nil && height-h.LastHeight > evidence.MaxAgeNumBlocks && now.Sub(*h.LastTime) > evidence.MaxAgeDuration:
			free = append(free, valAddr)
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	for _, valAddr := range stamp {
		h, err := k.Holds.Get(ctx, valAddr)
		if err != nil {
			return err
		}
		h.LastTime = &now
		if err := k.Holds.Set(ctx, valAddr, h); err != nil {
			return err
		}
	}
	for _, valAddr := range free {
		if err := k.release(ctx, valAddr); err != nil {
			return err
		}
	}
	return nil
}

// Hooks holds a validator whose unbonding starts with no shares, as a removal leaves it.
type Hooks struct{ k Keeper }

var _ stakingtypes.StakingHooks = Hooks{}

func (k Keeper) Hooks() Hooks { return Hooks{k} }

func (h Hooks) AfterUnbondingInitiated(ctx context.Context, id uint64) error {
	kind, err := h.k.staking.GetUnbondingType(ctx, id)
	if err != nil {
		return err
	}
	if kind != stakingtypes.UnbondingType_ValidatorUnbonding {
		return nil
	}
	v, err := h.k.staking.GetValidatorByUnbondingID(ctx, id)
	if err != nil {
		return err
	}
	valAddr, err := h.k.staking.ValidatorAddressCodec().StringToBytes(v.OperatorAddress)
	if err != nil {
		return err
	}
	return h.k.holdIfEmpty(ctx, valAddr)
}

func (Hooks) AfterValidatorCreated(context.Context, sdk.ValAddress) error   { return nil }
func (Hooks) BeforeValidatorModified(context.Context, sdk.ValAddress) error { return nil }
func (Hooks) AfterValidatorRemoved(context.Context, sdk.ConsAddress, sdk.ValAddress) error {
	return nil
}
func (Hooks) AfterValidatorBonded(context.Context, sdk.ConsAddress, sdk.ValAddress) error { return nil }
func (Hooks) AfterValidatorBeginUnbonding(context.Context, sdk.ConsAddress, sdk.ValAddress) error {
	return nil
}
func (Hooks) BeforeDelegationCreated(context.Context, sdk.AccAddress, sdk.ValAddress) error {
	return nil
}
func (Hooks) BeforeDelegationSharesModified(context.Context, sdk.AccAddress, sdk.ValAddress) error {
	return nil
}
func (Hooks) BeforeDelegationRemoved(context.Context, sdk.AccAddress, sdk.ValAddress) error {
	return nil
}
func (Hooks) AfterDelegationModified(context.Context, sdk.AccAddress, sdk.ValAddress) error {
	return nil
}
func (Hooks) BeforeValidatorSlashed(context.Context, sdk.ValAddress, math.LegacyDec) error {
	return nil
}
