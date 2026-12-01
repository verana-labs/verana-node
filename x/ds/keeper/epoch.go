package keeper

import (
	"context"
	"errors"
	"math/big"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/comet"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"github.com/verana-labs/verana-node/util/events"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	"github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// CountBlock adds the block to the open epoch: a member block for every
// seated validator in the block's last commit or out of the active set, jailed
// ones included, and a signed block when the last commit carries its signature.
func (k Keeper) CountBlock(ctx context.Context) error {
	votes := sdk.UnwrapSDKContext(ctx).VoteInfos()
	// the first block of a chain has no last commit to measure
	if len(votes) == 0 {
		return nil
	}
	// whether each validator the last commit lists signed it
	lastCommit := make(map[string]bool, len(votes))
	for _, v := range votes {
		flag := comet.BlockIDFlag(v.BlockIdFlag)
		lastCommit[string(v.Validator.Address)] = flag == comet.BlockIDFlagCommit || flag == comet.BlockIDFlagNil
	}

	validators, err := k.staking.GetAllValidators(ctx)
	if err != nil {
		return err
	}
	for _, v := range validators {
		// x/poa seats a validator while it holds tokens: a removal or a slash to zero ends the seat
		if !v.Tokens.IsPositive() {
			continue
		}
		op, err := k.staking.ValidatorAddressCodec().StringToBytes(v.OperatorAddress)
		if err != nil {
			return err
		}
		cons, err := v.GetConsAddr()
		if err != nil {
			return err
		}
		// a bonded validator reaches the last commit three blocks after its bonding and is measured from there
		signed, listed := lastCommit[string(cons)]
		if !listed && v.IsBonded() {
			continue
		}
		b, err := k.ValidatorBlocks.Get(ctx, op)
		if err != nil && !errors.Is(err, collections.ErrNotFound) {
			return err
		}
		b.MemberBlocks++
		if signed {
			b.SignedBlocks++
		}
		if err := k.ValidatorBlocks.Set(ctx, op, b); err != nil {
			return err
		}
	}

	n, err := k.epochBlocks(ctx)
	if err != nil {
		return err
	}
	return k.EpochBlocks.Set(ctx, n+1)
}

// PayoutEpoch performs steps (1) and (2) of the boundary of epoch: it pays out
// the pool per [DIST-1] from the counters of the closed epoch, or skips the
// payout when the epoch has no block or no valid rate, then resets the counters.
func (k Keeper) PayoutEpoch(ctx context.Context, epoch uint64) error {
	epochBlocks, err := k.epochBlocks(ctx)
	if err != nil {
		return err
	}
	var addrs []sdk.ValAddress
	var blocks []types.ValidatorBlocks
	err = k.ValidatorBlocks.Walk(ctx, nil, func(addr sdk.ValAddress, b types.ValidatorBlocks) (bool, error) {
		addrs, blocks = append(addrs, addr), append(blocks, b)
		return false, nil
	})
	if err != nil {
		return err
	}
	if err := k.ValidatorBlocks.Clear(ctx, nil); err != nil {
		return err
	}
	if err := k.EpochBlocks.Remove(ctx); err != nil {
		return err
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	ev := events.New(types.ModuleName, types.EventTypeCloseEpoch).
		Uint(types.AttributeKeyEpoch, epoch).
		Uint(types.AttributeKeyEpochBlocks, epochBlocks)
	skip := func() error {
		ev.Bool(types.AttributeKeySkipped, true).Emit(sdkCtx)
		return nil
	}
	if epochBlocks == 0 {
		return skip()
	}
	if _, _, err := k.xr.GenesisRate(ctx); err != nil {
		return skip()
	}

	params, err := k.Params.Get(ctx)
	if err != nil {
		return err
	}
	denom := tdtypes.BondDenom
	fiat := k.td.K.MainFiatCurrency(ctx)
	var budgets [3]math.Int
	for i, b := range []math.LegacyDec{params.ValidatorNodeBudget, params.CouncilBudget, params.FoundationBudget} {
		budgets[i], err = k.toNative(ctx, fiat, denom, b)
		if err != nil {
			return skip()
		}
	}
	nodeBudget, councilBudget, foundationBudget := budgets[0], budgets[1], budgets[2]

	pool := k.bank.GetBalance(ctx, authtypes.NewModuleAddress(types.ModuleName), denom).Amount
	dues := make([]math.Int, len(blocks))
	// big.Int: the sum and the pro-rata product may exceed the 256-bit range, the shares never do
	total := new(big.Int)
	for i, b := range blocks {
		dues[i] = validatorPayout(nodeBudget, b, epochBlocks, params)
		total.Add(total, dues[i].BigInt())
	}
	// a pool short of the validators' total is shared pro rata
	if total.Cmp(pool.BigInt()) > 0 {
		for i := range dues {
			share := new(big.Int).Mul(dues[i].BigInt(), pool.BigInt())
			dues[i] = math.NewIntFromBigInt(share.Quo(share, total))
		}
	}
	ev.Bool(types.AttributeKeySkipped, false)

	paid := math.ZeroInt()
	for i, addr := range addrs {
		if err := k.pay(ctx, sdk.AccAddress(addr), denom, dues[i]); err != nil {
			return err
		}
		ev.Addr(types.AttributeKeyValidator, sdk.AccAddress(addr)).
			Uint(types.AttributeKeySignedBlocks, blocks[i].SignedBlocks).
			Uint(types.AttributeKeyMemberBlocks, blocks[i].MemberBlocks).
			Int(types.AttributeKeyValidatorPayout, dues[i])
		paid = paid.Add(dues[i])
	}
	pool = pool.Sub(paid)

	council := math.MinInt(councilBudget, pool)
	if err := k.pay(ctx, k.authority, denom, council); err != nil {
		return err
	}
	pool = pool.Sub(council)
	foundation := math.MinInt(foundationBudget, pool)
	if err := k.pay(ctx, sdk.MustAccAddressFromBech32(params.FoundationAccount), denom, foundation); err != nil {
		return err
	}
	pool = pool.Sub(foundation)

	// no bonding mechanism exists yet, so item 4 pays nothing whatever bonding_enabled says
	if pool.IsPositive() {
		if err := k.bank.BurnCoins(ctx, types.ModuleName, sdk.NewCoins(sdk.NewCoin(denom, pool))); err != nil {
			return err
		}
	}
	ev.Int(types.AttributeKeyCouncilPayout, council).
		Int(types.AttributeKeyFoundationPayout, foundation).
		Int(types.AttributeKeyBurned, pool).
		Emit(sdkCtx)
	return nil
}

// validatorPayout is the budget pro-rated to the validator's share of the
// epoch, docked by its signed-block ratio.
func validatorPayout(budget math.Int, b types.ValidatorBlocks, epochBlocks uint64, p types.Params) math.Int {
	ratio := math.LegacyNewDecFromInt(math.NewIntFromUint64(b.SignedBlocks)).QuoTruncate(math.LegacyNewDecFromInt(math.NewIntFromUint64(b.MemberBlocks)))
	var factor math.LegacyDec
	switch {
	case ratio.GTE(p.ValidatorTargetUptime):
		factor = math.LegacyOneDec()
	case ratio.LT(p.ValidatorMinUptime):
		return math.ZeroInt()
	default:
		factor = ratio.Sub(p.ValidatorMinUptime).QuoTruncate(p.ValidatorTargetUptime.Sub(p.ValidatorMinUptime))
	}
	// budget × member_blocks / epoch_blocks at 18 decimals, truncated as LegacyDec.QuoTruncate does
	share := new(big.Int).Mul(budget.BigInt(), new(big.Int).SetUint64(b.MemberBlocks))
	share.Mul(share, math.LegacyOneDec().BigInt()).Quo(share, new(big.Int).SetUint64(epochBlocks))
	return math.LegacyNewDecFromBigIntWithPrec(share, math.LegacyPrecision).MulTruncate(factor).TruncateInt()
}

// toNative converts a budget in minor units of the main fiat currency through Get Price.
func (k Keeper) toNative(ctx context.Context, fiat, denom string, amount math.LegacyDec) (math.Int, error) {
	return k.xr.GetPrice(ctx, cstypes.PricingAssetType_FIAT, fiat, cstypes.PricingAssetType_COIN, denom, amount.TruncateInt())
}

func (k Keeper) pay(ctx context.Context, to sdk.AccAddress, denom string, amount math.Int) error {
	if !amount.IsPositive() {
		return nil
	}
	return k.bank.SendCoinsFromModuleToAccount(ctx, types.ModuleName, to, sdk.NewCoins(sdk.NewCoin(denom, amount)))
}

func (k Keeper) epochBlocks(ctx context.Context) (uint64, error) {
	n, err := k.EpochBlocks.Get(ctx)
	if errors.Is(err, collections.ErrNotFound) {
		return 0, nil
	}
	return n, err
}
