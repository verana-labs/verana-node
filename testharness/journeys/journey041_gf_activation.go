package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func init() {
	Register(Journey{ID: 41, Area: "gf", Name: "Governance framework activation: corporation and ecosystem versions, acceptance deadlines", Run: RunGfActivationJourney})
}

// gfIncrease has by's delegate activate the next version of ecosystem eco's framework or, when eco is 0, of its own.
func gfIncrease(client cosmosclient.Client, ctx context.Context, by *lib.Corporation, eco uint64, grace time.Duration) (lib.Events, time.Time, error) {
	return lib.GfSend(client, ctx, by.Delegate, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: by.Policy, Signer: by.DelegateAddr,
		EcosystemId: eco, AcceptanceGrace: grace})
}

// gfStamp is t as events carry it.
func gfStamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// gfDeadline is the acceptance deadline a corporation or an ecosystem stores for an activation at at with grace:
// its records keep timestamps at second precision.
func gfDeadline(at time.Time, grace time.Duration) time.Time {
	return at.Add(grace).Truncate(time.Second)
}

// gfActivation checks the event of an activation at block time at of version with grace, and its version entry.
func gfActivation(c *lib.Checks, client cosmosclient.Client, ctx context.Context, name string, evs lib.Events, at time.Time, version uint32, grace time.Duration) uint64 {
	ev := evs.First(gftypes.EventTypeIncreaseActiveGovernanceFrameworkVersion)
	id := ev.Uint(gftypes.AttributeKeyGFVersionID)
	v, err := gfGetVersion(client, ctx, id, "")
	c.Check(name+": event carries the version, its activation and the acceptance deadline", ev.Uint(gftypes.AttributeKeyVersion) == uint64(version) &&
		ev[gftypes.AttributeKeyActiveSince] == gfStamp(at) && ev[gftypes.AttributeKeyAcceptanceDeadline] == gfStamp(at.Add(grace)), ev)
	c.Check(name+": version active since the block time", err == nil && v.Version == version && v.ActiveSince != nil && v.ActiveSince.Equal(at.Truncate(time.Second)), err, v)
	return id
}

// RunGfActivationJourney covers Increase Active Governance Framework Version for a corporation's and an ecosystem's
// framework: its refusals, the acceptance grace and deadline, the replacement of a running grace, the group-proposal path.
func RunGfActivationJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "gf41_e", nil, nil, gfMsgTypes...)
	if err != nil {
		return err
	}
	o, err := lib.NewCorporation(client, ctx, "gf41_o", gfMsgTypes...)
	if err != nil {
		return err
	}
	params, err := lib.GfParams(client, ctx)
	if err != nil {
		return err
	}
	min := params.Params.GfAcceptanceGraceMin
	corp := func() *cotypes.CorporationWithGF {
		co, err := lib.QueryCorporation(client, ctx, e.Corporation.ID)
		if err != nil {
			return &cotypes.CorporationWithGF{}
		}
		return &co.Corporation
	}
	eco := func(activeOnly bool) *ectypes.EcosystemWithVersions {
		r, err := ectypes.NewQueryClient(client.Context()).GetEcosystem(ctx, &ectypes.QueryGetEcosystemRequest{Id: e.ID, ActiveGfOnly: activeOnly})
		if err != nil {
			return &ectypes.EcosystemWithVersions{}
		}
		return &r.Ecosystem
	}
	addDoc := func(eco uint64, lang string, v uint32) error {
		_, _, err := gfAddDoc(client, ctx, e.Corporation, eco, lang, fmt.Sprintf("%s?gf41=%d-%s", lib.FixtureDocURL, v, lang), lib.FixtureDocSRI, v)
		return err
	}

	// The corporation's own framework.
	co := corp()
	active := co.ActiveVersion
	next := active + 1
	c.Check("no acceptance deadline before the first activation", co.AcceptanceDeadline == nil, co.AcceptanceDeadline)
	_, _, err = gfIncrease(client, ctx, e.Corporation, 0, min)
	c.Check("activating with no next version refused", lib.ErrIs(err, gftypes.ErrNoActivatableVersion, fmt.Sprintf("no GFV for next version %d", next)), err)
	c.Check("add the next version in another language only", addDoc(0, "fr", next) == nil)
	_, _, err = gfIncrease(client, ctx, e.Corporation, 0, min)
	c.Check("activating with no document in the corporation's language refused", lib.ErrIs(err, gftypes.ErrMissingDefaultLang), err)
	c.Check("add the document in the corporation's language", addDoc(0, "en", next) == nil)
	_, _, err = gfIncrease(client, ctx, e.Corporation, 0, 0)
	c.Check("a missing acceptance_grace refused", lib.ErrIs(err, gftypes.ErrAcceptanceGraceTooShort, "acceptance_grace is required"), err)
	_, _, err = gfIncrease(client, ctx, e.Corporation, 0, min-time.Second)
	c.Check("an acceptance_grace shorter than gf_acceptance_grace_min refused", lib.ErrIs(err, gftypes.ErrAcceptanceGraceTooShort, fmt.Sprintf("%s < %s", min-time.Second, min)), err)

	evs, at, err := gfIncrease(client, ctx, e.Corporation, 0, min)
	c.Check("activation with a grace of exactly gf_acceptance_grace_min", err == nil, err)
	ev := evs.First(gftypes.EventTypeIncreaseActiveGovernanceFrameworkVersion)
	c.Check("event carries the corporation, no ecosystem, no message on the delegate path", ev.Uint("corporation_id") == e.Corporation.ID &&
		ev["ecosystem_id"] == "" && ev["network"] == "" && ev["msg"] == "", ev)
	gfActivation(&c, client, ctx, "corporation", evs, at, next, min)
	co = corp()
	c.Check("corporation active version and acceptance deadline = activation + grace", co.ActiveVersion == next && co.AcceptanceDeadline != nil &&
		co.AcceptanceDeadline.Equal(gfDeadline(at, min)), co.ActiveVersion, co.AcceptanceDeadline)
	only, err := cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: e.Corporation.ID, ActiveGfOnly: true})
	c.Check("the active version alone with active_gf_only", err == nil && len(only.Corporation.Versions) == 1 && only.Corporation.Versions[0].Version == next, err)
	_, _, err = gfAddDoc(client, ctx, e.Corporation, 0, "en", lib.FixtureDocURL, lib.FixtureDocSRI, next)
	c.Check("the version just activated can no longer be edited", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("must be greater than active_version %d", next)), err)

	// A second activation during a grace replaces the deadline, even by an earlier one.
	long := min + 2*time.Hour
	c.Check("add a further version", addDoc(0, "en", next+1) == nil)
	_, at1, err := gfIncrease(client, ctx, e.Corporation, 0, long)
	co = corp()
	c.Check("activation with a longer grace", err == nil && co.ActiveVersion == next+1 && co.AcceptanceDeadline != nil && co.AcceptanceDeadline.Equal(gfDeadline(at1, long)), err, co.AcceptanceDeadline)
	c.Check("add a further version", addDoc(0, "en", next+2) == nil)
	_, at2, err := gfIncrease(client, ctx, e.Corporation, 0, min)
	co = corp()
	c.Check("a new activation during the grace replaces the deadline by its own, earlier one", err == nil && co.ActiveVersion == next+2 &&
		co.AcceptanceDeadline != nil && co.AcceptanceDeadline.Equal(gfDeadline(at2, min)) && co.AcceptanceDeadline.Before(gfDeadline(at1, long)), err, co.AcceptanceDeadline)

	// The corporation activates alone, through a group proposal.
	url := fmt.Sprintf("%s?gf41=group-%d", lib.FixtureDocURL, next+3)
	evs, err = e.Propose(client, ctx,
		&gftypes.MsgAddGovernanceFrameworkDocument{Corporation: e.Policy, Signer: e.Policy, DocLanguage: "en", DocUrl: url, DocDigestSri: lib.FixtureDocSRI, Version: next + 3},
		&gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: e.Policy, Signer: e.Policy, AcceptanceGrace: min})
	ev = evs.First(gftypes.EventTypeIncreaseActiveGovernanceFrameworkVersion)
	c.Check("corporation adds and activates a version through a group proposal", err == nil && ev.Uint(gftypes.AttributeKeyVersion) == uint64(next+3) &&
		corp().ActiveVersion == next+3, err, ev)
	c.Check("event of the group-proposal path carries the message", ev.Uint("corporation_id") == e.Corporation.ID && strings.Contains(ev["msg"], "acceptance_grace"), ev)

	// An ecosystem's framework: its controller only.
	_, _, err = gfIncrease(client, ctx, e.Corporation, 1<<40, min)
	c.Check("an unknown ecosystem refused", lib.ErrIs(err, gftypes.ErrSubjectNotFound, fmt.Sprintf("ecosystem %d", uint64(1)<<40)), err)
	_, _, err = gfIncrease(client, ctx, o, e.ID, min)
	c.Check("a corporation that does not control the ecosystem refused", lib.ErrIs(err, gftypes.ErrSubjectNotControlled), err)
	en := eco(false)
	ecoNext := en.ActiveVersion + 1
	c.Check("no ecosystem acceptance deadline before its first activation", en.AcceptanceDeadline == nil, en.AcceptanceDeadline)
	_, _, err = gfIncrease(client, ctx, e.Corporation, e.ID, min)
	c.Check("activating an ecosystem version that does not exist refused", lib.ErrIs(err, gftypes.ErrNoActivatableVersion, fmt.Sprintf("no GFV for next version %d", ecoNext)), err)
	c.Check("add the ecosystem's next version in another language only", addDoc(e.ID, "fr", ecoNext) == nil)
	_, _, err = gfIncrease(client, ctx, e.Corporation, e.ID, min)
	c.Check("activating with no document in the ecosystem's language refused", lib.ErrIs(err, gftypes.ErrMissingDefaultLang), err)
	c.Check("add the document in the ecosystem's language", addDoc(e.ID, "en", ecoNext) == nil)
	_, _, err = gfIncrease(client, ctx, e.Corporation, e.ID, min-time.Second)
	c.Check("an ecosystem grace shorter than gf_acceptance_grace_min refused", lib.ErrIs(err, gftypes.ErrAcceptanceGraceTooShort), err)
	evs, at, err = gfIncrease(client, ctx, e.Corporation, e.ID, min)
	ev = evs.First(gftypes.EventTypeIncreaseActiveGovernanceFrameworkVersion)
	c.Check("controller activates the ecosystem's next version", err == nil && ev.Uint("ecosystem_id") == e.ID && ev.Uint("corporation_id") == e.Corporation.ID && ev["msg"] == "", err, ev)
	gfActivation(&c, client, ctx, "ecosystem", evs, at, ecoNext, min)
	en = eco(false)
	c.Check("ecosystem active version and acceptance deadline = activation + grace", en.ActiveVersion == ecoNext && en.AcceptanceDeadline != nil &&
		en.AcceptanceDeadline.Equal(gfDeadline(at, min)), en.ActiveVersion, en.AcceptanceDeadline)
	ea := eco(true)
	c.Check("the ecosystem's active version alone with active_gf_only", len(ea.Versions) == 1 && ea.Versions[0].Version == ecoNext, ea.Versions)
	c.Check("the corporation's framework unchanged by the ecosystem's", corp().ActiveVersion == next+3)

	// A language tag is case-insensitive (BCP 47): a document "EN" is in the corporation's language "en".
	c.Check("add a further version in the upper-case tag of the corporation's language", addDoc(0, "EN", next+4) == nil)
	_, _, err = gfIncrease(client, ctx, e.Corporation, 0, min)
	c.Check("activating with the subject's language in another case", err == nil, err)

	// The network framework is the council's.
	_, err = e.Send(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Signer: e.DelegateAddr, Network: true, AcceptanceGrace: min})
	c.Check("a network activation signed by a delegate refused", lib.ErrIs(err, gftypes.ErrInvalidSigner, "expected "+lib.CouncilAuthority()), err)
	_, err = e.Send(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: e.Policy, Signer: e.DelegateAddr, Network: true, AcceptanceGrace: min})
	c.Check("a network activation naming a corporation refused", lib.ErrIs(err, gftypes.ErrInvalidSubject, "corporation and ecosystem_id must be absent"), err)

	return c.Err()
}
