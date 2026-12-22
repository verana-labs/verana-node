package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// CreationFee converts a creation fee, in minor units of the main fiat
// currency, to the native denom at the rate of the block. A fee of 0 costs 0
// and reads no rate; a greater one needs the genesis exchange rate enabled and
// not expired [XRG].
func (k Keeper) CreationFee(ctx context.Context, fiat uint64) (math.Int, error) {
	if fiat == 0 {
		return math.ZeroInt(), nil
	}
	fee, err := k.GetPrice(ctx, cstypes.PricingAssetType_FIAT, k.td.k.MainFiatCurrency(ctx),
		cstypes.PricingAssetType_COIN, tdtypes.BondDenom, math.NewIntFromUint64(fiat))
	if err != nil {
		return math.Int{}, errorsmod.Wrap(err, "creation fee")
	}
	return fee, nil
}
