package journeys

import (
	"context"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 15, Area: "co", Name: "Sponsorship cycles and expiry: reset at first use, absolute end", Run: RunCoSponsorshipCyclesJourney, Needs: []string{lib.PlatformNeedFees}})
}

// RunCoSponsorshipCyclesJourney covers the time rules of a sponsorship [FUND-CHECK]: a periodic sponsorship
// resets its remaining spend at its first use after the cycle end and moves the end to now + period; a
// sponsorship with an expiration and no period stops paying once expired, the election staying in place.
func RunCoSponsorshipCyclesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	register := detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE
	s, err := lib.NewCorporation(client, ctx, "co15_s")
	if err != nil {
		return err
	}
	a, err := lib.NewCorporation(client, ctx, "co15_a", register)
	if err != nil {
		return err
	}
	b, err := lib.NewCorporation(client, ctx, "co15_b", register)
	if err != nil {
		return err
	}
	// pays registers a service of x and reports who paid the deposit, at which block time.
	pays := func(x *lib.Corporation) (string, time.Time, lib.Events) {
		resp, evs, err := lib.CoSend(client, ctx, x.Delegate, &vstypes.MsgRegisterVerifiableService{Corporation: x.Policy, Signer: x.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
		if err != nil {
			c.Check("register a service", false, err)
			return "", time.Time{}, evs
		}
		bt, _ := lib.CoBlockTime(client, ctx, resp.Height)
		return evs.First("register_verifiable_service")["funding_account"], bt, evs
	}
	get := func(x *lib.Corporation) *detypes.Sponsorship {
		sp, err := lib.CoSponsorship(client, ctx, s.ID, x.ID)
		if err != nil {
			c.Check("query sponsorship", false, err)
			return &detypes.Sponsorship{}
		}
		return sp
	}

	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	period := 60 * time.Second
	end := now.Add(period)
	limit := lib.Uvna(deposit)
	if _, err := s.Propose(client, ctx,
		&detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: a.ID, SpendLimit: limit, Period: &period, Expiration: &end},
		&detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: b.ID, Expiration: &end},
	); err != nil {
		return err
	}
	for _, x := range []*lib.Corporation{a, b} {
		if _, err := x.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: x.Policy, SponsorCorporationId: s.ID}); err != nil {
			return err
		}
	}

	// First cycle of A: one deposit, then the corporation pays.
	payer, _, _ := pays(a)
	c.Check("first cycle: S pays A's deposit", payer == s.Policy && get(a).RemainingSpend.AmountOf("uvna").IsZero(), payer, get(a))
	payer, _, evs := pays(a)
	c.Check("cycle spent: A pays, sponsor_could_not_pay emitted", payer == a.Policy && evs.First(detypes.EventTypeSponsorCouldNotPay).Uint("sponsored_corporation_id") == a.ID, payer, evs.First(detypes.EventTypeSponsorCouldNotPay))
	payer, _, _ = pays(b)
	c.Check("before its expiration: S pays B's deposit", payer == s.Policy, payer)

	if err := lib.WaitForBlockTime(client, ctx, end.Add(time.Second)); err != nil {
		return err
	}
	sp := get(a)
	c.Check("cycle ended: a read shows the cycle its next use would open, the full limit and a later end", sp.Expiration != nil && sp.Expiration.After(end) &&
		sp.RemainingSpend.Equal(sp.SpendLimit), sp)
	payer, used, _ := pays(a)
	sp = get(a)
	c.Check("first use after the cycle end resets it: S pays again", payer == s.Policy && sp.RemainingSpend.AmountOf("uvna").IsZero(), payer, sp)
	c.Check("new cycle ends one period after that use", sp.Expiration != nil && sp.Expiration.Equal(used.Add(period)), sp.Expiration, " != ", used.Add(period))

	// B's sponsorship has expired: B pays, silently, and keeps its election.
	payer, _, evs = pays(b)
	c.Check("expired: B pays its deposit", payer == b.Policy, payer)
	c.Check("no sponsor_could_not_pay once the sponsorship expired", len(evs.Of(detypes.EventTypeSponsorCouldNotPay)) == 0, evs.Of(detypes.EventTypeSponsorCouldNotPay))
	co, err := lib.CoCorporation(client, ctx, b.ID)
	l, _, lerr := lib.CoListed(client, ctx, s.ID, b.ID)
	c.Check("B still elects S, listed inactive", err == nil && lerr == nil && co.SponsorCorporationId == s.ID && !l.Active, err, lerr, co.SponsorCorporationId, l)
	_, err = s.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: b.ID})
	c.Check("S lifts the expiration", err == nil, err)
	payer, _, _ = pays(b)
	c.Check("live again: S pays B's deposit", payer == s.Policy, payer)
	return c.Err()
}
