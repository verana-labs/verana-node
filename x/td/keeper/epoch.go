package keeper

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/td/types"
)

// ProcessEpochBoundaries closes, in sequence, every epoch that ended at or before the block time.
func (k Keeper) ProcessEpochBoundaries(ctx sdk.Context) error {
	origin, err := k.EpochOrigin.Get(ctx)
	if err != nil {
		return err
	}
	next := uint64(0)
	last, err := k.LastClosedEpoch.Get(ctx)
	switch {
	case err == nil:
		next = last + 1
	case !errors.Is(err, collections.ErrNotFound):
		return err
	}
	// Sub saturates, so the count of ended epochs never overflows
	ended := ctx.BlockTime().Sub(time.Unix(origin, 0)) / k.GetParams(ctx).EpochLength
	for ; ended > 0 && next < uint64(ended); next++ {
		if err := k.closeEpoch(ctx, next); err != nil {
			return err
		}
	}
	return nil
}

// EpochAt returns the number of the epoch t falls in; a time before the epoch origin falls in epoch 0.
func (k Keeper) EpochAt(ctx context.Context, t time.Time) (uint64, error) {
	origin, err := k.EpochOrigin.Get(ctx)
	if err != nil {
		return 0, err
	}
	length := k.GetParams(ctx).EpochLength
	elapsed := t.Sub(time.Unix(origin, 0))
	if elapsed < 0 || length <= 0 {
		return 0, nil
	}
	return uint64(elapsed / length), nil
}

// closeEpoch performs the boundary steps of the Trust Unit Index for epoch.
func (k Keeper) closeEpoch(ctx sdk.Context, epoch uint64) error {
	payoutErr := ""
	if k.distributionKeeper != nil {
		// a failed payout writes nothing and is skipped: the index never pauses
		if err := k.payoutEpoch(ctx, epoch); err != nil {
			payoutErr = err.Error()
			k.Logger().Error("epoch payout skipped", "epoch", epoch, "error", err)
		}
	}
	rate := k.GetParams(ctx).TuDecayRate
	peg, err := k.TuPegValue.Get(ctx)
	if err != nil {
		return err
	}
	peg = peg.MulTruncate(math.LegacyOneDec().Sub(rate))
	if err := k.TuPegValue.Set(ctx, peg); err != nil {
		return err
	}
	applied, err := k.applyPendingTuDecayRate(ctx)
	if err != nil {
		return err
	}
	gasPrice, gasTarget, err := k.recomputeNetworkGasPriceNative(ctx)
	gasPriceErr := ""
	if err != nil {
		gasPriceErr = err.Error()
		k.Logger().Error("network gas price kept", "epoch", epoch, "error", err)
	}
	if err := k.LastClosedEpoch.Set(ctx, epoch); err != nil {
		return err
	}
	events.New(types.ModuleName, types.EventTypeCloseEpoch).
		Uint(types.AttributeKeyEpoch, epoch).
		Dec(types.AttributeKeyTuPegValue, peg).
		Dec(types.AttributeKeyTuDecayRate, rate).
		Dec(types.AttributeKeyAppliedTuDecayRate, applied).
		Str(types.AttributeKeyPayoutError, payoutErr).
		Dec(types.AttributeKeyNetworkGasPriceNative, gasPrice).
		Dec(types.AttributeKeyGasPriceTarget, gasTarget).
		Str(types.AttributeKeyGasPriceError, gasPriceErr).
		Emit(ctx)
	return nil
}

// payoutEpoch runs steps (1) and (2) in a cache context, written only on success; a panic is returned as an error.
func (k Keeper) payoutEpoch(ctx sdk.Context, epoch uint64) error {
	return isolated(ctx, "payout", func(ctx sdk.Context) error { return k.distributionKeeper.PayoutEpoch(ctx, epoch) })
}

// isolated runs a boundary step in a cache context written only on success; a panic is returned as an error.
func isolated(ctx sdk.Context, step string, fn func(sdk.Context) error) error {
	cacheCtx, write := ctx.CacheContext()
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%s panicked: %s", step, r)
			}
		}()
		return fn(cacheCtx)
	}()
	if err != nil {
		return err
	}
	write()
	return nil
}

// NativeDenomPrice returns P(now), the price of one base unit of native denom in minor units of the
// main fiat currency, from the genesis exchange rate entry, rounded down to the ledger precision.
func (k Keeper) NativeDenomPrice(ctx context.Context) (math.LegacyDec, error) {
	rate, scale, err := k.xrKeeper.GenesisRate(ctx)
	if err != nil {
		return math.LegacyDec{}, err
	}
	return math.LegacyNewDecFromInt(math.NewIntWithDecimal(1, int(scale))).
		QuoTruncate(math.LegacyNewDecFromInt(math.NewIntFromUint64(rate))), nil
}
