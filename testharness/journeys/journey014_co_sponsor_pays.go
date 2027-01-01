package journeys

import (
	"context"
	"fmt"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 14, Area: "co", Name: "Funding account: the active sponsor pays, or the corporation, or nobody", Run: RunCoSponsorPaysJourney, Needs: []string{lib.PlatformNeedFees}})
}

// RunCoSponsorPaysJourney covers the debit rule [FUND-CHECK-1] on the registration fee of Register
// Verifiable Service: the active sponsor pays when the message type, its remaining spend and its balance cover
// the total, else the corporation pays and sponsor_could_not_pay is emitted, else the message aborts; a
// sponsor's own sponsor is never consulted, and a delegate's spend limit still applies.
func RunCoSponsorPaysJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	pool := lib.CoDistributionPool()
	corp := func(name string, msgTypes ...detypes.MsgType) *lib.Corporation {
		x, err := lib.NewCorporation(client, ctx, name, msgTypes...)
		if err != nil {
			panic(err)
		}
		return x
	}
	register := detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE
	s := corp("co14_s")
	sponsor := func(sp, x *lib.Corporation, g *detypes.MsgGrantSponsorship) {
		if err := sp.Sponsor(client, ctx, x, g); err != nil {
			panic(err)
		}
	}
	remaining := func(sp, x *lib.Corporation) sdk.Coins {
		r, err := lib.CoSponsorship(client, ctx, sp.ID, x.ID)
		if err != nil {
			c.Check("query sponsorship", false, err)
			return nil
		}
		return r.RemainingSpend
	}
	// pays registers a service of x through its delegate and checks that payer alone paid the deposit.
	pays := func(name string, x, payer *lib.Corporation, watch ...*lib.Corporation) lib.Events {
		accts := append([]*lib.Corporation{payer}, watch...)
		before := make([]math.Int, len(accts))
		for i, w := range accts {
			before[i] = c.Balance(client, ctx, w.Policy)
		}
		_, evs, err := lib.CoSend(client, ctx, x.Delegate, &vstypes.MsgRegisterVerifiableService{Corporation: x.Policy, Signer: x.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
		ev := evs.First("register_verifiable_service")
		ok := err == nil && ev["funding_account"] == payer.Policy && ev[vstypes.AttributeKeyCreationFee] == deposit.String() &&
			lib.CoTransferred(evs, payer.Policy, pool, lib.Uvna(deposit)) && before[0].Sub(c.Balance(client, ctx, payer.Policy)).Equal(deposit)
		for i := 1; i < len(accts); i++ {
			ok = ok && c.Balance(client, ctx, accts[i].Policy).Equal(before[i])
		}
		c.Check(name, ok, err, ev)
		return evs
	}
	couldNotPay := func(name string, evs lib.Events, sp, x *lib.Corporation) {
		ev := evs.First(detypes.EventTypeSponsorCouldNotPay)
		c.Check(name, ev.Uint("sponsor_corporation_id") == sp.ID && ev.Uint("sponsored_corporation_id") == x.ID && ev["module"] == "de" &&
			ev["msg_type"] == register.String() && ev["totals"] == lib.Uvna(deposit).String(), ev)
	}
	silent := func(name string, evs lib.Events) {
		c.Check(name, len(evs.Of(detypes.EventTypeSponsorCouldNotPay)) == 0, evs.Of(detypes.EventTypeSponsorCouldNotPay))
	}

	// Granted but not elected, then elected.
	a := corp("co14_a", register)
	limit := lib.Uvna(deposit.MulRaw(3))
	if _, err := s.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: a.ID, SpendLimit: limit}); err != nil {
		return err
	}
	evs := pays("sponsorship not elected: A pays its deposit", a, a, s)
	silent("no sponsor_could_not_pay without an active sponsor", evs)
	c.Check("remaining spend untouched", remaining(s, a).Equal(limit), remaining(s, a))
	if _, err := a.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: a.Policy, SponsorCorporationId: s.ID}); err != nil {
		return err
	}
	d0 := c.Balance(client, ctx, a.DelegateAddr)
	evs = pays("active sponsor S pays A's deposit", a, s, a)
	fee, _ := lib.CoFeePaid(evs)
	c.Check("delegate pays its transaction fee only", d0.Sub(c.Balance(client, ctx, a.DelegateAddr)).Equal(fee.AmountOf("uvna")), d0, fee)
	c.Check("remaining spend decremented by the deposit once", remaining(s, a).Equal(lib.Uvna(deposit.MulRaw(2))), remaining(s, a))
	s0, a0 := c.Balance(client, ctx, s.Policy), c.Balance(client, ctx, a.Policy)
	evs, err = a.Propose(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: a.Policy, Signer: a.Policy, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("on A's proposal path too, S pays", err == nil && s0.Sub(c.Balance(client, ctx, s.Policy)).Equal(deposit) && c.Balance(client, ctx, a.Policy).Equal(a0) &&
		evs.First("register_verifiable_service")["funding_account"] == s.Policy, err, evs.First("register_verifiable_service"))
	c.Check("remaining spend at one deposit", remaining(s, a).Equal(lib.Uvna(deposit)), remaining(s, a))

	// The sponsor does not cover the message type, the denom or the amount: the corporation pays.
	a2 := corp("co14_a2", register)
	sponsor(s, a2, &detypes.MsgGrantSponsorship{MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}, SpendLimit: limit})
	couldNotPay("message type not covered: sponsor_could_not_pay", pays("message type not covered: A2 pays", a2, a2, s), s, a2)
	c.Check("remaining spend untouched", remaining(s, a2).Equal(limit), remaining(s, a2))
	a3 := corp("co14_a3", register)
	sponsor(s, a3, &detypes.MsgGrantSponsorship{SpendLimit: sdk.NewCoins(sdk.NewInt64Coin("ufoo", 1_000_000_000))})
	couldNotPay("denom absent from the spend limit: sponsor_could_not_pay", pays("denom absent from the spend limit: A3 pays", a3, a3, s), s, a3)
	a4 := corp("co14_a4", register)
	short := lib.Uvna(deposit.SubRaw(1))
	sponsor(s, a4, &detypes.MsgGrantSponsorship{SpendLimit: short})
	couldNotPay("remaining spend short by 1: sponsor_could_not_pay", pays("remaining spend short by 1: A4 pays", a4, a4, s), s, a4)
	c.Check("remaining spend untouched", remaining(s, a4).Equal(short), remaining(s, a4))

	// A sponsor short of funds: one level deep, then nobody can pay.
	t := corp("co14_t")
	s2 := corp("co14_s2", register)
	a5 := corp("co14_a5", register)
	sponsor(t, s2, &detypes.MsgGrantSponsorship{})
	sponsor(s2, a5, &detypes.MsgGrantSponsorship{})
	pays("S2's own deposit paid by its sponsor T", s2, t, s2)
	if err := lib.CoDrain(client, ctx, s2, deposit.SubRaw(1)); err != nil {
		return err
	}
	evs = pays("S2 short of the deposit by 1: A5 pays, T is never consulted", a5, a5, s2, t)
	couldNotPay("sponsor short of funds: sponsor_could_not_pay", evs, s2, a5)
	if err := lib.CoDrain(client, ctx, a5, deposit.SubRaw(1)); err != nil {
		return err
	}
	s2b, a5b, tb := c.Balance(client, ctx, s2.Policy), c.Balance(client, ctx, a5.Policy), c.Balance(client, ctx, t.Policy)
	vid := lib.GenerateUniqueDID(client, ctx)
	_, err = a5.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: a5.Policy, Signer: a5.DelegateAddr, Vid: vid})
	c.Check("neither the sponsor nor the corporation can pay: refused", lib.ErrIs(err, detypes.ErrNoFundingAccount, fmt.Sprintf("corporation %d must cover %s", a5.ID, lib.Uvna(deposit))), err)
	_, verr := vstypes.NewQueryClient(client.Context()).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: vid})
	c.Check("nothing moved, nothing registered", c.Absent(verr) && c.Balance(client, ctx, s2.Policy).Equal(s2b) && c.Balance(client, ctx, a5.Policy).Equal(a5b) &&
		c.Balance(client, ctx, t.Policy).Equal(tb), verr)

	// A sponsor never widens a delegate's spend limit: what it pays is the delegate's consumed amount.
	a6 := corp("co14_a6")
	if err := lib.GrantDelegateAuthorizationWithSpendViaGroup(client, ctx, a6.Admin, a6.Member, a6.Policy, a6.DelegateAddr, a6.DelegateAddr,
		[]detypes.MsgType{register}, lib.Uvna(deposit), nil); err != nil {
		return err
	}
	sponsor(s, a6, &detypes.MsgGrantSponsorship{})
	pays("S pays A6's deposit", a6, s, a6)
	da, err := detypes.NewQueryClient(client.Context()).GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: a6.ID, Delegate: a6.DelegateAddr})
	c.Check("deposit paid by the sponsor consumed from the delegate's spend limit", err == nil && da.DelegateAuthorization.RemainingSpend.AmountOf("uvna").IsZero(), err, da)
	sb := c.Balance(client, ctx, s.Policy)
	_, err = a6.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: a6.Policy, Signer: a6.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("delegate past its spend limit refused though the sponsor could pay", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded) && c.Balance(client, ctx, s.Policy).Equal(sb), err)
	return c.Err()
}
