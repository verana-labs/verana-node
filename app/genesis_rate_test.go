package app

import (
	"encoding/json"
	"time"

	"cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// genesisFeeder is the launch feeder of the test genesis exchange rate.
var genesisFeeder = sdk.AccAddress([]byte("genesis_rate_feeder_"))

// setGenesisExchangeRate adds the genesis exchange rate entry of [XRG] and its launch feeder: 1 minor unit of the main
// fiat currency is 10^6 uvna.
func setGenesisExchangeRate(cdc codec.JSONCodec, gen map[string]json.RawMessage, now time.Time) {
	xr := xrtypes.DefaultGenesis()
	xr.ExchangeRates = []xrtypes.ExchangeRate{{
		Id: 1, BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: tdtypes.DefaultMainFiatCurrency,
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom,
		Rate: 1_000_000, AnchorRate: 1_000_000, ValidityDuration: 365 * 24 * time.Hour, Expires: now.AddDate(10, 0, 0), State: true, Updated: now,
	}}
	xr.NextExchangeRateId = 1
	xr.ExchangeRateAuthorizations = []xrtypes.ExchangeRateAuthorization{{
		XrId: 1, Feeder: genesisFeeder.String(), Expiration: now.AddDate(10, 0, 0), MinInterval: time.Minute, MaxDeviationBps: 1000,
	}}
	gen[xrtypes.ModuleName] = cdc.MustMarshalJSON(xr)
}

// setGenesisTotalSupply sets vna_total_supply to the uvna the genesis balances hold.
func setGenesisTotalSupply(cdc codec.JSONCodec, gen map[string]json.RawMessage) {
	var bank banktypes.GenesisState
	cdc.MustUnmarshalJSON(gen[banktypes.ModuleName], &bank)
	total := math.ZeroInt()
	for _, b := range bank.Balances {
		total = total.Add(b.Coins.AmountOf(tdtypes.BondDenom))
	}
	var td tdtypes.GenesisState
	cdc.MustUnmarshalJSON(gen[tdtypes.ModuleName], &td)
	td.Params.VnaTotalSupply = total.Uint64()
	gen[tdtypes.ModuleName] = cdc.MustMarshalJSON(&td)
}
