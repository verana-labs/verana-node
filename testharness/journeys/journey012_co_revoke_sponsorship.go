package journeys

import (
	"context"
	"fmt"

	"cosmossdk.io/math"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

func init() {
	Register(Journey{ID: 12, Area: "co", Name: "Revoke Sponsorship: delegate and proposal paths, election, allowance, refusals", Run: RunCoRevokeSponsorshipJourney})
}

// RunCoRevokeSponsorshipJourney covers Revoke Sponsorship [MOD-DE-MSG-11]: an authorized delegate or the
// sponsor's proposal deletes the sponsorship and its fee allowance, and clears the sponsored corporation's
// election only when it named this sponsor.
func RunCoRevokeSponsorshipJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	s, err := lib.NewCorporation(client, ctx, "co12_s", detypes.MsgType_MSG_TYPE_REVOKE_SPONSORSHIP)
	if err != nil {
		return err
	}
	o, err := lib.NewCorporation(client, ctx, "co12_o")
	if err != nil {
		return err
	}
	a, err := lib.NewCorporation(client, ctx, "co12_a")
	if err != nil {
		return err
	}
	b, err := lib.NewCorporation(client, ctx, "co12_b")
	if err != nil {
		return err
	}
	x, err := lib.NewCorporation(client, ctx, "co12_x", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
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
	revoke := func(signer *lib.Corporation, corporation string, sponsored uint64) (lib.Events, error) {
		return signer.Send(client, ctx, &detypes.MsgRevokeSponsorship{Corporation: corporation, Signer: signer.DelegateAddr, SponsoredCorporationId: sponsored})
	}

	// S sponsors A, fees covered, and A elects S; S and O sponsor B, which elects O.
	if err := s.Sponsor(client, ctx, a, &detypes.MsgGrantSponsorship{CoversFees: true, FeeSpendLimit: lib.Uvna(math.NewInt(1_000_000))}); err != nil {
		return err
	}
	if _, err := s.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: b.ID}); err != nil {
		return err
	}
	if err := o.Sponsor(client, ctx, b, &detypes.MsgGrantSponsorship{}); err != nil {
		return err
	}
	noAllowance, err := lib.CoNoAllowance(client, ctx, s.Policy, a.Policy)
	c.Check("fee allowance of S to A in place", err == nil && !noAllowance, err)

	// Refusals.
	_, err = revoke(s, s.Policy, 0)
	c.Check("missing sponsored corporation refused", lib.ErrIs(err, detypes.ErrInvalidSponsorship, "sponsored_corporation_id must be set"), err)
	_, err = revoke(s, "verana1notanaddress", a.ID)
	c.Check("invalid corporation account refused", lib.ErrIs(err, sdkerrors.ErrInvalidAddress, "corporation"), err)
	_, err = revoke(s, s.DelegateAddr, a.ID)
	c.Check("account that is no corporation refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	_, err = revoke(x, s.Policy, a.ID)
	c.Check("delegate of another corporation refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = revoke(x, x.Policy, a.ID)
	c.Check("delegate not authorized for Revoke Sponsorship refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	_, err = revoke(s, s.Policy, x.ID)
	c.Check("missing sponsorship refused", lib.ErrIs(err, detypes.ErrSponsorshipNotFound, fmt.Sprintf("sponsor %d, sponsored %d", s.ID, x.ID)), err)
	_, err = a.Propose(client, ctx, &detypes.MsgRevokeSponsorship{Corporation: s.Policy, Signer: a.Policy, SponsoredCorporationId: a.ID})
	c.Check("sponsored corporation's proposal cannot revoke its sponsor's grant", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)

	// S's delegate revokes A's sponsorship: entry, allowance and election go.
	evs, err := revoke(s, s.Policy, a.ID)
	ev := evs.First(detypes.EventTypeRevokeSponsorship)
	c.Check("S's delegate revokes the sponsorship of A", err == nil, err)
	c.Check("event carries both corporations and the cleared election", ev.Uint("sponsor_corporation_id") == s.ID && ev.Uint("sponsored_corporation_id") == a.ID &&
		ev["sponsor_cleared"] == "true" && ev["module"] == "de" && ev["msg"] == "", ev)
	_, err = lib.CoSponsorship(client, ctx, s.ID, a.ID)
	c.Check("sponsorship deleted", c.Absent(err), err)
	_, listed, err := lib.CoListed(client, ctx, s.ID, a.ID)
	c.Check("sponsorship no longer listed", err == nil && !listed, err)
	noAllowance, err = lib.CoNoAllowance(client, ctx, s.Policy, a.Policy)
	c.Check("fee allowance of S to A revoked", err == nil && noAllowance, err)
	c.Check("A's election cleared", sponsorOf(a.ID) == 0, sponsorOf(a.ID))

	// S's proposal revokes B's sponsorship: B elected O, which stays.
	evs, err = s.Propose(client, ctx, &detypes.MsgRevokeSponsorship{Corporation: s.Policy, Signer: s.Policy, SponsoredCorporationId: b.ID})
	ev = evs.First(detypes.EventTypeRevokeSponsorship)
	c.Check("S's proposal revokes the sponsorship of B", err == nil && ev["sponsor_cleared"] == "false" &&
		lib.ErrHas(fmt.Errorf("%s", ev["msg"]), fmt.Sprintf(`"sponsored_corporation_id":"%d"`, b.ID)), err, ev)
	l, listed, err := lib.CoListed(client, ctx, o.ID, b.ID)
	c.Check("B keeps its election of O", sponsorOf(b.ID) == o.ID && err == nil && listed && l.Active, sponsorOf(b.ID), err, l)

	_, err = revoke(s, s.Policy, a.ID)
	c.Check("revoking again refused", lib.ErrIs(err, detypes.ErrSponsorshipNotFound), err)

	// A new grant needs a new election.
	_, err = s.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: a.ID})
	l, listed, lerr := lib.CoListed(client, ctx, s.ID, a.ID)
	c.Check("fresh grant is inactive until A elects S again", err == nil && lerr == nil && listed && !l.Active && sponsorOf(a.ID) == 0, err, lerr, l)
	return c.Err()
}
