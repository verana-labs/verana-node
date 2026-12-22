package journeys

import (
	"context"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// RunExchangeRatesJourney covers exchange rates: creation and state by the council, feeder
// authorization, updates within the allowed deviation, Get Price and revocation.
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
	update := func(value uint64) error {
		_, err := lib.Send(client, ctx, feeder, &xrtypes.MsgUpdateExchangeRate{Signer: feederAddr, Id: id, Rate: value})
		return err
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
	c.Check("feeder updates within 10%", update(within) == nil && rate(id).Rate == within && rate(id).Updated.After(current.Updated), rate(id))
	c.Check("update beyond max_deviation_bps refused", lib.ErrHas(update(beyond), "max_deviation_bps") && rate(id).Rate == within)
	amount := math.NewInt(1_000_000)
	v, err := price(amount)
	expected := amount.Mul(math.NewIntFromUint64(within)).Quo(math.NewIntWithDecimal(1, int(current.RateScale)))
	c.Check("Get Price converts amount × rate / 10^rate_scale", err == nil && v == expected.String(), err, v, " != ", expected)

	c.Check("council revokes the feeder", lib.CouncilAct(client, ctx, "revoke feeder", &xrtypes.MsgRevokeExchangeRateAuthorization{Signer: council, XrId: id, Feeder: feederAddr}) == nil)
	c.Check("revoked feeder refused", lib.ErrHas(update(within), "is not authorized to update exchange rate"))
	_, err = lib.Send(client, ctx, feeder, &xrtypes.MsgSetExchangeRateState{Signer: feederAddr, Id: id, State: false})
	c.Check("state change refused to an account other than the council", lib.ErrHas(err, "expected council account"), err)
	return c.Err()
}
