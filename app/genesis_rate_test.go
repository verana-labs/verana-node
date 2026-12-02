package app

import (
	"encoding/json"
	"time"

	"github.com/cosmos/cosmos-sdk/codec"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// setGenesisExchangeRate adds the genesis exchange rate entry of [XRG]: 1 minor unit of the main fiat currency is 10^6 uvna.
func setGenesisExchangeRate(cdc codec.JSONCodec, gen map[string]json.RawMessage, now time.Time) {
	xr := xrtypes.DefaultGenesis()
	xr.ExchangeRates = []xrtypes.ExchangeRate{{
		Id: 1, BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: tdtypes.DefaultMainFiatCurrency,
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom,
		Rate: 1_000_000, ValidityDuration: 365 * 24 * time.Hour, Expires: now.AddDate(10, 0, 0), State: true, Updated: now,
	}}
	xr.NextExchangeRateId = 1
	gen[xrtypes.ModuleName] = cdc.MustMarshalJSON(xr)
}
