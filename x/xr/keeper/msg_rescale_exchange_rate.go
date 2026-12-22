package keeper

import (
	"context"
	"math/big"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/xr/types"
)

// minRescaledRate is the least rate and anchor_rate a rescale down leaves.
const minRescaledRate = 10000

// RescaleExchangeRate implements [MOD-XR-MSG-7] Rescale Exchange Rate.
func (ms msgServer) RescaleExchangeRate(ctx context.Context, msg *types.MsgRescaleExchangeRate) (*types.MsgRescaleExchangeRateResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	if err := council.CheckSigner(ms.councilAccount(), msg.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}

	xr, err := ms.ExchangeRates.Get(ctx, msg.Id)
	if err != nil {
		return nil, errorsmod.Wrapf(types.ErrExchangeRateNotFound, "exchange rate with id %d not found", msg.Id)
	}
	former := xr.RateScale
	scale := msg.RateScale
	if scale == former {
		return nil, errorsmod.Wrapf(types.ErrInvalidRescale, "rate_scale is already %d", scale)
	}

	rate, anchor, err := rescaled(xr.Rate, xr.AnchorRate, former, scale)
	if err != nil {
		return nil, err
	}
	xr.Rate, xr.AnchorRate, xr.RateScale = rate, anchor, scale
	if err := ms.ExchangeRates.Set(ctx, msg.Id, xr); err != nil {
		return nil, errorsmod.Wrap(err, "failed to store rescaled exchange rate")
	}

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	ev := events.New(types.ModuleName, types.EventTypeRescaleExchangeRate).
		Uint(types.AttributeKeyXrID, msg.Id).
		Uint(types.AttributeKeyFormerRateScale, uint64(former)).
		Uint(types.AttributeKeyRateScale, uint64(scale)).
		Uint(types.AttributeKeyRate, xr.Rate).
		Uint(types.AttributeKeyAnchorRate, xr.AnchorRate)
	if err := ev.Msg(sdkCtx, false, ms.cdc, msg); err != nil {
		return nil, err
	}
	ev.Emit(sdkCtx)

	return &types.MsgRescaleExchangeRateResponse{}, nil
}

// rescaled moves rate and anchor from scale former to scale next: up must fit a uint64, down rounds down and must stay at least 10000.
func rescaled(rate, anchor uint64, former, next uint32) (uint64, uint64, error) {
	if next > former {
		factor := pow10(next - former)
		up := func(v uint64) (uint64, error) {
			p := math.NewIntFromUint64(v).Mul(factor)
			if !p.IsUint64() {
				return 0, errorsmod.Wrapf(types.ErrInvalidRescale, "%d x 10^%d does not fit a uint64", v, next-former)
			}
			return p.Uint64(), nil
		}
		r, err := up(rate)
		if err != nil {
			return 0, 0, err
		}
		a, err := up(anchor)
		return r, a, err
	}
	divisor := pow10(former - next)
	down := func(v uint64) (uint64, error) {
		q := math.NewIntFromUint64(v).Quo(divisor).Uint64()
		if q < minRescaledRate {
			return 0, errorsmod.Wrapf(types.ErrInvalidRescale, "%d / 10^%d is below %d", v, former-next, minRescaledRate)
		}
		return q, nil
	}
	r, err := down(rate)
	if err != nil {
		return 0, 0, err
	}
	a, err := down(anchor)
	return r, a, err
}

func pow10(n uint32) math.Int {
	return math.NewIntFromBigInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil))
}
