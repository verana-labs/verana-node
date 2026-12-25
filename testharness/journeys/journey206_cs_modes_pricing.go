package journeys

import (
	"context"
	"fmt"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
)

func init() {
	Register(Journey{ID: 206, Area: "cs", Name: "Create Credential Schema: onboarding modes, verifier schemas, pricing, digest algorithm, validity periods", Run: RunCsModesPricingJourney})
}

// RunCsModesPricingJourney covers the onboarding mode, verifier_credential_schema_ids, pricing, digest_algorithm,
// validity period and presentation_validity_period checks of MOD-CS-MSG-1-2-1, accepted values stored as sent.
func RunCsModesPricingJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, eco, err := lib.EcController(client, ctx, "cs206_own")
	if err != nil {
		return err
	}
	other, otherEco, err := lib.EcController(client, ctx, "cs206_other")
	if err != nil {
		return err
	}
	send := func(edit func(*cstypes.MsgCreateCredentialSchema)) (uint64, error) {
		m := lib.EcSchemaMsg(own, eco)
		edit(m)
		id, _, err := lib.EcSendSchema(client, ctx, own, m)
		return id, err
	}
	accepted := func(name string, edit func(*cstypes.MsgCreateCredentialSchema), stored func(cstypes.CredentialSchema) bool) uint64 {
		id, err := send(edit)
		ok := err == nil
		if ok {
			ok = stored(c.EcGetSchema(client, ctx, id))
		}
		c.Check(name, ok, err)
		return id
	}
	refused := func(name string, edit func(*cstypes.MsgCreateCredentialSchema), parts ...string) {
		_, err := send(edit)
		c.Check(name, lib.ErrHas(err, parts...), err)
	}
	publicSchema := func(by *lib.Corporation, ecoID uint64) uint64 {
		m := lib.EcSchemaMsg(by, ecoID)
		m.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_PUBLIC)
		id, _, err := lib.EcSendSchema(client, ctx, by, m)
		c.Check("SERVICE PUBLIC schema for verifier credentials", err == nil, err)
		return id
	}

	// Onboarding modes.
	for _, v := range []cstypes.IssuerOnboardingMode{1, 2, 3} {
		accepted("issuer_onboarding_mode "+v.String()+" stored", func(m *cstypes.MsgCreateCredentialSchema) { m.IssuerOnboardingMode = uint32(v) },
			func(s cstypes.CredentialSchema) bool { return s.IssuerOnboardingMode == v })
	}
	for _, v := range []uint32{0, 4} {
		refused(fmt.Sprintf("issuer_onboarding_mode %d refused", v), func(m *cstypes.MsgCreateCredentialSchema) { m.IssuerOnboardingMode = v }, "invalid issuer_onboarding_mode")
	}
	for _, v := range []cstypes.VerifierOnboardingMode{1, 2, 3} {
		accepted("verifier_onboarding_mode "+v.String()+" stored, without verifier schemas", func(m *cstypes.MsgCreateCredentialSchema) { m.VerifierOnboardingMode = uint32(v) },
			func(s cstypes.CredentialSchema) bool {
				return s.VerifierOnboardingMode == v && len(s.VerifierCredentialSchemaIds) == 0
			})
	}
	for _, v := range []uint32{0, 5} {
		refused(fmt.Sprintf("verifier_onboarding_mode %d refused", v), func(m *cstypes.MsgCreateCredentialSchema) { m.VerifierOnboardingMode = v }, "invalid verifier_onboarding_mode")
	}
	for _, v := range []cstypes.HolderOnboardingMode{1, 2} {
		accepted("holder_onboarding_mode "+v.String()+" stored", func(m *cstypes.MsgCreateCredentialSchema) { m.HolderOnboardingMode = uint32(v) },
			func(s cstypes.CredentialSchema) bool { return s.HolderOnboardingMode == v })
	}
	for _, v := range []uint32{0, 3} {
		refused(fmt.Sprintf("holder_onboarding_mode %d refused", v), func(m *cstypes.MsgCreateCredentialSchema) { m.HolderOnboardingMode = v }, "invalid holder_onboarding_mode")
	}

	// verifier_credential_schema_ids: present iff CREDENTIAL, each a SERVICE PUBLIC schema, of any ecosystem.
	p1, p2, foreign := publicSchema(own, eco), publicSchema(own, eco), publicSchema(other, otherEco)
	onRequest, err := send(func(*cstypes.MsgCreateCredentialSchema) {})
	if err != nil {
		return err
	}
	personM := func(m *cstypes.MsgCreateCredentialSchema) {
		m.SubjectKind, m.PresentationMode = uint32(cstypes.SubjectKind_SUBJECT_KIND_PERSON), 0
	}
	person, err := send(personM)
	if err != nil {
		return err
	}
	credential := func(ids ...uint64) func(*cstypes.MsgCreateCredentialSchema) {
		return func(m *cstypes.MsgCreateCredentialSchema) {
			m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL)
			m.VerifierCredentialSchemaIds = ids
		}
	}
	accepted("CREDENTIAL mode with two PUBLIC schemas, one of another ecosystem", credential(p1, foreign), func(s cstypes.CredentialSchema) bool {
		return s.VerifierOnboardingMode == cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL && fmt.Sprint(s.VerifierCredentialSchemaIds) == fmt.Sprint([]uint64{p1, foreign})
	})
	invalidIDs := cstypes.ErrInvalidVerifierSchemas.Error()
	refused("CREDENTIAL mode without verifier schemas refused", credential(), invalidIDs)
	refused("verifier schemas with OPEN mode refused", func(m *cstypes.MsgCreateCredentialSchema) { m.VerifierCredentialSchemaIds = []uint64{p1} }, invalidIDs)
	refused("unknown verifier schema refused", credential(p1, 1<<50), invalidIDs, "not found")
	refused("ON_REQUEST verifier schema refused", credential(onRequest), invalidIDs, "not a SERVICE and PUBLIC schema")
	refused("PERSON verifier schema refused", credential(person), invalidIDs, "not a SERVICE and PUBLIC schema")
	refused("repeated verifier schema refused", credential(p1, p2, p1), invalidIDs, "distinct")
	refused("verifier schema id 0 refused", credential(0), invalidIDs, "non-zero")

	// Pricing: a COIN denom or an ISO-4217 code.
	for _, tc := range []struct {
		t     cstypes.PricingAssetType
		asset string
	}{
		{cstypes.PricingAssetType_COIN, "uvna"},
		{cstypes.PricingAssetType_COIN, "ibc/27394FB092D2ECCD56123C74F36E4C1F926001CEADA9CA97EA622B25F41E5EB2"},
		{cstypes.PricingAssetType_COIN, "factory/" + own.Policy + "/ueurv"},
		{cstypes.PricingAssetType_FIAT, "USD"},
		{cstypes.PricingAssetType_FIAT, "EUR"},
		{cstypes.PricingAssetType_FIAT, "JPY"},
	} {
		accepted("pricing "+tc.t.String()+" "+tc.asset+" stored", func(m *cstypes.MsgCreateCredentialSchema) {
			m.PricingAssetType, m.PricingAsset = uint32(tc.t), tc.asset
		},
			func(s cstypes.CredentialSchema) bool { return s.PricingAssetType == tc.t && s.PricingAsset == tc.asset })
	}
	for _, tc := range []struct {
		t          uint32
		asset, why string
	}{
		{uint32(cstypes.PricingAssetType_FIAT), "XYZ", "FIAT code that is not ISO-4217"},
		{uint32(cstypes.PricingAssetType_FIAT), "uvna", "FIAT with a denom"},
		{uint32(cstypes.PricingAssetType_COIN), "1uvna", "COIN that is not a denom"},
		{uint32(cstypes.PricingAssetType_COIN), "", "empty pricing_asset"},
		{0, "uvna", "pricing_asset_type absent"},
		{1, "uvna", "trust units are not a pricing asset"},
		{4, "uvna", "pricing_asset_type out of range"},
	} {
		refused("refused: "+tc.why, func(m *cstypes.MsgCreateCredentialSchema) { m.PricingAssetType, m.PricingAsset = tc.t, tc.asset }, "invalid request")
	}

	// digest_algorithm: the lowercase tokens sha384 and sha512 only.
	for _, a := range []string{"sha384", "sha512"} {
		accepted("digest_algorithm "+a+" stored", func(m *cstypes.MsgCreateCredentialSchema) { m.DigestAlgorithm = a },
			func(s cstypes.CredentialSchema) bool { return s.DigestAlgorithm == a })
	}
	for _, a := range []string{"SHA384", "sha256", ""} {
		refused("digest_algorithm "+a+" refused", func(m *cstypes.MsgCreateCredentialSchema) { m.DigestAlgorithm = a }, "digest_algorithm")
	}

	// Validity periods in days: mandatory, between 0 and their governance maximum.
	p, err := cstypes.NewQueryClient(client.Context()).Params(ctx, &cstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	pp := p.Params
	periods := []struct {
		name string
		max  uint32
		set  func(*cstypes.MsgCreateCredentialSchema, *cstypes.OptionalUInt32)
	}{
		{"issuer_grantor_accreditation_validity_period", pp.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays,
			func(m *cstypes.MsgCreateCredentialSchema, v *cstypes.OptionalUInt32) {
				m.IssuerGrantorAccreditationValidityPeriod = v
			}},
		{"verifier_grantor_accreditation_validity_period", pp.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays,
			func(m *cstypes.MsgCreateCredentialSchema, v *cstypes.OptionalUInt32) {
				m.VerifierGrantorAccreditationValidityPeriod = v
			}},
		{"issuer_accreditation_validity_period", pp.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays,
			func(m *cstypes.MsgCreateCredentialSchema, v *cstypes.OptionalUInt32) {
				m.IssuerAccreditationValidityPeriod = v
			}},
		{"verifier_accreditation_validity_period", pp.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays,
			func(m *cstypes.MsgCreateCredentialSchema, v *cstypes.OptionalUInt32) {
				m.VerifierAccreditationValidityPeriod = v
			}},
		{"holder_accreditation_validity_period", pp.CredentialSchemaHolderAccreditationValidityPeriodMaxDays,
			func(m *cstypes.MsgCreateCredentialSchema, v *cstypes.OptionalUInt32) {
				m.HolderAccreditationValidityPeriod = v
			}},
	}
	accepted("every validity period at its maximum accepted", func(m *cstypes.MsgCreateCredentialSchema) {
		for _, f := range periods {
			f.set(m, &cstypes.OptionalUInt32{Value: f.max})
		}
	}, func(s cstypes.CredentialSchema) bool {
		return s.IssuerGrantorAccreditationValidityPeriod == periods[0].max && s.VerifierGrantorAccreditationValidityPeriod == periods[1].max &&
			s.IssuerAccreditationValidityPeriod == periods[2].max && s.VerifierAccreditationValidityPeriod == periods[3].max && s.HolderAccreditationValidityPeriod == periods[4].max
	})
	for _, f := range periods {
		refused(f.name+" one day over its maximum refused", func(m *cstypes.MsgCreateCredentialSchema) { f.set(m, &cstypes.OptionalUInt32{Value: f.max + 1}) },
			cstypes.ErrInvalidValidityPeriod.Error(), f.name)
		refused(f.name+" absent refused", func(m *cstypes.MsgCreateCredentialSchema) { f.set(m, nil) }, f.name+" is mandatory")
	}

	// presentation_validity_period in whole seconds, at most its maximum in days, 0 for PUBLIC.
	maxPVP := time.Duration(pp.CredentialSchemaPresentationValidityPeriodMaxDays) * 24 * time.Hour
	pvp := func(d time.Duration) func(*cstypes.MsgCreateCredentialSchema) {
		return func(m *cstypes.MsgCreateCredentialSchema) { m.PresentationValidityPeriod = &d }
	}
	accepted("presentation_validity_period at its maximum stored", pvp(maxPVP), func(s cstypes.CredentialSchema) bool { return s.PresentationValidityPeriod == maxPVP })
	accepted("presentation_validity_period 0 stored", pvp(0), func(s cstypes.CredentialSchema) bool { return s.PresentationValidityPeriod == 0 })
	refused("presentation_validity_period one second over its maximum refused", pvp(maxPVP+time.Second), cstypes.ErrInvalidValidityPeriod.Error())
	refused("presentation_validity_period of a fraction of a second refused", pvp(1500*time.Millisecond), cstypes.ErrInvalidValidityPeriod.Error())
	refused("negative presentation_validity_period refused", pvp(-time.Second), cstypes.ErrInvalidValidityPeriod.Error())
	refused("presentation_validity_period on a PUBLIC schema refused", func(m *cstypes.MsgCreateCredentialSchema) {
		pvp(time.Minute)(m)
		m.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_PUBLIC)
	}, cstypes.ErrInvalidValidityPeriod.Error(), "PUBLIC")
	accepted("presentation_validity_period 0 on a PUBLIC schema accepted", func(m *cstypes.MsgCreateCredentialSchema) {
		pvp(0)(m)
		m.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_PUBLIC)
	}, func(s cstypes.CredentialSchema) bool { return s.PresentationValidityPeriod == 0 })
	return c.Err()
}
