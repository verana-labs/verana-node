package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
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

// RunNetworkFeesJourney covers network fees: the required fee at the network gas price, paid by the
// signer, by a corporation through a delegate fee grant within the gas cap, and by a sponsor.
func RunNetworkFeesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	price := gp.NetworkGasPriceNative
	currency, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	xr, err := xrtypes.NewQueryClient(client.Context()).GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: currency, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
	})
	if err != nil {
		return err
	}
	native := gp.NetworkGasPrice.MulInt(math.NewIntFromUint64(xr.ExchangeRate.Rate)).QuoInt(math.NewIntWithDecimal(1, int(xr.ExchangeRate.RateScale)))
	c.Check("gas price in native denom is network_gas_price at the genesis exchange rate", price.Equal(native), price, " != ", native)

	a, err := lib.NewCorporation(client, ctx, "nf_a")
	if err != nil {
		return err
	}
	expiration := time.Now().Add(24 * time.Hour)
	if err := lib.GrantDelegateAuthorizationWithFeegrantViaGroup(client, ctx, a.Admin, a.Member, a.Policy, a.DelegateAddr,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, sdk.NewCoins(sdk.NewInt64Coin("uvna", 10_000_000)), &expiration); err != nil {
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
	c.Check("corporation untouched by a self-paid fee", p0.Equal(p1), p0, " -> ", p1)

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
	c.Check("corporation pays the required fee of a fee-granted transaction", p0.Sub(p1).Equal(capFee) && payer == a.Policy, p0.Sub(p1), " payer ", payer)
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
	c.Check("sponsor pays the required fee", s0.Sub(s1).Equal(capFee) && payer == s.Policy, s0.Sub(s1), " payer ", payer)
	c.Check("sponsored corporation and delegate pay nothing", p0.Equal(p1) && d0.Equal(d1), p0, "->", p1, " ", d0, "->", d1)

	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: limit + 1, Fee: lib.Uvna(lib.RequiredFee(price, limit+1)), Granter: a.Policy}, digest())
	c.Check("sponsored transaction above the gas cap refused", err == nil && lib.CodeIs(resp, sdkerrors.ErrInvalidGasLimit) && lib.ErrHas(fmt.Errorf("%s", resp.RawLog), "gas cap"), err, resp)
	c.Check("sponsor not charged for the refused transaction", c.Balance(client, ctx, s.Policy).Equal(s1), s1)
	return c.Err()
}
