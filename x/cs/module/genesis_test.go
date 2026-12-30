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

const genesisJSONSchema = `{"$id":"vpr:verana:vna-test:cs:1","$schema":"https://json-schema.org/draft/2020-12/schema","description":"test","properties":{"name":{"type":"string"}},"title":"Test","type":"object"}`

// canonicalSchema is genesisJSONSchema with the $id of id.
func canonicalSchema(id string) string {
	return strings.Replace(genesisJSONSchema, "cs:1", "cs:"+id, 1)
}

func TestGenesisImportExport(t *testing.T) {
	created := time.Unix(1_700_000_000, 0).UTC()
	publicService := types.CredentialSchema{
		Id:                                       2,
		EcosystemId:                              101,
		Created:                                  created,
		Archived:                                 true,
		JsonSchema:                               canonicalSchema("2"),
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
		JsonSchema:                               canonicalSchema("5"),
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

// createAtTheMaxima returns a Create message whose periods are the governance maxima.
func createAtTheMaxima(corp string, ecosystem uint64, params types.Params, jsonSchema string) *types.MsgCreateCredentialSchema {
	pvp := time.Duration(params.CredentialSchemaPresentationValidityPeriodMaxDays) * 24 * time.Hour
	return &types.MsgCreateCredentialSchema{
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
	msg := createAtTheMaxima(corp, ecosystem, params, jsonSchema)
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

// Create judges the canonical schema it stores, so every schema it accepts imports again.
func TestExportedGenesisValidates_CanonicalJSONSchema(t *testing.T) {
	k, eco, ctx := keepertest.CredentialschemaKeeper(t)
	ctx = ctx.WithBlockTime(time.Unix(1_700_000_000, 0))
	ms := keeper.NewMsgServerImpl(k)
	corp := sdk.AccAddress([]byte("test_authority______")).String()
	ecosystem := eco.CreateMockEcosystem(corp)
	doc := func(draft, property string) string {
		return `{"$schema":"` + draft + `","title":"T","description":"d","type":"object","properties":{"a":` + property + `}}`
	}
	cases := []struct {
		schema   string
		accepted bool
	}{
		{doc("https://json-schema.org/draft/2020-12/schema", `{"type":"number","multipleOf":1e-330}`), false},
		{doc("https://json-schema.org/draft/2020-12/schema", `{"const":1.00000000000000000001}`), false},
		{doc("https://json-schema.org/draft/2020-12/schema", `{"type":"number","minimum":1e-300,"maximum":1.00000000000000000001}`), false},
		{doc("https://json-schema.org/draft/2020-12/schema", `{"type":"number","minimum":1e-300,"maximum":1.50}`), true},
		{doc("https://json-schema.org/draft/2020-12/schema", "{ \"const\" : {\"\U0001F600\":\"<a&b>\u2028\\u0001\\/\",\"\ufb33\":-0.0,\"n\":[1E30,0.000001,1e-7,100.0]} }"), true},
	}
	errs := make([]error, len(cases))
	for i, tc := range cases {
		msg := createAtTheMaxima(corp, ecosystem, k.GetParams(ctx), tc.schema)
		require.NoError(t, msg.ValidateBasic())
		_, errs[i] = ms.CreateCredentialSchema(ctx, msg)
	}

	exported := credentialschema.ExportGenesis(ctx, k)
	require.NoError(t, exported.Validate())
	k2, _, ctx2 := keepertest.CredentialschemaKeeper(t)
	credentialschema.InitGenesis(ctx2, k2, *exported)
	require.Equal(t, exported, credentialschema.ExportGenesis(ctx2, k2))
	for i, tc := range cases {
		require.Equal(t, tc.accepted, errs[i] == nil, "%s: %v", tc.schema, errs[i])
	}
}

// validGenesisSchema is a schema InitGenesis accepts.
func validGenesisSchema() types.CredentialSchema {
	return types.CredentialSchema{
		Id:                     1,
		EcosystemId:            100,
		Created:                time.Unix(1_700_000_000, 0).UTC(),
		JsonSchema:             genesisJSONSchema,
		IssuerOnboardingMode:   types.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN,
		VerifierOnboardingMode: types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN,
		HolderOnboardingMode:   types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS,
		SubjectKind:            types.SubjectKind_SUBJECT_KIND_SERVICE,
		PresentationMode:       types.PresentationMode_PRESENTATION_MODE_ON_REQUEST,
		CredentialFormat:       types.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD,
		CredentialAnchoring:    types.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST,
		PricingAssetType:       types.PricingAssetType_COIN,
		PricingAsset:           "uvna",
		DigestAlgorithm:        "sha384",
	}
}

// InitChain does not run ValidateGenesis: InitGenesis refuses what the runtime
// could never store.
func TestInitGenesis_RefusesInvalidState(t *testing.T) {
	valid := validGenesisSchema
	tests := map[string]func(*types.GenesisState){
		"negative presentation validity period": func(gs *types.GenesisState) { gs.CredentialSchemas[0].PresentationValidityPeriod = -time.Second },
		"presentation validity period beyond the record": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].PresentationValidityPeriod = 5_000_000_000 * time.Second
		},
		"sub-second presentation validity period": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].PresentationValidityPeriod = 1500 * time.Millisecond
		},
		"PERSON with a presentation mode": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].SubjectKind = types.SubjectKind_SUBJECT_KIND_PERSON
			gs.CredentialSchemas[0].HolderOnboardingMode = types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS
		},
		"unparseable json_schema": func(gs *types.GenesisState) { gs.CredentialSchemas[0].JsonSchema = "{" },
		"json_schema with a lookahead pattern": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].JsonSchema = strings.Replace(genesisJSONSchema, `"type":"string"`, `"pattern":"(?=a)","type":"string"`, 1)
		},
		"json_schema not in JCS form": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].JsonSchema = strings.Replace(genesisJSONSchema, ",", ", ", 1)
		},
		"created not set": func(gs *types.GenesisState) { gs.CredentialSchemas[0].Created = time.Time{} },
		"missing verifier schema": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].VerifierOnboardingMode = types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL
			gs.CredentialSchemas[0].VerifierCredentialSchemaIds = []uint64{99}
		},
		"presentation maximum beyond the record": func(gs *types.GenesisState) {
			gs.Params.CredentialSchemaPresentationValidityPeriodMaxDays = types.MaxPresentationValidityPeriodDays + 1
		},
	}
	for name, mut := range tests {
		t.Run(name, func(t *testing.T) {
			gs := types.GenesisState{Params: types.DefaultParams(), CredentialSchemas: []types.CredentialSchema{valid()}, SchemaCounter: 1}
			mut(&gs)
			err := gs.Validate()
			require.Error(t, err)
			if gs.CredentialSchemas[0].JsonSchema != genesisJSONSchema {
				require.ErrorIs(t, err, types.ErrInvalidJSONSchema)
			}
			k, _, ctx := keepertest.CredentialschemaKeeper(t)
			require.PanicsWithValue(t, "invalid genesis: "+err.Error(), func() { credentialschema.InitGenesis(ctx, k, gs) })
			_, err = k.CredentialSchema.Get(ctx, 1)
			require.Error(t, err)
		})
	}
}

// InitGenesis refuses a schema whose $id is not the one of its id in this VPR.
func TestInitGenesis_RefusesAnotherSchemaID(t *testing.T) {
	tests := map[string]func(*types.GenesisState){
		"$id of another vpr_id": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].JsonSchema = strings.Replace(genesisJSONSchema, "vna-test", "other", 1)
		},
		"$id of another schema": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].JsonSchema = strings.Replace(genesisJSONSchema, "cs:1", "cs:2", 1)
		},
		"$id of the former chain-id form": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].JsonSchema = strings.Replace(genesisJSONSchema, "vna-test", "vna-test-1", 1)
		},
		"no $id": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].JsonSchema = strings.Replace(genesisJSONSchema, `"$id":"vpr:verana:vna-test:cs:1",`, "", 1)
		},
		"$id that is not a string": func(gs *types.GenesisState) {
			gs.CredentialSchemas[0].JsonSchema = strings.Replace(genesisJSONSchema, `"vpr:verana:vna-test:cs:1"`, "1", 1)
		},
	}
	for name, mut := range tests {
		t.Run(name, func(t *testing.T) {
			gs := types.GenesisState{Params: types.DefaultParams(), CredentialSchemas: []types.CredentialSchema{validGenesisSchema()}, SchemaCounter: 1}
			mut(&gs)
			require.NoError(t, gs.Validate())
			k, _, ctx := keepertest.CredentialschemaKeeper(t)
			require.Panics(t, func() { credentialschema.InitGenesis(ctx, k, gs) })
			_, err := k.CredentialSchema.Get(ctx, 1)
			require.Error(t, err)
		})
	}
}

// A genesis schema is stored byte for byte when its $id is the one of its id in this VPR; the chain id plays no part.
func TestInitGenesis_StoresTheSchemaUnchanged(t *testing.T) {
	gs := types.GenesisState{Params: types.DefaultParams(), SchemaCounter: 5}
	for _, id := range []uint64{2, 5} {
		cs := validGenesisSchema()
		cs.Id = id
		gs.CredentialSchemas = append(gs.CredentialSchemas, cs)
	}
	gs.CredentialSchemas[0].JsonSchema = canonicalSchema("2")
	gs.CredentialSchemas[1].JsonSchema = canonicalSchema("5")
	want := []string{gs.CredentialSchemas[0].JsonSchema, gs.CredentialSchemas[1].JsonSchema}
	require.NoError(t, gs.Validate())

	k, _, ctx := keepertest.CredentialschemaKeeper(t)
	ctx = ctx.WithChainID("another-chain-id-7")
	credentialschema.InitGenesis(ctx, k, gs)
	for i, id := range []uint64{2, 5} {
		got, err := k.GetCredentialSchemaById(ctx, id)
		require.NoError(t, err)
		require.Equal(t, want[i], got.JsonSchema)
	}
}

func TestInitGenesis_RefusesInvalidParams(t *testing.T) {
	k, _, ctx := keepertest.CredentialschemaKeeper(t)
	gs := *types.DefaultGenesis()
	gs.Params.CredentialSchemaSchemaMaxSize = 0
	require.Panics(t, func() { credentialschema.InitGenesis(ctx, k, gs) })
}
