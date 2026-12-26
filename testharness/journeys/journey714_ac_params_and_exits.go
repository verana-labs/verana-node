package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 714, Area: "ac", Name: "Accreditation parameters by the council; the exits of a lapsed framework acceptance",
		Run: RunAcParamsAndExitsJourney, Needs: []string{"council"}})
}

// RunAcParamsAndExitsJourney covers Update Accreditation Module Parameters and the entry bound it sets, then
// the exits a party keeps once its acceptance of the ecosystem framework lapses.
func RunAcParamsAndExitsJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	acQ := actypes.NewQueryClient(client.Context())
	p0, err := acQ.Params(ctx, &actypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	council := lib.CouncilAuthority()
	setMax := func(n uint32) (group.ProposalExecutorResult, string, lib.Events, error) {
		return lib.AcCouncilTry(client, ctx, fmt.Sprintf("accreditation_max_entries_per_participation %d", n),
			&actypes.MsgUpdateParams{Signer: council, Params: actypes.NewParams(n), Keys: []string{"accreditation_max_entries_per_participation"}})
	}
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		cur, qerr := acQ.Params(ctx, &actypes.QueryParamsRequest{})
		if qerr == nil && cur.Params.AccreditationMaxEntriesPerParticipation != p0.Params.AccreditationMaxEntriesPerParticipation {
			if _, _, _, rerr := setMax(p0.Params.AccreditationMaxEntriesPerParticipation); rerr != nil && err == nil {
				err = rerr
			}
		}
	}()
	gfMsgs := []detypes.MsgType{detypes.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT, detypes.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION}
	e, err := lib.NewEcosystem(client, ctx, "acp_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		acDays(m, map[tdtypes.AccreditationRole]uint32{acIssuerGrantor: 365, acIssuer: 365})
	}, &actypes.MsgCreateRootAccreditation{}, append(gfMsgs, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)...)
	if err != nil {
		return err
	}
	g, err := lib.NewParticipant(client, ctx, "acp_g", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "acp_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING,
		detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION)
	if err != nil {
		return err
	}
	service := func(by *lib.Corporation) uint64 {
		id, err := by.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		if err != nil {
			c.Check("register a service", false, err)
		}
		return id
	}
	start := func(by *lib.Corporation, role tdtypes.AccreditationRole, validator, vsID uint64) (uint64, error) {
		evs, err := by.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: by.Policy, Signer: by.DelegateAddr, Role: role, ValidatorAccreditationId: validator, VsId: vsID})
		return evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id"), err
	}
	validate := func(by *lib.Corporation, id uint64) error {
		_, err := by.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: by.Policy, Signer: by.DelegateAddr, Id: id,
			IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
		return err
	}
	withdraw := func(id uint64) error {
		_, err := a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id})
		return err
	}
	grantors := make([]uint64, 5)
	for k := range grantors {
		vsID := g.VsID
		if k > 0 {
			vsID = service(g)
		}
		id, err := start(g, acIssuerGrantor, e.RootID, vsID)
		if err != nil {
			return err
		}
		if err := validate(e.Corporation, id); err != nil {
			return err
		}
		grantors[k] = id
	}

	// Update Accreditation Module Parameters: the council only, within 2 to 64.
	_, err = e.Send(client, ctx, &actypes.MsgUpdateParams{Signer: e.DelegateAddr, Params: actypes.NewParams(4), Keys: []string{"accreditation_max_entries_per_participation"}})
	c.Check("parameters refused to another signer than the council", lib.ErrIs(err, actypes.ErrInvalidSigner), err)
	for _, n := range []uint32{1, 65} {
		result, logs, _, err := setMax(n)
		c.Check(fmt.Sprintf("accreditation_max_entries_per_participation %d refused", n), err == nil && result == group.PROPOSAL_EXECUTOR_RESULT_FAILURE &&
			lib.ErrHas(fmt.Errorf("%s", logs), "from 2 to 64"), err, result, logs)
	}

	// The bound applies to the entries created afterwards; existing ones are kept.
	vsA := service(a)
	pending := make([]uint64, 3)
	for k := range pending {
		if pending[k], err = start(a, acIssuer, grantors[k], vsA); err != nil {
			return err
		}
	}
	result, logs, evs, err := setMax(2)
	ev := evs.First(actypes.EventTypeUpdateModuleParameters)
	p, qerr := acQ.Params(ctx, &actypes.QueryParamsRequest{})
	c.Check("the council lowers the bound to 2", err == nil && qerr == nil && result == group.PROPOSAL_EXECUTOR_RESULT_SUCCESS &&
		p.Params.AccreditationMaxEntriesPerParticipation == 2 && ev["module"] == actypes.ModuleName, err, qerr, result, logs, ev)
	d, err := lib.AcDeposit(client, ctx, vsA, e.SchemaID, acIssuer)
	c.Check("the participation keeps its three entries", err == nil && d != nil && len(d.AccreditationIds) == 3, err, d)
	_, err = start(a, acIssuer, grantors[3], vsA)
	c.Check("a fourth entry refused above the bound", lib.ErrIs(err, actypes.ErrTooManyEntries, "holds 3 entries"), err)
	c.Check("two requests withdrawn", withdraw(pending[1]) == nil && withdraw(pending[2]) == nil)
	_, err = start(a, acIssuer, grantors[3], vsA)
	c.Check("back under the bound, a new entry accepted", err == nil, err)
	_, err = start(a, acIssuer, grantors[4], vsA)
	c.Check("a third entry refused at the bound", lib.ErrIs(err, actypes.ErrTooManyEntries, "holds 2 entries"), err)
	result, _, _, err = setMax(p0.Params.AccreditationMaxEntriesPerParticipation)
	p, qerr = acQ.Params(ctx, &actypes.QueryParamsRequest{})
	c.Check("the council restores the bound", err == nil && qerr == nil && result == group.PROPOSAL_EXECUTOR_RESULT_SUCCESS &&
		p.Params.AccreditationMaxEntriesPerParticipation == p0.Params.AccreditationMaxEntriesPerParticipation, err, qerr, result)

	// A new framework version of the ecosystem: once its grace ends, a party that did not accept it keeps its exits only.
	own, err := start(a, acIssuer, grantors[0], a.VsID)
	if err != nil {
		return err
	}
	c.Check("the grantor validates the applicant", validate(g, own) == nil)
	pend, err := start(a, acIssuer, grantors[1], a.VsID)
	if err != nil {
		return err
	}
	grantorPending, err := start(g, acIssuerGrantor, e.RootID, service(g))
	if err != nil {
		return err
	}
	gfQ := gftypes.NewQueryClient(client.Context())
	gp, err := gfQ.Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	minGrace := gp.Params.GfAcceptanceGraceMin
	if err := lib.CouncilAct(client, ctx, "gf_acceptance_grace_min 5s", &gftypes.MsgUpdateParams{Signer: council, Params: gftypes.NewParams(5*time.Second, 0), Keys: []string{"gf_acceptance_grace_min"}}); err != nil {
		return err
	}
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if rerr := lib.CouncilAct(client, ctx, "restore gf_acceptance_grace_min", &gftypes.MsgUpdateParams{Signer: council, Params: gftypes.NewParams(minGrace, 0), Keys: []string{"gf_acceptance_grace_min"}}); rerr != nil && err == nil {
			err = rerr
		}
	}()
	if _, err := e.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: e.Policy, Signer: e.DelegateAddr, EcosystemId: e.ID,
		DocLanguage: "en", DocUrl: lib.FixtureDocURL + "?v=2", DocDigestSri: lib.FixtureDocSRI, Version: 2}); err != nil {
		return err
	}
	if _, err := e.Send(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: e.Policy, Signer: e.DelegateAddr, EcosystemId: e.ID,
		AcceptanceGrace: 10 * time.Second}); err != nil {
		return err
	}
	eco, err := lib.QueryEcosystem(client, ctx, e.ID)
	if err != nil || eco.Ecosystem.AcceptanceDeadline == nil {
		return fmt.Errorf("ecosystem %d acceptance deadline: %v", e.ID, err)
	}
	if err := lib.WaitForBlockTime(client, ctx, eco.Ecosystem.AcceptanceDeadline.Add(time.Second)); err != nil {
		return err
	}
	_, err = start(a, acIssuer, grantors[2], a.VsID)
	c.Check("start refused once the grace ended", lib.ErrIs(err, gftypes.ErrGFNotAccepted, "version 2"), err)
	_, err = a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: own})
	c.Check("renew refused once the grace ended", lib.ErrIs(err, gftypes.ErrGFNotAccepted), err)
	c.Check("a validator that did not accept the version validates nothing", lib.ErrIs(validate(g, pend), gftypes.ErrGFNotAccepted))
	c.Check("the controller still validates", validate(e.Corporation, grantorPending) == nil)
	before := c.Balance(client, ctx, a.Policy)
	c.Check("the applicant still withdraws its request", withdraw(pend) == nil && c.Balance(client, ctx, a.Policy).GTE(before))
	acc, _ := lib.AcGet(client, ctx, pend)
	c.Check("the withdrawn request deleted", acc == nil, acc)
	_, err = a.Send(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Id: own})
	acc, _ = lib.AcGet(client, ctx, own)
	c.Check("the applicant still revokes its own entry", err == nil && acc == nil, err, acc)
	_, err = a.Send(client, ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: a.Policy, Signer: a.DelegateAddr, EcosystemId: e.ID, Version: 2})
	c.Check("the applicant accepts version 2", err == nil, err)
	_, err = start(a, acIssuer, grantors[2], a.VsID)
	c.Check("and starts again, under a validator that did not accept it", err == nil, err)
	return c.Err()
}
