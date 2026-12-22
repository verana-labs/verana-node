package lib

import (
	"context"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// PlatformGenesisRateUpdated returns when the genesis exchange rate (main fiat currency into the native denom) was
// last updated. Journeys price deposits through Get Price before the transaction that pays them, and set up exact
// amounts (one unit short of a deposit, for instance) at that price: a feeder moving the rate in between, which only
// happens on a shared network, changes the amount the transaction pays.
func PlatformGenesisRateUpdated(ctx context.Context, client cosmosclient.Client) (time.Time, error) {
	fiat, err := MainFiatCurrency(client, ctx)
	if err != nil {
		return time.Time{}, err
	}
	r, err := xrtypes.NewQueryClient(client.Context()).GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: fiat, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom,
	})
	if err != nil {
		return time.Time{}, err
	}
	return r.ExchangeRate.Updated, nil
}
