package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// feePaid returns the fee and fee payer the fee decorator reported.
func feePaid(evs lib.Events) (string, string) {
	for _, e := range evs.Of("tx") {
		if fee, ok := e["fee"]; ok {
			return fee, e["fee_payer"]
		}
	}
	return "", ""
}

// nfFirstBlockAt returns the first block whose time is at or after t, searching the blocks up to the latest.
func nfFirstBlockAt(ctx context.Context, client cosmosclient.Client, t time.Time) (int64, error) {
	hi, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return 0, err
	}
	lo := int64(1)
	for lo < hi {
		mid := (lo + hi) / 2
		b, err := client.RPC.Block(ctx, &mid)
		if err != nil {
			// a pruned block: search above it
			lo = mid + 1
			continue
		}
		if b.Block.Time.Before(t) {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, nil
}

// nfGasPriceFormula checks the network_gas_price_native of the current epoch [NET-FEE-1]: in epoch 0 the genesis
// computation, network_gas_price × rate / 10^rate_scale, when the genesis rate has not moved since; in a later epoch
// the price set by the boundary of the previous one, from network_gas_price and the rate at that boundary, clamped
// to half and twice the price of the ending epoch, and unchanged since.
func nfGasPriceFormula(ctx context.Context, client cosmosclient.Client, c *lib.Checks, gp *tdtypes.QueryGetNetworkGasPriceResponse) error {
	price := gp.NetworkGasPriceNative
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	fiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	rateAt := func(height int64) (*xrtypes.ExchangeRate, error) {
		r, err := xrtypes.NewQueryClient(client.Context()).GetExchangeRate(lib.QryAtHeight(ctx, height), &xrtypes.QueryGetExchangeRateRequest{
			BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: fiat, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom})
		if err != nil {
			return nil, err
		}
		return &r.ExchangeRate, nil
	}
	target := func(gasPrice math.LegacyDec, xr *xrtypes.ExchangeRate) math.LegacyDec {
		return gasPrice.MulInt(math.NewIntFromUint64(xr.Rate)).QuoInt(math.NewIntWithDecimal(1, int(xr.RateScale)))
	}
	start := gp.EpochEnds.Add(-params.EpochLength)
	if gp.Epoch == 0 {
		xr, err := rateAt(0)
		if err != nil {
			return err
		}
		if xr.Updated.After(start) {
			fmt.Printf("ℹ️  epoch 0, genesis rate updated %s: the genesis price formula is not checked\n", xr.Updated)
			return nil
		}
		want := target(gp.NetworkGasPrice, xr)
		c.Check("gas price in native denom is network_gas_price at the genesis exchange rate (epoch 0)", price.Equal(want), price, " != ", want)
		return nil
	}
	// The boundary of the previous epoch set the price: its block and close_epoch event.
	h, err := nfFirstBlockAt(ctx, client, start)
	if err != nil {
		return err
	}
	b, err := findBoundary(ctx, client, h-1, gp.Epoch-1)
	if err != nil || b.td == nil {
		fmt.Printf("ℹ️  epoch %d: the boundary block of epoch %d is not available (%v): the price formula is not checked\n", gp.Epoch, gp.Epoch-1, err)
		return nil
	}
	prev, err1 := tdtypes.NewQueryClient(client.Context()).GetNetworkGasPrice(lib.QryAtHeight(ctx, b.height-1), &tdtypes.QueryGetNetworkGasPriceRequest{})
	at, err2 := tdtypes.NewQueryClient(client.Context()).Params(lib.QryAtHeight(ctx, b.height), &tdtypes.QueryParamsRequest{})
	xr, err3 := rateAt(b.height)
	if err1 != nil || err2 != nil || err3 != nil {
		fmt.Printf("ℹ️  epoch %d: the state at the boundary block %d is pruned (%v %v %v): the price formula is not checked\n", gp.Epoch, b.height, err1, err2, err3)
		return nil
	}
	tgt := target(at.Params.NetworkGasPrice, xr)
	ending := prev.NetworkGasPriceNative
	want := math.LegacyMinDec(math.LegacyMaxDec(tgt, ending.QuoRoundUp(math.LegacyNewDec(2))), ending.MulInt64(2))
	c.Check(fmt.Sprintf("the boundary of epoch %d targets network_gas_price × rate / 10^rate_scale at that block", gp.Epoch-1),
		b.td[tdtypes.AttributeKeyGasPriceTarget] == tgt.String(), b.td, " target ", tgt)
	c.Check("the gas price of the epoch is that target, clamped to half and twice the ending price", price.Equal(want) &&
		b.td[tdtypes.AttributeKeyNetworkGasPriceNative] == want.String(), price, " ", b.td, " want ", want, " ending ", ending)
	return nil
}

// RunNetworkFeesJourney covers network fees: the required fee at the network gas price, paid by the
// signer, by a corporation through a delegate fee grant within the gas cap, and by a sponsor.
func RunNetworkFeesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	price := gp.NetworkGasPriceNative
	if err := nfGasPriceFormula(ctx, client, &c, gp); err != nil {
		return err
	}

	a, err := lib.NewCorporation(client, ctx, "nf_a")
	if err != nil {
		return err
	}
	expiration := lib.ChainNow(client, ctx).Add(24 * time.Hour)
	if err := lib.GrantDelegateAuthorizationWithFeegrantViaGroup(client, ctx, a.Admin, a.Member, a.Policy, a.DelegateAddr,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, sdk.NewCoins(sdk.NewInt64Coin("uvna", 10_000_000)), &expiration); err != nil {
		return err
	}
	dp, err := ditypes.NewQueryClient(client.Context()).Params(ctx, &ditypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	digestFee, err := lib.NativeCreationFee(client, ctx, dp.Params.DigestCreationFee)
	if err != nil {
		return err
	}
	n := 0
	digest := func() sdk.Msg {
		n++
		return &ditypes.MsgStoreDigest{Corporation: a.Policy, Signer: a.DelegateAddr, Digest: lib.Digest(fmt.Sprintf("nf-%d-%d", time.Now().UnixNano(), n)), VsId: a.VsID}
	}
	balances := func() (math.Int, math.Int) {
		return c.Balance(client, ctx, a.DelegateAddr), c.Balance(client, ctx, a.Policy)
	}

	// The signer pays exactly the required fee, never the declared excess.
	gas := uint64(300_000)
	required := lib.RequiredFee(price, gas)
	d0, p0 := balances()
	resp, err := lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: gas, Fee: lib.Uvna(required.AddRaw(1_000_000))}, digest())
	d1, p1 := balances()
	c.Check("self-paid transaction executes", err == nil && resp.Code == 0, err, resp)
	fee, payer := feePaid(lib.TxEvents(resp))
	c.Check("signer debited the required fee, not the declared excess", d0.Sub(d1).Equal(required), d0.Sub(d1), " != ", required)
	c.Check("fee event reports the required fee and the signer", fee == lib.Uvna(required).String() && payer == a.DelegateAddr, fee, " ", payer)
	c.Check("the whole fee goes to the distribution pool", transferred(lib.TxEvents(resp), a.DelegateAddr, distributionPool()).Equal(required),
		transferred(lib.TxEvents(resp), a.DelegateAddr, distributionPool()))
	c.Check("corporation pays only the digest creation fee of a self-paid transaction", p0.Sub(p1).Equal(digestFee), p0.Sub(p1), " != ", digestFee)

	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: gas, Fee: lib.Uvna(required.SubRaw(1))}, digest())
	d2, _ := balances()
	c.Check("fee below the required fee refused at admission", err == nil && lib.CodeIs(resp, sdkerrors.ErrInsufficientFee) && lib.ErrHas(fmt.Errorf("%s", resp.RawLog), "insufficient fee"), err, resp)
	c.Check("refused transaction pays nothing", d2.Equal(d1), d1, " -> ", d2)

	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: gas, Fee: lib.Uvna(required).Add(sdk.NewInt64Coin("uatom", 1))}, digest())
	c.Check("fee in another denom refused", err == nil && lib.CodeIs(resp, sdkerrors.ErrInvalidCoins) && lib.ErrHas(fmt.Errorf("%s", resp.RawLog), "paid in uvna only"), err, resp)

	failing := &ditypes.MsgStoreDigest{Corporation: a.Policy, Signer: a.DelegateAddr, Digest: lib.Digest("nf-failing"), VsId: a.VsID + 1_000_000}
	d0, _ = balances()
	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: gas, Fee: lib.Uvna(required)}, failing)
	d1, _ = balances()
	c.Check("transaction failing in execution is included", err == nil && lib.CodeIs(resp, vstypes.ErrVerifiableServiceNotFound) && resp.Height > 0, err, resp)
	c.Check("failed transaction still pays the required fee", d0.Sub(d1).Equal(required), d0.Sub(d1))

	// A fee-granted transaction is paid by the corporation, up to the gas cap of its messages.
	msg := digest()
	limit := lib.GasCap(gp, msg)
	c.Check("store digest has a gas cap", limit > 0, limit)
	capFee := lib.RequiredFee(price, limit)
	d0, p0 = balances()
	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: limit, Fee: lib.Uvna(capFee), Granter: a.Policy}, msg)
	d1, p1 = balances()
	c.Check("fee-granted transaction at the gas cap executes", err == nil && resp.Code == 0, err, resp)
	fee, payer = feePaid(lib.TxEvents(resp))
	c.Check("corporation pays the required fee of a fee-granted transaction", p0.Sub(p1).Equal(capFee.Add(digestFee)) && payer == a.Policy, p0.Sub(p1), " payer ", payer)
	c.Check("delegate pays nothing under the fee grant", d0.Equal(d1), d0, " -> ", d1)

	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: limit + 1, Fee: lib.Uvna(lib.RequiredFee(price, limit+1)), Granter: a.Policy}, digest())
	d2, p2 := balances()
	c.Check("fee-granted transaction above the gas cap refused", err == nil && lib.CodeIs(resp, sdkerrors.ErrInvalidGasLimit) && lib.ErrHas(fmt.Errorf("%s", resp.RawLog), "gas cap"), err, resp)
	c.Check("refused fee-granted transaction draws nothing", d2.Equal(d1) && p2.Equal(p1), d2, " ", p2)

	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: limit + 1, Fee: lib.Uvna(lib.RequiredFee(price, limit+1))}, digest())
	c.Check("self-paid transaction above the gas cap executes", err == nil && resp.Code == 0, err, resp)

	// A sponsor covering fees pays the fee-granted transactions of the sponsored corporation.
	s, err := lib.NewCorporation(client, ctx, "nf_s")
	if err != nil {
		return err
	}
	if err := s.Sponsor(client, ctx, a, &detypes.MsgGrantSponsorship{CoversFees: true, FeeSpendLimit: lib.Uvna(math.NewInt(10_000_000))}); err != nil {
		return err
	}
	s0 := c.Balance(client, ctx, s.Policy)
	d0, p0 = balances()
	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: limit, Fee: lib.Uvna(capFee), Granter: a.Policy}, digest())
	d1, p1 = balances()
	s1 := c.Balance(client, ctx, s.Policy)
	c.Check("sponsored fee-granted transaction executes", err == nil && resp.Code == 0, err, resp)
	_, payer = feePaid(lib.TxEvents(resp))
	c.Check("sponsor pays the required fee and the digest creation fee", s0.Sub(s1).Equal(capFee.Add(digestFee)) && payer == s.Policy, s0.Sub(s1), " payer ", payer)
	c.Check("sponsored corporation and delegate pay nothing", p0.Equal(p1) && d0.Equal(d1), p0, "->", p1, " ", d0, "->", d1)

	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: limit + 1, Fee: lib.Uvna(lib.RequiredFee(price, limit+1)), Granter: a.Policy}, digest())
	c.Check("sponsored transaction above the gas cap refused", err == nil && lib.CodeIs(resp, sdkerrors.ErrInvalidGasLimit) && lib.ErrHas(fmt.Errorf("%s", resp.RawLog), "gas cap"), err, resp)
	c.Check("sponsor not charged for the refused transaction", c.Balance(client, ctx, s.Policy).Equal(s1), s1)

	// A corporation pays only for its own messages, whatever the sponsor.
	foreign := &ditypes.MsgStoreDigest{Corporation: s.Policy, Signer: a.DelegateAddr, Digest: lib.Digest(fmt.Sprintf("nf-foreign-%d", time.Now().UnixNano())), VsId: s.VsID}
	d0, p0 = balances()
	s0 = c.Balance(client, ctx, s.Policy)
	for name, msgs := range map[string][]sdk.Msg{
		"a message of another corporation":    {foreign},
		"its own and another corporation's":   {digest(), foreign},
		"another corporation's group message": {&group.MsgSubmitProposal{GroupPolicyAddress: s.Policy, Proposers: []string{a.DelegateAddr}}},
	} {
		gas := lib.GasCap(gp, msgs...)
		resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: gas, Fee: lib.Uvna(lib.RequiredFee(price, gas)), Granter: a.Policy}, msgs...)
		c.Check("fee grant of a corporation refused for "+name, err == nil && lib.CodeIs(resp, detypes.ErrFeeMsgNotForCorporation), err, resp)
	}
	d1, p1 = balances()
	c.Check("refused fee-granted transactions charge nobody", d0.Equal(d1) && p0.Equal(p1) && s0.Equal(c.Balance(client, ctx, s.Policy)), d0, "->", d1, " ", p0, "->", p1)
	return c.Err()
}
