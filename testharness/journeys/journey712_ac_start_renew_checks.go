package journeys

import (
	"context"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 712, Area: "ac", Name: "Start and Renew Onboarding: each precondition refused", Run: RunAcStartRenewChecksJourney})
}

// RunAcStartRenewChecksJourney refuses Start, Renew and Withdraw Onboarding on each precondition the spec
// lists, and accepts the group-proposal path.
func RunAcStartRenewChecksJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "acq_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		acDays(m, map[tdtypes.AccreditationRole]uint32{acIssuerGrantor: 365, acIssuer: 365})
	}, &actypes.MsgCreateRootAccreditation{}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION,
		detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING)
	if err != nil {
		return err
	}
	g, err := lib.NewParticipant(client, ctx, "acq_g", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING,
		detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "acq_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING,
		detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST,
		detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION)
	if err != nil {
		return err
	}
	z, err := lib.NewCorporation(client, ctx, "acq_z", detypes.MsgType_MSG_TYPE_START_ONBOARDING)
	if err != nil {
		return err
	}
	narrow, narrowAddr, err := lib.Account(client, ctx, lib.Unique("acq_narrow"))
	if err != nil {
		return err
	}
	if err := lib.GrantDelegateAuthorizationViaGroup(client, ctx, a.Admin, a.Member, a.Policy, narrowAddr, narrowAddr,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION}); err != nil {
		return err
	}
	dec := math.LegacyMustNewDecFromStr
	evs, err := g.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: g.Policy, Signer: g.DelegateAddr, Role: acIssuerGrantor, ValidatorAccreditationId: e.RootID, VsId: g.VsID})
	ig := evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id")
	if err != nil {
		return err
	}
	if _, err := e.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: e.Policy, Signer: e.DelegateAddr, Id: ig,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()}); err != nil {
		return err
	}
	start := func(m *actypes.MsgStartOnboarding) (uint64, error) {
		if m.Corporation == "" {
			m.Corporation, m.Signer = a.Policy, a.DelegateAddr
		}
		if m.Role == tdtypes.AccreditationRole_UNSPECIFIED {
			m.Role = acIssuer
		}
		evs, err := lib.Send(client, ctx, a.Delegate, m)
		return evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id"), err
	}
	renew := func(by *lib.Corporation, id uint64) error {
		_, err := by.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: by.Policy, Signer: by.DelegateAddr, Id: id})
		return err
	}
	exclude := func(vsID uint64, role tdtypes.AccreditationRole, excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: vsID, SchemaId: e.SchemaID,
			Role: role, Excluded: excluded})
		return err
	}
	service := func(by *lib.Corporation) uint64 {
		id, err := by.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		if err != nil {
			c.Check("register a service", false, err)
		}
		return id
	}

	// Start Onboarding: authorization and acceptance.
	_, err = start(&actypes.MsgStartOnboarding{Corporation: a.DelegateAddr, Signer: a.DelegateAddr, ValidatorAccreditationId: ig, VsId: a.VsID})
	c.Check("start for an account that is no corporation refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	_, err = lib.Send(client, ctx, narrow, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: narrowAddr, Role: acIssuer, ValidatorAccreditationId: ig, VsId: a.VsID})
	c.Check("start by a delegate not authorized for it refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	_, err = z.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: z.Policy, Signer: z.DelegateAddr, Role: acIssuer, ValidatorAccreditationId: ig, VsId: z.VsID})
	c.Check("start by a corporation that never accepted the ecosystem's framework refused", lib.ErrIs(err, gftypes.ErrGFNotAccepted), err)

	// The validator and the service entry.
	_, err = start(&actypes.MsgStartOnboarding{VsId: a.VsID})
	c.Check("start without a validator refused", lib.ErrHas(err, "validator_accreditation_id is mandatory"), err)
	_, err = start(&actypes.MsgStartOnboarding{ValidatorAccreditationId: 1 << 40, VsId: a.VsID})
	c.Check("start under an unknown validator refused", lib.ErrIs(err, actypes.ErrAccreditationNotFound), err)
	_, err = start(&actypes.MsgStartOnboarding{ValidatorAccreditationId: ig})
	c.Check("start without a service entry refused", lib.ErrHas(err, "vs_id is mandatory"), err)
	_, err = start(&actypes.MsgStartOnboarding{ValidatorAccreditationId: ig, VsId: 1 << 40})
	c.Check("start for an unknown service entry refused", lib.ErrIs(err, vstypes.ErrVerifiableServiceNotFound), err)
	_, err = start(&actypes.MsgStartOnboarding{ValidatorAccreditationId: ig, VsId: z.VsID})
	c.Check("start for another corporation's service entry refused", lib.ErrIs(err, actypes.ErrServiceNotOwned), err)
	c.Check("the controller excludes the grantor's participation", exclude(g.VsID, acIssuerGrantor, true) == nil)
	_, err = start(&actypes.MsgStartOnboarding{ValidatorAccreditationId: ig, VsId: a.VsID})
	c.Check("start under a validator whose participation is barred refused", lib.ErrIs(err, actypes.ErrInvalidValidator, "not active"), err)
	c.Check("the exclusion lifted", exclude(g.VsID, acIssuerGrantor, false) == nil)
	gOther := service(g)
	c.Check("the controller excludes another participation of the grantor", exclude(gOther, acIssuer, true) == nil)
	_, err = start(&actypes.MsgStartOnboarding{ValidatorAccreditationId: ig, VsId: a.VsID})
	c.Check("start under a validator whose corporation is barred in the ecosystem refused", lib.ErrIs(err, tdtypes.ErrEcosystemBarred), err)
	c.Check("the exclusion lifted", exclude(gOther, acIssuer, false) == nil)

	// vua_reward_rate: an ISSUER's, between 0 and the global rate.
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	over, neg, global := params.VuaRewardRate.Add(dec("0.000000000000000001")), dec("-0.01"), params.VuaRewardRate
	_, err = start(&actypes.MsgStartOnboarding{Role: acIssuerGrantor, ValidatorAccreditationId: e.RootID, VsId: a.VsID, VuaRewardRate: &global})
	c.Check("a vua_reward_rate on a non-ISSUER refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "ISSUER entries only"), err)
	_, err = start(&actypes.MsgStartOnboarding{ValidatorAccreditationId: ig, VsId: a.VsID, VuaRewardRate: &neg})
	c.Check("a negative vua_reward_rate refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "must not be negative"), err)
	_, err = start(&actypes.MsgStartOnboarding{ValidatorAccreditationId: ig, VsId: a.VsID, VuaRewardRate: &over})
	c.Check("a vua_reward_rate above the global rate refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "must not exceed"), err)

	// The group-proposal path, at the global rate.
	evs, err = a.Propose(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.Policy, Role: acIssuer, ValidatorAccreditationId: ig,
		VsId: a.VsID, VuaRewardRate: &global})
	ev := evs.First(actypes.EventTypeStartOnboarding)
	id := ev.Uint("accreditation_id")
	acc, _ := lib.AcGet(client, ctx, id)
	c.Check("the corporation starts alone through a proposal, at the global vua_reward_rate", err == nil && id > 0 && ev["msg"] != "" &&
		acc != nil && acc.VuaRewardRate != nil && acc.VuaRewardRate.Equal(global), err, ev, acc)

	// The bars of the applicant: its corporation is barred in the whole ecosystem.
	aOther := service(a)
	c.Check("the controller excludes another participation of the applicant", exclude(aOther, acIssuer, true) == nil)
	_, err = start(&actypes.MsgStartOnboarding{ValidatorAccreditationId: e.RootID, Role: acIssuerGrantor, VsId: service(a)})
	c.Check("start by a corporation barred in the ecosystem refused", lib.ErrIs(err, tdtypes.ErrEcosystemBarred), err)
	c.Check("renew by a corporation barred in the ecosystem refused", lib.ErrIs(renew(a, id), tdtypes.ErrEcosystemBarred))
	c.Check("the exclusion lifted", exclude(aOther, acIssuer, false) == nil)

	// Withdraw: the applicant's own pending request only.
	_, err = g.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: g.Policy, Signer: g.DelegateAddr, Id: id})
	c.Check("another corporation may not withdraw the request", lib.ErrIs(err, actypes.ErrNotAuthorized, "not an entry of corporation"), err)
	_, err = a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: 1 << 40})
	c.Check("withdraw of an unknown entry refused", lib.ErrIs(err, actypes.ErrAccreditationNotFound), err)

	// Renew Onboarding: only a validated entry of the corporation, under an active validator.
	c.Check("renew of a pending entry refused", lib.ErrIs(renew(a, id), actypes.ErrOnboardingState))
	validateByGrantor := func() error {
		_, err := g.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: g.Policy, Signer: g.DelegateAddr, Id: id,
			IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
		return err
	}
	c.Check("the controller excludes another participation of the grantor", exclude(gOther, acIssuer, true) == nil)
	c.Check("a validator barred in the ecosystem validates nothing", lib.ErrIs(validateByGrantor(), tdtypes.ErrEcosystemBarred))
	c.Check("the exclusion lifted", exclude(gOther, acIssuer, false) == nil)
	if err := validateByGrantor(); err != nil {
		return err
	}
	_, err = a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr})
	c.Check("renew without an id refused", lib.ErrHas(err, "id is mandatory"), err)
	c.Check("renew of an unknown entry refused", lib.ErrIs(renew(a, 1<<40), actypes.ErrAccreditationNotFound))
	c.Check("renew of another corporation's entry refused", lib.ErrIs(renew(g, id), actypes.ErrNotAuthorized, "not an entry of corporation"))
	_, err = lib.Send(client, ctx, narrow, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: narrowAddr, Id: id})
	c.Check("renew by a delegate not authorized for it refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	c.Check("the controller excludes the grantor's participation", exclude(g.VsID, acIssuerGrantor, true) == nil)
	c.Check("renew under a validator whose participation is barred refused", lib.ErrIs(renew(a, id), actypes.ErrInvalidValidator, "not active"))
	c.Check("the exclusion lifted", exclude(g.VsID, acIssuerGrantor, false) == nil)
	c.Check("a root entry never renews: it has no validator", lib.ErrIs(renew(e.Corporation, e.RootID), actypes.ErrAccreditationNotFound))
	c.Check("a grantor entry renews under its root", renew(g, ig) == nil)
	open, err := e.CreateSchema(client, ctx, e.ID, nil)
	if err != nil {
		return err
	}
	openRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: open})
	if err != nil {
		return err
	}
	until := lib.ChainNow(client, ctx).Add(time.Hour).Truncate(time.Second)
	evs, err = a.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer,
		ValidatorAccreditationId: openRoot, VsId: a.VsID, EffectiveUntil: &until})
	selfID := evs.First(actypes.EventTypeSelfCreateAccreditation).Uint("accreditation_id")
	c.Check("a self-created entry", err == nil && selfID > 0, err)
	c.Check("a self-created entry never renews", lib.ErrIs(renew(a, selfID), actypes.ErrRoleMode))
	_, err = a.Send(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Id: selfID})
	d, derr := lib.AcDeposit(client, ctx, a.VsID, open, acIssuer)
	c.Check("its owner revokes it, deleting the deposit it leaves empty", err == nil && derr == nil && d == nil, err, derr, d)
	c.Check("the validated entry renews", renew(a, id) == nil)
	c.Check("a second renewal while one is pending refused", lib.ErrIs(renew(a, id), actypes.ErrOnboardingState))
	return c.Err()
}
