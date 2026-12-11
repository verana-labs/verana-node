package journeys

import (
	"context"
	"fmt"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 403, Area: "td", Name: "Corporation exclusion, full slash and repayment through a proposal", Run: RunTdExclusionJourney, Needs: []string{"council"}})
}

// issuerWithTrustUnits creates a corporation that accepted an ecosystem's framework and minted trust units by one issuance.
func issuerWithTrustUnits(ctx context.Context, client cosmosclient.Client, name string, msgTypes ...detypes.MsgType) (*lib.Corporation, error) {
	eco, err := lib.NewEcosystem(client, ctx, name+"_e", nil, &actypes.MsgCreateRootAccreditation{IssuanceFees: 10_000_000})
	if err != nil {
		return nil, err
	}
	x, err := lib.NewParticipant(client, ctx, name+"_x", eco.ID, msgTypes...)
	if err != nil {
		return nil, err
	}
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return nil, err
	}
	fee := math.NewInt(10_000_000)
	debit := fee.Add(math.LegacyNewDecFromInt(fee).Mul(params.TrustDepositRate).TruncateInt())
	vsID, acct, acctAddr, err := x.NewVSAccount(client, ctx, name+"_vs", lib.Uvna(debit), detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return nil, err
	}
	_, err = lib.Send(client, ctx, acct, &actypes.MsgRecordCredentialIssuance{Corporation: x.Policy, Signer: acctAddr, ExchangeId: lib.ExchangeID(),
		SchemaId: eco.SchemaID, IssuerVsId: vsID, CredentialDigest: lib.Digest(lib.Unique(name))})
	return x, err
}

// RunTdExclusionJourney covers Set Corporation Exclusion on a corporation without a trust deposit, the refusals of
// Slash Trust Deposit, a full slash, Repay Slash by the corporation through its own proposal, and successive slashes.
func RunTdExclusionJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureRegistrationDeposit(client, ctx); err != nil {
		return err
	}
	council := lib.CouncilAuthority()
	tdQ := tdtypes.NewQueryClient(client.Context())
	deposit := func(id uint64) (tdtypes.TrustDeposit, error) {
		r, err := tdQ.GetTrustDeposit(ctx, &tdtypes.QueryGetTrustDepositRequest{CorporationId: id})
		if err != nil {
			return tdtypes.TrustDeposit{}, err
		}
		return r.TrustDeposit, nil
	}
	n, err := lib.NewCorporation(client, ctx, "td_n", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	y, err := issuerWithTrustUnits(ctx, client, "td_y")
	if err != nil {
		return err
	}
	_, err = deposit(n.ID)
	c.Check("a corporation that never minted has no trust deposit", c.Absent(err), err)
	ty, err := deposit(y.ID)
	if err != nil || !ty.Tu.IsPositive() {
		return fmt.Errorf("issuer holds no trust units: %v %v", ty, err)
	}
	slash := func(id uint64, percent string, exclude bool) sdk.Msg {
		return &tdtypes.MsgSlashTrustDeposit{Signer: council, CorporationId: id, Percent: math.LegacyMustNewDecFromStr(percent), Exclude: exclude}
	}
	exclusion := func(id uint64, excluded bool) sdk.Msg {
		return &tdtypes.MsgSetCorporationExclusion{Signer: council, CorporationId: id, Excluded: excluded}
	}

	results, err := lib.NetCouncilBatch(client, ctx, "refused trust deposit operations",
		[]sdk.Msg{slash(n.ID, "0.5", false)}, []sdk.Msg{exclusion(n.ID, false)}, []sdk.Msg{exclusion(1<<40, true)},
		[]sdk.Msg{slash(y.ID, "0", false)}, []sdk.Msg{slash(y.ID, "1.000000000000000001", false)}, []sdk.Msg{slash(y.ID, "0.000000000000000001", false)})
	if err != nil {
		return err
	}
	c.Check("slash refused without a trust deposit", results[0].Refused(tdtypes.ErrTrustDepositNotFound.Error()), results[0].Logs)
	c.Check("lifting an exclusion refused without a trust deposit", results[1].Refused(tdtypes.ErrNoChange.Error()), results[1].Logs)
	c.Check("exclusion of an unknown corporation refused", results[2].Refused(tdtypes.ErrCorporationNotFound.Error()), results[2].Logs)
	c.Check("slash of 0 percent refused", results[3].Refused(tdtypes.ErrInvalidAmount.Error(), "percent"), results[3].Logs)
	c.Check("slash above 1 refused", results[4].Refused(tdtypes.ErrInvalidAmount.Error(), "percent"), results[4].Logs)
	c.Check("slash whose trust units round to 0 refused", ty.Tu.MulTruncate(math.LegacyNewDecWithPrec(1, 18)).IsZero() &&
		results[5].Refused(tdtypes.ErrInvalidAmount.Error(), "rounds to 0"), results[5].Logs)

	// The network excludes a corporation that holds no trust deposit: an empty one is created.
	res, err := lib.NetCouncil(client, ctx, "exclude", exclusion(n.ID, true))
	if err != nil {
		return err
	}
	ev := res.Events.First(tdtypes.EventTypeSetCorporationExclusion)
	c.Check("exclusion of a corporation without trust deposit", res.OK() && ev.Uint("corporation_id") == n.ID && ev[tdtypes.AttributeKeyExcluded] == "true" && ev["now"] != "", res.Logs, ev)
	tn, err := deposit(n.ID)
	c.Check("an empty trust deposit is created, excluded", err == nil && tn.Excluded && tn.Tu.IsZero() && tn.FiatCost.IsZero() &&
		tn.UnrepaidSlash.IsZero() && tn.UnrepaidFiat.IsZero() && tn.SlashCount == 0, err, tn)
	_, err = n.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("excluded corporation refused a service registration", lib.ErrHas(err, "is excluded"), err)
	results, err = lib.NetCouncilBatch(client, ctx, "refused on an empty trust deposit", []sdk.Msg{exclusion(n.ID, true)}, []sdk.Msg{slash(n.ID, "1", false)})
	if err != nil {
		return err
	}
	c.Check("excluding again refused: nothing to change", results[0].Refused(tdtypes.ErrNoChange.Error()), results[0].Logs)
	c.Check("slash of an empty trust deposit refused", results[1].Refused(tdtypes.ErrInsufficientTrustDeposit.Error()), results[1].Logs)

	// A full slash takes every trust unit and the whole cost basis.
	res, err = lib.NetCouncil(client, ctx, "full slash", slash(y.ID, "1", false))
	if err != nil {
		return err
	}
	t1, err := deposit(y.ID)
	c.Check("slash of 100% moves every trust unit and the whole cost basis to the debt", res.OK() && err == nil && t1.Tu.IsZero() && t1.FiatCost.IsZero() &&
		t1.UnrepaidSlash.Equal(ty.Tu) && t1.UnrepaidFiat.Equal(ty.FiatCost) && t1.SlashCount == ty.SlashCount+1 && !t1.Excluded, res.Logs, err, t1)
	_, err = y.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: y.Policy, Signer: y.DelegateAddr})
	c.Check("repay refused to a delegate without the authorization", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)

	// The corporation repays alone through its own proposal.
	price, err := nativeDenomPrice(ctx, client)
	if err != nil {
		return err
	}
	expected := repayAmountOf(t1.UnrepaidFiat, price)
	pool := distributionPool()
	before := c.Balance(client, ctx, y.Policy)
	evs, err := y.Propose(client, ctx, &tdtypes.MsgRepaySlash{Corporation: y.Policy, Signer: y.Policy})
	repay := evs.First(tdtypes.EventTypeRepaySlash)
	c.Check("the corporation repays through its proposal", err == nil && repay[tdtypes.AttributeKeyRepayAmount] == expected.String() &&
		repay[tdtypes.AttributeKeyFundingAccount] == y.Policy && repay["msg"] != "" && repay["now"] != "", err, repay, " expected ", expected)
	c.Check("its account paid debt_fiat / P rounded up", before.Sub(c.Balance(client, ctx, y.Policy)).Equal(expected), before.Sub(c.Balance(client, ctx, y.Policy)))
	c.Check("the repayment is transferred from the corporation to the distribution pool", transferred(evs, y.Policy, pool).Equal(expected), transferred(evs, y.Policy, pool))
	t2, err := deposit(y.ID)
	c.Check("the full debt restored the trust units and cost basis", err == nil && t2.Tu.Equal(ty.Tu) && t2.FiatCost.Equal(ty.FiatCost) &&
		t2.UnrepaidSlash.IsZero() && t2.UnrepaidFiat.IsZero(), err, t2)

	// Successive slashes add up; a later slash without exclusion keeps an earlier exclusion.
	res, err = lib.NetCouncil(client, ctx, "two slashes", slash(y.ID, "0.5", true), slash(y.ID, "0.5", false))
	if err != nil {
		return err
	}
	first := t2.Tu.MulTruncate(math.LegacyMustNewDecFromStr("0.5"))
	firstFiat := slashedFiatOf(t2.FiatCost, first, t2.Tu)
	left, leftFiat := t2.Tu.Sub(first), t2.FiatCost.Sub(firstFiat)
	second := left.MulTruncate(math.LegacyMustNewDecFromStr("0.5"))
	secondFiat := slashedFiatOf(leftFiat, second, left)
	t3, err := deposit(y.ID)
	c.Check("successive slashes accumulate the debt", res.OK() && err == nil && t3.UnrepaidSlash.Equal(first.Add(second)) &&
		t3.UnrepaidFiat.Equal(firstFiat.Add(secondFiat)) && t3.Tu.Equal(left.Sub(second)) && t3.SlashCount == t2.SlashCount+2, res.Logs, err, t3)
	c.Check("a later slash without exclusion keeps the exclusion", t3.Excluded, t3)
	if price, err = nativeDenomPrice(ctx, client); err != nil {
		return err
	}
	expected = repayAmountOf(t3.UnrepaidFiat, price)
	before = c.Balance(client, ctx, y.Policy)
	evs, err = y.Propose(client, ctx, &tdtypes.MsgRepaySlash{Corporation: y.Policy, Signer: y.Policy})
	c.Check("the accumulated debt is repaid in one payment", err == nil && evs.First(tdtypes.EventTypeRepaySlash)[tdtypes.AttributeKeyRepayAmount] == expected.String() &&
		before.Sub(c.Balance(client, ctx, y.Policy)).Equal(expected), err, " expected ", expected)
	t4, err := deposit(y.ID)
	c.Check("repaid, still excluded, slash count kept", err == nil && t4.UnrepaidSlash.IsZero() && t4.Tu.Equal(t2.Tu) && t4.FiatCost.Equal(t2.FiatCost) &&
		t4.Excluded && t4.SlashCount == t3.SlashCount, err, t4)

	res, err = lib.NetCouncil(client, ctx, "lift exclusions", exclusion(y.ID, false), exclusion(n.ID, false))
	if err != nil {
		return err
	}
	t5, err5 := deposit(y.ID)
	tn, errN := deposit(n.ID)
	c.Check("the council lifts both exclusions", res.OK() && err5 == nil && errN == nil && !t5.Excluded && !tn.Excluded, res.Logs, t5, tn)
	_, err = n.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("lifted corporation registers again", err == nil, err)
	return c.Err()
}
