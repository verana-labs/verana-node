package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 802, Area: "net", Name: "Network fees: gas caps of plain fee allowances, summed per message, changed by the council", Run: RunNetFeeCapsJourney, Needs: []string{"council"}})
}

// createCorporationMsg is a Create Corporation of a one-member group signed by signer.
func createCorporationMsg(ctx context.Context, client cosmosclient.Client, signer string) (*cotypes.MsgCreateCorporation, error) {
	gf, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return nil, err
	}
	policy, err := codectypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
	if err != nil {
		return nil, err
	}
	return &cotypes.MsgCreateCorporation{Signer: signer, Members: []cotypes.Member{{Address: signer, Weight: "1"}}, DecisionPolicy: policy,
		Vid: lib.GenerateUniqueDID(client, ctx), Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, NgfVersion: gf.NgfVersion}, nil
}

// RunNetFeeCapsJourney covers NET-FEE-3 for an x/feegrant allowance between two ordinary accounts: a message type
// absent from max_gas_per_msg_type counts 0, the cap of a transaction is the sum over its messages, the granter
// pays the required fee within the cap and nothing beyond it, and a governance change of a cap applies to the
// transactions admitted after it.
func RunNetFeeCapsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	council := lib.CouncilAuthority()
	granter, granterAddr, err := lib.Account(client, ctx, lib.Unique("nf_granter"))
	if err != nil {
		return err
	}
	grantee, granteeAddr, err := lib.Account(client, ctx, lib.Unique("nf_grantee"))
	if err != nil {
		return err
	}
	allowance, err := codectypes.NewAnyWithValue(&feegrant.BasicAllowance{SpendLimit: lib.Uvna(math.NewInt(50_000_000))})
	if err != nil {
		return err
	}
	if _, err := lib.Send(client, ctx, granter, &feegrant.MsgGrantAllowance{Granter: granterAddr, Grantee: granteeAddr, Allowance: allowance}); err != nil {
		return err
	}
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	price := gp.NetworkGasPriceNative
	balances := func() (math.Int, math.Int) {
		return c.Balance(client, ctx, granterAddr), c.Balance(client, ctx, granteeAddr)
	}
	granted := func(gas uint64, msgs ...sdk.Msg) (*sdk.TxResponse, error) {
		return lib.BroadcastWithFee(client, ctx, grantee, lib.TxFee{Gas: gas, Fee: lib.Uvna(lib.RequiredFee(price, gas)), Granter: granterAddr}, msgs...)
	}
	refusedCap := func(resp *sdk.TxResponse, err error) bool {
		return err == nil && lib.CodeIs(resp, sdkerrors.ErrInvalidGasLimit) && lib.ErrHas(fmt.Errorf("%s", resp.RawLog), "gas cap")
	}

	// A message type absent from the map counts 0: a granted bank send is refused whatever its gas.
	send := &banktypes.MsgSend{FromAddress: granteeAddr, ToAddress: granterAddr, Amount: lib.Uvna(math.NewInt(1))}
	c.Check("a bank send has no gas cap", lib.GasCap(gp, send) == 0)
	g0, e0 := balances()
	resp, err := granted(100_000, send)
	g1, e1 := balances()
	c.Check("a fee-granted bank send between ordinary accounts refused before any deduction", refusedCap(resp, err) && g1.Equal(g0) && e1.Equal(e0), err, resp)

	// Within the cap of its message, the granter pays the required fee.
	msg, err := createCorporationMsg(ctx, client, granteeAddr)
	if err != nil {
		return err
	}
	limit := lib.GasCap(gp, msg)
	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	creation := nf.Corporation.Add(nf.GfDocument).Add(nf.Service)
	g0, e0 = balances()
	resp, err = granted(limit, msg)
	g1, e1 = balances()
	fee, payer := feePaid(lib.TxEvents(resp))
	c.Check("a fee-granted Create Corporation at its gas cap executes", err == nil && resp.Code == 0, err, resp)
	c.Check("the granter pays exactly gas_limit × network_gas_price_native", g0.Sub(g1).Equal(lib.RequiredFee(price, limit)) && payer == granterAddr &&
		fee == lib.Uvna(lib.RequiredFee(price, limit)).String(), g0.Sub(g1), " payer ", payer, " fee ", fee)
	c.Check("the grantee pays only the creation fees of the corporation", e0.Sub(e1).Equal(creation), e0.Sub(e1), " creation fees ", creation)
	c.Check("the whole fee goes to the distribution pool", transferred(lib.TxEvents(resp), granterAddr, distributionPool()).Equal(lib.RequiredFee(price, limit)),
		transferred(lib.TxEvents(resp), granterAddr, distributionPool()))
	msg, err = createCorporationMsg(ctx, client, granteeAddr)
	if err != nil {
		return err
	}
	g0, e0 = balances()
	resp, err = granted(limit+1, msg)
	g1, e1 = balances()
	c.Check("one unit of gas above the cap refused before any deduction", refusedCap(resp, err) && g1.Equal(g0) && e1.Equal(e0), err, resp)

	// The cap of a transaction is the sum of the caps of its messages; an absent type adds 0.
	other, err := createCorporationMsg(ctx, client, granteeAddr)
	if err != nil {
		return err
	}
	resp, err = granted(2*limit+1, msg, other)
	c.Check("two messages refused one unit of gas above the sum of their caps", refusedCap(resp, err), err, resp)
	resp, err = granted(limit+1, msg, send)
	c.Check("a message without cap adds nothing to the sum", refusedCap(resp, err), err, resp)
	g0, _ = balances()
	resp, err = granted(2*limit, msg, other)
	g1, _ = balances()
	c.Check("two messages at the sum of their caps execute, paid by the granter", err == nil && resp.Code == 0 && g0.Sub(g1).Equal(lib.RequiredFee(price, 2*limit)), err, resp)

	// The council lowers the cap: the next transactions are bound by the new value, then it is restored.
	p, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	lowered := tdParamsCopy(*p)
	url := sdk.MsgTypeURL(msg)
	for i, e := range lowered.MaxGasPerMsgType {
		if e.MsgTypeUrl == url {
			lowered.MaxGasPerMsgType[i].MaxGas = e.MaxGas - 100_000
		}
	}
	restoreCap := func(ctx context.Context) (lib.NetCouncilResult, error) {
		return lib.NetCouncil(client, ctx, "restore the gas cap", &tdtypes.MsgUpdateParams{Signer: council, Params: tdParamsCopy(*p), Keys: []string{"max_gas_per_msg_type"}})
	}
	restored := false
	defer func() {
		if restored {
			return
		}
		rctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if res, err := restoreCap(rctx); err != nil || !res.OK() {
			fmt.Printf("❌ restore the gas cap: %v %s\n", err, res.Logs)
		}
	}()
	res, err := lib.NetCouncil(client, ctx, "lower a gas cap", &tdtypes.MsgUpdateParams{Signer: council, Params: lowered, Keys: []string{"max_gas_per_msg_type"}})
	if err != nil {
		return err
	}
	c.Check("the council lowers the gas cap of Create Corporation", res.OK(), res.Logs)
	if gp, err = lib.NetworkGasPrice(client, ctx); err != nil {
		return err
	}
	msg, err = createCorporationMsg(ctx, client, granteeAddr)
	if err != nil {
		return err
	}
	c.Check("the gas price query returns the lowered cap", lib.GasCap(gp, msg) == limit-100_000, lib.GasCap(gp, msg))
	g0, e0 = balances()
	resp, err = granted(limit, msg)
	g1, e1 = balances()
	c.Check("the former cap is refused once lowered", refusedCap(resp, err) && g1.Equal(g0) && e1.Equal(e0), err, resp)
	res, err = restoreCap(ctx)
	if err != nil {
		return err
	}
	restored = res.OK()
	if gp, err = lib.NetworkGasPrice(client, ctx); err != nil {
		return err
	}
	c.Check("the council restores the gas cap", res.OK() && lib.GasCap(gp, msg) == limit, res.Logs, lib.GasCap(gp, msg))
	resp, err = granted(limit, msg)
	c.Check("the restored cap admits the transaction again", err == nil && resp.Code == 0, err, resp)
	return c.Err()
}
