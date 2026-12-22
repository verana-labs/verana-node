package journeys

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 904, Area: "ds", Name: "Distribution pool short of the budgets: paid in order, nothing burned", Run: RunDsPoolShortJourney,
		Needs: []string{"council", "short-epoch"}})
}

// RunDsPoolShortJourney covers the bootstrap rule of DIST-1: when the pool cannot cover the budgets, the available
// balance is paid in order, validators first, then the council, and nothing is left to the foundation or burned.
func RunDsPoolShortJourney(ctx context.Context, client cosmosclient.Client) error {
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
	orig, err := lib.NetDsParams(client, ctx)
	if err != nil {
		return err
	}
	_, foundation, err := lib.Account(client, ctx, lib.Unique("ds_short_foundation"))
	if err != nil {
		return err
	}
	fiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	feeder, err := lib.NewCorporation(client, ctx, "ds_short_feeder", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	// A council budget no pool of a test chain covers.
	short := orig
	short.ValidatorNodeBudget, short.CouncilBudget, short.FoundationBudget = math.LegacyNewDec(1), math.LegacyNewDec(1_000_000_000), math.LegacyNewDec(3)
	short.FoundationAccount = foundation
	client, gp, from, err := nextEpoch(ctx, client)
	if err != nil {
		return err
	}
	n := gp.Epoch
	res, err := lib.NetCouncil(client, ctx, "budgets above the pool", &dstypes.MsgUpdateParams{Signer: council, Params: short, Keys: lib.DsParamKeys})
	if err != nil {
		return err
	}
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if _, err := lib.NetCouncil(client, ctx, "restore the distribution parameters", &dstypes.MsgUpdateParams{Signer: council, Params: orig, Keys: lib.DsParamKeys}); err != nil {
			fmt.Println("restore the distribution parameters:", err)
		}
	}()
	if !c.Check("the council sets a council budget above the pool", res.OK(), res.Logs) {
		return c.Err()
	}
	// a registration deposit lets the pool cover the validators' budget
	if _, err := feeder.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{}); err != nil {
		return err
	}
	nodeBudget, err := lib.NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, fiat, math.NewInt(1))
	if err != nil {
		return err
	}
	councilBudget, err := lib.NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, fiat, math.NewInt(1_000_000_000))
	if err != nil {
		return err
	}
	client, _, from, err = nextEpoch(ctx, client)
	if err != nil {
		return err
	}
	b, err := findBoundary(ctx, client, from, n)
	if err != nil {
		return err
	}
	if !c.Check("the boundary pays out", b.ds != nil && b.ds[dstypes.AttributeKeySkipped] == "false" && len(b.validators) > 0, b.ds) {
		return c.Err()
	}
	pool := distributionPool()
	before, after := c.Balance(client, ctx, pool, b.height-1), c.Balance(client, ctx, pool, b.height)
	epochBlocks, err := strconv.ParseInt(b.ds[dstypes.AttributeKeyEpochBlocks], 10, 64)
	if err != nil {
		return err
	}
	dues := math.ZeroInt()
	for _, v := range b.validators {
		dues = dues.Add(expectedValidatorPayout(nodeBudget, v, epochBlocks, short))
	}
	c.Check("the pool covers the validators' budgets", before.GTE(dues), before, " < ", dues)
	validators := math.ZeroInt()
	for _, v := range b.validators {
		expected := expectedValidatorPayout(nodeBudget, v, epochBlocks, short)
		c.Check("validator "+v.operator+" paid first, its full budget", v.payout.Equal(expected), v.payout, " != ", expected)
		validators = validators.Add(v.payout)
	}
	councilPaid, foundationPaid := intAttr(lib.Event(b.ds), dstypes.AttributeKeyCouncilPayout), intAttr(lib.Event(b.ds), dstypes.AttributeKeyFoundationPayout)
	c.Check("the budgets exceed the pool", councilBudget.Add(validators).GT(before), councilBudget, " pool ", before)
	block, err := client.RPC.Block(ctx, &b.height)
	if err != nil {
		return err
	}
	if len(block.Block.Txs) == 0 {
		c.Check("the council receives the rest of the pool", councilPaid.Equal(before.Sub(validators)), councilPaid, " pool ", before, " validators ", validators)
	} else {
		c.Check("the council receives the rest of the pool", councilPaid.IsPositive() && councilPaid.LT(councilBudget), councilPaid)
	}
	c.Check("nothing is left for the foundation", foundationPaid.IsZero() && b.ds[dstypes.AttributeKeyFoundationPayoutError] == "", b.ds)
	c.Check("nothing is burned and the pool is empty", intAttr(lib.Event(b.ds), dstypes.AttributeKeyBurned).IsZero() && after.IsZero(), b.ds, " pool ", after)
	return c.Err()
}
