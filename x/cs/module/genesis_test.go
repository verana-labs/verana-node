package credentialschema_test

import (
	"strings"
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/cs/keeper"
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

// Stored schemas stay valid after their $id grows the JSON past the submitted
// size limit and after the council lowers the maxima they were created under.
func TestExportedGenesisValidates(t *testing.T) {
	k, eco, ctx := keepertest.CredentialschemaKeeper(t)
	ctx = ctx.WithBlockTime(time.Unix(1_700_000_000, 0))
	ms := keeper.NewMsgServerImpl(k)
	corp := sdk.AccAddress([]byte("test_authority______")).String()
	ecosystem := eco.CreateMockEcosystem(corp)
	params := k.GetParams(ctx)

	prefix := `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","type":"object","properties":{"name":{"type":"string"}},"description":"`
	jsonSchema := prefix + strings.Repeat("d", int(params.CredentialSchemaSchemaMaxSize)-len(prefix)-2) + `"}`
	require.Len(t, jsonSchema, int(params.CredentialSchemaSchemaMaxSize))
	pvp := time.Duration(params.CredentialSchemaPresentationValidityPeriodMaxDays) * 24 * time.Hour
	msg := &types.MsgCreateCredentialSchema{
		Corporation:                              corp,
		Signer:                                   corp,
		EcosystemId:                              ecosystem,
		JsonSchema:                               jsonSchema,
		IssuerGrantorAccreditationValidityPeriod: &types.OptionalUInt32{Value: params.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays},
		VerifierGrantorAccreditationValidityPeriod: &types.OptionalUInt32{Value: params.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays},
		IssuerAccreditationValidityPeriod:          &types.OptionalUInt32{Value: params.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays},
		VerifierAccreditationValidityPeriod:        &types.OptionalUInt32{Value: params.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays},
		HolderAccreditationValidityPeriod:          &types.OptionalUInt32{Value: params.CredentialSchemaHolderAccreditationValidityPeriodMaxDays},
		IssuerOnboardingMode:                       uint32(types.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN),
		VerifierOnboardingMode:                     uint32(types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN),
		HolderOnboardingMode:                       uint32(types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS),
		SubjectKind:                                uint32(types.SubjectKind_SUBJECT_KIND_SERVICE),
		PresentationMode:                           uint32(types.PresentationMode_PRESENTATION_MODE_ON_REQUEST),
		CredentialFormat:                           uint32(types.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD),
		CredentialAnchoring:                        uint32(types.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST),
		PresentationValidityPeriod:                 &pvp,
		PricingAssetType:                           uint32(types.PricingAssetType_COIN),
		PricingAsset:                               "uvna",
		DigestAlgorithm:                            "sha384",
	}
	require.NoError(t, msg.ValidateBasic())
	resp, err := ms.CreateCredentialSchema(ctx, msg)
	require.NoError(t, err)
	stored, err := k.GetCredentialSchemaById(ctx, resp.Id)
	require.NoError(t, err)
	require.Greater(t, uint64(len(stored.JsonSchema)), params.CredentialSchemaSchemaMaxSize)

	params.CredentialSchemaSchemaMaxSize = 1024
	params.CredentialSchemaIssuerGrantorAccreditationValidityPeriodMaxDays = 1
	params.CredentialSchemaVerifierGrantorAccreditationValidityPeriodMaxDays = 1
	params.CredentialSchemaIssuerAccreditationValidityPeriodMaxDays = 1
	params.CredentialSchemaVerifierAccreditationValidityPeriodMaxDays = 1
	params.CredentialSchemaHolderAccreditationValidityPeriodMaxDays = 1
	params.CredentialSchemaPresentationValidityPeriodMaxDays = 1
	require.NoError(t, k.SetParams(ctx, params))

	exported := credentialschema.ExportGenesis(ctx, k)
	require.NoError(t, exported.Validate())

	k2, _, ctx2 := keepertest.CredentialschemaKeeper(t)
	credentialschema.InitGenesis(ctx2, k2, *exported)
	require.Equal(t, exported, credentialschema.ExportGenesis(ctx2, k2))
}
