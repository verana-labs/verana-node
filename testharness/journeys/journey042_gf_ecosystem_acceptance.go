package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 42, Area: "gf", Name: "Ecosystem framework acceptance: Accept Governance Framework Version and GF-CHECK-3", Run: RunGfEcosystemAcceptanceJourney})
}

// gfSelfCreate has by register a service and self-create an ISSUER entry on it under root.
func gfSelfCreate(client cosmosclient.Client, ctx context.Context, by *lib.Corporation, root uint64) error {
	vsID, err := by.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}
	_, err = by.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: by.Policy, Signer: by.DelegateAddr,
		Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: root, VsId: vsID})
	return err
}

// gfAcceptance returns the acceptance of ecosystem eco by corporation co.
func gfAcceptance(client cosmosclient.Client, ctx context.Context, eco, co uint64) (*gftypes.EcosystemAcceptance, error) {
	r, err := gftypes.NewQueryClient(client.Context()).GetEcosystemAcceptance(ctx, &gftypes.QueryGetEcosystemAcceptanceRequest{EcosystemId: eco, CorporationId: co})
	if err != nil {
		return nil, err
	}
	return &r.Acceptance, nil
}

// gfNotAccepted is the GF-CHECK-3 refusal of corporation co in ecosystem eco until it accepts version.
func gfNotAccepted(err error, co, eco uint64, version uint32) bool {
	return lib.ErrIs(err, gftypes.ErrGFNotAccepted, fmt.Sprintf("corporation %d must accept version %d of the governance framework of ecosystem %d", co, version, eco))
}

// RunGfEcosystemAcceptanceJourney covers Accept Governance Framework Version for an ecosystem: its refusals, the
// acceptance entry and Get Ecosystem Acceptance, the group-proposal path, and GF-CHECK-3 on an accreditation message:
// refused before acceptance, accepted after, a former acceptance within the grace of a new version, never-accepted refused.
func RunGfEcosystemAcceptanceJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	acceptType := detypes.MsgType_MSG_TYPE_ACCEPT_GOVERNANCE_FRAMEWORK_VERSION
	e, err := lib.NewEcosystem(client, ctx, "gf42_e", nil, &actypes.MsgCreateRootAccreditation{}, append(gfMsgTypes, acceptType, detypes.MsgType_MSG_TYPE_ARCHIVE_ECOSYSTEM)...)
	if err != nil {
		return err
	}
	acts := []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION}
	x, err := lib.NewCorporation(client, ctx, "gf42_x", append(acts, acceptType)...)
	if err != nil {
		return err
	}
	y, err := lib.NewCorporation(client, ctx, "gf42_y", acts...)
	if err != nil {
		return err
	}
	params, err := lib.GfParams(client, ctx)
	if err != nil {
		return err
	}
	eco, err := lib.QueryEcosystem(client, ctx, e.ID)
	if err != nil {
		return err
	}
	v1 := eco.Ecosystem.ActiveVersion
	accept := func(by *lib.Corporation, ecosystem uint64, network bool, version uint32) (lib.Events, error) {
		evs, _, err := lib.GfSend(client, ctx, by.Delegate, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: by.Policy, Signer: by.DelegateAddr,
			EcosystemId: ecosystem, Network: network, Version: version})
		return evs, err
	}

	// [MOD-GF-MSG-3-2-1] basic checks
	_, err = accept(x, e.ID, true, v1)
	c.Check("an ecosystem and the network together refused", lib.ErrIs(err, gftypes.ErrInvalidSubject, "exactly one of ecosystem_id and network must be given"), err)
	_, err = accept(x, 0, false, v1)
	c.Check("neither an ecosystem nor the network refused", lib.ErrIs(err, gftypes.ErrInvalidSubject, "exactly one of ecosystem_id and network must be given"), err)
	_, err = accept(x, e.ID, false, 0)
	c.Check("version 0 refused", lib.ErrIs(err, gftypes.ErrInvalidVersion, "version must be >= 1"), err)
	_, err = accept(x, 1<<40, false, v1)
	c.Check("an unknown ecosystem refused", lib.ErrIs(err, gftypes.ErrSubjectNotFound, fmt.Sprintf("ecosystem %d", uint64(1)<<40)), err)
	_, err = accept(e.Corporation, e.ID, false, v1)
	c.Check("the controller of the ecosystem accepts nothing", lib.ErrIs(err, gftypes.ErrControllerAcceptance), err)
	_, err = accept(x, e.ID, false, v1+1)
	c.Check("a version other than the active one refused", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d, the active version of ecosystem %d", v1, e.ID)), err)
	_, err = accept(y, e.ID, false, v1)
	c.Check("a delegate not authorized for the message refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound, acceptType.String()), err)

	// GF-CHECK-3: a corporation acts in an ecosystem once it accepted the version in force.
	_, err = gfAcceptance(client, ctx, e.ID, x.ID)
	c.Check("no acceptance before the first one", c.Absent(err), err)
	c.Check("acting in the ecosystem refused before accepting its framework", gfNotAccepted(gfSelfCreate(client, ctx, x, e.RootID), x.ID, e.ID, v1))
	evs, at, err := lib.GfSend(client, ctx, x.Delegate, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: x.Policy, Signer: x.DelegateAddr, EcosystemId: e.ID, Version: v1})
	ev := evs.First(gftypes.EventTypeAcceptGovernanceFrameworkVersion)
	c.Check("delegate accepts the active version", err == nil, err)
	c.Check("event carries the corporation, the ecosystem, the version and the time", ev.Uint("corporation_id") == x.ID && ev.Uint("ecosystem_id") == e.ID &&
		ev.Uint(gftypes.AttributeKeyVersion) == uint64(v1) && ev["now"] == gfStamp(at) && ev["network"] == "" && ev["msg"] == "", ev)
	acc, err := gfAcceptance(client, ctx, e.ID, x.ID)
	c.Check("acceptance recorded with the version and the block time", err == nil && acc.EcosystemId == e.ID && acc.CorporationId == x.ID &&
		acc.Version == v1 && acc.Accepted.Equal(at.Truncate(time.Second)), err, acc)
	c.Check("acting in the ecosystem once accepted", gfSelfCreate(client, ctx, x, e.RootID) == nil)
	_, err = gfAcceptance(client, ctx, e.ID, e.Corporation.ID)
	c.Check("the controller acted in its ecosystem with no acceptance entry", c.Absent(err) && e.RootID > 0, err)
	_, at2, err := lib.GfSend(client, ctx, x.Delegate, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: x.Policy, Signer: x.DelegateAddr, EcosystemId: e.ID, Version: v1})
	acc, _ = gfAcceptance(client, ctx, e.ID, x.ID)
	c.Check("accepting again renews the acceptance time", err == nil && acc != nil && acc.Version == v1 && acc.Accepted.Equal(at2.Truncate(time.Second)) && at2.After(at), err, acc)

	// A new version: former acceptances hold within its grace, a corporation that never accepted does not.
	v2 := v1 + 1
	if _, _, err := gfAddDoc(client, ctx, e.Corporation, e.ID, "en", fmt.Sprintf("%s?gf42=%d", lib.FixtureDocURL, v2), lib.FixtureDocSRI, v2); err != nil {
		return err
	}
	_, _, err = gfIncrease(client, ctx, e.Corporation, e.ID, params.Params.GfAcceptanceGraceMin)
	c.Check("controller activates a new version with a grace", err == nil, err)
	c.Check("a former acceptance holds within the grace", gfSelfCreate(client, ctx, x, e.RootID) == nil)
	c.Check("a corporation that never accepted is refused within the grace", gfNotAccepted(gfSelfCreate(client, ctx, y, e.RootID), y.ID, e.ID, v2))
	_, err = accept(x, e.ID, false, v1)
	c.Check("the former version can no longer be accepted", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d", v2)), err)

	// The corporation accepts alone, through a group proposal.
	evs, err = y.Propose(client, ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: y.Policy, Signer: y.Policy, EcosystemId: e.ID, Version: v2})
	ev = evs.First(gftypes.EventTypeAcceptGovernanceFrameworkVersion)
	c.Check("corporation accepts through a group proposal", err == nil && ev.Uint("corporation_id") == y.ID && ev.Uint("ecosystem_id") == e.ID, err, ev)
	c.Check("event of the group-proposal path carries the message", strings.Contains(ev["msg"], fmt.Sprintf(`"ecosystem_id":"%d"`, e.ID)), ev)
	acc, err = gfAcceptance(client, ctx, e.ID, y.ID)
	c.Check("acceptance recorded for the group-proposal path", err == nil && acc.Version == v2, err, acc)
	c.Check("the corporation acts once it accepted", gfSelfCreate(client, ctx, y, e.RootID) == nil)
	// Archiving is informational: no message refuses an archived ecosystem.
	_, err = e.Send(client, ctx, &ectypes.MsgArchiveEcosystem{Corporation: e.Policy, Signer: e.DelegateAddr, Id: e.ID, Archive: true})
	c.Check("controller archives the ecosystem", err == nil, err)
	_, err = accept(x, e.ID, false, v2)
	acc, _ = gfAcceptance(client, ctx, e.ID, x.ID)
	c.Check("delegate accepts the new version of the archived ecosystem", err == nil && acc != nil && acc.Version == v2, err, acc)
	c.Check("acting in the archived ecosystem under the new version", gfSelfCreate(client, ctx, x, e.RootID) == nil)
	_, _, err = gfAddDoc(client, ctx, e.Corporation, e.ID, "en", fmt.Sprintf("%s?gf42=%d", lib.FixtureDocURL, v2+1), lib.FixtureDocSRI, v2+1)
	c.Check("controller drafts a version of the archived ecosystem", err == nil, err)

	return c.Err()
}
