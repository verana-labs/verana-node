package journeys

import (
	"context"
	"slices"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 710, Area: "ac", Name: "Self Create Accreditation: modes, windows, bounds and owner-set ends", Run: RunAcSelfCreateJourney})
}

// RunAcSelfCreateJourney covers Self Create Accreditation: each precondition, the entries written under a
// current and a future root, and their ends set by their owner within the governing root.
func RunAcSelfCreateJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "acc_e", nil, nil, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION,
		detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION, detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL,
		detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	i, err := lib.NewParticipant(client, ctx, "acc_i", e.ID, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION,
		detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL)
	if err != nil {
		return err
	}
	z, err := lib.NewCorporation(client, ctx, "acc_z", detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
	if err != nil {
		return err
	}
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	t0 := now.Truncate(time.Second)
	at := func(t time.Time) *time.Time { return &t }
	r, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: e.SchemaID, EffectiveUntil: at(t0.Add(1200 * time.Second))})
	if err != nil {
		return err
	}
	r2, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: e.SchemaID, EffectiveFrom: at(t0.Add(1200 * time.Second)),
		EffectiveUntil: at(t0.Add(2400 * time.Second))})
	if err != nil {
		return err
	}
	onboarded, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
	})
	if err != nil {
		return err
	}
	onboardedRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: onboarded})
	if err != nil {
		return err
	}
	public, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_PUBLIC)
	})
	if err != nil {
		return err
	}
	credential, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL)
		m.VerifierCredentialSchemaIds = []uint64{public}
	})
	if err != nil {
		return err
	}
	credentialRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: credential})
	if err != nil {
		return err
	}
	get := func(id uint64) *actypes.Accreditation {
		r, err := lib.AcGet(client, ctx, id)
		if err != nil {
			c.Check("query accreditation", false, err)
		}
		return r
	}
	from := func(id uint64) time.Time {
		if a := get(id); a != nil && a.EffectiveFrom != nil {
			return *a.EffectiveFrom
		}
		return time.Time{}
	}
	until := func(id uint64) time.Time {
		if a := get(id); a != nil && a.EffectiveUntil != nil {
			return *a.EffectiveUntil
		}
		return time.Time{}
	}
	self := func(by *lib.Corporation, m *actypes.MsgSelfCreateAccreditation) (lib.Events, error) {
		m.Corporation, m.Signer = by.Policy, by.DelegateAddr
		if m.Role == tdtypes.AccreditationRole_UNSPECIFIED {
			m.Role = acIssuer
		}
		if m.VsId == 0 {
			m.VsId = by.VsID
		}
		if m.ValidatorAccreditationId == 0 {
			m.ValidatorAccreditationId = r
		}
		return by.Send(client, ctx, m)
	}
	refused := func(name string, err error, want error, parts ...string) {
		c.Check(name, err != nil && lib.ErrHas(err, append([]string{want.Error()}, parts...)...), err)
	}
	vsExtra := func(by *lib.Corporation) uint64 {
		id, err := by.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		if err != nil {
			c.Check("register a service", false, err)
		}
		return id
	}

	// Each precondition refused.
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acHolder, EffectiveUntil: at(t0.Add(100 * time.Second))})
	c.Check("a HOLDER entry refused", lib.ErrHas(err, "role must be ISSUER or VERIFIER"), err)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acIssuerGrantor, EffectiveUntil: at(t0.Add(100 * time.Second))})
	c.Check("an ISSUER_GRANTOR entry refused", lib.ErrHas(err, "role must be ISSUER or VERIFIER"), err)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{ValidatorAccreditationId: 1 << 40, EffectiveUntil: at(t0.Add(100 * time.Second))})
	refused("an unknown validator refused", err, actypes.ErrAccreditationNotFound)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{VsId: z.VsID, EffectiveUntil: at(t0.Add(100 * time.Second))})
	refused("another corporation's service entry refused", err, actypes.ErrServiceNotOwned)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{EffectiveFrom: at(t0.Add(-time.Minute)), EffectiveUntil: at(t0.Add(100 * time.Second))})
	refused("an effective_from in the past refused", err, actypes.ErrInvalidWindow)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{EffectiveFrom: at(t0.Add(1200 * time.Second)), EffectiveUntil: at(t0.Add(1210 * time.Second))})
	refused("an effective_from at the root's end refused", err, actypes.ErrInvalidWindow, "validator's window")
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{ValidatorAccreditationId: r2, EffectiveUntil: at(t0.Add(1500 * time.Second))})
	refused("no effective_from under a future root refused", err, actypes.ErrInvalidWindow, "validator's window")
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{ValidatorAccreditationId: r2, EffectiveFrom: at(t0.Add(1190 * time.Second)), EffectiveUntil: at(t0.Add(1500 * time.Second))})
	refused("an effective_from before the future root's refused", err, actypes.ErrInvalidWindow, "validator's window")
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{})
	refused("no effective_until under a root that ends refused", err, actypes.ErrInvalidWindow, "required")
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{EffectiveFrom: at(t0.Add(50 * time.Second)), EffectiveUntil: at(t0.Add(50 * time.Second))})
	refused("an effective_until not after effective_from refused", err, actypes.ErrInvalidWindow, "after effective_from")
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{EffectiveUntil: at(t0.Add(1201 * time.Second))})
	refused("an effective_until beyond the root's refused", err, actypes.ErrInvalidWindow, "validator's")
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acVerifier, VerificationFees: 1, EffectiveUntil: at(t0.Add(100 * time.Second))})
	c.Check("a VERIFIER entry with verification fees refused", lib.ErrHas(err, "charges no verification or validation fees"), err)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acVerifier, ValidationFees: 1, EffectiveUntil: at(t0.Add(100 * time.Second))})
	c.Check("a VERIFIER entry with validation fees refused", lib.ErrHas(err, "charges no verification or validation fees"), err)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{ValidatorAccreditationId: onboardedRoot})
	refused("an ISSUER entry refused when issuers are onboarded", err, actypes.ErrSelfCreationNotAllowed)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acVerifier, ValidatorAccreditationId: onboardedRoot})
	refused("a VERIFIER entry refused when verifiers are onboarded", err, actypes.ErrSelfCreationNotAllowed)
	_, err = self(z, &actypes.MsgSelfCreateAccreditation{EffectiveUntil: at(t0.Add(100 * time.Second))})
	refused("a corporation that never accepted the ecosystem's framework refused", err, gftypes.ErrGFNotAccepted)

	// The entries an OPEN or CREDENTIAL schema lets a service create under a current or a future root.
	end := t0.Add(300 * time.Second)
	evs, err := self(i, &actypes.MsgSelfCreateAccreditation{EffectiveUntil: at(end), ValidationFees: 9, VerificationFees: 8})
	ev := evs.First(actypes.EventTypeSelfCreateAccreditation)
	first := ev.Uint("accreditation_id")
	created, _ := time.Parse(time.RFC3339, ev["now"])
	c.Check("self-create an ISSUER entry: event carries the tree edge", err == nil && first > 0 && ev.Uint("schema_id") == e.SchemaID && ev["role"] == acIssuer.String() &&
		ev.Uint("validator_accreditation_id") == r && ev.Uint("vs_id") == i.VsID && ev["effective_from"] == ev["now"], err, ev)
	a := get(first)
	c.Check("ISSUER entry written as the spec defines", a != nil && a.Role == acIssuer && a.SchemaId == e.SchemaID && a.VsId == i.VsID &&
		a.ValidatorAccreditationId == r && a.Created.Equal(created) && a.EffectiveFrom.Equal(created) && a.EffectiveUntil.Equal(end) &&
		a.ValidationFees == 9 && a.IssuanceFees == 0 && a.VerificationFees == 8 && a.VuaRewardRate == nil && a.OnboardingState == actypes.OnboardingState_VALIDATED &&
		a.OnboardingLastStateChange.Equal(created) && a.OnboardingFees == 0 && a.OnboardingDeposit == 0 && a.OnboardingExp == nil &&
		a.IssuanceFeeDiscount.IsZero() && a.VerificationFeeDiscount.IsZero(), a)
	d, err := lib.AcDeposit(client, ctx, i.VsID, e.SchemaID, acIssuer)
	c.Check("the participation lists the entry", err == nil && d != nil && slices.Contains(d.AccreditationIds, first), err, d)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acVerifier, ValidatorAccreditationId: first, EffectiveUntil: at(end)})
	refused("an entry under a validator that is not a root refused", err, actypes.ErrInvalidValidator, "not ECOSYSTEM")
	evs, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acVerifier, EffectiveUntil: at(end)})
	v := get(evs.First(actypes.EventTypeSelfCreateAccreditation).Uint("accreditation_id"))
	c.Check("self-create a VERIFIER entry under an OPEN schema", err == nil && v != nil && v.Role == acVerifier && v.VerificationFees == 0, err, v)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acVerifier, ValidatorAccreditationId: credentialRoot})
	c.Check("self-create a VERIFIER entry under a CREDENTIAL schema", err == nil, err)
	evs, err = self(i, &actypes.MsgSelfCreateAccreditation{ValidatorAccreditationId: r2, EffectiveFrom: at(t0.Add(1200 * time.Second)), EffectiveUntil: at(t0.Add(1500 * time.Second))})
	ev = evs.First(actypes.EventTypeSelfCreateAccreditation)
	future := ev.Uint("accreditation_id")
	c.Check("self-create a future entry under the future root", err == nil && future > 0 && ev["effective_from"] == "" && from(future).Equal(t0.Add(1200*time.Second)), err, ev)

	// No overlap under one root, and at most two current entries under it.
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{EffectiveFrom: at(t0.Add(290 * time.Second)), EffectiveUntil: at(t0.Add(450 * time.Second))})
	refused("an overlapping entry refused", err, actypes.ErrOverlap)
	evs, err = self(i, &actypes.MsgSelfCreateAccreditation{EffectiveFrom: at(end), EffectiveUntil: at(t0.Add(600 * time.Second))})
	second := evs.First(actypes.EventTypeSelfCreateAccreditation).Uint("accreditation_id")
	c.Check("a successor entry under the same root", err == nil && second > first, err)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{EffectiveFrom: at(t0.Add(600 * time.Second)), EffectiveUntil: at(t0.Add(900 * time.Second))})
	refused("a third current entry under the root refused", err, actypes.ErrTooManyEntries, "two entries")

	// Bars: the participation of the controller, exempt from the ecosystem bar; the ecosystem bar of another corporation.
	ownVs := vsExtra(e.Corporation)
	exclude := func(vsID uint64, excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: vsID, SchemaId: e.SchemaID,
			Role: acIssuer, Excluded: excluded})
		return err
	}
	c.Check("the controller excludes one of its own participations", exclude(ownVs, true) == nil)
	_, err = self(e.Corporation, &actypes.MsgSelfCreateAccreditation{VsId: ownVs, EffectiveUntil: at(end)})
	refused("an entry of a barred participation refused", err, actypes.ErrBarred, "participation")
	c.Check("the exclusion lifted", exclude(ownVs, false) == nil)
	barredVs := vsExtra(i)
	c.Check("the controller excludes a participation of another corporation", exclude(barredVs, true) == nil)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acVerifier, EffectiveUntil: at(end), VsId: vsExtra(i)})
	refused("its corporation barred in the ecosystem, under any service", err, tdtypes.ErrEcosystemBarred)
	c.Check("the exclusion lifted", exclude(barredVs, false) == nil)

	excludeRoot := func(excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: e.VsID, SchemaId: credential,
			Role: acEcosystem, Excluded: excluded})
		return err
	}
	c.Check("the controller excludes a root's participation", excludeRoot(true) == nil)
	_, err = self(i, &actypes.MsgSelfCreateAccreditation{Role: acVerifier, ValidatorAccreditationId: credentialRoot, VsId: vsExtra(i)})
	refused("an entry under a barred root refused", err, actypes.ErrInvalidValidator, "neither active nor future")
	c.Check("the exclusion lifted", excludeRoot(false) == nil)

	// The owner moves the end of a self-created entry within its governing root.
	setUntil := func(by *lib.Corporation, id uint64, until time.Time) error {
		_, err := by.Send(client, ctx, &actypes.MsgSetAccreditationEffectiveUntil{Corporation: by.Policy, Signer: by.DelegateAddr, Id: id, EffectiveUntil: &until})
		return err
	}
	refused("the root's corporation may not set the end of a self-created entry", setUntil(e.Corporation, first, t0.Add(250*time.Second)), actypes.ErrNotAuthorized)
	refused("an end overlapping the owner's next entry refused", setUntil(i, first, t0.Add(450*time.Second)), actypes.ErrOverlap)
	c.Check("the owner reduces its entry's end", setUntil(i, first, t0.Add(250*time.Second)) == nil && until(first).Equal(t0.Add(250*time.Second)))
	refused("an end beyond the governing root refused", setUntil(i, future, t0.Add(2401*time.Second)), actypes.ErrInvalidWindow, "governing root")
	c.Check("a future entry's end bound by the future root, not the current one", setUntil(i, future, t0.Add(2400*time.Second)) == nil &&
		until(future).Equal(t0.Add(2400*time.Second)))
	return c.Err()
}
