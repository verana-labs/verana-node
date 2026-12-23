package journeys

import (
	"context"
	"fmt"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 603, Area: "xr", Name: "Exchange rate feeders: deviation bound, min_interval, expiry, revocation and rate expiry", Run: RunXrFeederBoundsJourney, Needs: []string{"council"}})
}

// RunXrFeederBoundsJourney covers Grant and Revoke Exchange Rate Authorization and Update Exchange Rate: the
// refusals of a grant, max_deviation_bps at its exact bound, min_interval, a re-grant updating the record, an
// expired authorization, the revocation, and a rate that expires and is refreshed by its feeder.
func RunXrFeederBoundsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	council := lib.CouncilAuthority()
	xrQ := xrtypes.NewQueryClient(client.Context())
	code, quote, err := lib.XrUnusedPair(client, ctx)
	if err != nil {
		return err
	}
	fmt.Printf("pricing %s in %s\n", code, quote)
	const validity = time.Minute
	res, err := lib.NetCouncil(client, ctx, "create "+code+"/"+quote, &xrtypes.MsgCreateExchangeRate{Signer: council, BaseAssetType: cstypes.PricingAssetType_FIAT,
		BaseAsset: code, QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote, Rate: 1_000_000, RateScale: 7, ValidityDuration: validity})
	if err != nil {
		return err
	}
	id := res.Events.First(xrtypes.EventTypeCreateExchangeRate).Uint(xrtypes.AttributeKeyXrID)
	if !c.Check("the council creates a rate valid one minute", res.OK() && id > 0, res.Logs) {
		return c.Err()
	}
	rate := func() xrtypes.QueryGetExchangeRateResponse {
		r, err := xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{Id: id})
		if err != nil {
			return xrtypes.QueryGetExchangeRateResponse{}
		}
		return *r
	}
	authorization := func(feeder string) (xrtypes.ExchangeRateAuthorization, bool) {
		for _, a := range rate().Authorizations {
			if a.Feeder == feeder {
				return a, true
			}
		}
		return xrtypes.ExchangeRateAuthorization{}, false
	}
	feeder, feederAddr, err := lib.Account(client, ctx, lib.Unique("xr_feeder"))
	if err != nil {
		return err
	}
	late, lateAddr, err := lib.Account(client, ctx, lib.Unique("xr_late_feeder"))
	if err != nil {
		return err
	}
	update := func(account string, value uint64) (lib.Events, error) {
		acc := feeder
		if account == lateAddr {
			acc = late
		}
		return lib.Send(client, ctx, acc, &xrtypes.MsgUpdateExchangeRate{Signer: account, Id: id, Rate: value, RateScale: 7, RateScaleSet: true})
	}
	hour := lib.ChainNow(client, ctx).Add(time.Hour)
	past := lib.ChainNow(client, ctx).Add(-time.Hour)
	zero := time.Duration(0)
	usd, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	genesis, err := xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: usd,
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna"})
	if err != nil {
		return err
	}
	grant := func(xrID uint64, feeder string, exp *time.Time, minInterval *time.Duration, bps uint32) sdk.Msg {
		return &xrtypes.MsgGrantExchangeRateAuthorization{Signer: council, XrId: xrID, Feeder: feeder, Expiration: exp, MinInterval: minInterval, MaxDeviationBps: bps}
	}
	refusals := []struct {
		name string
		msg  sdk.Msg
		want []string
	}{
		{"grant on an unknown rate refused", grant(1<<40, feederAddr, &hour, nil, 1000), []string{xrtypes.ErrExchangeRateNotFound.Error()}},
		{"grant expiring in the past refused", grant(id, feederAddr, &past, nil, 1000), []string{xrtypes.ErrInvalidExpiration.Error()}},
		{"grant without expiration refused", grant(id, feederAddr, nil, nil, 1000), []string{"expiration must be set"}},
		{"max_deviation_bps above 10000 refused", grant(id, feederAddr, &hour, nil, 10001), []string{xrtypes.ErrInvalidMaxDeviation.Error()}},
		{"min_interval 0 refused", grant(id, feederAddr, &hour, &zero, 1000), []string{xrtypes.ErrInvalidMinInterval.Error()}},
		{"grant on the genesis rate without max_deviation_bps refused", grant(genesis.ExchangeRate.Id, feederAddr, &hour, nil, 0),
			[]string{xrtypes.ErrInvalidMaxDeviation.Error(), "genesis"}},
		{"revocation of an absent authorization refused", &xrtypes.MsgRevokeExchangeRateAuthorization{Signer: council, XrId: id, Feeder: feederAddr},
			[]string{xrtypes.ErrAuthorizationNotFound.Error()}},
	}
	proposals := make([][]sdk.Msg, len(refusals))
	for i, r := range refusals {
		proposals[i] = []sdk.Msg{r.msg}
	}
	results, err := lib.NetCouncilBatch(client, ctx, "invalid feeder authorizations", proposals...)
	if err != nil {
		return err
	}
	for i, r := range refusals {
		c.Check(r.name, results[i].Refused(r.want...), results[i].Logs)
	}
	_, err = update(feederAddr, 1_000_000)
	c.Check("update refused on a disabled rate", lib.ErrIs(err, xrtypes.ErrExchangeRateNotActive), err)
	_, err = lib.Send(client, ctx, feeder, &xrtypes.MsgUpdateExchangeRate{Signer: feederAddr, Id: 1 << 40, Rate: 1_000_000, RateScale: 7, RateScaleSet: true})
	c.Check("update refused on an unknown rate", lib.ErrIs(err, xrtypes.ErrExchangeRateNotFound), err)

	// Enabled, with a feeder bounded by 10% and a second feeder whose authorization ends shortly.
	soon := lib.BlockTimeIn(client, ctx, 50*time.Second)
	res, err = lib.NetCouncil(client, ctx, "enable and authorize feeders", &xrtypes.MsgSetExchangeRateState{Signer: council, Id: id, State: true},
		grant(id, feederAddr, &hour, nil, 1000), grant(id, lateAddr, &soon, nil, 1000))
	if err != nil {
		return err
	}
	ev := res.Events.First(xrtypes.EventTypeGrantExchangeRateAuthorization)
	a, found := authorization(feederAddr)
	c.Check("the council authorizes the feeders", res.OK() && found && a.MaxDeviationBps == 1000 && a.MinInterval == 0 && a.Expiration.Unix() == hour.Unix() && a.XrId == id, res.Logs, a)
	c.Check("grant event carries xr_id, feeder and the message", ev.Uint(xrtypes.AttributeKeyXrID) == id && ev[xrtypes.AttributeKeyFeeder] == feederAddr && ev["msg"] != "", ev)
	_, err = update(feederAddr, 1_100_001)
	c.Check("a change just above max_deviation_bps refused", lib.ErrIs(err, xrtypes.ErrRateDeviationExceeded) && rate().ExchangeRate.Rate == 1_000_000, err)
	_, err = update(feederAddr, 0)
	c.Check("rate 0 refused", lib.ErrIs(err, xrtypes.ErrInvalidRate), err)
	before := rate().ExchangeRate
	evs, err := update(feederAddr, 1_100_000)
	after := rate().ExchangeRate
	ev = evs.First(xrtypes.EventTypeUpdateExchangeRate)
	c.Check("a change of exactly max_deviation_bps accepted", err == nil && after.Rate == 1_100_000, err, after)
	c.Check("the update refreshes updated and expires = updated + validity_duration", after.Updated.After(before.Updated) && after.Expires.Equal(after.Updated.Add(validity)), before, after)
	c.Check("update event carries xr_id, updated and expires", ev.Uint(xrtypes.AttributeKeyXrID) == id && ev[xrtypes.AttributeKeyUpdated] == after.Updated.UTC().Format(time.RFC3339) &&
		ev[xrtypes.AttributeKeyExpires] == after.Expires.UTC().Format(time.RFC3339), ev)
	v, err := xrQ.GetPrice(ctx, &xrtypes.QueryGetPriceRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: code, QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote, Amount: "15"})
	c.Check("Get Price uses the pushed rate, rounded down: 15 × 1100000 / 10^7 = 1", err == nil && v.Price == "1", err, v)

	// A re-grant updates the record: min_interval now applies.
	interval := 20 * time.Second
	res, err = lib.NetCouncil(client, ctx, "re-grant with min_interval", grant(id, feederAddr, &hour, &interval, 1000))
	if err != nil {
		return err
	}
	a, found = authorization(feederAddr)
	c.Check("a re-grant updates the authorization", res.OK() && found && a.MinInterval == interval, res.Logs, a)
	if err := lib.WaitForBlockTime(client, ctx, after.Updated.Add(interval).Add(time.Second)); err != nil {
		return err
	}
	// The band is multiplicative around the rate at the start of the epoch: the lowest rate is anchor × 10000 / (10000 + bps), rounded up.
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	anchor := rate().ExchangeRate.Rate
	if x := rate().ExchangeRate; x.AnchorEpoch == gp.Epoch {
		anchor = x.AnchorRate
	}
	lowest := (anchor*10000 + 10999) / 11000
	_, err = update(feederAddr, lowest-1)
	c.Check("a change just below the lower bound of the deviation refused", lib.ErrIs(err, xrtypes.ErrRateDeviationExceeded), err, anchor)
	_, err = update(feederAddr, lowest)
	c.Check("update accepted once min_interval elapsed, at the lower bound of the deviation", err == nil && rate().ExchangeRate.Rate == lowest, err, anchor, lowest)
	_, err = update(feederAddr, 1_000_000)
	c.Check("an update within min_interval of the previous one refused", lib.ErrIs(err, xrtypes.ErrUpdateTooSoon) && rate().ExchangeRate.Rate == lowest, err)

	// The second feeder's authorization ends.
	if err := lib.WaitForBlockTime(client, ctx, soon.Add(time.Second)); err != nil {
		return err
	}
	_, err = update(lateAddr, 1_000_000)
	c.Check("update refused once the authorization expired", lib.ErrIs(err, xrtypes.ErrAuthorizationExpired), err)

	// The rate itself expires one minute after its last update, then its feeder refreshes it.
	last := rate().ExchangeRate
	if err := lib.WaitForBlockTime(client, ctx, last.Expires.Add(time.Second)); err != nil {
		return err
	}
	_, err = xrQ.GetPrice(ctx, &xrtypes.QueryGetPriceRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: code, QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote, Amount: "100"})
	c.Check("Get Price refused on an expired rate", lib.ErrIs(err, xrtypes.ErrExchangeRateExpired), err)
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	_, err = xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{Id: id, Expires: &now})
	c.Check("expires filter at the block time no longer finds it", status.Code(err) == codes.NotFound, err)
	_, err = update(feederAddr, 1_000_000)
	v, perr := xrQ.GetPrice(ctx, &xrtypes.QueryGetPriceRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: code, QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: quote, Amount: "100"})
	c.Check("the feeder refreshes the expired rate: Get Price works again", err == nil && perr == nil && v.Price == "10", err, perr, v)

	// Revocation stops the feeder at once.
	res, err = lib.NetCouncil(client, ctx, "revoke feeder", &xrtypes.MsgRevokeExchangeRateAuthorization{Signer: council, XrId: id, Feeder: feederAddr})
	if err != nil {
		return err
	}
	ev = res.Events.First(xrtypes.EventTypeRevokeExchangeRateAuthorization)
	_, found = authorization(feederAddr)
	c.Check("the council revokes the feeder", res.OK() && !found && ev.Uint(xrtypes.AttributeKeyXrID) == id && ev[xrtypes.AttributeKeyFeeder] == feederAddr, res.Logs, ev)
	_, err = update(feederAddr, 1_000_000)
	c.Check("revoked feeder refused", lib.ErrIs(err, xrtypes.ErrAuthorizationNotFound), err)
	_, err = lib.Send(client, ctx, feeder, &xrtypes.MsgGrantExchangeRateAuthorization{Signer: feederAddr, XrId: id, Feeder: feederAddr, Expiration: &hour, MaxDeviationBps: 10000})
	c.Check("a feeder cannot grant itself", lib.ErrIs(err, xrtypes.ErrInvalidSigner), err)
	return c.Err()
}
