package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cosmossdk.io/math"
	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 1010, Area: "qry", Name: "Queries: Get Exchange Rate, Get Price", Run: RunQryExchangeRatesJourney, Needs: []string{"council"}})
}

// RunQryExchangeRatesJourney covers Get Exchange Rate [MOD-XR-QRY-1] by id and by pair with its state and expires
// filters and the feeder authorizations, and Get Price [MOD-XR-QRY-3]: the floor formula, zero, identical assets,
// disabled, expired and missing rates, invalid amounts and assets.
func RunQryExchangeRatesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	xrQ := xrtypes.NewQueryClient(client.Context())
	council := lib.CouncilAuthority()
	fiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	// A new pair FIAT cur → FIAT quote, created disabled with the minimum validity.
	cur, quote, err := lib.XrUnusedPair(client, ctx)
	if err != nil {
		return err
	}
	const rate, scale = 1_234_567, 3
	err = lib.CouncilAct(client, ctx, "create "+cur+"/"+quote, &xrtypes.MsgCreateExchangeRate{Signer: council, BaseAssetType: cstypes.PricingAssetType_FIAT,
		BaseAsset: cur, QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote, Rate: rate, RateScale: scale, ValidityDuration: time.Minute})
	if err != nil {
		return err
	}
	pair := []string{"base_asset_type", "FIAT", "base_asset", cur, "quote_asset_type", "FIAT", "quote_asset", quote}
	get := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/xr/v1/get", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	price := func(base, quote []string, amount string) *lib.QryResponse {
		kv := []string{"base_asset_type", base[0], "base_asset", base[1], "quote_asset_type", quote[0], "quote_asset", quote[1]}
		if amount != "-" {
			kv = append(kv, "amount", amount)
		}
		r, err := lib.QryGet(ctx, "/xr/v1/price", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	curA, quoteA, uvna, fiatA := []string{"FIAT", cur}, []string{"FIAT", quote}, []string{"COIN", tdtypes.BondDenom}, []string{"FIAT", fiat}

	// Get Exchange Rate by pair and by id [MOD-XR-QRY-1].
	r := get(pair...)
	c.Check("Get by pair: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: cur,
			QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote})
	})
	c.Check("Get by pair: REST equals gRPC", err == nil, err)
	kinds := map[string]string{"exchange_rate.id": "u64", "exchange_rate.base_asset_type": "enum", "exchange_rate.base_asset": "str",
		"exchange_rate.quote_asset_type": "enum", "exchange_rate.quote_asset": "str", "exchange_rate.rate": "u64", "exchange_rate.rate_scale": "u32",
		"exchange_rate.validity_duration": "dur", "exchange_rate.expires": "time", "exchange_rate.state": "bool", "exchange_rate.updated": "time"}
	c.Check("Get: field encodings", len(lib.QryKinds(r.JSON, kinds)) == 0, lib.QryKinds(r.JSON, kinds))
	c.Check("Get: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	id := r.U64("exchange_rate.id")
	updated, expires := lib.QryTime(r.At("exchange_rate.updated")), lib.QryTime(r.At("exchange_rate.expires"))
	c.Check("Get: the pair as created, disabled, expires = updated + validity_duration", r.Str("exchange_rate.base_asset_type") == "FIAT" &&
		r.Str("exchange_rate.base_asset") == cur && r.Str("exchange_rate.quote_asset_type") == "FIAT" && r.Str("exchange_rate.quote_asset") == quote &&
		r.U64("exchange_rate.rate") == rate && r.U64("exchange_rate.rate_scale") == scale && r.Str("exchange_rate.validity_duration") == "60s" &&
		r.At("exchange_rate.state") == false && expires.Equal(updated.Add(time.Minute)) && r.Len("authorizations") == 0, r)
	byID := get("id", fmt.Sprint(id))
	c.Check("Get by id: the same answer", byID.OK() && lib.QryDiff(byID.JSON, r.JSON, "") == "", lib.QryDiff(byID.JSON, r.JSON, ""))
	r = get(append(pair, "state", "true")...)
	c.Check("Get state=true of a disabled rate: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r = get(append(pair, "state", "false")...)
	c.Check("Get state=false of a disabled rate", r.OK() && r.U64("exchange_rate.id") == id, r)
	r = price(curA, quoteA, "7")
	c.Check("Get Price on a disabled rate: 400 FailedPrecondition", r.Refused(400, int(codes.FailedPrecondition)) && strings.Contains(r.Message(), "not active"), r)
	r = price(curA, quoteA, "0")
	c.Check("Get Price of 0 on a disabled rate: 0", r.OK() && r.Str("price") == "0", r)

	// The council enables the rate and authorizes a feeder.
	feeder := lib.QryRandomAddress()
	authExp := lib.ChainNow(client, ctx).Add(24 * time.Hour).Truncate(time.Second)
	interval := 30 * time.Second
	err = lib.CouncilAct(client, ctx, "enable "+cur+"/"+quote, &xrtypes.MsgSetExchangeRateState{Signer: council, Id: id, State: true},
		&xrtypes.MsgGrantExchangeRateAuthorization{Signer: council, XrId: id, Feeder: feeder, Expiration: &authExp, MinInterval: &interval, MaxDeviationBps: 500})
	if err != nil {
		return err
	}
	r = get("id", fmt.Sprint(id))
	akinds := map[string]string{"authorizations.0.xr_id": "u64", "authorizations.0.feeder": "addr", "authorizations.0.expiration": "time",
		"authorizations.0.min_interval": "dur", "authorizations.0.max_deviation_bps": "u32"}
	c.Check("Get: enabled, with its feeder authorization", r.OK() && r.At("exchange_rate.state") == true && r.Len("authorizations") == 1 &&
		r.U64("authorizations.0.xr_id") == id && r.Str("authorizations.0.feeder") == feeder && lib.QryTime(r.At("authorizations.0.expiration")).Equal(authExp) &&
		r.Str("authorizations.0.min_interval") == "30s" && r.U64("authorizations.0.max_deviation_bps") == 500, r)
	c.Check("Get: authorization encodings", len(lib.QryKinds(r.JSON, akinds)) == 0, lib.QryKinds(r.JSON, akinds))
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{Id: id})
	})
	c.Check("Get by id: REST equals gRPC", err == nil, err)
	r = get(append(pair, "state", "true")...)
	c.Check("Get state=true of an enabled rate", r.OK(), r)
	r = get(append(pair, "state", "false")...)
	c.Check("Get state=false of an enabled rate: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r = get(append(pair, "expires", expires.Add(-time.Second).Format(time.RFC3339))...)
	c.Check("Get expires just before xr.expires: returned", r.OK(), r)
	r = get(append(pair, "expires", expires.Format(time.RFC3339))...)
	c.Check("Get expires equal to xr.expires: 404 NotFound (strictly greater)", r.Refused(404, int(codes.NotFound)), r)
	r = get(append(pair, "state", "2")...)
	c.Check("Get state not a boolean: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)

	// Get Price [MOD-XR-QRY-3-3]: floor(amount × rate / 10^rate_scale).
	for _, p := range []struct{ amount, want string }{{"7", "8641"}, {"1", "1234"}, {"1000", "1234567"}, {"999", "1233332"}} {
		r := price(curA, quoteA, p.amount)
		c.Check(fmt.Sprintf("Get Price of %s %s at %d/10^%d, rounded down", p.amount, cur, rate, scale), r.OK() && r.Str("price") == p.want, r, " != ", p.want)
	}
	r = price(curA, quoteA, "7")
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return xrQ.GetPrice(ctx, &xrtypes.QueryGetPriceRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: cur,
			QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote, Amount: "7"})
	})
	c.Check("Get Price: REST equals gRPC", err == nil, err)
	c.Check("Get Price: snake_case keys, price a decimal string", len(lib.QryNonSnake(r.JSON)) == 0 && lib.QryKind(r.At("price"), "u64"), r)
	r = price(fiatA, uvna, "1234")
	xrg, err := xrQ.GetExchangeRate(lib.QryAtHeight(ctx, r.Height), &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT,
		BaseAsset: fiat, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom})
	if err != nil {
		return err
	}
	want := math.NewInt(1234).Mul(math.NewIntFromUint64(xrg.ExchangeRate.Rate)).Quo(math.NewIntWithDecimal(1, int(xrg.ExchangeRate.RateScale)))
	c.Check("Get Price of the main fiat currency at the genesis pair's rate", r.OK() && r.Str("price") == want.String(), r, " != ", want)
	r = price(uvna, uvna, "12345")
	c.Check("Get Price of identical assets: the amount, no entry needed", r.OK() && r.Str("price") == "12345", r)
	r = price(fiatA, fiatA, "5")
	c.Check("Get Price of identical fiat assets: the amount", r.OK() && r.Str("price") == "5", r)
	r = price([]string{"FIAT", "ISK"}, []string{"COIN", "unone"}, "0")
	c.Check("Get Price of 0 without any rate: 0", r.OK() && r.Str("price") == "0", r)
	r = price(uvna, fiatA, "5")
	c.Check("Get Price of a pair without a rate: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r = price(fiatA, uvna, "abc")
	c.Check("Get Price amount not an integer: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = price(fiatA, uvna, "-")
	c.Check("Get Price without amount: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = price(fiatA, uvna, "-5")
	c.Check("Get Price of a negative amount: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)) && strings.Contains(r.Message(), "negative"), r)
	r = price(fiatA, uvna, "1"+strings.Repeat("0", 75))
	c.Check("Get Price overflowing 256 bits: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)) && strings.Contains(r.Message(), "overflow"), r)
	r = price([]string{"FIAT", "us"}, uvna, "5")
	c.Check("Get Price of a fiat asset that is not ISO-4217: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)) && strings.Contains(r.Message(), "ISO-4217"), r)
	r = price([]string{"GOLD", "XAU"}, uvna, "5")
	c.Check("Get Price of an unknown asset type: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)

	// Get Exchange Rate errors.
	r = get("base_asset_type", "FIAT", "base_asset", cur)
	c.Check("Get with neither id nor a full pair: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = get("id", lib.QryMaxU64)
	c.Check("Get an unknown id: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r = get("base_asset_type", "FIAT", "base_asset", fiat, "quote_asset_type", "FIAT", "quote_asset", fiat)
	c.Check("Get a pair without an entry: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	r = get("id", "x")
	c.Check("Get id not a number: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)

	// An expired rate is still returned, filtered by expires, and no longer prices.
	if err := lib.WaitForBlockTime(client, ctx, expires.Add(time.Second)); err != nil {
		return err
	}
	r = price(curA, quoteA, "7")
	c.Check("Get Price on an expired rate: 400 FailedPrecondition", r.Refused(400, int(codes.FailedPrecondition)) && strings.Contains(r.Message(), "expired"), r)
	r = get(pair...)
	c.Check("Get an expired rate without filter: returned", r.OK() && r.U64("exchange_rate.id") == id, r)
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	r = get(append(pair, "expires", now.UTC().Format(time.RFC3339))...)
	c.Check("Get an expired rate with expires now: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	return c.Err()
}
