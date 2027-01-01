package journeys

import (
	"context"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 705, Area: "ac", Name: "Onboarding modes: the accreditation tree of every role", Run: RunAcModesJourney})
}

const (
	acIssuerGrantor   = tdtypes.AccreditationRole_ISSUER_GRANTOR
	acVerifierGrantor = tdtypes.AccreditationRole_VERIFIER_GRANTOR
	acIssuer          = tdtypes.AccreditationRole_ISSUER
	acVerifier        = tdtypes.AccreditationRole_VERIFIER
	acHolder          = tdtypes.AccreditationRole_HOLDER
	acEcosystem       = tdtypes.AccreditationRole_ECOSYSTEM
)

// acDays sets the validity period of each role of a schema, in days.
func acDays(m *cstypes.MsgCreateCredentialSchema, days map[tdtypes.AccreditationRole]uint32) {
	m.IssuerGrantorAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: days[acIssuerGrantor]}
	m.VerifierGrantorAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: days[acVerifierGrantor]}
	m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: days[acIssuer]}
	m.VerifierAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: days[acVerifier]}
	m.HolderAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: days[acHolder]}
}

// RunAcModesJourney builds the accreditation tree of every onboarding mode: the validator role each mode
// requires, the pairings refused, the discounts of each role and its onboarding expiration.
func RunAcModesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	grantorDays := map[tdtypes.AccreditationRole]uint32{acIssuerGrantor: 10, acVerifierGrantor: 20, acIssuer: 30, acVerifier: 40, acHolder: 50}
	e, err := lib.NewEcosystem(client, ctx, "acm_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		m.HolderOnboardingMode = uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS)
		acDays(m, grantorDays)
	}, &actypes.MsgCreateRootAccreditation{}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	g, err := lib.NewParticipant(client, ctx, "acm_g", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	i, err := lib.NewParticipant(client, ctx, "acm_i", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	h, err := lib.NewParticipant(client, ctx, "acm_h", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING)
	if err != nil {
		return err
	}
	dec := math.LegacyMustNewDecFromStr
	start := func(by *lib.Corporation, role tdtypes.AccreditationRole, validator uint64) (uint64, lib.Events, error) {
		evs, err := by.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: by.Policy, Signer: by.DelegateAddr, Role: role,
			ValidatorAccreditationId: validator, VsId: by.VsID})
		return evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id"), evs, err
	}
	validate := func(by *lib.Corporation, id uint64, fees uint64, issuance, verification string) (lib.Events, error) {
		return by.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: by.Policy, Signer: by.DelegateAddr, Id: id,
			ValidationFees: fees, IssuanceFees: 7, VerificationFees: 3, IssuanceFeeDiscount: dec(issuance), VerificationFeeDiscount: dec(verification)})
	}
	refused := func(name string, by *lib.Corporation, role tdtypes.AccreditationRole, validator uint64) {
		_, _, err := start(by, role, validator)
		c.Check(name, lib.ErrIs(err, actypes.ErrRoleMode), err)
	}
	// validated checks the entry and its event after a first validation without effective_until.
	validated := func(name string, id uint64, evs lib.Events, err error, schema uint64, days map[tdtypes.AccreditationRole]uint32,
		role tdtypes.AccreditationRole, validator, fees uint64, issuance, verification string) {
		ev := evs.First(actypes.EventTypeValidateOnboarding)
		now, perr := time.Parse(time.RFC3339, ev["now"])
		exp := now.Add(time.Duration(days[role]) * 24 * time.Hour)
		a, qerr := lib.AcGet(client, ctx, id)
		ok := err == nil && perr == nil && qerr == nil && a != nil && a.Role == role && a.SchemaId == schema && a.ValidatorAccreditationId == validator &&
			a.OnboardingState == actypes.OnboardingState_VALIDATED && a.EffectiveFrom != nil && a.EffectiveFrom.Equal(now) &&
			a.OnboardingExp != nil && a.OnboardingExp.Equal(exp) && a.EffectiveUntil != nil && a.EffectiveUntil.Equal(exp) &&
			a.ValidationFees == fees && a.IssuanceFees == 7 && a.VerificationFees == 3 &&
			a.IssuanceFeeDiscount.Equal(dec(issuance)) && a.VerificationFeeDiscount.Equal(dec(verification)) &&
			a.OnboardingFees == 0 && a.OnboardingDeposit == 0 && a.OnboardingFundingAccount == "" &&
			ev["effective_from"] == now.Format(time.RFC3339) && ev["effective_until"] == exp.Format(time.RFC3339) && ev["onboarding_exp"] == exp.Format(time.RFC3339)
		c.Check(name, ok, err, perr, qerr, a, ev)
	}

	// GRANTOR_ONBOARDING_PROCESS: the root onboards the grantors, which may carry any discount of their side.
	ig, evs, err := start(g, acIssuerGrantor, e.RootID)
	sev := evs.First(actypes.EventTypeStartOnboarding)
	c.Check("start ISSUER_GRANTOR under the root", err == nil && ig > 0 && sev["role"] == acIssuerGrantor.String() && sev.Uint("validator_accreditation_id") == e.RootID &&
		sev.Uint("vs_id") == g.VsID && sev.Uint("schema_id") == e.SchemaID && sev[actypes.AttributeKeyOnboardingFees] == "0uvna" &&
		sev[actypes.AttributeKeyOnboardingDeposit] == "0uvna" && sev[actypes.AttributeKeyOnboardingFundingAccount] == "", err, sev)
	_, err = validate(e.Corporation, ig, 300, "0.5", "0.1")
	c.Check("an ISSUER_GRANTOR refused a verification discount", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "verification_fee_discount"), err)
	evs, err = validate(e.Corporation, ig, 300, "0.5", "0")
	validated("root validates the ISSUER_GRANTOR with an issuance discount", ig, evs, err, e.SchemaID, grantorDays, acIssuerGrantor, e.RootID, 300, "0.5", "0")
	vg, _, err := start(g, acVerifierGrantor, e.RootID)
	c.Check("start VERIFIER_GRANTOR under the root", err == nil && vg > 0, err)
	_, err = validate(e.Corporation, vg, 200, "0.1", "0.4")
	c.Check("a VERIFIER_GRANTOR refused an issuance discount", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "issuance_fee_discount"), err)
	evs, err = validate(e.Corporation, vg, 200, "0", "0.4")
	validated("root validates the VERIFIER_GRANTOR with a verification discount", vg, evs, err, e.SchemaID, grantorDays, acVerifierGrantor, e.RootID, 200, "0", "0.4")

	// The grantors onboard ISSUER and VERIFIER, within their own discount; an ISSUER onboards a HOLDER.
	refused("ISSUER under the root refused in GRANTOR mode", i, acIssuer, e.RootID)
	refused("VERIFIER under the root refused in GRANTOR mode", i, acVerifier, e.RootID)
	refused("ISSUER under a VERIFIER_GRANTOR refused", i, acIssuer, vg)
	refused("VERIFIER under an ISSUER_GRANTOR refused", i, acVerifier, ig)
	refused("ISSUER_GRANTOR under an ISSUER_GRANTOR refused", i, acIssuerGrantor, ig)
	refused("VERIFIER_GRANTOR under a VERIFIER_GRANTOR refused", i, acVerifierGrantor, vg)
	refused("HOLDER under the root refused", h, acHolder, e.RootID)
	refused("HOLDER under an ISSUER_GRANTOR refused", h, acHolder, ig)
	iss, evs, err := start(i, acIssuer, ig)
	sev = evs.First(actypes.EventTypeStartOnboarding)
	c.Check("start ISSUER under the ISSUER_GRANTOR escrows the grantor's validation fees", err == nil && iss > 0 &&
		sev[actypes.AttributeKeyOnboardingFees] == "300uvna" && sev[actypes.AttributeKeyOnboardingDeposit] == "15uvna" &&
		sev[actypes.AttributeKeyOnboardingFundingAccount] == i.Policy, err, sev)
	_, err = validate(g, iss, 0, "0.6", "0")
	c.Check("an ISSUER discount above its grantor's refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "issuance_fee_discount"), err)
	_, err = validate(g, iss, 0, "0.5", "0.1")
	c.Check("an ISSUER refused a verification discount", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "verification_fee_discount"), err)
	evs, err = validate(g, iss, 0, "0.5", "0")
	validated("the grantor validates the ISSUER at its own discount", iss, evs, err, e.SchemaID, grantorDays, acIssuer, ig, 0, "0.5", "0")
	vev := evs.First(actypes.EventTypeValidateOnboarding)
	c.Check("the grantor is paid 300 net of its 15 deposit, both deposits 15", vev[actypes.AttributeKeyValidatorFees] == "285uvna" &&
		vev[actypes.AttributeKeyValidatorDeposit] == "15uvna" && vev[actypes.AttributeKeyApplicantDeposit] == "15uvna" &&
		vev[actypes.AttributeKeyValidatorFundingAccount] == g.Policy, vev)
	ver, _, err := start(i, acVerifier, vg)
	c.Check("start VERIFIER under the VERIFIER_GRANTOR", err == nil && ver > 0, err)
	_, err = validate(g, ver, 0, "0", "0.5")
	c.Check("a VERIFIER discount above its grantor's refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "verification_fee_discount"), err)
	evs, err = validate(g, ver, 0, "0", "0.4")
	validated("the grantor validates the VERIFIER at its own discount", ver, evs, err, e.SchemaID, grantorDays, acVerifier, vg, 0, "0", "0.4")
	refused("HOLDER under a VERIFIER refused", h, acHolder, ver)
	hol, _, err := start(h, acHolder, iss)
	c.Check("start HOLDER under the ISSUER", err == nil && hol > 0, err)
	_, err = validate(i, hol, 0, "0.1", "0")
	c.Check("a HOLDER refused an issuance discount", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "issuance_fee_discount"), err)
	_, err = validate(i, hol, 0, "0", "0.1")
	c.Check("a HOLDER refused a verification discount", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "verification_fee_discount"), err)
	evs, err = validate(i, hol, 0, "0", "0")
	validated("the ISSUER validates the HOLDER", hol, evs, err, e.SchemaID, grantorDays, acHolder, iss, 0, "0", "0")

	// ECOSYSTEM_ONBOARDING_PROCESS: the root onboards ISSUER and VERIFIER, with discounts up to 1; no grantor, no HOLDER.
	ecoDays := map[tdtypes.AccreditationRole]uint32{acIssuer: 60, acVerifier: 70}
	se, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		acDays(m, ecoDays)
	})
	if err != nil {
		return err
	}
	re, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: se})
	if err != nil {
		return err
	}
	refused("ISSUER_GRANTOR refused in ECOSYSTEM mode", g, acIssuerGrantor, re)
	refused("VERIFIER_GRANTOR refused in ECOSYSTEM mode", g, acVerifierGrantor, re)
	ie, _, err := start(i, acIssuer, re)
	c.Check("start ISSUER under the root in ECOSYSTEM mode", err == nil && ie > 0, err)
	evs, err = validate(e.Corporation, ie, 0, "1", "0")
	validated("the root validates the ISSUER with a full issuance discount", ie, evs, err, se, ecoDays, acIssuer, re, 0, "1", "0")
	ve, _, err := start(i, acVerifier, re)
	c.Check("start VERIFIER under the root in ECOSYSTEM mode", err == nil && ve > 0, err)
	evs, err = validate(e.Corporation, ve, 0, "0", "1")
	validated("the root validates the VERIFIER with a full verification discount", ve, evs, err, se, ecoDays, acVerifier, re, 0, "0", "1")
	refused("HOLDER refused under NO_ONBOARDING_PROCESS", h, acHolder, ie)

	// OPEN and CREDENTIAL run no onboarding.
	so, err := e.CreateSchema(client, ctx, e.ID, nil)
	if err != nil {
		return err
	}
	ro, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: so})
	if err != nil {
		return err
	}
	refused("ISSUER onboarding refused in OPEN mode", i, acIssuer, ro)
	refused("VERIFIER onboarding refused in OPEN mode", i, acVerifier, ro)
	sp, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_PUBLIC)
	})
	if err != nil {
		return err
	}
	sc, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL)
		m.VerifierCredentialSchemaIds = []uint64{sp}
	})
	if err != nil {
		return err
	}
	rc, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: sc})
	if err != nil {
		return err
	}
	refused("VERIFIER onboarding refused in CREDENTIAL mode", i, acVerifier, rc)

	// ECOSYSTEM and an unspecified role are never onboarded.
	_, _, err = start(i, acEcosystem, e.RootID)
	c.Check("an ECOSYSTEM applicant refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "cannot be onboarded"), err)
	_, _, err = start(i, tdtypes.AccreditationRole_UNSPECIFIED, e.RootID)
	c.Check("an unspecified role refused", lib.ErrIs(err, actypes.ErrInvalidOnboarding, "cannot be onboarded"), err)
	return c.Err()
}
