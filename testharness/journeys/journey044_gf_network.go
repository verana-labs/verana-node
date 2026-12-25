package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 44, Area: "gf", Name: "Network governance framework: council drafts, activation, grace and GF-CHECK-1", Run: RunGfNetworkJourney, Needs: []string{"council", "local"}})
}

// gfReopenGrace is the grace a journey that activates a network framework version leaves open at its end, so that
// every corporation of the chain acts whatever version it accepted.
const gfReopenGrace = 365 * 24 * time.Hour

// gfShortGraceMin is the gf_acceptance_grace_min the council journeys run with, to see a grace end.
const gfShortGraceMin = 5 * time.Second

// gfCreateCorporationMsg is a Create Corporation of signer alone, accepting network framework version ngf.
func gfCreateCorporationMsg(client cosmosclient.Client, ctx context.Context, signer string, ngf uint32) (*cotypes.MsgCreateCorporation, error) {
	policy, err := codectypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Minute}})
	if err != nil {
		return nil, err
	}
	return &cotypes.MsgCreateCorporation{Signer: signer, Members: []cotypes.Member{{Address: signer, Weight: "1"}}, DecisionPolicy: policy,
		Vid: lib.GenerateUniqueDID(client, ctx), Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, NgfVersion: ngf}, nil
}

// gfNetworkRefused is the GF-CHECK-1 refusal of corporation co until it accepts network version.
func gfNetworkRefused(err error, co uint64, version uint32) bool {
	return lib.ErrIs(err, gftypes.ErrGFNotAccepted, fmt.Sprintf("corporation %d must accept version %d of the network governance framework", co, version))
}

// gfNetworkDoc is a council document of network framework version v.
func gfNetworkDoc(lang, url string, v uint32) *gftypes.MsgAddGovernanceFrameworkDocument {
	return &gftypes.MsgAddGovernanceFrameworkDocument{Signer: lib.CouncilAuthority(), Network: true, DocLanguage: lang, DocUrl: url, DocDigestSri: lib.FixtureDocSRI, Version: v}
}

// gfNetworkIncrease is a council activation of the network framework's draft.
func gfNetworkIncrease(grace time.Duration) *gftypes.MsgIncreaseActiveGovernanceFrameworkVersion {
	return &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Signer: lib.CouncilAuthority(), Network: true, AcceptanceGrace: grace}
}

// RunGfNetworkJourney covers the network governance framework: council-only documents and activation, the draft and
// version rules, Params, the version in force at Create Corporation and Accept Governance Framework Version, and
// GF-CHECK-1 on the delegate, group-proposal and VS account paths within and after a grace, a second activation
// replacing a running grace, and the re-acceptance through a group proposal. It leaves a long grace open.
func RunGfNetworkJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	p0, err := lib.GfParams(client, ctx)
	if err != nil {
		return err
	}
	if last, lerr := gfGetVersion(client, ctx, p0.NetworkGovernanceFrameworkVersions[len(p0.NetworkGovernanceFrameworkVersions)-1], ""); lerr != nil || last.ActiveSince == nil {
		// a draft left by an interrupted run is activated first
		if err := lib.GfReopenNetworkGrace(client, ctx, gfReopenGrace); err != nil {
			return err
		}
		if p0, err = lib.GfParams(client, ctx); err != nil {
			return err
		}
	}
	n := p0.NgfVersion
	x, err := lib.NewCorporation(client, ctx, "gf44_x", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_ACCEPT_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return err
	}
	vsaID, vsa, vsaAddr, err := x.NewVSAccount(client, ctx, "gf44_vsa", lib.Uvna(math.NewInt(50_000_000)), detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	if err != nil {
		return err
	}
	g, err := lib.NewCorporation(client, ctx, "gf44_g", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM)
	if err != nil {
		return err
	}
	ecoID, err := g.CreateEcosystem(client, ctx)
	if err != nil {
		return err
	}
	signer, signerAddr, err := lib.Account(client, ctx, lib.Unique("gf44_founder"))
	if err != nil {
		return err
	}
	byDelegate := func() error {
		_, err := x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		return err
	}
	byGroup := func() error {
		_, err := x.Propose(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: x.Policy, Signer: x.Policy, Vid: lib.GenerateUniqueDID(client, ctx)})
		return err
	}
	byVSAccount := func() error {
		_, err := lib.Send(client, ctx, vsa, &ditypes.MsgStoreDigest{Corporation: x.Policy, Signer: vsaAddr, Digest: lib.Digest(lib.Unique("gf44")), VsId: vsaID})
		return err
	}
	nonDelegable := func() error {
		_, err := x.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: x.Policy})
		return err
	}
	createWith := func(ngf uint32) error {
		msg, err := gfCreateCorporationMsg(client, ctx, signerAddr, ngf)
		if err != nil {
			return err
		}
		_, err = lib.Send(client, ctx, signer, msg)
		return err
	}
	acceptNetwork := func(version uint32) error {
		_, err := x.Send(client, ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: x.Policy, Signer: x.DelegateAddr, Network: true, Version: version})
		return err
	}

	if err := lib.GfSetGraceMin(client, ctx, gfShortGraceMin); err != nil {
		return err
	}
	reopened := false
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if !reopened {
			if rerr := lib.GfReopenNetworkGrace(client, ctx, gfReopenGrace); rerr != nil && err == nil {
				err = rerr
			}
		}
		if rerr := lib.GfSetGraceMin(client, ctx, p0.Params.GfAcceptanceGraceMin); rerr != nil && err == nil {
			err = rerr
		}
	}()

	// Documents of the network framework: the council only, the draft or the version after the one in force.
	_, err = x.Propose(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Signer: x.Policy, Network: true, DocLanguage: "en",
		DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, Version: n + 1})
	c.Check("a network document from a corporation's proposal refused", lib.ErrIs(err, gftypes.ErrInvalidSigner, "expected "+lib.CouncilAuthority()), err)
	_, _, err = lib.GfCouncilExec(client, ctx, "skip a network version", gfNetworkDoc("en", lib.FixtureDocURL, n+2))
	c.Check("a network version other than the next one refused", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d", n+1)), err)
	urlEn := fmt.Sprintf("%s?ngf=%d-en", lib.FixtureDocURL, n+1)
	evs, at, err := lib.GfCouncilExec(client, ctx, "draft a network version", gfNetworkDoc("en", urlEn, n+1), gfNetworkDoc("fr", urlEn+"-fr", n+1))
	adds := evs.Of(gftypes.EventTypeAddGovernanceFrameworkDocument)
	c.Check("council drafts the next network version in two languages", err == nil && len(adds) == 2, err, adds)
	var draft uint64
	if len(adds) == 2 {
		draft = adds[0].Uint(gftypes.AttributeKeyGFVersionID)
		c.Check("events carry the network version and the message, no corporation", draft > 0 && adds[1][gftypes.AttributeKeyGFVersionID] == adds[0][gftypes.AttributeKeyGFVersionID] &&
			adds[0]["corporation_id"] == "" && strings.Contains(adds[0]["msg"], urlEn), adds)
	}
	v, verr := gfGetVersion(client, ctx, draft, "")
	c.Check("draft owned by no subject, created now, not active", verr == nil && v.EcosystemId == 0 && v.CorporationId == 0 && v.Version == n+1 &&
		v.ActiveSince == nil && v.Created.Equal(at.Truncate(time.Second)) && len(v.Documents) == 2, verr, v)
	pref, _ := gfGetVersion(client, ctx, draft, "it")
	c.Check("a network version with no document in the preferred language returns its earliest", pref != nil && len(pref.Documents) == 1 && pref.Documents[0].Language == "en", pref)
	p, _ := lib.GfParams(client, ctx)
	c.Check("Params list the draft, the version in force unchanged", p != nil && len(p.NetworkGovernanceFrameworkVersions) == len(p0.NetworkGovernanceFrameworkVersions)+1 &&
		p.NetworkGovernanceFrameworkVersions[len(p.NetworkGovernanceFrameworkVersions)-1] == draft && p.NgfVersion == n && p.CouncilAccount == lib.CouncilAuthority(), p)
	c.Check("a draft is not in force at Create Corporation", lib.ErrIs(createWith(n+1), cotypes.ErrNgfVersionNotInForce, fmt.Sprintf("ngf_version %d, version in force %d", n+1, n)))
	c.Check("a draft cannot be accepted", lib.ErrIs(acceptNetwork(n+1), gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d, the network governance framework version in force", n)))
	_, _, err = lib.GfCouncilExec(client, ctx, "skip the draft", gfNetworkDoc("en", lib.FixtureDocURL, n+2))
	c.Check("a version other than the draft refused", lib.ErrIs(err, gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d, the draft", n+1)), err)

	// Activation by the council: the version in force changes, its grace opens.
	grace := 45 * time.Second
	urlEn2 := urlEn + "-2"
	evs, at, err = lib.GfCouncilExec(client, ctx, "activate the network draft", gfNetworkDoc("en", urlEn2, n+1), gfNetworkIncrease(grace))
	ev := evs.First(gftypes.EventTypeIncreaseActiveGovernanceFrameworkVersion)
	if !c.Check("council replaces the draft's document and activates it", err == nil && ev.Uint(gftypes.AttributeKeyGFVersionID) == draft, err, ev) {
		return c.Err()
	}
	c.Check("activation event carries the network, the version, its activation, the deadline and the message", ev[gftypes.AttributeKeyNetwork] == "true" &&
		ev.Uint(gftypes.AttributeKeyVersion) == uint64(n+1) && ev[gftypes.AttributeKeyActiveSince] == gfStamp(at) &&
		ev[gftypes.AttributeKeyAcceptanceDeadline] == gfStamp(at.Add(grace)) && ev["corporation_id"] == "" && strings.Contains(ev["msg"], `"network":true`), ev)
	v, _ = gfGetVersion(client, ctx, draft, "")
	c.Check("version active since the block time, its document replaced", v != nil && v.ActiveSince != nil && v.ActiveSince.Equal(at.Truncate(time.Second)) && len(v.Documents) == 2 &&
		gfDoc(v, "en") != nil && gfDoc(v, "en").Url == urlEn2, v)
	p, _ = lib.GfParams(client, ctx)
	c.Check("Params: the new version in force, deadline = activation + grace", p != nil && p.NgfVersion == n+1 && p.NgfAcceptanceDeadline != nil &&
		p.NgfAcceptanceDeadline.Equal(at.Truncate(time.Second).Add(grace)), p)

	// Within the grace.
	c.Check("a corporation that accepted the former version acts within the grace", byDelegate() == nil)
	c.Check("the former version is no longer in force at Create Corporation", lib.ErrIs(createWith(n), cotypes.ErrNgfVersionNotInForce, fmt.Sprintf("ngf_version %d, version in force %d", n, n+1)))
	c.Check("the former version can no longer be accepted", lib.ErrIs(acceptNetwork(n), gftypes.ErrInvalidVersion, fmt.Sprintf("version must be %d", n+1)))
	_, _, err = lib.GfCouncilExec(client, ctx, "activate with no draft", gfNetworkIncrease(grace))
	c.Check("activating with no draft refused", lib.ErrIs(err, gftypes.ErrNoActivatableVersion, fmt.Sprintf("network governance framework version %d is already active", n+1)), err)

	// After the grace: every path of a corporation that did not accept is refused, the acceptance itself is not.
	if err := lib.WaitForBlockTime(client, ctx, p.NgfAcceptanceDeadline.Add(time.Second)); err != nil {
		return err
	}
	c.Check("delegate path refused after the grace", gfNetworkRefused(byDelegate(), x.ID, n+1))
	c.Check("group-proposal path refused after the grace", gfNetworkRefused(byGroup(), x.ID, n+1))
	c.Check("VS account path refused after the grace", gfNetworkRefused(byVSAccount(), x.ID, n+1))
	c.Check("a non-delegable message of the corporation refused after the grace", gfNetworkRefused(nonDelegable(), x.ID, n+1))
	_, err = lib.Send(client, ctx, x.Delegate, &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: x.DelegateAddr, CorporationId: x.ID, Version: 1})
	c.Check("the delegate's own acceptance of the corporation's framework is not checked", err == nil, err)
	_, err = x.Send(client, ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: x.Policy, Signer: x.DelegateAddr, EcosystemId: ecoID, Version: 1})
	c.Check("accepting an ecosystem's framework refused after the grace", gfNetworkRefused(err, x.ID, n+1), err)
	evs, err = x.Propose(client, ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: x.Policy, Signer: x.Policy, Network: true, Version: n + 1})
	ev = evs.First(gftypes.EventTypeAcceptGovernanceFrameworkVersion)
	co, _ := lib.QueryCorporation(client, ctx, x.ID)
	c.Check("the corporation re-accepts alone through a group proposal", err == nil && co != nil && co.Corporation.AcceptedNgfVersion == n+1, err)
	c.Check("acceptance event carries the corporation, the network, the version and the message", ev.Uint("corporation_id") == x.ID && ev[gftypes.AttributeKeyNetwork] == "true" &&
		ev.Uint(gftypes.AttributeKeyVersion) == uint64(n+1) && ev["now"] != "" && ev["ecosystem_id"] == "" && strings.Contains(ev["msg"], `"network":true`), ev)
	c.Check("delegate path acts again", byDelegate() == nil)
	c.Check("VS account path acts again", byVSAccount() == nil)
	c.Check("non-delegable messages act again", nonDelegable() == nil)
	f, err := lib.NewCorporation(client, ctx, "gf44_f", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_ACCEPT_GOVERNANCE_FRAMEWORK_VERSION)
	if err != nil {
		return err
	}
	co, _ = lib.QueryCorporation(client, ctx, f.ID)
	c.Check("a corporation created after the activation accepted the version in force", co != nil && co.Corporation.AcceptedNgfVersion == n+1, co)
	_, err = f.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("and acts", err == nil, err)

	// A second activation during a grace replaces its deadline, even by an earlier one.
	_, at1, err := lib.GfCouncilExec(client, ctx, "activate with a long grace", gfNetworkDoc("en", lib.FixtureDocURL+"?ngf=long", n+2), gfNetworkIncrease(time.Hour))
	c.Check("council activates a version with a 1h grace", err == nil, err)
	_, err = f.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("a corporation that accepted the former version acts within it", err == nil, err)
	short := 20 * time.Second
	_, at2, err := lib.GfCouncilExec(client, ctx, "activate with a short grace", gfNetworkDoc("en", lib.FixtureDocURL+"?ngf=short", n+3), gfNetworkIncrease(short))
	p, _ = lib.GfParams(client, ctx)
	if !c.Check("a new activation during the grace replaces the deadline by its own", err == nil && p != nil && p.NgfVersion == n+3 && p.NgfAcceptanceDeadline != nil &&
		p.NgfAcceptanceDeadline.Equal(at2.Truncate(time.Second).Add(short)) && p.NgfAcceptanceDeadline.Before(at1.Add(time.Hour)), err, p) {
		return c.Err()
	}
	if err := lib.WaitForBlockTime(client, ctx, p.NgfAcceptanceDeadline.Add(time.Second)); err != nil {
		return err
	}
	_, err = f.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("the replaced grace no longer holds", gfNetworkRefused(err, f.ID, n+3), err)
	_, err = f.Send(client, ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: f.Policy, Signer: f.DelegateAddr, Network: true, Version: n + 3})
	c.Check("the delegate re-accepts for its corporation after the grace", err == nil, err)
	_, err = f.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	c.Check("and the corporation acts", err == nil, err)

	// Leave the chain usable: a long grace for every corporation.
	err = lib.GfReopenNetworkGrace(client, ctx, gfReopenGrace)
	reopened = err == nil
	c.Check("council reopens a long grace", err == nil, err)
	c.Check("a corporation that accepted a former version acts again", byDelegate() == nil)
	return c.Err()
}
