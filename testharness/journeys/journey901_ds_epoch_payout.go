package journeys

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/grpc"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/metadata"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// boundary is what the boundary block of an epoch reports.
type boundary struct {
	height     int64
	ds, td     map[string]string
	dsFirst    bool
	validators []validatorPayout
}

type validatorPayout struct {
	operator                      string
	signed, member, delay, payout math.Int
}

// findBoundary scans the blocks after from for the boundary block of epoch.
func findBoundary(ctx context.Context, client cosmosclient.Client, from int64, epoch uint64) (*boundary, error) {
	to, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return nil, err
	}
	for h := from + 1; h <= to; h++ {
		res, err := client.RPC.BlockResults(ctx, &h)
		if err != nil {
			return nil, err
		}
		b := &boundary{height: h}
		for _, e := range res.FinalizeBlockEvents {
			if e.Type != dstypes.EventTypeCloseEpoch && e.Type != dstypes.EventTypePayValidator {
				continue
			}
			attrs := eventAttrs(e)
			if attrs["epoch"] != strconv.FormatUint(epoch, 10) {
				continue
			}
			switch {
			case e.Type == dstypes.EventTypePayValidator:
				b.validators = append(b.validators, validatorPayoutOf(attrs))
			case attrs["module"] == dstypes.ModuleName:
				b.ds, b.dsFirst = attrs, b.td == nil
			case attrs["module"] == tdtypes.ModuleName:
				b.td = attrs
			}
		}
		if b.ds != nil || b.td != nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("no boundary block for epoch %d after height %d", epoch, from)
}

func eventAttrs(e abci.Event) map[string]string {
	m := map[string]string{}
	for _, a := range e.Attributes {
		m[a.Key] = strings.Trim(a.Value, `"`)
	}
	return m
}

// validatorPayoutOf reads a pay_validator event.
func validatorPayoutOf(attrs map[string]string) validatorPayout {
	num := func(key string) math.Int {
		n, ok := math.NewIntFromString(attrs[key])
		if !ok {
			return math.NewInt(-1)
		}
		return n
	}
	return validatorPayout{operator: attrs[dstypes.AttributeKeyValidator], signed: num(dstypes.AttributeKeySignedBlocks),
		member: num(dstypes.AttributeKeyMemberBlocks), delay: num(dstypes.AttributeKeySeatDelayBlocks), payout: num(dstypes.AttributeKeyValidatorPayout)}
}

// expectedValidatorPayout is the node budget pro-rated to the blocks of membership and docked by uptime (DIST-1),
// measured over the member blocks a last commit could carry.
func expectedValidatorPayout(budget math.Int, v validatorPayout, epochBlocks int64, p dstypes.Params) math.Int {
	measured := v.member.Sub(v.delay)
	if !measured.IsPositive() {
		return math.ZeroInt()
	}
	ratio := math.LegacyNewDecFromInt(v.signed).QuoTruncate(math.LegacyNewDecFromInt(measured))
	factor := math.LegacyOneDec()
	switch {
	case ratio.LT(p.ValidatorMinUptime):
		return math.ZeroInt()
	case ratio.LT(p.ValidatorTargetUptime):
		factor = ratio.Sub(p.ValidatorMinUptime).QuoTruncate(p.ValidatorTargetUptime.Sub(p.ValidatorMinUptime))
	}
	return math.LegacyNewDecFromInt(budget.Mul(v.member)).QuoTruncate(math.LegacyNewDec(epochBlocks)).MulTruncate(factor).TruncateInt()
}

// RunDsEpochPayoutJourney covers the boundary block of an epoch: the distribution pool pays the
// validator, council and foundation budgets in that order and burns the residual, then the trust
// unit index declines by tu_decay_rate.
func RunDsEpochPayoutJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureRegistrationDeposit(client, ctx); err != nil {
		return err
	}
	start, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return err
	}
	from := start
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	if now, err := lib.BlockTime(client, ctx); err != nil || gp.EpochEnds.Sub(now) > 10*time.Minute {
		return fmt.Errorf("epoch %d ends at %s: run the chain with a short EPOCH_LENGTH (%v)", gp.Epoch, gp.EpochEnds, err)
	}
	_, foundation, err := lib.Account(client, ctx, "ds_foundation")
	if err != nil {
		return err
	}
	params := dstypes.DefaultParams()
	params.ValidatorNodeBudget, params.CouncilBudget, params.FoundationBudget = math.LegacyNewDec(1), math.LegacyNewDec(2), math.LegacyNewDec(3)
	params.FoundationAccount = foundation
	council := lib.CouncilAuthority()
	if err := lib.CouncilAct(client, ctx, "set the distribution budgets", &dstypes.MsgUpdateParams{Signer: council, Params: params, Keys: lib.DsParamKeys}); err != nil {
		return err
	}
	currency, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	var budgets [3]math.Int
	for i, b := range []math.LegacyDec{params.ValidatorNodeBudget, params.CouncilBudget, params.FoundationBudget} {
		if budgets[i], err = lib.NativePrice(client, ctx, cstypes.PricingAssetType_FIAT, currency, b.TruncateInt()); err != nil {
			return err
		}
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil || !deposit.IsPositive() {
		return fmt.Errorf("registration deposit %s: %v", deposit, err)
	}
	feeder, err := lib.NewCorporation(client, ctx, "ds_feeder", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}

	// Start at the beginning of an epoch, then fund the pool within that epoch with registration deposits.
	pool := sdk.MustBech32ifyAddressBytes(lib.GetAddressPrefix(), authtypes.NewModuleAddress(dstypes.ModuleName))
	total := budgets[0].Add(budgets[1]).Add(budgets[2])
	for attempt := 0; ; attempt++ {
		if attempt == 3 {
			return fmt.Errorf("could not fund the pool within one epoch")
		}
		if err := lib.WaitForBlockTime(client, ctx, gp.EpochEnds); err != nil {
			return err
		}
		if gp, err = lib.NetworkGasPrice(client, ctx); err != nil {
			return err
		}
		if from, err = client.LatestBlockHeight(ctx); err != nil {
			return err
		}
		for n := total.Quo(deposit).Int64() + 1; n > 0; n-- {
			if _, err := feeder.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{}); err != nil {
				return err
			}
		}
		now, err := lib.NetworkGasPrice(client, ctx)
		if err != nil {
			return err
		}
		if now.Epoch == gp.Epoch {
			break
		}
	}
	fmt.Printf("waiting for the end of epoch %d at %s\n", gp.Epoch, gp.EpochEnds)
	if err := lib.WaitForBlockTime(client, ctx, gp.EpochEnds); err != nil {
		return err
	}
	b, err := findBoundary(ctx, client, from, gp.Epoch)
	if err != nil {
		return err
	}
	previous, err := findBoundary(ctx, client, start, gp.Epoch-1)
	if err != nil {
		return err
	}
	if !c.Check("boundary block pays out the closed epoch", b.ds != nil && b.ds["skipped"] == "false" && len(b.validators) > 0, b.ds) {
		return c.Err()
	}
	c.Check("the distribution event precedes the trust unit index event in the boundary block", b.td != nil && b.dsFirst, b.td)

	height := b.height
	delta := func(addr string) math.Int {
		return c.Balance(client, ctx, addr, height).Sub(c.Balance(client, ctx, addr, height-1))
	}
	before, after := c.Balance(client, ctx, pool, height-1), c.Balance(client, ctx, pool, height)
	c.Check("pool covers the budgets", before.GTE(total), before, " < ", total)
	epochBlocks, err := strconv.ParseInt(b.ds[dstypes.AttributeKeyEpochBlocks], 10, 64)
	if err != nil {
		return err
	}
	// The boundary block counts in the epoch it opens: the epoch runs from its first boundary block to the block before the next.
	c.Check("epoch blocks are the blocks between the two boundaries", epochBlocks == b.height-previous.height, epochBlocks, " != ", b.height-previous.height)
	paid := math.ZeroInt()
	for _, v := range b.validators {
		c.Check("validator "+v.operator+" was a member for every block of the epoch", v.member.Equal(math.NewInt(epochBlocks)), v.member)
		if len(b.validators) == 1 {
			c.Check("the only validator signed every block of the epoch", v.signed.Equal(v.member), v.signed, " of ", v.member)
		}
		expected := expectedValidatorPayout(budgets[0], v, epochBlocks, params)
		c.Check("validator "+v.operator+" receives its budget pro-rated and docked by uptime", v.payout.Equal(expected), v.payout, " != ", expected)
		c.Check("validator "+v.operator+" credited", delta(v.operator).Equal(v.payout), delta(v.operator))
		paid = paid.Add(v.payout)
	}
	amount := func(key string) math.Int {
		v, ok := math.NewIntFromString(b.ds[key])
		if !ok {
			return math.NewInt(-1)
		}
		return v
	}
	councilPaid, foundationPaid, burned := amount(dstypes.AttributeKeyCouncilPayout), amount(dstypes.AttributeKeyFoundationPayout), amount(dstypes.AttributeKeyBurned)
	c.Check("council receives its budget at Get Price", councilPaid.Equal(budgets[1]), councilPaid, " != ", budgets[1])
	c.Check("foundation receives its budget at Get Price", foundationPaid.Equal(budgets[2]), foundationPaid, " != ", budgets[2])
	c.Check("council account credited", delta(council).Equal(councilPaid), delta(council))
	c.Check("foundation account credited", delta(foundation).Equal(foundationPaid), delta(foundation))
	c.Check("residual burned, pool emptied", burned.IsPositive() && after.IsZero(), burned, " pool ", after)
	c.Check("no payment nor the burn failed", b.ds[dstypes.AttributeKeyCouncilPayoutError] == "" && b.ds[dstypes.AttributeKeyFoundationPayoutError] == "" &&
		b.ds[dstypes.AttributeKeyBurnError] == "" && b.td[tdtypes.AttributeKeyPayoutError] == "", b.ds, b.td)
	block, err := client.RPC.Block(ctx, &height)
	if err != nil {
		return err
	}
	if len(block.Block.Txs) == 0 {
		c.Check("payouts and burn account for the whole pool", paid.Add(councilPaid).Add(foundationPaid).Add(burned).Equal(before), before)
	}

	// Step 3 of the boundary: tu_peg_value × (1 - tu_decay_rate) at the ledger precision.
	tdAt := metadata.AppendToOutgoingContext(ctx, grpc.GRPCBlockHeightHeader, strconv.FormatInt(height-1, 10))
	tdParams, err := tdtypes.NewQueryClient(client.Context()).Params(tdAt, &tdtypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	peg0, err0 := math.LegacyNewDecFromStr(previous.td[tdtypes.AttributeKeyTuPegValue])
	peg1, err1 := math.LegacyNewDecFromStr(b.td[tdtypes.AttributeKeyTuPegValue])
	c.Check("trust unit peg declines by tu_decay_rate over the epoch", err0 == nil && err1 == nil &&
		peg1.Equal(peg0.MulTruncate(math.LegacyOneDec().Sub(tdParams.Params.TuDecayRate))), peg0, " -> ", peg1, " rate ", tdParams.Params.TuDecayRate)
	return c.Err()
}
