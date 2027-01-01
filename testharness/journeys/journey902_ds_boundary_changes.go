package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 902, Area: "ds", Name: "Epoch boundaries: pending tu_decay_rate applied, network gas price recomputed within its clamp", Run: RunDsBoundaryChangesJourney,
		Needs: []string{"council", "short-epoch"}})
}

// nextEpoch waits for the end of the current epoch and returns a client paying the new gas price, the gas price
// of the new epoch and the height before the wait.
func nextEpoch(ctx context.Context, client cosmosclient.Client) (cosmosclient.Client, *tdtypes.QueryGetNetworkGasPriceResponse, int64, error) {
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return client, nil, 0, err
	}
	from, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return client, nil, 0, err
	}
	fmt.Printf("waiting for the end of epoch %d at %s\n", gp.Epoch, gp.EpochEnds)
	if err := lib.WaitForBlockTime(client, ctx, gp.EpochEnds.Add(2*time.Second)); err != nil {
		return client, nil, 0, err
	}
	if client, err = lib.NewClient(ctx, lib.DefaultConfig()); err != nil {
		return client, nil, 0, err
	}
	next, err := lib.NetworkGasPrice(client, ctx)
	return client, next, from, err
}

// genesisRate returns rate and rate_scale of the genesis exchange rate.
func genesisRate(ctx context.Context, client cosmosclient.Client) (uint64, uint32, error) {
	fiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return 0, 0, err
	}
	r, err := xrtypes.NewQueryClient(client.Context()).GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT,
		BaseAsset: fiat, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna"})
	if err != nil {
		return 0, 0, err
	}
	return r.ExchangeRate.Rate, r.ExchangeRate.RateScale, nil
}

// RunDsBoundaryChangesJourney covers steps (3) to (5) of the epoch boundary: a tu_decay_rate stored as pending by
// Update Module Parameters is applied at the next boundary and first used by the decline that follows; a new
// network_gas_price changes nothing within the epoch and moves network_gas_price_native at the next boundary, by at
// most twice and at least half the ending value.
func RunDsBoundaryChangesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	council := lib.CouncilAuthority()
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	if now, err := lib.BlockTime(client, ctx); err != nil || gp.EpochEnds.Sub(now) > 10*time.Minute {
		return fmt.Errorf("epoch %d ends at %s: run the chain with a short EPOCH_LENGTH (%v)", gp.Epoch, gp.EpochEnds, err)
	}
	tdQ := func(client cosmosclient.Client) tdtypes.QueryClient { return tdtypes.NewQueryClient(client.Context()) }
	r, err := tdQ(client).Params(ctx, &tdtypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	if r.PendingTuDecayRate != nil {
		return fmt.Errorf("a tu_decay_rate of %s is already pending", r.PendingTuDecayRate)
	}
	orig := tdParamsCopy(r.Params)
	r0, g0 := orig.TuDecayRate, orig.NetworkGasPrice
	r1 := r0.MulInt64(2)
	if r1.IsZero() || r1.GT(tdtypes.MaxTuDecayRate) {
		r1 = math.LegacyMustNewDecFromStr("0.002")
	}
	rate, scale, err := genesisRate(ctx, client)
	if err != nil {
		return err
	}
	target := func(price math.LegacyDec) math.LegacyDec {
		return price.MulInt(math.NewIntFromUint64(rate)).QuoInt(math.NewIntWithDecimal(1, int(scale)))
	}

	// restoreParams puts back orig, with the rate in force and orig's rate pending: the gas price returns to the
	// former one within a boundary or two, which the client's margin covers.
	restored := false
	restoreParams := func(ctx context.Context, client cosmosclient.Client) (lib.NetCouncilResult, error) {
		res, err := lib.NetCouncil(client, ctx, "restore the trust deposit parameters", &tdtypes.MsgUpdateParams{Signer: council, Params: orig,
			Keys: []string{"trust_deposit_rate", "network_gas_price", tdtypes.ParamTuDecayRate}})
		restored = err == nil && res.OK()
		return res, err
	}
	defer func() {
		if restored {
			return
		}
		rctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if res, err := restoreParams(rctx, client); err != nil || !res.OK() {
			fmt.Printf("❌ restore the trust deposit parameters: %v %s\n", err, res.Logs)
		}
	}()

	// Epoch n starts: the council triples network_gas_price and stores a pending tu_decay_rate.
	client, gp, from, err := nextEpoch(ctx, client)
	if err != nil {
		return err
	}
	n := gp.Epoch
	start, err := findBoundary(ctx, client, from, n-1)
	if err != nil {
		return err
	}
	native0 := gp.NetworkGasPriceNative
	up := tdParamsCopy(orig)
	up.NetworkGasPrice = g0.MulInt64(3)
	up.TuDecayRate = r1
	res, err := lib.NetCouncil(client, ctx, "triple the gas price, pending decay rate", &tdtypes.MsgUpdateParams{Signer: council, Params: up,
		Keys: []string{"network_gas_price", tdtypes.ParamTuDecayRate}})
	if err != nil {
		return err
	}
	if !c.Check("the council changes network_gas_price and stores a pending tu_decay_rate", res.OK(), res.Logs) {
		return c.Err()
	}
	within, err := lib.NetworkGasPrice(client, ctx)
	c.Check("network_gas_price_native unchanged within the epoch", err == nil && within.Epoch == n && within.NetworkGasPriceNative.Equal(native0) &&
		within.NetworkGasPrice.Equal(up.NetworkGasPrice), err, within)
	// A later update of another parameter, voted now and executed after the boundary applies the pending rate.
	other := tdParamsCopy(orig)
	other.TrustDepositRate = orig.TrustDepositRate.Add(math.LegacyMustNewDecFromStr("0.01"))
	if other.TrustDepositRate.GT(math.LegacyOneDec()) {
		other.TrustDepositRate = orig.TrustDepositRate.Sub(math.LegacyMustNewDecFromStr("0.01"))
	}
	late, err := lib.NetCouncilSubmit(client, ctx, "change trust_deposit_rate", &tdtypes.MsgUpdateParams{Signer: council, Params: other, Keys: []string{"trust_deposit_rate"}})
	if err != nil {
		return err
	}

	// Boundary n: decline at the old rate, the pending rate applied, the gas price doubled at most.
	client, gp, from, err = nextEpoch(ctx, client)
	if err != nil {
		return err
	}
	b, err := findBoundary(ctx, client, from, n)
	if err != nil {
		return err
	}
	if !c.Check("the boundary of epoch n closes it in the trust deposit module", b.td != nil, b) {
		return c.Err()
	}
	peg0, peg1 := decAttr(start.td, tdtypes.AttributeKeyTuPegValue), decAttr(b.td, tdtypes.AttributeKeyTuPegValue)
	c.Check("the decline of epoch n uses the rate in force during it", !peg0.IsNil() && !peg1.IsNil() && peg1.Equal(peg0.MulTruncate(math.LegacyOneDec().Sub(r0))) &&
		b.td[tdtypes.AttributeKeyTuDecayRate] == r0.String(), peg0, " -> ", peg1, " ", b.td)
	c.Check("the pending rate is applied after the decline", b.td[tdtypes.AttributeKeyAppliedTuDecayRate] == r1.String(), b.td)
	want := math.LegacyMinDec(target(up.NetworkGasPrice), native0.MulInt64(2))
	c.Check("the next gas price is the new target clamped to twice the ending one", b.td[tdtypes.AttributeKeyNetworkGasPriceNative] == want.String() &&
		b.td[tdtypes.AttributeKeyGasPriceTarget] == target(up.NetworkGasPrice).String() && gp.NetworkGasPriceNative.Equal(want) && gp.Epoch == n+1, b.td, gp)
	p1, err := tdQ(client).Params(ctx, &tdtypes.QueryParamsRequest{})
	c.Check("the applied rate is in force, none pending", err == nil && p1.Params.TuDecayRate.Equal(r1) && p1.PendingTuDecayRate == nil, err, p1)
	if late.ID > 0 {
		res, err = lib.NetCouncilExec(client, ctx, late.ID)
		if err != nil {
			return err
		}
		p2, err := tdQ(client).Params(ctx, &tdtypes.QueryParamsRequest{})
		c.Check("an update of trust_deposit_rate alone applies after the pending tu_decay_rate became the rate in force", res.OK() && err == nil &&
			p2.Params.TrustDepositRate.Equal(other.TrustDepositRate) && p2.Params.TuDecayRate.Equal(r1) && p2.Params.NetworkGasPrice.Equal(up.NetworkGasPrice), res.Logs, err, p2)
	}

	// Epoch n+1: the council cuts network_gas_price to a sixth and restores the decay rate as pending.
	down := tdParamsCopy(orig)
	down.NetworkGasPrice = g0.QuoInt64(6)
	res, err = lib.NetCouncil(client, ctx, "cut the gas price, restore the decay rate", &tdtypes.MsgUpdateParams{Signer: council, Params: down,
		Keys: []string{"network_gas_price", tdtypes.ParamTuDecayRate}})
	if err != nil {
		return err
	}
	c.Check("the council cuts network_gas_price", res.OK(), res.Logs)
	native1 := gp.NetworkGasPriceNative
	client, gp, from, err = nextEpoch(ctx, client)
	if err != nil {
		return err
	}
	b2, err := findBoundary(ctx, client, from, n+1)
	if err != nil {
		return err
	}
	peg2 := decAttr(b2.td, tdtypes.AttributeKeyTuPegValue)
	c.Check("the decline of epoch n+1 uses the rate applied at the previous boundary", !peg2.IsNil() && peg2.Equal(peg1.MulTruncate(math.LegacyOneDec().Sub(r1))) &&
		b2.td[tdtypes.AttributeKeyTuDecayRate] == r1.String() && b2.td[tdtypes.AttributeKeyAppliedTuDecayRate] == r0.String(), peg1, " -> ", peg2, " ", b2.td)
	want = math.LegacyMaxDec(target(down.NetworkGasPrice), native1.QuoRoundUp(math.LegacyNewDec(2)))
	c.Check("the next gas price is the new target clamped to half the ending one", b2.td[tdtypes.AttributeKeyNetworkGasPriceNative] == want.String() &&
		b2.td[tdtypes.AttributeKeyGasPriceTarget] == target(down.NetworkGasPrice).String() && gp.NetworkGasPriceNative.Equal(want), b2.td, gp)

	// Restore network_gas_price: its target is the price in force, which then stays.
	res, err = restoreParams(ctx, client)
	if err != nil {
		return err
	}
	final, err := tdQ(client).Params(ctx, &tdtypes.QueryParamsRequest{})
	c.Check("the council restores the parameters", res.OK() && err == nil && final.Params.Equal(orig) && final.PendingTuDecayRate == nil, res.Logs, err, final)
	c.Check("the restored network_gas_price targets the price in force", target(orig.NetworkGasPrice).Equal(gp.NetworkGasPriceNative), target(orig.NetworkGasPrice), " vs ", gp.NetworkGasPriceNative)
	return c.Err()
}
