package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

func init() {
	Register(Journey{ID: 45, Area: "gf", Name: "Governance framework parameters: List and Update Module Parameters", Run: RunGfParamsJourney, Needs: []string{"council"}})
}

// RunGfParamsJourney covers List Module Parameters (the network governance group and the version in force) and
// Update Module Parameters: council only, a positive gf_acceptance_grace_min, and its effect on an activation.
func RunGfParamsJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	x, err := lib.NewCorporation(client, ctx, "gf45_x", gfMsgTypes...)
	if err != nil {
		return err
	}
	p0, err := lib.GfParams(client, ctx)
	if err != nil {
		return err
	}
	min0 := p0.Params.GfAcceptanceGraceMin

	// [MOD-GF-QRY-3] the parameters, the network governance group and the version in force.
	var inForce, prev uint32
	ordered, network := true, true
	for _, id := range p0.NetworkGovernanceFrameworkVersions {
		v, err := gfGetVersion(client, ctx, id, "")
		if err != nil {
			network = false
			continue
		}
		network = network && v.EcosystemId == 0 && v.CorporationId == 0
		ordered = ordered && v.Version > prev
		prev = v.Version
		if v.ActiveSince != nil {
			inForce = v.Version
		}
	}
	c.Check("Params: a positive gf_acceptance_grace_min and the council account", min0 > 0 && p0.CouncilAccount == lib.CouncilAuthority(), p0)
	c.Check("Params: the network versions, in version order, owned by no subject", len(p0.NetworkGovernanceFrameworkVersions) > 0 && ordered && network, p0.NetworkGovernanceFrameworkVersions)
	c.Check("Params: ngf_version is the last active network version", p0.NgfVersion == inForce && inForce > 0, p0.NgfVersion, " != ", inForce)

	// [MOD-GF-MSG-5-2-1] the council only.
	update := &gftypes.MsgUpdateParams{Signer: x.DelegateAddr, Params: gftypes.NewParams(time.Hour, 0), Keys: []string{"gf_acceptance_grace_min"}}
	_, err = x.Send(client, ctx, update)
	c.Check("Update Module Parameters signed by an account refused", lib.ErrIs(err, gftypes.ErrInvalidSigner, "expected "+lib.CouncilAuthority()), err)
	_, err = x.Propose(client, ctx, &gftypes.MsgUpdateParams{Signer: x.Policy, Params: gftypes.NewParams(time.Hour, 0), Keys: []string{"gf_acceptance_grace_min"}})
	c.Check("Update Module Parameters from a corporation's proposal refused", lib.ErrIs(err, gftypes.ErrInvalidSigner, "expected "+lib.CouncilAuthority()), err)
	_, _, err = lib.GfCouncilExec(client, ctx, "zero gf_acceptance_grace_min", &gftypes.MsgUpdateParams{Signer: lib.CouncilAuthority(), Params: gftypes.NewParams(0, 0), Keys: []string{"gf_acceptance_grace_min"}})
	c.Check("a gf_acceptance_grace_min of zero refused", lib.ErrIs(err, gftypes.ErrInvalidParams, "gf_acceptance_grace_min must be a positive whole number of seconds"), err)
	_, _, err = lib.GfCouncilExec(client, ctx, "negative gf_acceptance_grace_min", &gftypes.MsgUpdateParams{Signer: lib.CouncilAuthority(), Params: gftypes.NewParams(-time.Hour, 0), Keys: []string{"gf_acceptance_grace_min"}})
	c.Check("a negative gf_acceptance_grace_min refused", lib.ErrIs(err, gftypes.ErrInvalidParams, "gf_acceptance_grace_min must be a positive whole number of seconds"), err)

	min1 := min0 + time.Hour
	evs, _, err := lib.GfCouncilExec(client, ctx, "raise gf_acceptance_grace_min", &gftypes.MsgUpdateParams{Signer: lib.CouncilAuthority(), Params: gftypes.NewParams(min1, 0), Keys: []string{"gf_acceptance_grace_min"}})
	restored := false
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if restored {
			return
		}
		if rerr := lib.GfSetGraceMin(client, ctx, min0); rerr != nil && err == nil {
			err = rerr
		}
	}()
	ev := evs.First(gftypes.EventTypeUpdateModuleParameters)
	c.Check("council updates gf_acceptance_grace_min", err == nil && ev["module"] == gftypes.ModuleName && strings.Contains(ev["msg"], fmt.Sprintf("%.0fs", min1.Seconds())), err, ev)
	p, _ := lib.GfParams(client, ctx)
	c.Check("Params return the new value, the network group unchanged", p != nil && p.Params.GfAcceptanceGraceMin == min1 && p.NgfVersion == p0.NgfVersion &&
		len(p.NetworkGovernanceFrameworkVersions) == len(p0.NetworkGovernanceFrameworkVersions), p)

	// The new minimum applies to the next activation.
	co, err := lib.QueryCorporation(client, ctx, x.ID)
	if err != nil {
		return err
	}
	next := co.Corporation.ActiveVersion + 1
	if _, _, err := gfAddDoc(client, ctx, x, 0, "en", fmt.Sprintf("%s?gf45=%d", lib.FixtureDocURL, next), lib.FixtureDocSRI, next); err != nil {
		return err
	}
	_, _, err = gfIncrease(client, ctx, x, 0, min0)
	c.Check("a grace of the former minimum refused", lib.ErrIs(err, gftypes.ErrAcceptanceGraceTooShort, fmt.Sprintf("%s < %s", min0, min1)), err)
	_, _, err = gfIncrease(client, ctx, x, 0, min1)
	c.Check("a grace of the new minimum accepted", err == nil, err)

	err = lib.GfSetGraceMin(client, ctx, min0)
	restored = err == nil
	p, _ = lib.GfParams(client, ctx)
	c.Check("council restores the former minimum", err == nil && p != nil && p.Params.GfAcceptanceGraceMin == min0, err, p)
	return c.Err()
}
