package keeper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/x/td/types"
)

// gasPriceNative converts network_gas_price at the genesis exchange rate (NET-FEE-1), rounded down.
func gasPriceNative(price sdkmath.LegacyDec, rate uint64, scale uint32) sdkmath.LegacyDec {
	return price.MulInt(sdkmath.NewIntFromUint64(rate)).QuoInt(sdkmath.NewIntWithDecimal(1, int(scale)))
}

// InitNetworkGasPriceNative sets the gas price of the first epoch from the genesis values of network_gas_price
// and of the genesis exchange rate entry, unless the genesis carried it. It runs once every module is loaded.
func (k Keeper) InitNetworkGasPriceNative(ctx context.Context) error {
	if set, err := k.NetworkGasPriceNative.Has(ctx); err != nil || set {
		return err
	}
	rate, scale, err := k.xrKeeper.GenesisRate(ctx)
	if err != nil {
		return errorsmod.Wrap(err, "the genesis exchange rate entry is required to compute network_gas_price_native and must be enabled and unexpired at the first genesis")
	}
	params := k.GetParams(ctx)
	price := gasPriceNative(params.NetworkGasPrice, rate, scale)
	if !price.IsPositive() {
		return errorsmod.Wrapf(types.ErrInvalidParams, "network_gas_price %s at the genesis exchange rate rounds to 0", params.NetworkGasPrice)
	}
	return k.NetworkGasPriceNative.Set(ctx, price)
}

// recomputeNetworkGasPriceNative is step (5) of an epoch boundary: the price of the next epoch at the
// last stored genesis exchange rate, even if disabled or expired, within half and twice the ending one.
// It returns the price of the next epoch and its target before the clamp. On an error or a panic nothing
// is written and it returns the ending price, which stays: fee computation never aborts.
func (k Keeper) recomputeNetworkGasPriceNative(ctx sdk.Context) (price, target sdkmath.LegacyDec, err error) {
	var current, next sdkmath.LegacyDec
	err = isolated(ctx, "gas price", func(ctx sdk.Context) (err error) {
		if current, err = k.NetworkGasPriceNative.Get(ctx); err != nil {
			return err
		}
		rate, scale, err := k.xrKeeper.LastGenesisRate(ctx)
		if err != nil {
			return err
		}
		target = gasPriceNative(k.GetParams(ctx).NetworkGasPrice, rate, scale)
		// half rounds up, so a positive price never reaches 0
		floor := current.QuoRoundUp(sdkmath.LegacyNewDec(2))
		next = sdkmath.LegacyMinDec(sdkmath.LegacyMaxDec(target, floor), current.MulInt64(2))
		return k.NetworkGasPriceNative.Set(ctx, next)
	})
	if err != nil {
		return current, sdkmath.LegacyDec{}, err
	}
	return next, target, nil
}

// CheckTxFee is the fee checker of NET-FEE-2 and NET-FEE-3: the declared fee must cover the required fee in
// native denom, a fee-granted transaction must stay within the gas cap of its messages, and the fee to
// deduct is the required fee. Validators apply no local minimum gas price. Simulation does the same reads and
// returns the required fee, at least one base unit so that the debit is attempted at gas 0, but rejects nothing.
func (k Keeper) CheckTxFee(ctx sdk.Context, feeTx sdk.FeeTx, simulate bool) (sdk.Coins, error) {
	price, err := k.NetworkGasPriceNative.Get(ctx)
	if err != nil {
		return nil, errorsmod.Wrap(err, "network_gas_price_native")
	}
	gas := feeTx.GetGas()
	required := sdk.NewCoins(sdk.NewCoin(types.BondDenom, price.MulInt(sdkmath.NewIntFromUint64(gas)).Ceil().TruncateInt()))
	if simulate && required.IsZero() {
		required = sdk.NewCoins(sdk.NewInt64Coin(types.BondDenom, 1))
	}
	if !simulate {
		if err := checkDeclaredFee(feeTx.GetFee(), required); err != nil {
			return nil, err
		}
	}
	if granter := feeTx.FeeGranter(); len(granter) > 0 && !bytes.Equal(granter, feeTx.FeePayer()) {
		if limit := k.GasCap(ctx, feeTx.GetMsgs()); gas > limit && !simulate {
			return nil, errorsmod.Wrapf(sdkerrors.ErrInvalidGasLimit, "gas limit %d exceeds %d, the gas cap of a fee-granted transaction", gas, limit)
		}
	}
	return required, nil
}

// checkDeclaredFee requires a declared fee in native denom only, covering the required fee.
func checkDeclaredFee(fee, required sdk.Coins) error {
	for _, c := range fee {
		if c.Denom != types.BondDenom {
			return errorsmod.Wrapf(sdkerrors.ErrInvalidCoins, "network fees are paid in %s only: %s", types.BondDenom, fee)
		}
	}
	if !fee.IsAllGTE(required) {
		return errorsmod.Wrapf(sdkerrors.ErrInsufficientFee, "insufficient fee; got: %s required: %s", fee, required)
	}
	return nil
}

// GasCap is the sum of max_gas_per_msg_type over msgs, a type absent from the map counting as 0.
func (k Keeper) GasCap(ctx context.Context, msgs []sdk.Msg) uint64 {
	caps := make(map[string]uint64)
	for _, e := range k.GetParams(ctx).MaxGasPerMsgType {
		caps[e.MsgTypeUrl] = e.MaxGas
	}
	var sum uint64
	for _, m := range msgs {
		c := caps[sdk.MsgTypeURL(m)]
		if sum > math.MaxUint64-c {
			return math.MaxUint64
		}
		sum += c
	}
	return sum
}

// GetNetworkGasPrice implements MOD-TD-QRY-3.
func (k Keeper) GetNetworkGasPrice(ctx context.Context, req *types.QueryGetNetworkGasPriceRequest) (*types.QueryGetNetworkGasPriceResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "empty request")
	}
	params := k.GetParams(ctx)
	price, err := k.NetworkGasPriceNative.Get(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to get network_gas_price_native: %s", err))
	}
	origin, err := k.EpochOrigin.Get(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to get epoch_origin: %s", err))
	}
	epoch := uint64(0)
	last, err := k.LastClosedEpoch.Get(ctx)
	switch {
	case err == nil:
		epoch = last + 1
	case !errors.Is(err, collections.ErrNotFound):
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to get last_closed_epoch: %s", err))
	}
	return &types.QueryGetNetworkGasPriceResponse{
		NetworkGasPrice:       params.NetworkGasPrice,
		NetworkGasPriceNative: price,
		Epoch:                 epoch,
		EpochEnds:             time.Unix(origin, 0).Add(time.Duration(epoch+1) * params.EpochLength).UTC(),
		MaxGasPerMsgType:      params.MaxGasPerMsgType,
	}, nil
}
