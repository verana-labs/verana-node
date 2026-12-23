package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// RunExchangeRatesJourney covers exchange rates: creation and state by the council, feeder
// authorization, updates bounded by the rate at the start of the epoch, a rescale by the council, Get Price and revocation.
func RunExchangeRatesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	council := lib.CouncilAuthority()
	xrQ := xrtypes.NewQueryClient(client.Context())
	mainFiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	currency := "EUR"
	if mainFiat == currency {
		currency = "USD"
	}
	pair := &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: currency, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna"}
	rate := func(id uint64) xrtypes.ExchangeRate {
		r, err := xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{Id: id})
		if err != nil {
			return xrtypes.ExchangeRate{}
		}
		return r.ExchangeRate
	}
	price := func(amount math.Int) (string, error) {
		r, err := xrQ.GetPrice(ctx, &xrtypes.QueryGetPriceRequest{BaseAssetType: pair.BaseAssetType, BaseAsset: pair.BaseAsset,
			QuoteAssetType: pair.QuoteAssetType, QuoteAsset: pair.QuoteAsset, Amount: amount.String()})
		if err != nil {
			return "", err
		}
		return r.Price, nil
	}

	// The council creates the rate disabled, then enables it.
	if _, err := xrQ.GetExchangeRate(ctx, pair); err != nil {
		err = lib.CouncilAct(client, ctx, "create "+currency+"/uvna", &xrtypes.MsgCreateExchangeRate{Signer: council, BaseAssetType: pair.BaseAssetType, BaseAsset: pair.BaseAsset,
			QuoteAssetType: pair.QuoteAssetType, QuoteAsset: pair.QuoteAsset, Rate: 1_000_000, RateScale: 6, ValidityDuration: 24 * time.Hour})
		if err != nil {
			return err
		}
		got, err := xrQ.GetExchangeRate(ctx, pair)
		c.Check("council creates the rate disabled", err == nil && !got.ExchangeRate.State && got.ExchangeRate.Rate == 1_000_000, err, got)
	}
	got, err := xrQ.GetExchangeRate(ctx, pair)
	if err != nil {
		return err
	}
	id := got.ExchangeRate.Id
	if !got.ExchangeRate.State {
		_, err = price(math.NewInt(1_000_000))
		c.Check("Get Price refused on a disabled rate", lib.ErrHas(err, "not active"), err)
		c.Check("council enables the rate", lib.CouncilAct(client, ctx, "enable "+currency+"/uvna", &xrtypes.MsgSetExchangeRateState{Signer: council, Id: id, State: true}) == nil && rate(id).State)
	}

	// A proposal carrying the yes vote of one seat only is rejected at the end of its voting period.
	voters, err := lib.CouncilVoters(client, ctx)
	if err != nil {
		return err
	}
	if len(voters) > 1 {
		rejected, err := lib.SubmitCouncilProposal(client, ctx, voters[0], "disable "+currency+"/uvna", "one seat votes yes",
			&xrtypes.MsgSetExchangeRateState{Signer: council, Id: id, State: false})
		if err != nil {
			return err
		}
		if err := lib.VoteCouncilProposal(client, ctx, voters[0], rejected, true); err != nil {
			return err
		}
		p, err := lib.QueryCouncilProposal(client, ctx, rejected)
		if err != nil || p == nil {
			return err
		}
		if err := lib.WaitForBlockTime(client, ctx, p.VotingPeriodEnd.Add(time.Second)); err != nil {
			return err
		}
		for range 10 {
			if p, err = lib.QueryCouncilProposal(client, ctx, rejected); err != nil || p == nil || p.Status != group.PROPOSAL_STATUS_SUBMITTED {
				break
			}
			time.Sleep(time.Second)
		}
		c.Check("proposal below the threshold rejected", err == nil && p != nil && p.Status == group.PROPOSAL_STATUS_REJECTED, err, p)
		c.Check("rejected proposal left the rate enabled", rate(id).State)
	}

	// Feeder authorization bounds each update by max_deviation_bps.
	feeder, feederAddr, err := lib.Account(client, ctx, lib.Unique("xr_feeder"))
	if err != nil {
		return err
	}
	push := func(msg *xrtypes.MsgUpdateExchangeRate) error {
		msg.Signer, msg.Id = feederAddr, id
		_, err := lib.Send(client, ctx, feeder, msg)
		return err
	}
	// update pushes value in the scale the entry has now
	update := func(value uint64) error {
		return push(&xrtypes.MsgUpdateExchangeRate{Rate: value, RateScale: rate(id).RateScale, RateScaleSet: true})
	}
	current := rate(id)
	within, beyond := current.Rate*105/100, current.Rate*2
	c.Check("update refused to an account without authorization", lib.ErrHas(update(within), "is not authorized to update exchange rate"))
	expiration := lib.ChainNow(client, ctx).Add(24 * time.Hour)
	err = lib.CouncilAct(client, ctx, "authorize feeder", &xrtypes.MsgGrantExchangeRateAuthorization{Signer: council, XrId: id, Feeder: feederAddr, Expiration: &expiration, MaxDeviationBps: 1000})
	got, gerr := xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{Id: id})
	authorized := false
	for _, a := range got.GetAuthorizations() {
		authorized = authorized || a.Feeder == feederAddr
	}
	c.Check("council authorizes a feeder", err == nil && gerr == nil && authorized, err, gerr, got)
	c.Check("update without rate_scale refused", lib.ErrHas(push(&xrtypes.MsgUpdateExchangeRate{Rate: within}), "rate_scale is mandatory") && rate(id).Rate == current.Rate)
	c.Check("update with another rate_scale refused", lib.ErrHas(push(&xrtypes.MsgUpdateExchangeRate{Rate: within, RateScale: current.RateScale + 1, RateScaleSet: true}), "differs from the exchange rate's") && rate(id).Rate == current.Rate)
	c.Check("feeder updates within 10%", update(within) == nil && rate(id).Rate == within && rate(id).Updated.After(current.Updated), rate(id))
	c.Check("update beyond max_deviation_bps refused", lib.ErrHas(update(beyond), "max_deviation_bps") && rate(id).Rate == within)
	amount := math.NewInt(1_000_000)
	v, err := price(amount)
	expected := amount.Mul(math.NewIntFromUint64(within)).Quo(math.NewIntWithDecimal(1, int(current.RateScale)))
	c.Check("Get Price converts amount × rate / 10^rate_scale", err == nil && v == expected.String(), err, v, " != ", expected)

	// The band is around the rate at the start of the epoch, not around the last rate.
	anchored := rate(id)
	c.Check("anchor_rate is set", anchored.AnchorRate > 0, anchored)
	first, second := anchored.AnchorRate*109/100, anchored.AnchorRate*118/100
	c.Check("update within 10% of the anchor accepted", update(first) == nil && rate(id).Rate == first, rate(id))
	errSecond := update(second)
	if now := rate(id); errSecond == nil && now.AnchorEpoch > anchored.AnchorEpoch && now.AnchorRate == first {
		fmt.Println("a new epoch began between the two updates: the bound by the anchor is not checked")
	} else {
		c.Check("update within 10% of the last rate but beyond the anchor refused", lib.ErrHas(errSecond, "max_deviation_bps") && now.Rate == first, errSecond, now)
	}

	// A new epoch starts the band from the rate the first update replaces.
	if p, err := tdtypes.NewQueryClient(client.Context()).Params(ctx, &tdtypes.QueryParamsRequest{}); err == nil && p.Params.EpochLength <= 2*time.Minute {
		if err := lib.WaitForBlockTime(client, ctx, lib.ChainNow(client, ctx).Add(p.Params.EpochLength+5*time.Second)); err != nil {
			return err
		}
		before := rate(id)
		c.Check("first update of a new epoch bounded by the rate it replaces", update(second) == nil && rate(id).Rate == second && rate(id).AnchorRate == before.Rate && rate(id).AnchorEpoch > before.AnchorEpoch, before, rate(id))
	} else {
		fmt.Println("epoch_length is above 2 minutes: the move of the anchor in a new epoch is not exercised")
	}

	// The council rescales by proposal, keeping the value of the rate.
	before := rate(id)
	priceBefore, _ := price(amount)
	// two digits more while the numbers have room, else two less (a rerun finds the entry as the last run left it)
	up := before.Rate < 1e16 && before.AnchorRate < 1e16 && before.RateScale+2 <= 18
	target, scaled := before.RateScale+2, func(v uint64) uint64 { return v * 100 }
	if !up {
		target, scaled = before.RateScale-2, func(v uint64) uint64 { return v / 100 }
	}
	pid, err := lib.SubmitCouncilProposal(client, ctx, voters[0], "rescale", "rescale",
		&xrtypes.MsgRescaleExchangeRate{Signer: council, Id: id, RateScale: target, RateScaleSet: true})
	if err != nil {
		return err
	}
	c.Check("rescale executed through a council proposal", lib.PassCouncilProposal(client, ctx, pid) == nil)
	after := rate(id)
	c.Check("rescale scales rate and anchor_rate, keeps updated, expires and anchor_epoch",
		after.RateScale == target && after.Rate == scaled(before.Rate) && after.AnchorRate == scaled(before.AnchorRate) &&
			after.AnchorEpoch == before.AnchorEpoch && after.Updated.Equal(before.Updated) && after.Expires.Equal(before.Expires) && after.State, before, after)
	priceAfter, _ := price(amount)
	c.Check("rescale keeps the price", priceBefore == priceAfter, priceBefore, priceAfter)
	res, err := client.RPC.TxSearch(ctx, fmt.Sprintf("rescale_exchange_rate.xr_id='%d'", id), false, nil, nil, "desc")
	found := false
	if err == nil && len(res.Txs) > 0 {
		for _, e := range res.Txs[0].TxResult.Events {
			if e.Type != "rescale_exchange_rate" {
				continue
			}
			attrs := map[string]string{}
			for _, a := range e.Attributes {
				attrs[a.Key] = a.Value
			}
			found = attrs["former_rate_scale"] == fmt.Sprint(before.RateScale) && attrs["rate_scale"] == fmt.Sprint(after.RateScale) &&
				attrs["rate"] == fmt.Sprint(after.Rate) && attrs["anchor_rate"] == fmt.Sprint(after.AnchorRate)
		}
	}
	c.Check("rescale event carries the scales, rate and anchor_rate", found, err)
	c.Check("update in the former scale refused", lib.ErrHas(push(&xrtypes.MsgUpdateExchangeRate{Rate: after.Rate, RateScale: before.RateScale, RateScaleSet: true}), "differs from the exchange rate's"))
	c.Check("update in the new scale accepted", update(after.Rate) == nil && rate(id).Updated.After(after.Updated), rate(id))
	within = rate(id).Rate

	c.Check("council revokes the feeder", lib.CouncilAct(client, ctx, "revoke feeder", &xrtypes.MsgRevokeExchangeRateAuthorization{Signer: council, XrId: id, Feeder: feederAddr}) == nil)
	c.Check("revoked feeder refused", lib.ErrHas(update(within), "is not authorized to update exchange rate"))
	_, err = lib.Send(client, ctx, feeder, &xrtypes.MsgSetExchangeRateState{Signer: feederAddr, Id: id, State: false})
	c.Check("state change refused to an account other than the council", lib.ErrHas(err, "expected council account"), err)
	return c.Err()
}
