package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

func init() {
	Register(Journey{ID: 10, Area: "co", Name: "Set Sponsor: live sponsorship only, expiry, period, switch and clear", Run: RunCoSetSponsorJourney})
}

// RunCoSetSponsorJourney covers Set Sponsor [MOD-CO-MSG-4]: only a registered corporation's proposal elects,
// only a corporation that granted it a sponsorship that has not expired, or clears the election.
func RunCoSetSponsorJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	a, err := lib.NewCorporation(client, ctx, "co10_a")
	if err != nil {
		return err
	}
	b, err := lib.NewCorporation(client, ctx, "co10_b")
	if err != nil {
		return err
	}
	d, err := lib.NewCorporation(client, ctx, "co10_d")
	if err != nil {
		return err
	}
	plain, err := lib.CoPlainGroup(client, ctx, "co10_plain")
	if err != nil {
		return err
	}
	sponsorOf := func(id uint64) uint64 {
		co, err := lib.CoCorporation(client, ctx, id)
		if err != nil {
			c.Check("query corporation", false, err)
		}
		return co.SponsorCorporationId
	}
	active := func(sponsor, sponsored uint64) bool {
		l, found, err := lib.CoListed(client, ctx, sponsor, sponsored)
		if err != nil || !found {
			c.Check("sponsorship listed", false, err, found)
		}
		return l.Active
	}
	elect := func(sponsor uint64) (lib.Events, error) {
		return a.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: a.Policy, SponsorCorporationId: sponsor})
	}

	_, err = plain.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: plain.Policy, SponsorCorporationId: b.ID})
	c.Check("proposal of a group that is no corporation refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	_, err = elect(1 << 40)
	c.Check("unknown sponsor refused", lib.ErrIs(err, cotypes.ErrInvalidSponsor, "not found"), err)
	_, err = elect(a.ID)
	c.Check("electing itself refused", lib.ErrIs(err, cotypes.ErrInvalidSponsor, "cannot sponsor itself"), err)
	_, err = elect(b.ID)
	c.Check("sponsor without a sponsorship refused", lib.ErrIs(err, cotypes.ErrInvalidSponsor, fmt.Sprintf("corporation %d holds no active sponsorship for corporation %d", b.ID, a.ID)), err)
	_, err = b.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: b.Policy, SponsoredCorporationId: d.ID})
	c.Check("B sponsors D", err == nil, err)
	_, err = elect(b.ID)
	c.Check("sponsorship granted to another corporation does not count", lib.ErrIs(err, cotypes.ErrInvalidSponsor, "holds no active sponsorship"), err)

	// B's sponsorship of A ends at an expiration; D's renews every period.
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	end := now.Add(45 * time.Second)
	_, err = b.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: b.Policy, SponsoredCorporationId: a.ID, Expiration: &end})
	c.Check("B sponsors A until an expiration", err == nil, err)
	period := 20 * time.Second
	if now, err = lib.BlockTime(client, ctx); err != nil {
		return err
	}
	cycle := now.Add(period)
	_, err = d.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: d.Policy, SponsoredCorporationId: a.ID,
		SpendLimit: lib.Uvna(math.NewInt(1_000_000)), Period: &period, Expiration: &cycle})
	c.Check("D sponsors A by period", err == nil, err)
	if err := lib.WaitForBlockTime(client, ctx, end.Add(time.Second)); err != nil {
		return err
	}
	_, err = elect(b.ID)
	c.Check("expired sponsorship refused", lib.ErrIs(err, cotypes.ErrInvalidSponsor, "holds no active sponsorship"), err)
	c.Check("A has no sponsor", sponsorOf(a.ID) == 0, sponsorOf(a.ID))
	evs, err := elect(d.ID)
	ev := evs.First(cotypes.EventTypeSetSponsor)
	c.Check("sponsorship whose cycle ended stays electable: A elects D", err == nil && sponsorOf(a.ID) == d.ID, err)
	c.Check("event carries the corporation and its election", ev.Uint("corporation_id") == a.ID && ev["module"] == "co" &&
		lib.ErrHas(fmt.Errorf("%s", ev["msg"]), fmt.Sprintf(`"sponsor_corporation_id":"%d"`, d.ID)), ev)
	c.Check("D's sponsorship listed active", active(d.ID, a.ID), active(d.ID, a.ID))

	// Raising B's sponsorship to no end makes it live again; A switches to B.
	_, err = b.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: b.Policy, SponsoredCorporationId: a.ID})
	c.Check("B removes the expiration", err == nil, err)
	_, err = elect(b.ID)
	c.Check("A switches to B", err == nil && sponsorOf(a.ID) == b.ID, err)
	c.Check("B active, D no longer", active(b.ID, a.ID) && !active(d.ID, a.ID), active(b.ID, a.ID), active(d.ID, a.ID))

	// A null sponsor clears the election and deletes nothing.
	evs, err = elect(0)
	ev = evs.First(cotypes.EventTypeSetSponsor)
	c.Check("A clears its sponsor", err == nil && sponsorOf(a.ID) == 0 && ev.Uint("corporation_id") == a.ID, err, ev)
	c.Check("no sponsorship of A active, both kept", !active(b.ID, a.ID) && !active(d.ID, a.ID), active(b.ID, a.ID), active(d.ID, a.ID))
	_, err = elect(0)
	c.Check("clearing with no sponsor succeeds", err == nil && sponsorOf(a.ID) == 0, err)
	return c.Err()
}
