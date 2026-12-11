package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 46, Area: "gf", Name: "Acceptance grace expiry: exits of GF-CHECK-3, VS accounts and the group path under GF-CHECK-2", Run: RunGfGraceExpiryJourney, Needs: []string{"council"}})
}

// RunGfGraceExpiryJourney lets the grace of a new version end. Ecosystem: a corporation that did not accept it is
// refused its acts in the ecosystem but keeps its exits (withdraw a pending onboarding, revoke its own entry) and
// Trigger Resolver. Corporation: its delegates that did not accept are refused, its VS account and its group are not,
// and a second activation during a grace replaces the deadline by its own.
func RunGfGraceExpiryJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "gf46_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		m.VerifierAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 365}
	}, &actypes.MsgCreateRootAccreditation{ValidationFees: 1000}, gfMsgTypes...)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "gf46_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST,
		detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION, detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER)
	if err != nil {
		return err
	}
	x, err := lib.NewCorporation(client, ctx, "gf46_x", append(gfMsgTypes, detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)...)
	if err != nil {
		return err
	}
	vsaID, vsa, vsaAddr, err := x.NewVSAccount(client, ctx, "gf46_vsa", lib.Uvna(math.NewInt(50_000_000)), detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	if err != nil {
		return err
	}
	p0, err := lib.GfParams(client, ctx)
	if err != nil {
		return err
	}
	if err := lib.GfSetGraceMin(client, ctx, gfShortGraceMin); err != nil {
		return err
	}
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if rerr := lib.GfSetGraceMin(client, ctx, p0.Params.GfAcceptanceGraceMin); rerr != nil && err == nil {
			err = rerr
		}
	}()
	selfCreate := func() (uint64, uint64, error) {
		vsID, err := a.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		if err != nil {
			return 0, 0, err
		}
		evs, err := a.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr,
			Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: e.RootID, VsId: vsID})
		if err != nil {
			return 0, vsID, err
		}
		id, err := evs.First(actypes.EventTypeSelfCreateAccreditation).ID("accreditation_id")
		return id, vsID, err
	}
	start := func() (uint64, error) {
		evs, err := a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: tdtypes.AccreditationRole_VERIFIER,
			ValidatorAccreditationId: e.RootID, VsId: a.VsID})
		if err != nil {
			return 0, err
		}
		return evs.First(actypes.EventTypeStartOnboarding).ID("accreditation_id")
	}
	// activate adds the next version of eco's framework (0: by's own) and activates it with grace.
	activate := func(by *lib.Corporation, eco uint64, version uint32, grace time.Duration) (time.Time, error) {
		if _, _, err := gfAddDoc(client, ctx, by, eco, "en", fmt.Sprintf("%s?gf46=%d-%d", lib.FixtureDocURL, eco, version), lib.FixtureDocSRI, version); err != nil {
			return time.Time{}, err
		}
		_, at, err := gfIncrease(client, ctx, by, eco, grace)
		return at, err
	}
	grace := 10 * time.Second

	// Ecosystem: the exits of a corporation that did not accept the version in force.
	own, ownVs, err := selfCreate()
	c.Check("participant self-creates an entry under the accepted version", err == nil, err)
	pending, err := start()
	c.Check("participant starts an onboarding under the accepted version", err == nil, err)
	eco, err := lib.QueryEcosystem(client, ctx, e.ID)
	if err != nil {
		return err
	}
	v2 := eco.Ecosystem.ActiveVersion + 1
	at, err := activate(e.Corporation, e.ID, v2, grace)
	c.Check("controller activates a new version with a 10s grace", err == nil, err)
	if err := lib.WaitForBlockTime(client, ctx, gfDeadline(at, grace).Add(time.Second)); err != nil {
		return err
	}
	_, _, err = selfCreate()
	c.Check("acting in the ecosystem refused after the grace", gfNotAccepted(err, a.ID, e.ID, v2), err)
	_, err = a.Send(client, ctx, &actypes.MsgTriggerResolver{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: ownVs})
	c.Check("Trigger Resolver on the service of its entry is not checked", err == nil, err)
	evs, err := a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: pending})
	c.Check("withdrawing its pending onboarding is an exit, not checked", err == nil && len(evs.Of(actypes.EventTypeWithdrawOnboardingRequest)) == 1, err)
	_, err = start()
	c.Check("starting an onboarding refused after the grace", gfNotAccepted(err, a.ID, e.ID, v2), err)
	evs, err = a.Send(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Id: own})
	c.Check("revoking its own entry is an exit, not checked", err == nil && len(evs.Of(actypes.EventTypeRevokeAccreditation)) == 1, err)
	c.Check("the participant accepts the version in force", a.AcceptEcosystem(client, ctx, e.ID) == nil)
	_, _, err = selfCreate()
	c.Check("and acts in the ecosystem again", err == nil, err)

	// Corporation: GF-CHECK-2 binds its delegates only.
	co, err := lib.QueryCorporation(client, ctx, x.ID)
	if err != nil {
		return err
	}
	next := co.Corporation.ActiveVersion + 1
	register := func() error {
		_, err := x.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		return err
	}
	at, err = activate(x, 0, next, grace)
	c.Check("corporation activates a new version with a 10s grace", err == nil, err)
	if err := lib.WaitForBlockTime(client, ctx, gfDeadline(at, grace).Add(time.Second)); err != nil {
		return err
	}
	c.Check("its delegate refused after the grace", gfDelegateRefused(register(), x.DelegateAddr, x.ID, next))
	_, err = lib.Send(client, ctx, vsa, &ditypes.MsgStoreDigest{Corporation: x.Policy, Signer: vsaAddr, Digest: lib.Digest(lib.Unique("gf46")), VsId: vsaID})
	c.Check("its VS account acts: no framework activation stops a running service", err == nil, err)
	_, err = x.Propose(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: x.Policy, Signer: x.Policy, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("the corporation acts for itself through its group", err == nil, err)
	c.Check("the delegate accepts the version in force and acts", lib.AcceptCorporationGovernanceFramework(client, ctx, x.ID, x.DelegateAddr) == nil && register() == nil)

	// A second activation during a grace replaces its deadline.
	_, err = activate(x, 0, next+1, time.Hour)
	c.Check("corporation activates a version with a 1h grace", err == nil, err)
	c.Check("its delegate acts within it", register() == nil)
	at, err = activate(x, 0, next+2, grace)
	c.Check("and another one with a 10s grace", err == nil, err)
	if err := lib.WaitForBlockTime(client, ctx, gfDeadline(at, grace).Add(time.Second)); err != nil {
		return err
	}
	c.Check("the replaced grace no longer holds for the delegate", gfDelegateRefused(register(), x.DelegateAddr, x.ID, next+2))
	c.Check("the delegate accepts and acts", lib.AcceptCorporationGovernanceFramework(client, ctx, x.ID, x.DelegateAddr) == nil && register() == nil)
	return c.Err()
}
