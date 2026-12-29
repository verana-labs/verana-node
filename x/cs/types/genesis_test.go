package types_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/verana-labs/verana-node/x/cs/types"
)

func TestGenesisState_Validate(t *testing.T) {
	// Create a valid JSON schema for testing
	validJsonSchema := `{
  "$id": "vpr:verana:VPR_CHAIN_ID:cs:VPR_CREDENTIAL_SCHEMA_ID",
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "ExampleCredential",
  "description": "ExampleCredential using JsonSchema",
  "type": "object",
  "properties": {
    "credentialSubject": {
      "type": "object",
      "properties": {
        "id": {
          "type": "string",
          "format": "uri"
        },
        "firstName": {
          "type": "string",
          "minLength": 0,
          "maxLength": 256
        },
        "lastName": {
          "type": "string",
          "minLength": 1,
          "maxLength": 256
        },
        "expirationDate": {
          "type": "string",
          "format": "date"
        },
        "countryOfResidence": {
          "type": "string",
          "minLength": 2,
          "maxLength": 2
        }
      },
      "required": [
        "id",
        "lastName",
        "birthDate",
        "expirationDate",
        "countryOfResidence"
      ]
    }
  }
}`
	validJsonSchema, err := types.CanonicalizeJCS(validJsonSchema)
	require.NoError(t, err)

	now := time.Unix(1_700_000_000, 0).UTC()
	valid := func(id uint64) types.CredentialSchema {
		return types.CredentialSchema{
			Id:                                       id,
			EcosystemId:                              100,
			Created:                                  now,
			JsonSchema:                               validJsonSchema,
			IssuerGrantorAccreditationValidityPeriod: 365,
			VerifierGrantorAccreditationValidityPeriod: 365,
			IssuerAccreditationValidityPeriod:          180,
			VerifierAccreditationValidityPeriod:        180,
			HolderAccreditationValidityPeriod:          180,
			IssuerOnboardingMode:                       types.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			VerifierOnboardingMode:                     types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
			HolderOnboardingMode:                       types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS,
			SubjectKind:                                types.SubjectKind_SUBJECT_KIND_SERVICE,
			PresentationMode:                           types.PresentationMode_PRESENTATION_MODE_ON_REQUEST,
			CredentialFormat:                           types.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD,
			CredentialAnchoring:                        types.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST,
			PresentationValidityPeriod:                 24 * time.Hour,
			PricingAssetType:                           types.PricingAssetType_COIN,
			PricingAsset:                               "uvna",
			DigestAlgorithm:                            "sha384",
			RootAccreditationIds:                       []uint64{7, 9},
		}
	}
	// publicService can be named in verifier_credential_schema_ids.
	publicService := valid(2)
	publicService.PresentationMode = types.PresentationMode_PRESENTATION_MODE_PUBLIC
	publicService.PresentationValidityPeriod = 0
	credential := valid(3)
	credential.VerifierOnboardingMode = types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL
	credential.VerifierCredentialSchemaIds = []uint64{2}

	genesis := func(schemas ...types.CredentialSchema) *types.GenesisState {
		return &types.GenesisState{Params: types.DefaultParams(), CredentialSchemas: schemas, SchemaCounter: 3}
	}
	with := func(mut func(*types.CredentialSchema)) *types.GenesisState {
		cs := valid(1)
		mut(&cs)
		return genesis(cs, publicService, credential)
	}

	tests := []struct {
		name     string
		genState *types.GenesisState
		valid    bool
		err      string
	}{
		{name: "default is valid", genState: types.DefaultGenesis(), valid: true},
		{name: "valid schemas", genState: genesis(valid(1), publicService, credential), valid: true},
		{name: "valid PERSON schema", genState: with(func(cs *types.CredentialSchema) {
			cs.SubjectKind = types.SubjectKind_SUBJECT_KIND_PERSON
			cs.PresentationMode = types.PresentationMode_PRESENTATION_MODE_UNSPECIFIED
			cs.HolderOnboardingMode = types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS
			cs.CredentialFormat = types.CredentialFormat_CREDENTIAL_FORMAT_MDOC
			cs.CredentialAnchoring = types.CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST
		}), valid: true},
		{name: "duplicate schema ID", genState: genesis(valid(1), valid(1)), valid: false, err: "duplicate"},
		{name: "counter below the highest id", genState: &types.GenesisState{Params: types.DefaultParams(), CredentialSchemas: []types.CredentialSchema{valid(4)}, SchemaCounter: 3}, valid: false, err: "schema_counter"},
		{name: "exhausted counter", genState: &types.GenesisState{Params: types.DefaultParams(), SchemaCounter: math.MaxUint64}, valid: false, err: "id counter is exhausted"},
		{name: "invalid params", genState: &types.GenesisState{Params: types.Params{}}, valid: false, err: "invalid params"},
		{name: "ecosystem 0", genState: with(func(cs *types.CredentialSchema) { cs.EcosystemId = 0 }), valid: false, err: "ecosystem_id"},
		{name: "created not a whole second", genState: with(func(cs *types.CredentialSchema) { cs.Created = now.Add(time.Millisecond) }), valid: false, err: "whole second"},
		{name: "empty JSON schema", genState: with(func(cs *types.CredentialSchema) { cs.JsonSchema = "" }), valid: false, err: "JSON schema"},
		{name: "holder mode unspecified", genState: with(func(cs *types.CredentialSchema) {
			cs.HolderOnboardingMode = types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_UNSPECIFIED
		}), valid: false, err: "holder_onboarding_mode"},
		{name: "subject kind unspecified", genState: with(func(cs *types.CredentialSchema) { cs.SubjectKind = types.SubjectKind_SUBJECT_KIND_UNSPECIFIED }), valid: false, err: "subject_kind"},
		{name: "SERVICE without presentation mode", genState: with(func(cs *types.CredentialSchema) {
			cs.PresentationMode = types.PresentationMode_PRESENTATION_MODE_UNSPECIFIED
		}), valid: false, err: "mandatory for a SERVICE"},
		{name: "PERSON with presentation mode", genState: with(func(cs *types.CredentialSchema) {
			cs.SubjectKind = types.SubjectKind_SUBJECT_KIND_PERSON
			cs.HolderOnboardingMode = types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS
		}), valid: false, err: "absent for a PERSON"},
		{name: "PERSON with an issuer onboarding process for holders", genState: with(func(cs *types.CredentialSchema) {
			cs.SubjectKind = types.SubjectKind_SUBJECT_KIND_PERSON
			cs.PresentationMode = types.PresentationMode_PRESENTATION_MODE_UNSPECIFIED
		}), valid: false, err: "NO_ONBOARDING_PROCESS"},
		{name: "PUBLIC not W3C_JSONLD", genState: with(func(cs *types.CredentialSchema) {
			cs.PresentationMode = types.PresentationMode_PRESENTATION_MODE_PUBLIC
			cs.PresentationValidityPeriod = 0
			cs.CredentialFormat = types.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT
		}), valid: false, err: "PUBLIC schema must use credential_format W3C_JSONLD"},
		{name: "MDOC for a SERVICE", genState: with(func(cs *types.CredentialSchema) {
			cs.CredentialFormat = types.CredentialFormat_CREDENTIAL_FORMAT_MDOC
		}), valid: false, err: "MDOC requires subject_kind PERSON"},
		{name: "ANONCREDS with DIGEST", genState: with(func(cs *types.CredentialSchema) {
			cs.CredentialFormat = types.CredentialFormat_CREDENTIAL_FORMAT_ANONCREDS
		}), valid: false, err: "ANONCREDS requires"},
		{name: "W3C_JSONLD with NO_DIGEST", genState: with(func(cs *types.CredentialSchema) {
			cs.CredentialAnchoring = types.CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST
		}), valid: false, err: "W3C_JSONLD requires"},
		{name: "SD_JWT without anchoring", genState: with(func(cs *types.CredentialSchema) {
			cs.CredentialFormat = types.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT
			cs.CredentialAnchoring = types.CredentialAnchoring_CREDENTIAL_ANCHORING_UNSPECIFIED
		}), valid: false, err: "credential_anchoring is mandatory"},
		{name: "PUBLIC with a presentation validity period", genState: with(func(cs *types.CredentialSchema) {
			cs.PresentationMode = types.PresentationMode_PRESENTATION_MODE_PUBLIC
		}), valid: false, err: "must be 0 for a PUBLIC"},
		{name: "presentation validity period over a lowered maximum", genState: with(func(cs *types.CredentialSchema) {
			cs.PresentationValidityPeriod = time.Duration(types.DefaultParams().CredentialSchemaPresentationValidityPeriodMaxDays+1) * 24 * time.Hour
		}), valid: true},
		{name: "presentation validity period not whole seconds", genState: with(func(cs *types.CredentialSchema) { cs.PresentationValidityPeriod = 1500 * time.Millisecond }), valid: false, err: "whole number of seconds"},
		{name: "accreditation validity period over a lowered maximum", genState: with(func(cs *types.CredentialSchema) { cs.HolderAccreditationValidityPeriod = 99999 }), valid: true},
		{name: "invalid presentation mode", genState: with(func(cs *types.CredentialSchema) { cs.PresentationMode = 9 }), valid: false, err: "invalid presentation_mode"},
		{name: "invalid credential anchoring", genState: with(func(cs *types.CredentialSchema) { cs.CredentialAnchoring = 9 }), valid: false, err: "invalid credential_anchoring"},
		{name: "CREDENTIAL without verifier schemas", genState: with(func(cs *types.CredentialSchema) {
			cs.VerifierOnboardingMode = types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL
		}), valid: false, err: "iff verifier_onboarding_mode is CREDENTIAL"},
		{name: "verifier schemas without CREDENTIAL", genState: with(func(cs *types.CredentialSchema) { cs.VerifierCredentialSchemaIds = []uint64{2} }), valid: false, err: "iff verifier_onboarding_mode is CREDENTIAL"},
		{name: "verifier schema not PUBLIC", genState: with(func(cs *types.CredentialSchema) {
			cs.VerifierOnboardingMode = types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL
			cs.VerifierCredentialSchemaIds = []uint64{3}
		}), valid: false, err: "SERVICE and PUBLIC"},
		{name: "verifier schema missing", genState: with(func(cs *types.CredentialSchema) {
			cs.VerifierOnboardingMode = types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL
			cs.VerifierCredentialSchemaIds = []uint64{42}
		}), valid: false, err: "SERVICE and PUBLIC"},
		{name: "duplicate verifier schema", genState: with(func(cs *types.CredentialSchema) {
			cs.VerifierOnboardingMode = types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL
			cs.VerifierCredentialSchemaIds = []uint64{2, 2}
		}), valid: false, err: "distinct"},
		{name: "negative presentation validity period", genState: with(func(cs *types.CredentialSchema) { cs.PresentationValidityPeriod = -time.Second }), valid: false, err: "whole number of seconds"},
		{name: "presentation validity period beyond the record", genState: with(func(cs *types.CredentialSchema) { cs.PresentationValidityPeriod = 5_000_000_000 * time.Second }), valid: false, err: "whole number of seconds"},
		{name: "presentation maximum beyond the record", genState: &types.GenesisState{Params: func() types.Params {
			p := types.DefaultParams()
			p.CredentialSchemaPresentationValidityPeriodMaxDays = types.MaxPresentationValidityPeriodDays + 1
			return p
		}()}, valid: false, err: "invalid params"},
		{name: "not a valid JSON Schema", genState: with(func(cs *types.CredentialSchema) {
			cs.JsonSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"a":{"type":42}},"required":"a"}`
		}), valid: false, err: "not a valid JSON Schema"},
		{name: "unpaired surrogate in the JSON schema", genState: with(func(cs *types.CredentialSchema) {
			cs.JsonSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"a":{"const":"\ud800"}}}`
		}), valid: false, err: "unpaired surrogate"},
		{name: "unsupported $schema", genState: with(func(cs *types.CredentialSchema) {
			cs.JsonSchema = `{"$schema":"https://example.com/meta","title":"T","description":"d","type":"object","properties":{"a":{"type":"string"}}}`
		}), valid: false, err: "$schema"},
		{name: "draft-07 JSON Schema", genState: with(func(cs *types.CredentialSchema) {
			cs.JsonSchema = `{"$schema":"http://json-schema.org/draft-07/schema#","title":"T","description":"d","type":"object","properties":{"a":{"type":"string"}}}`
		}), valid: false, err: "$schema must be"},
		{name: "external $ref", genState: with(func(cs *types.CredentialSchema) {
			cs.JsonSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"a":{"$ref":"https://example.com/a.json"}}}`
		}), valid: false, err: "/properties/a/$ref"},
		{name: "nested $id", genState: with(func(cs *types.CredentialSchema) {
			cs.JsonSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"a":{"$id":"x"}}}`
		}), valid: false, err: "/properties/a/$id"},
		{name: "former TU pricing", genState: with(func(cs *types.CredentialSchema) { cs.PricingAssetType = 1 }), valid: false, err: "COIN or FIAT"},
		{name: "FIAT not ISO-4217", genState: with(func(cs *types.CredentialSchema) {
			cs.PricingAssetType = types.PricingAssetType_FIAT
			cs.PricingAsset = "uvna"
		}), valid: false, err: "ISO-4217"},
		{name: "invalid digest algorithm", genState: with(func(cs *types.CredentialSchema) { cs.DigestAlgorithm = "sha256" }), valid: false, err: "digest_algorithm"},
		{name: "three root accreditations", genState: with(func(cs *types.CredentialSchema) { cs.RootAccreditationIds = []uint64{7, 8, 9} }), valid: true},
		{name: "duplicate root accreditation", genState: with(func(cs *types.CredentialSchema) { cs.RootAccreditationIds = []uint64{7, 8, 7} }), valid: false, err: "distinct"},
		{name: "zero root accreditation", genState: with(func(cs *types.CredentialSchema) { cs.RootAccreditationIds = []uint64{7, 0} }), valid: false, err: "non-zero"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.genState.Validate()
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.err)
			}
		})
	}
}

func TestCredentialSchemaRecord_RefusesPeriodsTheRecordCannotHold(t *testing.T) {
	for _, d := range []time.Duration{-time.Second, 1500 * time.Millisecond, 5_000_000_000 * time.Second} {
		cs := types.CredentialSchema{DigestAlgorithm: "sha384", PresentationValidityPeriod: d}
		_, err := cs.Record()
		require.ErrorIs(t, err, types.ErrInvalidValidityPeriod, d.String())
	}
	cs := types.CredentialSchema{DigestAlgorithm: "sha384", PresentationValidityPeriod: time.Duration(math.MaxUint32) * time.Second}
	r, err := cs.Record()
	require.NoError(t, err)
	require.Equal(t, uint32(math.MaxUint32), r.PresentationValidityPeriod)
}
