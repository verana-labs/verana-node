package credentialschema_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	credentialschema "github.com/verana-labs/verana-node/x/cs/module"
	"github.com/verana-labs/verana-node/x/cs/types"
)

const genesisJSONSchema = `{"$id":"vpr:verana:test:cs:1","$schema":"https://json-schema.org/draft/2020-12/schema","description":"test","title":"Test","properties":{"name":{"type":"string"}},"type":"object"}`

func TestGenesisImportExport(t *testing.T) {
	created := time.Unix(1_700_000_000, 0).UTC()
	publicService := types.CredentialSchema{
		Id:                                       2,
		EcosystemId:                              101,
		Created:                                  created,
		Archived:                                 true,
		JsonSchema:                               genesisJSONSchema,
		IssuerGrantorAccreditationValidityPeriod: 180,
		VerifierGrantorAccreditationValidityPeriod: 180,
		IssuerAccreditationValidityPeriod:          90,
		VerifierAccreditationValidityPeriod:        90,
		HolderAccreditationValidityPeriod:          90,
		IssuerOnboardingMode:                       types.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		VerifierOnboardingMode:                     types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN,
		HolderOnboardingMode:                       types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS,
		SubjectKind:                                types.SubjectKind_SUBJECT_KIND_SERVICE,
		PresentationMode:                           types.PresentationMode_PRESENTATION_MODE_PUBLIC,
		CredentialFormat:                           types.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD,
		CredentialAnchoring:                        types.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST,
		PricingAssetType:                           types.PricingAssetType_FIAT,
		PricingAsset:                               "EUR",
		DigestAlgorithm:                            "sha512",
	}
	credential := types.CredentialSchema{
		Id:                                       5,
		EcosystemId:                              100,
		Created:                                  created.Add(time.Hour),
		JsonSchema:                               genesisJSONSchema,
		IssuerGrantorAccreditationValidityPeriod: 365,
		VerifierGrantorAccreditationValidityPeriod: 365,
		IssuerAccreditationValidityPeriod:          180,
		VerifierAccreditationValidityPeriod:        180,
		HolderAccreditationValidityPeriod:          180,
		IssuerOnboardingMode:                       types.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS,
		VerifierOnboardingMode:                     types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL,
		VerifierCredentialSchemaIds:                []uint64{2},
		HolderOnboardingMode:                       types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS,
		SubjectKind:                                types.SubjectKind_SUBJECT_KIND_SERVICE,
		PresentationMode:                           types.PresentationMode_PRESENTATION_MODE_ON_APPROVAL,
		CredentialFormat:                           types.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT,
		CredentialAnchoring:                        types.CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST,
		PresentationValidityPeriod:                 72 * time.Hour,
		PricingAssetType:                           types.PricingAssetType_COIN,
		PricingAsset:                               "uvna",
		DigestAlgorithm:                            "sha384",
		RootAccreditationIds:                       []uint64{11, 12},
	}
	genesisState := types.GenesisState{
		Params:            types.DefaultParams(),
		CredentialSchemas: []types.CredentialSchema{credential, publicService},
		SchemaCounter:     7,
	}
	require.NoError(t, genesisState.Validate())

	k, _, ctx := keepertest.CredentialschemaKeeper(t)
	credentialschema.InitGenesis(ctx, k, genesisState)

	got, err := k.GetCredentialSchemaById(ctx, 5)
	require.NoError(t, err)
	require.Equal(t, credential, got)

	exported := credentialschema.ExportGenesis(ctx, k)
	require.Equal(t, types.DefaultParams(), exported.Params)
	require.Equal(t, []types.CredentialSchema{publicService, credential}, exported.CredentialSchemas)
	require.Equal(t, uint64(7), exported.SchemaCounter)
}
