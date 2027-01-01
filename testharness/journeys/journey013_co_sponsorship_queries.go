package journeys

import (
	"context"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

func init() {
	Register(Journey{ID: 13, Area: "co", Name: "Get and List Sponsorships: keys, limits, derived active flag", Run: RunCoSponsorshipQueriesJourney})
}

// RunCoSponsorshipQueriesJourney covers Get Sponsorship [MOD-DE-QRY-5] and List Sponsorships [MOD-DE-QRY-6]:
// the key checks, response_max_size, and the active flag, true iff the sponsored corporation elected the
// sponsor and the sponsorship has not expired.
func RunCoSponsorshipQueriesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	dq := detypes.NewQueryClient(client.Context())
	s, err := lib.NewCorporation(client, ctx, "co13_s")
	if err != nil {
		return err
	}
	var sponsored []*lib.Corporation
	for _, name := range []string{"co13_a", "co13_b", "co13_d"} {
		x, err := lib.NewCorporation(client, ctx, name)
		if err != nil {
			return err
		}
		sponsored = append(sponsored, x)
	}
	a, b, d := sponsored[0], sponsored[1], sponsored[2]
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	end := now.Add(60 * time.Second)
	period := 20 * time.Second
	cycle := now.Add(period)
	limit := lib.Uvna(math.NewInt(1_000_000))
	if _, err := s.Propose(client, ctx,
		&detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: a.ID},
		&detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: b.ID, Expiration: &end},
		&detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: d.ID, SpendLimit: limit, Period: &period, Expiration: &cycle},
	); err != nil {
		return err
	}
	for _, x := range sponsored {
		if _, err := x.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: x.Policy, SponsorCorporationId: s.ID}); err != nil {
			return err
		}
	}
	list := func(max uint32) ([]detypes.ListedSponsorship, error) {
		r, err := dq.ListSponsorships(ctx, &detypes.QueryListSponsorshipsRequest{SponsorCorporationId: s.ID, ResponseMaxSize: max})
		if err != nil {
			return nil, err
		}
		return r.Sponsorships, nil
	}
	flags := func(l []detypes.ListedSponsorship) map[uint64]bool {
		out := map[uint64]bool{}
		for _, x := range l {
			out[x.Sponsorship.SponsoredCorporationId] = x.Active
		}
		return out
	}

	all, err := list(0)
	f := flags(all)
	c.Check("sponsorships of S, ordered by sponsored corporation, all active", err == nil && len(all) == 3 && all[0].Sponsorship.SponsoredCorporationId == a.ID &&
		all[1].Sponsorship.SponsoredCorporationId == b.ID && all[2].Sponsorship.SponsoredCorporationId == d.ID && f[a.ID] && f[b.ID] && f[d.ID], err, all)
	two, err := list(2)
	c.Check("response_max_size 2 returns the first two", err == nil && len(two) == 2 && two[1].Sponsorship.SponsoredCorporationId == b.ID, err, two)
	one, err := list(1)
	c.Check("response_max_size 1 returns one", err == nil && len(one) == 1, err, one)
	_, err = list(1025)
	c.Check("response_max_size above 1,024 refused", status.Code(err) == codes.InvalidArgument || lib.ErrHas(err, "InvalidArgument", "response_max_size"), err)
	_, err = dq.ListSponsorships(ctx, &detypes.QueryListSponsorshipsRequest{})
	c.Check("missing sponsor refused", lib.ErrHas(err, "InvalidArgument", "sponsor_corporation_id"), err)
	r, err := dq.ListSponsorships(ctx, &detypes.QueryListSponsorshipsRequest{SponsorCorporationId: 1 << 40})
	c.Check("unknown sponsor lists nothing", err == nil && len(r.Sponsorships) == 0, err, r)

	got, err := lib.CoSponsorship(client, ctx, s.ID, d.ID)
	c.Check("get returns the sponsorship of the key", err == nil && got.SponsorCorporationId == s.ID && got.SponsoredCorporationId == d.ID &&
		got.SpendLimit.Equal(limit) && got.Period != nil && *got.Period == period, err, got)
	_, err = dq.GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsoredCorporationId: a.ID})
	c.Check("get without the sponsor refused", lib.ErrHas(err, "InvalidArgument"), err)
	_, err = dq.GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsorCorporationId: s.ID})
	c.Check("get without the sponsored corporation refused", lib.ErrHas(err, "InvalidArgument"), err)
	_, err = lib.CoSponsorship(client, ctx, s.ID, 1<<40)
	c.Check("get of a missing key not found", c.Absent(err), err)

	// After B's expiration and D's first cycle: B inactive, D active, nothing rewritten by reading.
	if err := lib.WaitForBlockTime(client, ctx, end.Add(time.Second)); err != nil {
		return err
	}
	all, err = list(0)
	f = flags(all)
	c.Check("expired sponsorship inactive though elected; periodic one active past its cycle", err == nil && f[a.ID] && !f[b.ID] && f[d.ID], err, all)
	got, err = lib.CoSponsorship(client, ctx, s.ID, d.ID)
	c.Check("a read after the cycle ended shows the cycle the next check would open: the full limit, a later end", err == nil && got.Expiration != nil &&
		got.Expiration.After(cycle) && got.RemainingSpend.Equal(limit), err, got)
	if err := lib.WaitForBlockTime(client, ctx, lib.ChainNow(client, ctx).Add(2*time.Second)); err != nil {
		return err
	}
	again, err := lib.CoSponsorship(client, ctx, s.ID, d.ID)
	c.Check("the read wrote nothing: a later block gives a later end", err == nil && got != nil && again.Expiration != nil && got.Expiration != nil &&
		again.Expiration.After(*got.Expiration) && again.RemainingSpend.Equal(limit), err, again)
	if _, err := a.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: a.Policy}); err != nil {
		return err
	}
	all, err = list(0)
	f = flags(all)
	c.Check("sponsorship of a corporation that cleared its election inactive", err == nil && !f[a.ID] && len(all) == 3, err, all)
	return c.Err()
}
