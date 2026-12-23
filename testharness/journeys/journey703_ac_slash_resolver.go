package journeys

import (
	"context"
	"fmt"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// RunParticipationSlashJourney covers Trigger Resolver, the ecosystem slash of a participation
// trust deposit, its repayment, and Set Participation Exclusion.
func RunParticipationSlashJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "sl_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 365}
	}, &actypes.MsgCreateRootAccreditation{ValidationFees: 1_000_000},
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT,
		detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION, detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "sl_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING,
		detypes.MsgType_MSG_TYPE_REPAY_SLASH, detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER)
	if err != nil {
		return err
	}
	z, err := lib.NewCorporation(client, ctx, "sl_z")
	if err != nil {
		return err
	}
	start := func() (lib.Events, error) {
		return a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
			ValidatorAccreditationId: e.RootID, VsId: a.VsID})
	}
	evs, err := start()
	if err != nil {
		return err
	}
	entry, err := evs.First(actypes.EventTypeStartOnboarding).ID("accreditation_id")
	if err != nil {
		return err
	}
	if _, err := e.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: e.Policy, Signer: e.DelegateAddr, Id: entry,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()}); err != nil {
		return err
	}
	tdQ := tdtypes.NewQueryClient(client.Context())
	participation := func() *tdtypes.ParticipationTrustDeposit {
		r, err := tdQ.GetParticipationTrustDeposit(ctx, &tdtypes.QueryGetParticipationTrustDepositRequest{VsId: a.VsID, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ISSUER})
		if err != nil {
			c.Check("query the participation", false, err)
			return nil
		}
		return &r.ParticipationTrustDeposit
	}
	barred := func() bool {
		_, err := tdQ.GetEcosystemBar(ctx, &tdtypes.QueryGetEcosystemBarRequest{EcosystemId: e.ID, CorporationId: a.ID})
		return !c.Absent(err)
	}
	exists := func(id uint64) bool {
		_, err := actypes.NewQueryClient(client.Context()).GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{Id: id})
		return !c.Absent(err)
	}

	// Trigger Resolver: the owner on its service, an ancestor on an entry, nobody else.
	evs, err = a.Send(client, ctx, &actypes.MsgTriggerResolver{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: a.VsID})
	tr := evs.First(actypes.EventTypeTriggerResolver)
	c.Check("owner triggers the resolver of its service", err == nil && tr.Uint("vs_id") == a.VsID && tr["vid"] != "", err, tr)
	evs, err = e.Send(client, ctx, &actypes.MsgTriggerResolver{Corporation: e.Policy, Signer: e.DelegateAddr, Id: entry})
	tr = evs.First(actypes.EventTypeTriggerResolver)
	c.Check("the validator's corporation triggers on the entry", err == nil && tr.Uint("accreditation_id") == entry && tr.Uint("vs_id") == a.VsID, err, tr)
	_, err = z.Propose(client, ctx, &actypes.MsgTriggerResolver{Corporation: z.Policy, Signer: z.Policy, VsId: a.VsID})
	c.Check("another corporation refused", lib.ErrHas(err, "does not own service"), err)

	// The controller slashes the participation; the debt bars it until repaid.
	d0 := participation()
	c.Check("validated participation holds trust units", d0 != nil && d0.Tu.IsPositive(), d0)
	half := math.LegacyMustNewDecFromStr("0.5")
	_, err = a.Propose(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: a.Policy, Signer: a.Policy, VsId: a.VsID, SchemaId: e.SchemaID,
		Role: tdtypes.AccreditationRole_ISSUER, Percent: half})
	c.Check("slash refused to a corporation neither ancestor nor controller", lib.ErrHas(err, "neither an active validator ancestor"), err)
	evs, err = e.Send(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: a.VsID, SchemaId: e.SchemaID,
		Role: tdtypes.AccreditationRole_ISSUER, Percent: half})
	sl := evs.First(actypes.EventTypeSlashParticipationTrustDeposit)
	c.Check("controller slashes half", err == nil && sl.Uint("corporation_id") == a.ID && sl["exclude"] == "false", err, sl)
	d1 := participation()
	c.Check("participation ledger records the debt", d1 != nil && d1.Tu.Equal(d0.Tu.Sub(d0.Tu.MulTruncate(half))) && d1.UnrepaidSlash.IsPositive() && d1.SlashCount == 1, d1)
	revoked := map[uint64]bool{}
	for _, r := range evs.Of(actypes.EventTypeRevokeAccreditation) {
		revoked[r.Uint("accreditation_id")] = true
	}
	c.Check("the validated entry revoked", revoked[entry] && !exists(entry), revoked)
	c.Check("corporation barred in the ecosystem", barred())
	_, err = start()
	c.Check("barred corporation refused a new onboarding in the ecosystem", lib.ErrHas(err, "barred participations in the ecosystem"), err)
	evs, err = a.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: a.VsID, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ISSUER})
	c.Check("owner repays the participation debt", err == nil && len(evs.Of(tdtypes.EventTypeRepaySlash)) == 1, err)
	d2 := participation()
	c.Check("debt cleared and bar removed", d2 != nil && d2.UnrepaidSlash.IsZero() && !barred(), d2)

	// Exclusion is set and lifted by the controller only.
	exclude := func(by *lib.Corporation, excluded bool, group bool) error {
		msg := &actypes.MsgSetParticipationExclusion{Corporation: by.Policy, Signer: by.DelegateAddr, VsId: a.VsID, SchemaId: e.SchemaID,
			Role: tdtypes.AccreditationRole_ISSUER, Excluded: excluded}
		if group {
			msg.Signer = by.Policy
			_, err := by.Propose(client, ctx, msg)
			return err
		}
		_, err := by.Send(client, ctx, msg)
		return err
	}
	c.Check("exclusion refused to a corporation that is not the controller", lib.ErrHas(exclude(a, true, true), "not the controller"))
	excluded := func(want bool) bool {
		p := participation()
		return p != nil && p.Excluded == want
	}
	c.Check("controller excludes the participation", exclude(e.Corporation, true, false) == nil && excluded(true) && barred())
	c.Check("excluding it again refused", lib.ErrHas(exclude(e.Corporation, true, false), "already has excluded true"))
	c.Check("controller lifts the exclusion", exclude(e.Corporation, false, false) == nil && excluded(false) && !barred())

	// A validator ancestor revokes only the entries of its own branch: the entry of the same
	// participation under another grantor stays, and is not revoked again by the repayment.
	schema, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 365}
	})
	if err != nil {
		return err
	}
	root, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: schema, ValidationFees: 1_000_000})
	if err != nil {
		return err
	}
	onboard := func(applicant, validator *lib.Corporation, role tdtypes.AccreditationRole, validatorID, vsID, validationFees uint64) (uint64, error) {
		evs, err := applicant.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: applicant.Policy, Signer: applicant.DelegateAddr, Role: role,
			ValidatorAccreditationId: validatorID, VsId: vsID, ValidationFees: validationFees})
		if err != nil {
			return 0, err
		}
		id, err := evs.First(actypes.EventTypeStartOnboarding).ID("accreditation_id")
		if err != nil {
			return 0, err
		}
		_, err = validator.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: validator.Policy, Signer: validator.DelegateAddr, Id: id,
			ValidationFees: validationFees, IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
		return id, err
	}
	var grantors [2]*lib.Corporation
	var grantorEntries, branch [2]uint64
	for i := range grantors {
		if grantors[i], err = lib.NewParticipant(client, ctx, fmt.Sprintf("sl_g%d", i), e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING,
			detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT); err != nil {
			return err
		}
		if grantorEntries[i], err = onboard(grantors[i], e.Corporation, tdtypes.AccreditationRole_ISSUER_GRANTOR, root, grantors[i].VsID, 1_000_000); err != nil {
			return err
		}
	}
	issuer, err := lib.NewParticipant(client, ctx, "sl_i", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_REPAY_SLASH)
	if err != nil {
		return err
	}
	for i := range grantors {
		if branch[i], err = onboard(issuer, grantors[i], tdtypes.AccreditationRole_ISSUER, grantorEntries[i], issuer.VsID, 0); err != nil {
			return err
		}
	}
	evs, err = grantors[0].Send(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: grantors[0].Policy, Signer: grantors[0].DelegateAddr,
		VsId: issuer.VsID, SchemaId: schema, Role: tdtypes.AccreditationRole_ISSUER, Percent: half})
	revoked = map[uint64]bool{}
	for _, r := range evs.Of(actypes.EventTypeRevokeAccreditation) {
		revoked[r.Uint("accreditation_id")] = true
	}
	c.Check("a grantor slashes its issuer", err == nil && len(evs.Of(actypes.EventTypeSlashParticipationTrustDeposit)) == 1, err)
	c.Check("only the entry under the slashing grantor revoked", revoked[branch[0]] && !revoked[branch[1]] && len(revoked) == 1 && !exists(branch[0]) && exists(branch[1]), revoked)
	_, err = issuer.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: issuer.Policy, Signer: issuer.DelegateAddr, VsId: issuer.VsID, SchemaId: schema, Role: tdtypes.AccreditationRole_ISSUER})
	c.Check("the debt is repaid and the other entry stays", err == nil && exists(branch[1]), err)
	return c.Err()
}
