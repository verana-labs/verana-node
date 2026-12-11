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

// seatDelay is the number of blocks a new seat takes to reach the last commit:
// CometBFT applies a validator set update two blocks after the block that makes
// it, and the next block's last commit lists the validator.
const seatDelay = 3

// CountBlock adds the block to the open epoch: a member block for every seated
// validator, jailed or out of the active set included, and a signed block when
// the last commit carries its signature. The member blocks of a new seat before
// it can reach the last commit are left out of its uptime.
func (k Keeper) CountBlock(ctx context.Context) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	votes := sdkCtx.VoteInfos()
	// the first block of a chain has no last commit to measure, but the epoch has a block
	if len(votes) == 0 {
		return k.UnmeasuredBlock.Set(ctx, true)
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
	height := uint64(sdkCtx.BlockHeight())
	seated := make(map[string]bool, len(validators))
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
		seated[string(op)] = true
		seat, err := k.SeatHeight.Get(ctx, op)
		if errors.Is(err, collections.ErrNotFound) {
			seat, err = height, k.SeatHeight.Set(ctx, op, height)
		}
		if err != nil {
			return err
		}
		b, err := k.ValidatorBlocks.Get(ctx, op)
		if err != nil && !errors.Is(err, collections.ErrNotFound) {
			return err
		}
		b.MemberBlocks++
		signed, listed := lastCommit[string(cons)]
		switch {
		case signed:
			b.SignedBlocks++
		case !listed && v.IsBonded() && height-seat < seatDelay:
			b.SeatDelayBlocks++
		}
		if err := k.ValidatorBlocks.Set(ctx, op, b); err != nil {
			return err
		}
	}
	if err := k.endSeats(ctx, seated); err != nil {
		return err
	}

	n, err := k.epochBlocks(ctx)
	if err != nil {
		return err
	}
	return k.EpochBlocks.Set(ctx, n+1)
}

// endSeats forgets the seats that ended, so that a later seat of the same
// operator has its own delay.
func (k Keeper) endSeats(ctx context.Context, seated map[string]bool) error {
	var ended []sdk.ValAddress
	err := k.SeatHeight.Walk(ctx, nil, func(op sdk.ValAddress, _ uint64) (bool, error) {
		if !seated[string(op)] {
			ended = append(ended, op)
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	for _, op := range ended {
		if err := k.SeatHeight.Remove(ctx, op); err != nil {
			return err
		}
	}
	return nil
}

// PayoutEpoch performs steps (1) and (2) of the boundary of epoch: it resets
// the counters and pays out the pool per [DIST-1], or skips the payout when the
// epoch has no block or no valid rate. A failed payment stays in the pool; only
// a failure to read or reset the counters is returned.
func (k Keeper) PayoutEpoch(ctx context.Context, epoch uint64) error {
	epochBlocks, err := k.epochBlocks(ctx)
	if err != nil {
		return err
	}
	unmeasured, err := k.UnmeasuredBlock.Has(ctx)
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
	if err := k.UnmeasuredBlock.Remove(ctx); err != nil {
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
	if epochBlocks == 0 && !unmeasured {
		return skip()
	}
	if _, _, err := k.xr.GenesisRate(ctx); err != nil {
		return skip()
	}

	params, err := k.Params.Get(ctx)
	if err != nil {
		return skip()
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

	// an amount whose payment fails is carried over in the pool, not burned
	for i, addr := range addrs {
		paid, payErr := k.pay(sdkCtx, sdk.AccAddress(addr), denom, dues[i])
		events.New(types.ModuleName, types.EventTypePayValidator).
			Uint(types.AttributeKeyEpoch, epoch).
			Addr(types.AttributeKeyValidator, sdk.AccAddress(addr)).
			Uint(types.AttributeKeySignedBlocks, blocks[i].SignedBlocks).
			Uint(types.AttributeKeyMemberBlocks, blocks[i].MemberBlocks).
			Uint(types.AttributeKeySeatDelayBlocks, blocks[i].SeatDelayBlocks).
			Int(types.AttributeKeyValidatorPayout, paid).
			Str(types.AttributeKeyPayoutError, payErr).
			Emit(sdkCtx)
		pool = pool.Sub(dues[i])
	}

	council := math.MinInt(councilBudget, pool)
	pool = pool.Sub(council)
	paid, payErr := k.pay(sdkCtx, k.authority, denom, council)
	ev.Int(types.AttributeKeyCouncilPayout, paid).Str(types.AttributeKeyCouncilPayoutError, payErr)
	foundation := math.MinInt(foundationBudget, pool)
	pool = pool.Sub(foundation)
	if to, err := sdk.AccAddressFromBech32(params.FoundationAccount); err != nil {
		paid, payErr = math.ZeroInt(), err.Error()
	} else {
		paid, payErr = k.pay(sdkCtx, to, denom, foundation)
	}
	ev.Int(types.AttributeKeyFoundationPayout, paid).Str(types.AttributeKeyFoundationPayoutError, payErr)

	// no bonding mechanism exists yet, so item 4 pays nothing whatever bonding_enabled says
	burned := pool
	if pool.IsPositive() {
		cacheCtx, write := sdkCtx.CacheContext()
		if err := k.bank.BurnCoins(cacheCtx, types.ModuleName, sdk.NewCoins(sdk.NewCoin(denom, pool))); err != nil {
			ev.Str(types.AttributeKeyBurnError, err.Error())
			burned = math.ZeroInt()
		} else {
			write()
		}
	}
	ev.Int(types.AttributeKeyBurned, burned).Emit(sdkCtx)
	return nil
}

// validatorPayout is the budget pro-rated to the validator's share of the
// epoch, docked by its signed-block ratio.
func validatorPayout(budget math.Int, b types.ValidatorBlocks, epochBlocks uint64, p types.Params) math.Int {
	// a seat that never reached the last commit has no uptime to measure
	if b.SeatDelayBlocks >= b.MemberBlocks {
		return math.ZeroInt()
	}
	measured := b.MemberBlocks - b.SeatDelayBlocks
	ratio := math.LegacyNewDecFromInt(math.NewIntFromUint64(b.SignedBlocks)).QuoTruncate(math.LegacyNewDecFromInt(math.NewIntFromUint64(measured)))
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

// pay sends amount from the pool in its own cache context; a failed send pays 0 and returns its error text.
func (k Keeper) pay(ctx sdk.Context, to sdk.AccAddress, denom string, amount math.Int) (math.Int, string) {
	if !amount.IsPositive() {
		return amount, ""
	}
	cacheCtx, write := ctx.CacheContext()
	if err := k.bank.SendCoinsFromModuleToAccount(cacheCtx, types.ModuleName, to, sdk.NewCoins(sdk.NewCoin(denom, amount))); err != nil {
		return math.ZeroInt(), err.Error()
	}
	write()
	return amount, ""
}

func (k Keeper) epochBlocks(ctx context.Context) (uint64, error) {
	n, err := k.EpochBlocks.Get(ctx)
	if errors.Is(err, collections.ErrNotFound) {
		return 0, nil
	}
	return n, err
}
