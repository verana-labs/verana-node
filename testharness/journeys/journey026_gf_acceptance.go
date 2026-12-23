package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 26, Area: "gf", Name: "Governance framework acceptance by corporations and delegates", Run: RunGFAcceptanceJourney, Needs: []string{"council", "local"}})
}

// setGraceMin has the council set gf_acceptance_grace_min.
func setGraceMin(ctx context.Context, client cosmosclient.Client, grace time.Duration) error {
	return lib.CouncilAct(client, ctx, "set gf_acceptance_grace_min", &gftypes.MsgUpdateParams{Signer: lib.CouncilAuthority(), Params: gftypes.Params{GfAcceptanceGraceMin: grace}, Keys: []string{"gf_acceptance_grace_min"}})
}

// RunGFAcceptanceJourney covers the acceptance of governance frameworks: a corporation acting in an
// ecosystem accepts its active version, and a delegate the active version of its corporation, each
// within the acceptance grace of a new version; and every corporation the version in force of the
// network framework. It leaves a long network grace open, so that the corporations of other journeys keep acting.
func RunGFAcceptanceJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	gfMsgs := []detypes.MsgType{detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT, detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION}
	e, err := lib.NewEcosystem(client, ctx, "gfa_e", nil, &actypes.MsgCreateRootAccreditation{}, gfMsgs...)
	if err != nil {
		return err
	}
	x, err := lib.NewCorporation(client, ctx, "gfa_x", append(gfMsgs, detypes.MsgType_MSG_TYPE_ACCEPT_GOVERNANCE_FRAMEWORK_VERSION,
		detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)...)
	if err != nil {
		return err
	}
	gfQ := gftypes.NewQueryClient(client.Context())
	selfCreate := func() error {
		vsID, err := x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		if err != nil {
			return err
		}
		_, err = x.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: x.Policy, Signer: x.DelegateAddr,
			Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: e.RootID, VsId: vsID})
		return err
	}
	accept := func(version uint32) error {
		_, err := x.Send(client, ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: x.Policy, Signer: x.DelegateAddr, EcosystemId: e.ID, Version: version})
		return err
	}
	// newVersion adds version of the framework of the ecosystem, or of corporation x when ecosystem is 0, and activates it.
	newVersion := func(subject *lib.Corporation, ecosystem uint64, version uint32, grace time.Duration) error {
		if _, err := subject.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: subject.Policy, Signer: subject.DelegateAddr,
			EcosystemId: ecosystem, DocLanguage: "en", DocUrl: fmt.Sprintf("%s?v=%d", lib.FixtureDocURL, version), DocDigestSri: lib.FixtureDocSRI, Version: version}); err != nil {
			return err
		}
		_, err := subject.Send(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: subject.Policy, Signer: subject.DelegateAddr,
			EcosystemId: ecosystem, AcceptanceGrace: grace})
		return err
	}

	// GF-CHECK-3: a corporation acts in an ecosystem only under its active version.
	c.Check("acting in an ecosystem refused before accepting its framework", lib.ErrHas(selfCreate(), "must accept version 1 of the governance framework of ecosystem"))
	c.Check("accepting a version other than the active one refused", lib.ErrHas(accept(2), "version must be 1"))
	c.Check("accept the active version", accept(1) == nil)
	acc, err := gfQ.GetEcosystemAcceptance(ctx, &gftypes.QueryGetEcosystemAcceptanceRequest{EcosystemId: e.ID, CorporationId: x.ID})
	c.Check("acceptance recorded", err == nil && acc.Acceptance.Version == 1, err)
	c.Check("acting in the ecosystem once accepted", selfCreate() == nil)

	params, err := gfQ.Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	min := params.Params.GfAcceptanceGraceMin
	c.Check("a grace shorter than gf_acceptance_grace_min refused", lib.ErrHas(newVersion(e.Corporation, e.ID, 2, min-time.Second), "shorter than gf_acceptance_grace_min"))
	if err := setGraceMin(ctx, client, 5*time.Second); err != nil {
		return err
	}
	networkChanged, reopened := false, false
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if networkChanged && !reopened {
			if reopen := lib.GfReopenNetworkGrace(client, ctx, gfReopenGrace); reopen != nil && err == nil {
				err = reopen
			}
		}
		if restore := setGraceMin(ctx, client, min); restore != nil && err == nil {
			err = restore
		}
	}()
	_, err = e.Send(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: e.Policy, Signer: e.DelegateAddr, EcosystemId: e.ID, AcceptanceGrace: 20 * time.Second})
	c.Check("ecosystem activates version 2 with a 20s grace", err == nil, err)
	c.Check("the former acceptance holds within the grace", selfCreate() == nil)
	eco, err := lib.QueryEcosystem(client, ctx, e.ID)
	if err != nil {
		return err
	}
	if eco.Ecosystem.AcceptanceDeadline != nil {
		if err := lib.WaitForBlockTime(client, ctx, eco.Ecosystem.AcceptanceDeadline.Add(time.Second)); err != nil {
			return err
		}
	}
	c.Check("the former acceptance refused after the grace", lib.ErrHas(selfCreate(), "must accept version 2 of the governance framework of ecosystem"))
	c.Check("accept version 2", accept(2) == nil && selfCreate() == nil)

	// GF-CHECK-2: a delegate acts only under the active version of its corporation's framework.
	c.Check("corporation activates version 2 of its framework with a 5s grace", newVersion(x, 0, 2, 5*time.Second) == nil)
	co, err := lib.QueryCorporation(client, ctx, x.ID)
	if err != nil || co.Corporation.AcceptanceDeadline == nil {
		return fmt.Errorf("corporation %d acceptance deadline: %v", x.ID, err)
	}
	if err := lib.WaitForBlockTime(client, ctx, co.Corporation.AcceptanceDeadline.Add(time.Second)); err != nil {
		return err
	}
	_, err = x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("delegate refused after the grace", lib.ErrHas(err, "must accept version 2 of the governance framework of corporation"), err)
	_, err = lib.Send(client, ctx, x.Delegate, &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: x.DelegateAddr, CorporationId: x.ID, Version: 1})
	c.Check("delegate accepting a former version refused", lib.ErrHas(err, "version must be 2"), err)
	_, err = lib.Send(client, ctx, x.Delegate, &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: x.DelegateAddr, CorporationId: x.ID, Version: 2})
	c.Check("delegate accepts version 2", err == nil, err)
	a, err := detypes.NewQueryClient(client.Context()).GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: x.ID, Delegate: x.DelegateAddr})
	c.Check("authorization records version 2", err == nil && a.DelegateAuthorization.AcceptedCgfVersion == 2, err)
	_, err = x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("delegate acts again", err == nil, err)

	// GF-CHECK-1: a corporation acts only under the network framework version in force, or within its grace.
	council := lib.CouncilAuthority()
	ng, err := gfQ.Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	next := ng.NgfVersion + 1
	_, err = x.Propose(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Signer: x.Policy, Network: true, AcceptanceGrace: time.Minute})
	c.Check("network framework activation refused to a corporation", lib.ErrHas(err, "expected "+council), err)
	// The council account pays the creation fee of a network document.
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, council, lib.Uvna(math.NewInt(10_000_000))); err != nil {
		return err
	}
	networkChanged = true
	err = lib.CouncilAct(client, ctx, "activate a network framework version",
		&gftypes.MsgAddGovernanceFrameworkDocument{Signer: council, Network: true, DocLanguage: "en", DocUrl: fmt.Sprintf("%s?ngf=%d", lib.FixtureDocURL, next),
			DocDigestSri: lib.FixtureDocSRI, Version: next},
		&gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Signer: council, Network: true, AcceptanceGrace: 30 * time.Second})
	if err != nil {
		return err
	}
	if ng, err = gfQ.Params(ctx, &gftypes.QueryParamsRequest{}); err != nil {
		return err
	}
	if !c.Check("council activates a new network framework version with a 30s grace", ng.NgfVersion == next && ng.NgfAcceptanceDeadline != nil, ng) {
		return c.Err()
	}
	_, err = x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("the former network acceptance holds within the grace", err == nil, err)
	if err := lib.WaitForBlockTime(client, ctx, ng.NgfAcceptanceDeadline.Add(time.Second)); err != nil {
		return err
	}
	_, err = x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("corporation refused after the network grace", lib.ErrHas(err, fmt.Sprintf("must accept version %d of the network governance framework", next)), err)
	_, err = x.Send(client, ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: x.Policy, Signer: x.DelegateAddr, Network: true, Version: next})
	co, _ = lib.QueryCorporation(client, ctx, x.ID)
	c.Check("corporation accepts the network version in force", err == nil && co != nil && co.Corporation.AcceptedNgfVersion == next, err)
	_, err = x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("corporation acts again", err == nil, err)

	// Leave the chain usable: a long grace for every corporation, whatever network version it accepted.
	_, err = e.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: e.Policy, Signer: e.DelegateAddr, EcosystemId: e.ID, DocLanguage: "en",
		DocUrl: fmt.Sprintf("%s?v=%d", lib.FixtureDocURL, 3), DocDigestSri: lib.FixtureDocSRI, Version: 3})
	c.Check("a corporation that did not accept the network version is refused", lib.ErrHas(err, fmt.Sprintf("must accept version %d of the network governance framework", next)), err)
	err = lib.GfReopenNetworkGrace(client, ctx, gfReopenGrace)
	reopened = err == nil
	c.Check("council reopens a long network grace", err == nil, err)
	_, err = e.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: e.Policy, Signer: e.DelegateAddr, EcosystemId: e.ID, DocLanguage: "en",
		DocUrl: fmt.Sprintf("%s?v=%d", lib.FixtureDocURL, 3), DocDigestSri: lib.FixtureDocSRI, Version: 3})
	c.Check("and acts again within it", err == nil, err)

	return c.Err()
}
