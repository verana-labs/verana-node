package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 602, Area: "xr", Name: "Exchange rates: creation checks, state, Get Exchange Rate filters and Get Price", Run: RunXrValidationJourney, Needs: []string{"council"}})
}

// RunXrValidationJourney covers Create Exchange Rate and its refusals, Set Exchange Rate State, Get Exchange Rate
// by id and by pair with its state and expiry filters, and Get Price: rounding down, amount 0, identical assets,
// disabled and missing entries, malformed amounts.
func RunXrValidationJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	council := lib.CouncilAuthority()
	xrQ := xrtypes.NewQueryClient(client.Context())
	code, quote, err := lib.XrUnusedPair(client, ctx)
	if err != nil {
		return err
	}
	name := code + "/" + quote
	fmt.Printf("pricing %s in %s\n", code, quote)
	create := func(set func(*xrtypes.MsgCreateExchangeRate)) sdk.Msg {
		m := &xrtypes.MsgCreateExchangeRate{Signer: council, BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: code,
			QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote, Rate: 1_234_567, RateScale: 6, ValidityDuration: time.Hour}
		if set != nil {
			set(m)
		}
		return m
	}
	pair := &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: code, QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote}
	price := func(base string, quote string, quoteType cstypes.PricingAssetType, amount string) (string, error) {
		r, err := xrQ.GetPrice(ctx, &xrtypes.QueryGetPriceRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: base, QuoteAssetType: quoteType, QuoteAsset: quote, Amount: amount})
		if err != nil {
			return "", err
		}
		return r.Price, nil
	}

	outsider, outsiderAddr, err := lib.Account(client, ctx, lib.Unique("xr_outsider"))
	if err != nil {
		return err
	}
	direct := create(nil).(*xrtypes.MsgCreateExchangeRate)
	direct.Signer = outsiderAddr
	_, err = lib.Send(client, ctx, outsider, direct)
	c.Check("creation refused to a signer other than the council", lib.ErrIs(err, xrtypes.ErrInvalidSigner), err)

	res, err := lib.NetCouncil(client, ctx, "create "+name, create(nil))
	if err != nil {
		return err
	}
	ev := res.Events.First(xrtypes.EventTypeCreateExchangeRate)
	id := ev.Uint(xrtypes.AttributeKeyXrID)
	got, err := xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{Id: id})
	if !c.Check("the council creates the rate", res.OK() && id > 0 && err == nil, res.Logs, err) {
		return c.Err()
	}
	xr := got.ExchangeRate
	c.Check("created disabled with its rate, scale and validity, expiring validity_duration after its update", !xr.State && xr.Rate == 1_234_567 &&
		xr.RateScale == 6 && xr.ValidityDuration == time.Hour && xr.Expires.Equal(xr.Updated.Add(time.Hour)) && len(got.Authorizations) == 0, xr)
	c.Check("create event carries xr_id, updated, expires and the message", ev[xrtypes.AttributeKeyUpdated] == xr.Updated.UTC().Format(time.RFC3339) &&
		ev[xrtypes.AttributeKeyExpires] == xr.Expires.UTC().Format(time.RFC3339) && ev["msg"] != "", ev)
	byPair, err := xrQ.GetExchangeRate(ctx, pair)
	c.Check("Get Exchange Rate by pair returns the entry", err == nil && byPair.ExchangeRate.Id == id, err, byPair)

	// Refusals: the stateless checks refuse the proposal at submission, the others at execution.
	refusals := []struct {
		name string
		msg  sdk.Msg
		want []string
	}{
		{"duplicate pair refused", create(nil), []string{xrtypes.ErrDuplicatePair.Error()}},
		{"identical base and quote refused", create(func(m *xrtypes.MsgCreateExchangeRate) {
			m.QuoteAssetType, m.QuoteAsset = cstypes.PricingAssetType_FIAT, code
		}), []string{xrtypes.ErrIdenticalPair.Error()}},
		{"rate 0 refused", create(func(m *xrtypes.MsgCreateExchangeRate) { m.Rate = 0 }), []string{xrtypes.ErrInvalidRate.Error()}},
		{"rate_scale above 18 refused", create(func(m *xrtypes.MsgCreateExchangeRate) { m.RateScale = 19 }), []string{xrtypes.ErrInvalidRateScale.Error()}},
		{"validity_duration below 1 minute refused", create(func(m *xrtypes.MsgCreateExchangeRate) { m.ValidityDuration = 59 * time.Second }), []string{xrtypes.ErrInvalidDuration.Error()}},
		{"FIAT asset that is not an ISO-4217 code refused", create(func(m *xrtypes.MsgCreateExchangeRate) { m.BaseAsset = "ABC" }), []string{xrtypes.ErrInvalidAsset.Error()}},
		{"unspecified asset type refused", create(func(m *xrtypes.MsgCreateExchangeRate) {
			m.BaseAssetType = cstypes.PricingAssetType_PRICING_ASSET_TYPE_UNSPECIFIED
		}), []string{xrtypes.ErrInvalidAssetType.Error()}},
		{"COIN asset absent from the chain refused", create(func(m *xrtypes.MsgCreateExchangeRate) {
			m.QuoteAssetType, m.QuoteAsset = cstypes.PricingAssetType_COIN, "unotachain"
		}), []string{"does not exist on-chain"}},
		{"tokenfactory COIN asset refused", create(func(m *xrtypes.MsgCreateExchangeRate) {
			m.QuoteAssetType, m.QuoteAsset = cstypes.PricingAssetType_COIN, "factory/"+council+"/x"
		}), []string{"tokenfactory"}},
		{"state of an unknown rate refused", &xrtypes.MsgSetExchangeRateState{Signer: council, Id: 1 << 40, State: true}, []string{xrtypes.ErrExchangeRateNotFound.Error()}},
	}
	proposals := make([][]sdk.Msg, len(refusals))
	for i, r := range refusals {
		proposals[i] = []sdk.Msg{r.msg}
	}
	results, err := lib.NetCouncilBatch(client, ctx, "invalid exchange rates", proposals...)
	if err != nil {
		return err
	}
	for i, r := range refusals {
		c.Check(r.name, results[i].Refused(r.want...), results[i].Logs)
	}

	// Get Price on a disabled entry, amount 0, identical assets, missing pairs, malformed amounts.
	_, err = price(code, quote, cstypes.PricingAssetType_FIAT, "100")
	c.Check("Get Price refused on a disabled rate", lib.ErrIs(err, xrtypes.ErrExchangeRateNotActive), err)
	v, err := price(code, quote, cstypes.PricingAssetType_FIAT, "0")
	c.Check("amount 0 converts to 0 without a usable rate", err == nil && v == "0", err, v)
	v, err = price(code, code, cstypes.PricingAssetType_FIAT, "12345")
	c.Check("identical assets convert to the amount without a rate", err == nil && v == "12345", err, v)
	_, err = price(code, "uusdc", cstypes.PricingAssetType_COIN, "100")
	c.Check("Get Price refused for a pair without an entry", lib.ErrIs(err, xrtypes.ErrExchangeRateNotFound), err)
	_, err = price(code, quote, cstypes.PricingAssetType_FIAT, "-1")
	c.Check("negative amount refused", lib.ErrIs(err, xrtypes.ErrInvalidAmount), err)
	_, err = price(code, quote, cstypes.PricingAssetType_FIAT, "1.5")
	c.Check("non-integer amount refused", status.Code(err) == codes.InvalidArgument, err)

	// The council enables the rate.
	res, err = lib.NetCouncil(client, ctx, "enable "+name, &xrtypes.MsgSetExchangeRateState{Signer: council, Id: id, State: true})
	if err != nil {
		return err
	}
	ev = res.Events.First(xrtypes.EventTypeSetExchangeRateState)
	got, err = xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{Id: id})
	c.Check("the council enables the rate", res.OK() && err == nil && got.ExchangeRate.State && ev.Uint(xrtypes.AttributeKeyXrID) == id && ev["msg"] != "", res.Logs, err, ev)
	c.Check("a state change keeps the rate, its update time and expiry", err == nil && got.ExchangeRate.Rate == xr.Rate && got.ExchangeRate.Updated.Equal(xr.Updated) &&
		got.ExchangeRate.Expires.Equal(xr.Expires), got)
	filter := func(state *bool, expires *time.Time) error {
		_, err := xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{Id: id, State: state, Expires: expires})
		return err
	}
	before, at := xr.Expires.Add(-time.Second), xr.Expires
	active, inactive := true, false
	c.Check("state filter: an enabled entry is found as active", filter(&active, nil) == nil)
	c.Check("state filter: not found as inactive", status.Code(filter(&inactive, nil)) == codes.NotFound)
	c.Check("expires filter: found while expires is after the given time", filter(nil, &before) == nil)
	c.Check("expires filter: not found when expires is not strictly after it", status.Code(filter(nil, &at)) == codes.NotFound)
	_, err = xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{Id: 1 << 40})
	c.Check("Get Exchange Rate of an unknown id not found", status.Code(err) == codes.NotFound, err)

	for _, a := range []int64{3, 999, 1_000_000, 7_654_321} {
		v, err := price(code, quote, cstypes.PricingAssetType_FIAT, fmt.Sprint(a))
		want := math.NewInt(a).Mul(math.NewInt(1_234_567)).Quo(math.NewInt(1_000_000))
		c.Check(fmt.Sprintf("Get Price of %d is floor(amount × rate / 10^rate_scale) = %s", a, want), err == nil && v == want.String(), err, v)
	}

	// Disabled again: Get Price refused, the entry kept.
	res, err = lib.NetCouncil(client, ctx, "disable "+name, &xrtypes.MsgSetExchangeRateState{Signer: council, Id: id, State: false})
	if err != nil {
		return err
	}
	_, err = price(code, quote, cstypes.PricingAssetType_FIAT, "100")
	c.Check("the council disables the rate: Get Price refused again", res.OK() && lib.ErrIs(err, xrtypes.ErrExchangeRateNotActive), res.Logs, err)
	c.Check("state filter: a disabled entry is found as inactive only", filter(&inactive, nil) == nil &&
		status.Code(filter(&active, nil)) == codes.NotFound)
	_, err = lib.Send(client, ctx, outsider, &xrtypes.MsgUpdateExchangeRate{Signer: outsiderAddr, Id: id, Rate: 1_234_567, RateScale: 6, RateScaleSet: true})
	c.Check("update refused on a disabled rate", lib.ErrIs(err, xrtypes.ErrExchangeRateNotActive), err)
	return c.Err()
}
