package journeys

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 903, Area: "ds", Name: "Disabled genesis exchange rate: payout skipped and not paid later, index declines, fees continue, repayment halts",
		Run: RunDsRateDisabledJourney, Needs: []string{"council", "short-epoch", "local"}})
}

// RunDsRateDisabledJourney covers the boundary of an epoch without a valid exchange rate: the payout is skipped and
// the pool carried over, the trust unit index still declines, network_gas_price_native is recomputed from the last
// stored rate, transactions keep paying their fee, while Get Price, fiat-priced deposits and Repay Slash halt.
// The next boundary pays one epoch's budgets.
func RunDsRateDisabledJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureRegistrationDeposit(client, ctx); err != nil {
		return err
	}
	council := lib.CouncilAuthority()
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	if now, err := lib.BlockTime(client, ctx); err != nil || gp.EpochEnds.Sub(now) > 10*time.Minute {
		return fmt.Errorf("epoch %d ends at %s: run the chain with a short EPOCH_LENGTH (%v)", gp.Epoch, gp.EpochEnds, err)
	}
	fiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	xrQ := xrtypes.NewQueryClient(client.Context())
	genesis, err := xrQ.GetExchangeRate(ctx, &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: fiat,
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna"})
	if err != nil {
		return err
	}
	if !genesis.ExchangeRate.State {
		return fmt.Errorf("the genesis exchange rate is disabled")
	}
	xrID := genesis.ExchangeRate.Id

	// Budgets the pool can cover, a corporation with a network debt, one that registers services.
	orig, err := lib.NetDsParams(client, ctx)
	if err != nil {
		return err
	}
	_, foundation, err := lib.Account(client, ctx, lib.Unique("ds_foundation"))
	if err != nil {
		return err
	}
	budgets := orig
	budgets.ValidatorNodeBudget, budgets.CouncilBudget, budgets.FoundationBudget = math.LegacyNewDec(1), math.LegacyNewDec(2), math.LegacyNewDec(3)
	budgets.FoundationAccount = foundation
	y, err := issuerWithTrustUnits(ctx, client, "ds_y", detypes.MsgType_MSG_TYPE_REPAY_SLASH)
	if err != nil {
		return err
	}
	z, err := lib.NewCorporation(client, ctx, "ds_z", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	payer, payerAddr, err := lib.Account(client, ctx, lib.Unique("ds_payer"))
	if err != nil {
		return err
	}
	res, err := lib.NetCouncil(client, ctx, "budgets and a slash", &dstypes.MsgUpdateParams{Signer: council, Params: budgets, Keys: lib.DsParamKeys},
		&tdtypes.MsgSlashTrustDeposit{Signer: council, CorporationId: y.ID, Percent: math.LegacyMustNewDecFromStr("0.5")})
	if err != nil {
		return err
	}
	if !c.Check("the council sets the budgets and slashes a corporation", res.OK(), res.Logs) {
		return c.Err()
	}
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if _, err := lib.NetCouncil(client, ctx, "restore the distribution parameters", &dstypes.MsgUpdateParams{Signer: council, Params: orig, Keys: lib.DsParamKeys}); err != nil {
			fmt.Println("restore the distribution parameters:", err)
		}
	}()

	// A fresh epoch starts, then the council disables the genesis rate.
	client, gp, from, err := nextEpoch(ctx, client)
	if err != nil {
		return err
	}
	n := gp.Epoch
	start, err := findBoundary(ctx, client, from, n-1)
	if err != nil {
		return err
	}
	native := gp.NetworkGasPriceNative
	res, err = lib.NetCouncil(client, ctx, "disable the genesis exchange rate", &xrtypes.MsgSetExchangeRateState{Signer: council, Id: xrID, State: false})
	if err != nil {
		return err
	}
	if !c.Check("the council disables the genesis exchange rate", res.OK(), res.Logs) {
		return c.Err()
	}
	enabled := false
	enable := func() error {
		if enabled {
			return nil
		}
		res, err := lib.NetCouncil(client, ctx, "enable the genesis exchange rate", &xrtypes.MsgSetExchangeRateState{Signer: council, Id: xrID, State: true})
		if err == nil && !res.OK() {
			err = fmt.Errorf("enable the genesis exchange rate: %s", res.Logs)
		}
		enabled = err == nil
		return err
	}
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if err := enable(); err != nil {
			fmt.Println(err)
		}
	}()

	_, err = lib.NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, fiat, math.NewInt(100))
	c.Check("Get Price into the native denom refused", lib.ErrIs(err, xrtypes.ErrExchangeRateNotActive), err)
	_, err = z.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("a fiat-priced registration deposit halts", lib.ErrIs(err, xrtypes.ErrExchangeRateNotActive), err)
	_, err = y.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: y.Policy, Signer: y.DelegateAddr})
	c.Check("Repay Slash halts without a valid rate", lib.ErrIs(err, xrtypes.ErrExchangeRateNotActive), err)
	gas := uint64(200_000)
	fee := lib.RequiredFee(native, gas)
	b0 := c.Balance(client, ctx, payerAddr)
	resp, err := lib.BroadcastWithFee(client, ctx, payer, lib.TxFee{Gas: gas, Fee: lib.Uvna(fee)},
		&banktypes.MsgSend{FromAddress: payerAddr, ToAddress: lib.PlatformFaucetAddress(client), Amount: lib.Uvna(math.NewInt(1))})
	c.Check("transactions keep paying the required fee at the stored gas price", err == nil && resp.Code == 0 &&
		b0.Sub(c.Balance(client, ctx, payerAddr)).Equal(fee.AddRaw(1)), err, resp)

	// Boundary n: no payout, the pool carried over, the index declines, the gas price from the last stored rate.
	client, gp, from, err = nextEpoch(ctx, client)
	if err != nil {
		return err
	}
	b, err := findBoundary(ctx, client, from, n)
	if err != nil {
		return err
	}
	pool := distributionPool()
	c.Check("the payout of the epoch is skipped", b.ds != nil && b.ds[dstypes.AttributeKeySkipped] == "true" && len(b.validators) == 0 &&
		b.ds[dstypes.AttributeKeyBurned] == "", b.ds)
	poolBefore, poolAfter := c.Balance(client, ctx, pool, b.height-1), c.Balance(client, ctx, pool, b.height)
	c.Check("the pool carries over", poolAfter.GTE(poolBefore) && poolBefore.IsPositive(), poolBefore, " -> ", poolAfter)
	p, err := tdtypes.NewQueryClient(client.Context()).Params(ctx, &tdtypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	peg0, peg1 := decAttr(start.td, tdtypes.AttributeKeyTuPegValue), decAttr(b.td, tdtypes.AttributeKeyTuPegValue)
	c.Check("the trust unit index declines all the same", !peg0.IsNil() && !peg1.IsNil() && peg1.Equal(peg0.MulTruncate(math.LegacyOneDec().Sub(p.Params.TuDecayRate))), peg0, " -> ", peg1)
	c.Check("network_gas_price_native recomputed from the last stored rate", b.td[tdtypes.AttributeKeyGasPriceError] == "" &&
		b.td[tdtypes.AttributeKeyNetworkGasPriceNative] == native.String() && gp.NetworkGasPriceNative.Equal(native), b.td, gp)

	// Enabled again: repayment and registrations resume.
	if err := enable(); err != nil {
		return err
	}
	_, err = y.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: y.Policy, Signer: y.DelegateAddr})
	c.Check("Repay Slash resumes with the rate", err == nil, err)
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	total, err := lib.NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, fiat, math.NewInt(6))
	if err != nil {
		return err
	}
	for k := total.Quo(deposit).Int64() + 1; k > 0; k-- {
		if _, err := z.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{}); err != nil {
			c.Check("registrations resume with the rate", false, err)
			break
		}
	}

	// Boundary n+1 pays one epoch's budgets: those of the skipped epoch are not paid later.
	client, gp, from, err = nextEpoch(ctx, client)
	if err != nil {
		return err
	}
	b2, err := findBoundary(ctx, client, from, n+1)
	if err != nil {
		return err
	}
	councilBudget, err := lib.NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, fiat, math.NewInt(2))
	if err != nil {
		return err
	}
	foundationBudget, err := lib.NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, fiat, math.NewInt(3))
	if err != nil {
		return err
	}
	c.Check("the next boundary pays out", b2.ds != nil && b2.ds[dstypes.AttributeKeySkipped] == "false", b2.ds)
	before := c.Balance(client, ctx, pool, b2.height-1)
	if before.GTE(total) {
		c.Check("the council receives one epoch's budget", b2.ds[dstypes.AttributeKeyCouncilPayout] == councilBudget.String(), b2.ds, " budget ", councilBudget)
		c.Check("the foundation receives one epoch's budget", b2.ds[dstypes.AttributeKeyFoundationPayout] == foundationBudget.String(), b2.ds, " budget ", foundationBudget)
	} else {
		fmt.Printf("pool %s below the budgets %s: payout amounts not checked\n", before, total)
	}
	epochBlocks, _ := strconv.ParseInt(b2.ds[dstypes.AttributeKeyEpochBlocks], 10, 64)
	c.Check("the epoch paid is the one that just closed", epochBlocks == b2.height-b.height, epochBlocks, " blocks, boundaries ", b.height, " ", b2.height)
	return c.Err()
}
