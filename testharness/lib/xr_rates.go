package lib

import (
	"context"
	"fmt"
	"math/rand/v2"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/util/iso4217"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// xrCurrencies are the ISO-4217 codes the node accepts as FIAT assets.
func xrCurrencies() []string {
	var currencies []string
	for a := 'A'; a <= 'Z'; a++ {
		for b := 'A'; b <= 'Z'; b++ {
			for d := 'A'; d <= 'Z'; d++ {
				code := string([]rune{a, b, d})
				if _, ok := iso4217.MinorUnits(code); ok {
					currencies = append(currencies, code)
				}
			}
		}
	}
	return currencies
}

// XrUnusedPair returns two ISO-4217 currencies, other than the main fiat currency, with no exchange rate from the
// first into the second. A journey creating a rate takes such a pair: rates cannot be deleted, and the fiat pairs
// (tens of thousands) do not run out on a long-lived network as the pairs into the native denom would.
func XrUnusedPair(client cosmosclient.Client, ctx context.Context) (string, string, error) {
	main, err := MainFiatCurrency(client, ctx)
	if err != nil {
		return "", "", err
	}
	var currencies []string
	for _, code := range xrCurrencies() {
		if code != main {
			currencies = append(currencies, code)
		}
	}
	n := len(currencies)
	q := xrtypes.NewQueryClient(client.Context())
	start := rand.IntN(n * n)
	for i := 0; i < n*n; i++ {
		k := (start + i) % (n * n)
		base, quote := currencies[k/n], currencies[k%n]
		if base == quote {
			continue
		}
		_, err := q.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: base,
			QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote})
		switch status.Code(err) {
		case codes.NotFound:
			return base, quote, nil
		case codes.OK:
		default:
			return "", "", err
		}
	}
	return "", "", fmt.Errorf("every pair of fiat currencies has a rate")
}
