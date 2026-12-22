package keeper_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/cs/keeper"
	"github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func setupMsgServer(t testing.TB) (*keeper.Keeper, types.MsgServer, *keepertest.MockEcosystemKeeper, context.Context) {
	k, mockTrk, ctx := keepertest.CredentialschemaKeeper(t)
	return &k, keeper.NewMsgServerImpl(k), mockTrk, ctx
}

func TestMsgServerCreateCredentialSchema(t *testing.T) {
	k, ms, mockTrk, ctx := setupMsgServer(t)

	authority := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_______")).String()

	// First create a trust registry with authority as controller
	trID := mockTrk.CreateMockEcosystem(authority)

	// Schema with placeholder $id (will be replaced with canonical $id)
	validJsonSchemaWithPlaceholder := `{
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
        "expirationDate",
        "countryOfResidence"
      ]
    }
  }
}`

	// Schema with no $id field (will have canonical $id injected)
	validJsonSchemaNoId := `{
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
        "expirationDate",
        "countryOfResidence"
      ]
    }
  }
}`

	// Schema with wrong $id (will be replaced with canonical $id)
	validJsonSchemaWrongId := `{
  "$id": "lol-not-even-a-uri",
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
        "expirationDate",
        "countryOfResidence"
      ]
    }
  }
}`

	// Test basic JSON parsing
	var schemaDoc map[string]interface{}
	err := json.Unmarshal([]byte(validJsonSchemaWithPlaceholder), &schemaDoc)
	require.NoError(t, err, "JSON should be valid")

	testCases := []struct {
		name              string
		msg               *types.MsgCreateCredentialSchema
		isValid           bool
		expectIdInjection bool
	}{
		{
			name:              "Valid Create Credential Schema with placeholder $id",
			msg:               createMsg(authority, delegate, trID, validJsonSchemaWithPlaceholder, 365, 365, 180, 180, 180),
			isValid:           true,
			expectIdInjection: true,
		},
		{
			name:              "Valid Create Credential Schema with no $id",
			msg:               createMsg(authority, delegate, trID, validJsonSchemaNoId, 365, 365, 180, 180, 180),
			isValid:           true,
			expectIdInjection: true,
		},
		{
			name:              "Valid Create Credential Schema with wrong $id",
			msg:               createMsg(authority, delegate, trID, validJsonSchemaWrongId, 365, 365, 180, 180, 180),
			isValid:           true,
			expectIdInjection: true,
		},
		{
			name:              "Valid Create Credential Schema with a $id that is not a string",
			msg:               createMsg(authority, delegate, trID, strings.Replace(validJsonSchemaWrongId, `"lol-not-even-a-uri"`, `42`, 1), 365, 365, 180, 180, 180),
			isValid:           true,
			expectIdInjection: true,
		},
		{
			name:              "Valid Create Credential Schema with a $id that has a fragment",
			msg:               createMsg(authority, delegate, trID, strings.Replace(validJsonSchemaWrongId, `lol-not-even-a-uri`, `https://x.example/s#v1`, 1), 365, 365, 180, 180, 180),
			isValid:           true,
			expectIdInjection: true,
		},
		{
			name:              "Non-existent Trust Registry",
			msg:               createMsg(authority, delegate, 999, validJsonSchemaWithPlaceholder, 365, 365, 180, 180, 180),
			isValid:           false,
			expectIdInjection: false,
		},
		{
			name:              "Wrong Trust Registry Controller",
			msg:               createMsg(sdk.AccAddress([]byte("wrong_authority_____")).String(), delegate, trID, validJsonSchemaWithPlaceholder, 365, 365, 180, 180, 180),
			isValid:           false,
			expectIdInjection: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Test stateless validation first
			err := tc.msg.ValidateBasic()
			if tc.isValid {
				require.NoError(t, err, "ValidateBasic should pass for valid message")

				// Then test the message server
				resp, err := ms.CreateCredentialSchema(ctx, tc.msg)
				require.NoError(t, err)
				require.NotNil(t, resp)

				// Verify canonical $id injection if expected
				if tc.expectIdInjection {
					sdkCtx := sdk.UnwrapSDKContext(ctx)
					schema, err := k.GetCredentialSchemaById(sdkCtx, resp.Id)
					require.NoError(t, err)

					var schemaDoc map[string]interface{}
					err = json.Unmarshal([]byte(schema.JsonSchema), &schemaDoc)
					require.NoError(t, err)

					canonicalId, ok := schemaDoc["$id"].(string)
					require.True(t, ok, "$id field should be present")
					expectedId := fmt.Sprintf("vpr:verana:%s:cs:%d", keepertest.TestVprID, resp.Id)
					require.Equal(t, expectedId, canonicalId, "Schema should have canonical $id")

					// Verify new fields
					require.Equal(t, types.PricingAssetType(tc.msg.PricingAssetType), schema.PricingAssetType)
					require.Equal(t, tc.msg.PricingAsset, schema.PricingAsset)
					require.Equal(t, tc.msg.DigestAlgorithm, schema.DigestAlgorithm)
				}
			} else {
				// For invalid cases, check if it fails in ValidateBasic OR message server
				resp, msgServerErr := ms.CreateCredentialSchema(ctx, tc.msg)

				if err == nil {
					require.Error(t, msgServerErr)
				}
				require.Nil(t, resp)
			}
		})
	}
}

func TestCanonicalIdInjection(t *testing.T) {
	k, ms, mockTrk, ctx := setupMsgServer(t)

	authority := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_______")).String()

	trID := mockTrk.CreateMockEcosystem(authority)

	testCases := []struct {
		name        string
		inputSchema string
		description string
	}{
		{
			name: "No $id field",
			inputSchema: `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "NoIdSchema",
  "description": "Schema without $id field",
  "type": "object",
  "properties": {
    "name": { "type": "string" }
  },
  "required": ["name"],
  "additionalProperties": false
}`,
			description: "Schema without $id should have canonical $id injected",
		},
		{
			name: "Malformed $id field",
			inputSchema: `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "lol-not-even-a-uri",
  "title": "BadIdSchema",
  "description": "Schema with malformed $id",
  "type": "object",
  "properties": {
    "name": { "type": "string" }
  },
  "required": ["name"],
  "additionalProperties": false
}`,
			description: "Malformed $id should be replaced with canonical $id",
		},
		{
			name: "Wrong format $id",
			inputSchema: `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://totally.not/verana",
  "title": "WrongIdSchema",
  "description": "Schema with wrong $id format",
  "type": "object",
  "properties": {
    "name": { "type": "string" }
  },
  "required": ["name"],
  "additionalProperties": false
}`,
			description: "Wrong $id format should be replaced with canonical $id",
		},
		{
			name: "Correct placeholder $id",
			inputSchema: `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "vpr:verana:VPR_CHAIN_ID:cs:VPR_CREDENTIAL_SCHEMA_ID",
  "title": "PlaceholderIdSchema",
  "description": "Schema with placeholder $id",
  "type": "object",
  "properties": {
    "name": { "type": "string" }
  },
  "required": ["name"],
  "additionalProperties": false
}`,
			description: "Placeholder $id should be replaced with canonical $id",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			createMsg := createMsg(authority, delegate, trID, tc.inputSchema, 365, 365, 180, 180, 180)
			resp, err := ms.CreateCredentialSchema(ctx, createMsg)
			require.NoError(t, err)
			require.NotNil(t, resp)

			storedSchema, err := k.CredentialSchema.Get(ctx, resp.Id)
			require.NoError(t, err)

			var schemaDoc map[string]interface{}
			err = json.Unmarshal([]byte(storedSchema.JsonSchema), &schemaDoc)
			require.NoError(t, err, "Stored JSON schema should be valid JSON")

			storedId, ok := schemaDoc["$id"].(string)
			require.True(t, ok, "$id field should be present in stored schema")
			expectedId := fmt.Sprintf("vpr:verana:%s:cs:%d", keepertest.TestVprID, resp.Id)
			require.Equal(t, expectedId, storedId, "Stored schema should have canonical $id")

			require.Equal(t, "https://json-schema.org/draft/2020-12/schema", schemaDoc["$schema"], "$schema should be preserved")

			title, ok := schemaDoc["title"].(string)
			require.True(t, ok, "title should be preserved")
			require.NotEmpty(t, title, "title should not be empty")

			desc, ok := schemaDoc["description"].(string)
			require.True(t, ok, "description should be preserved")
			require.NotEmpty(t, desc, "description should not be empty")

			require.Equal(t, "object", schemaDoc["type"], "type should be preserved as 'object'")

			t.Logf("Test '%s': %s", tc.name, tc.description)
			t.Logf("  Expected canonical $id: %s", expectedId)
			t.Logf("  Actual stored $id: %s", storedId)
		})
	}
}

func TestQueryCanonicalId(t *testing.T) {
	k, ms, mockTrk, ctx := setupMsgServer(t)

	authority := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_______")).String()

	trID := mockTrk.CreateMockEcosystem(authority)

	schemaNoId := `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "TestSchema",
  "description": "Test schema",
  "type": "object",
  "properties": {
    "name": { "type": "string" }
  },
  "required": ["name"],
  "additionalProperties": false
}`

	createMsg := createMsg(authority, delegate, trID, schemaNoId, 365, 365, 180, 180, 180)
	resp, err := ms.CreateCredentialSchema(ctx, createMsg)
	require.NoError(t, err)
	require.NotNil(t, resp)

	t.Run("GetCredentialSchema returns canonical $id", func(t *testing.T) {
		queryResp, err := k.GetCredentialSchema(ctx, &types.QueryGetCredentialSchemaRequest{Id: resp.Id})
		require.NoError(t, err)
		require.NotNil(t, queryResp)

		var schemaDoc map[string]interface{}
		err = json.Unmarshal([]byte(queryResp.Schema.JsonSchema), &schemaDoc)
		require.NoError(t, err)

		storedId, ok := schemaDoc["$id"].(string)
		require.True(t, ok, "Query should return schema with $id")
		expectedId := fmt.Sprintf("vpr:verana:%s:cs:%d", keepertest.TestVprID, resp.Id)
		require.Equal(t, expectedId, storedId, "Query response should have canonical $id")
	})

	t.Run("RenderJsonSchema returns canonical $id", func(t *testing.T) {
		renderResp, err := k.RenderJsonSchema(ctx, &types.QueryRenderJsonSchemaRequest{Id: resp.Id})
		require.NoError(t, err)
		require.NotNil(t, renderResp)

		var schemaDoc map[string]interface{}
		err = json.Unmarshal([]byte(renderResp.Schema), &schemaDoc)
		require.NoError(t, err)

		storedId, ok := schemaDoc["$id"].(string)
		require.True(t, ok, "Render query should return schema with $id")
		expectedId := fmt.Sprintf("vpr:verana:%s:cs:%d", keepertest.TestVprID, resp.Id)
		require.Equal(t, expectedId, storedId, "Render response should have canonical $id")
	})
}

// The $id is built from vpr_id and never from the chain id: a chain restarted under another chain id returns the stored
// string.
func TestCreateCredentialSchema_IDDoesNotFollowTheChainID(t *testing.T) {
	k, ms, mockTrk, ctx := setupMsgServer(t)
	authority := sdk.AccAddress([]byte("test_authority______")).String()
	trID := mockTrk.CreateMockEcosystem(authority)
	schema := `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"name":{"type":"string"}},"$id":"vpr:verana:forged:cs:99"}`

	ctx = sdk.WrapSDKContext(sdk.UnwrapSDKContext(ctx).WithChainID("vna-test-1"))
	resp, err := ms.CreateCredentialSchema(ctx, createMsg(authority, authority, trID, schema, 365, 365, 180, 180, 180))
	require.NoError(t, err)
	wantID := fmt.Sprintf(`"$id":"vpr:verana:%s:cs:%d"`, keepertest.TestVprID, resp.Id)
	stored, err := k.CredentialSchema.Get(ctx, resp.Id)
	require.NoError(t, err)
	require.Contains(t, stored.JsonSchema, wantID)

	other := sdk.WrapSDKContext(sdk.UnwrapSDKContext(ctx).WithChainID("renamed-chain-7"))
	got, err := k.GetCredentialSchema(other, &types.QueryGetCredentialSchemaRequest{Id: resp.Id})
	require.NoError(t, err)
	require.Equal(t, stored.JsonSchema, got.Schema.JsonSchema)
	rendered, err := k.RenderJsonSchema(other, &types.QueryRenderJsonSchemaRequest{Id: resp.Id})
	require.NoError(t, err)
	require.Contains(t, rendered.Schema, wantID)
}

// On the group-proposal path the events carry the message; a delegate's
// transaction carries it itself.
func TestCredentialSchemaEvents_GroupPathCarriesMsg(t *testing.T) {
	_, ms, mockTrk, ctx := setupMsgServer(t)
	corporation := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_______")).String()
	trID := mockTrk.CreateMockEcosystem(corporation)

	_, err := ms.CreateCredentialSchema(ctx, createMsg(corporation, delegate, trID, declJSONSchema, 365, 365, 180, 180, 180))
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeCreateCredentialSchema, nil)

	create := createMsg(corporation, corporation, trID, declJSONSchema, 365, 365, 180, 180, 180)
	res, err := ms.CreateCredentialSchema(ctx, create)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeCreateCredentialSchema, create)

	update := updateMsg(corporation, corporation, res.Id, 365, 365, 180, 180, 90)
	_, err = ms.UpdateCredentialSchema(ctx, update)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeUpdateCredentialSchema, update)

	archive := &types.MsgArchiveCredentialSchema{Corporation: corporation, Signer: corporation, Id: res.Id, Archive: true}
	_, err = ms.ArchiveCredentialSchema(ctx, archive)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, ctx, types.EventTypeArchiveCredentialSchema, archive)
}

func TestUpdateCredentialSchema(t *testing.T) {
	k, ms, mockTrk, ctx := setupMsgServer(t)

	authority := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_______")).String()

	trID := mockTrk.CreateMockEcosystem(authority)

	validJsonSchema := `{
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": "/vpr/v1/cs/js/1",
        "title": "T",
        "description": "d",
        "type": "object",
        "properties": {
            "name": {
                "type": "string"
            }
        },
        "required": ["name"],
        "additionalProperties": false
    }`
	createMsg := createMsg(authority, delegate, trID, validJsonSchema, 365, 365, 180, 180, 180)

	schemaID, err := ms.CreateCredentialSchema(ctx, createMsg)
	require.NoError(t, err)

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	ctx = sdk.WrapSDKContext(sdkCtx.WithBlockTime(sdkCtx.BlockTime().Add(time.Hour)))

	testCases := []struct {
		name          string
		msg           *types.MsgUpdateCredentialSchema
		expPass       bool
		errorContains string
	}{
		{
			name:    "valid update",
			msg:     updateMsg(authority, delegate, schemaID.Id, 365, 365, 180, 180, 180),
			expPass: true,
		},
		{
			name:          "non-existent schema",
			msg:           updateMsg(authority, delegate, 999, 365, 365, 180, 180, 180),
			expPass:       false,
			errorContains: "credential schema not found",
		},
		{
			name:          "unauthorized update - not controller",
			msg:           updateMsg(sdk.AccAddress([]byte("wrong_authority_____")).String(), delegate, schemaID.Id, 365, 365, 180, 180, 180),
			expPass:       false,
			errorContains: "does not control",
		},
		{
			name:          "invalid validity period - exceeds maximum",
			msg:           updateMsg(authority, delegate, schemaID.Id, 99999, 365, 180, 180, 180),
			expPass:       false,
			errorContains: "exceeds",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := ms.UpdateCredentialSchema(ctx, tc.msg)
			if tc.expPass {
				require.NoError(t, err)
				require.NotNil(t, resp)

				schema, err := k.CredentialSchema.Get(ctx, tc.msg.Id)
				require.NoError(t, err)
				if tc.msg.GetIssuerGrantorAccreditationValidityPeriod() != nil {
					require.Equal(t, tc.msg.GetIssuerGrantorAccreditationValidityPeriod().GetValue(), schema.IssuerGrantorAccreditationValidityPeriod)
				}
				if tc.msg.GetVerifierGrantorAccreditationValidityPeriod() != nil {
					require.Equal(t, tc.msg.GetVerifierGrantorAccreditationValidityPeriod().GetValue(), schema.VerifierGrantorAccreditationValidityPeriod)
				}
				if tc.msg.GetIssuerAccreditationValidityPeriod() != nil {
					require.Equal(t, tc.msg.GetIssuerAccreditationValidityPeriod().GetValue(), schema.IssuerAccreditationValidityPeriod)
				}
				if tc.msg.GetVerifierAccreditationValidityPeriod() != nil {
					require.Equal(t, tc.msg.GetVerifierAccreditationValidityPeriod().GetValue(), schema.VerifierAccreditationValidityPeriod)
				}
				if tc.msg.GetHolderAccreditationValidityPeriod() != nil {
					require.Equal(t, tc.msg.GetHolderAccreditationValidityPeriod().GetValue(), schema.HolderAccreditationValidityPeriod)
				}
			} else {
				require.Error(t, err)
				if tc.errorContains != "" {
					require.Contains(t, err.Error(), tc.errorContains)
				}
				require.Nil(t, resp)
			}
		})
	}
}

func TestArchiveCredentialSchema(t *testing.T) {
	k, ms, mockTrk, ctx := setupMsgServer(t)

	authority := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_______")).String()

	trID := mockTrk.CreateMockEcosystem(authority)

	validJsonSchema := `{
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": "/vpr/v1/cs/js/1",
        "title": "T",
        "description": "d",
        "type": "object",
        "properties": {
            "name": {
                "type": "string"
            }
        },
        "required": ["name"],
        "additionalProperties": false
    }`
	createMsg := createMsg(authority, delegate, trID, validJsonSchema, 365, 365, 180, 180, 180)

	schemaID, err := ms.CreateCredentialSchema(ctx, createMsg)
	require.NoError(t, err)

	sdkCtx := sdk.UnwrapSDKContext(ctx)
	ctx = sdk.WrapSDKContext(sdkCtx.WithBlockTime(sdkCtx.BlockTime().Add(time.Hour)))

	testCases := []struct {
		name          string
		msg           *types.MsgArchiveCredentialSchema
		setupFn       func()
		expPass       bool
		errorContains string
	}{
		{
			// schema starts unarchived; archive=true must succeed
			name: "valid archive",
			msg: &types.MsgArchiveCredentialSchema{
				Corporation: authority,
				Signer:      delegate,
				Id:          schemaID.Id,
				Archive:     true,
			},
			expPass: true,
		},
		{
			// [MOD-CS-MSG-3-3] spec v4 draft 13: archive=false on an archived CS unarchives it.
			name: "unarchive succeeds",
			msg: &types.MsgArchiveCredentialSchema{
				Corporation: authority,
				Signer:      delegate,
				Id:          schemaID.Id,
				Archive:     false,
			},
			expPass: true,
		},
		{
			// [MOD-CS-MSG-3-2-1] archive=false on a non-archived CS must abort.
			name: "unarchive not archived",
			msg: &types.MsgArchiveCredentialSchema{
				Corporation: authority,
				Signer:      delegate,
				Id:          schemaID.Id,
				Archive:     false,
			},
			expPass:       false,
			errorContains: "not archived",
		},
		{
			// Re-archive the CS to set up the next "already archived" case.
			name: "re-archive for next case",
			msg: &types.MsgArchiveCredentialSchema{
				Corporation: authority,
				Signer:      delegate,
				Id:          schemaID.Id,
				Archive:     true,
			},
			expPass: true,
		},
		{
			// schema is archived; archive=true again must fail.
			name: "already archived",
			msg: &types.MsgArchiveCredentialSchema{
				Corporation: authority,
				Signer:      delegate,
				Id:          schemaID.Id,
				Archive:     true,
			},
			expPass:       false,
			errorContains: "already archived",
		},
		{
			name: "non-existent schema",
			msg: &types.MsgArchiveCredentialSchema{
				Corporation: authority,
				Signer:      delegate,
				Id:          999,
				Archive:     true,
			},
			expPass:       false,
			errorContains: "credential schema not found",
		},
		{
			name: "unauthorized archive - not controller",
			msg: &types.MsgArchiveCredentialSchema{
				Corporation: sdk.AccAddress([]byte("wrong_authority_____")).String(),
				Signer:      delegate,
				Id:          schemaID.Id,
				Archive:     true,
			},
			expPass:       false,
			errorContains: "does not control",
		},
		{
			// schema is already archived; archive=true again must fail
			name: "already archived again",
			msg: &types.MsgArchiveCredentialSchema{
				Corporation: authority,
				Signer:      delegate,
				Id:          schemaID.Id,
				Archive:     true,
			},
			expPass:       false,
			errorContains: "already archived",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.setupFn != nil {
				tc.setupFn()
			}

			resp, err := ms.ArchiveCredentialSchema(ctx, tc.msg)
			if tc.expPass {
				require.NoError(t, err)
				require.NotNil(t, resp)

				schema, err := k.CredentialSchema.Get(ctx, tc.msg.Id)
				require.NoError(t, err)
				require.Equal(t, tc.msg.Archive, schema.Archived)
			} else {
				require.Error(t, err)
				if tc.errorContains != "" {
					require.Contains(t, err.Error(), tc.errorContains)
				}
				require.Nil(t, resp)
			}
		})
	}
}

// feeSetup is a keeper whose credential_schema_creation_fee is 30 minor fiat units, priced at 2 native units each.
func feeSetup(t *testing.T) (keeper.Keeper, types.MsgServer, *keepertest.MockDelegationKeeper, *keepertest.RateFake, *keepertest.BankFake, uint64, sdk.Context) {
	k, eco, _, del, rate, bank, ctx := keepertest.CredentialschemaKeeperWithFees(t)
	rate.Rate = 2
	del.DebitAccount = sdk.AccAddress([]byte("sponsor_policy______"))
	bank.Fund(del.DebitAccount, 1000)
	params := types.DefaultParams()
	params.CredentialSchemaCreationFee = 30
	require.NoError(t, k.SetParams(ctx, params))
	return k, keeper.NewMsgServerImpl(k), del, rate, bank, eco.CreateMockEcosystem(sdk.AccAddress([]byte("test_authority______")).String()), ctx
}

func TestCreateCredentialSchema_CreationFee(t *testing.T) {
	corporation := sdk.AccAddress([]byte("test_authority______")).String()
	delegate := sdk.AccAddress([]byte("test_delegate_______")).String()
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 60))

	t.Run("delegate path debits the funding account and counts the delegate spend", func(t *testing.T) {
		_, ms, del, rate, bank, ecoID, ctx := feeSetup(t)
		_, err := ms.CreateCredentialSchema(ctx, createMsg(corporation, delegate, ecoID, declJSONSchema, 365, 365, 180, 180, 180))
		require.NoError(t, err)
		require.Equal(t, []uint64{30}, rate.Priced)
		require.Equal(t, []sdk.Coins{fee}, del.DebitCalls)
		require.Equal(t, []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA}, del.DebitMsgTypes)
		require.Equal(t, []sdk.Coins{fee}, del.DelegateSpendCalls)
		require.Equal(t, []keepertest.BankSend{{From: del.DebitAccount, Module: dstypes.ModuleName, Amount: fee}}, bank.Sends)
		attrs := eventAttrs(ctx, types.EventTypeCreateCredentialSchema)
		require.Equal(t, "60", attrs["creation_fee"])
		require.Equal(t, del.DebitAccount.String(), attrs["funding_account"])
	})

	t.Run("group path counts no delegate spend", func(t *testing.T) {
		_, ms, del, _, bank, ecoID, ctx := feeSetup(t)
		_, err := ms.CreateCredentialSchema(ctx, createMsg(corporation, corporation, ecoID, declJSONSchema, 365, 365, 180, 180, 180))
		require.NoError(t, err)
		require.Len(t, del.DebitCalls, 1)
		require.Empty(t, del.DelegateSpendCalls)
		require.Equal(t, fee, bank.Sent(dstypes.ModuleName))
	})

	t.Run("a fee of 0 reads no rate and debits nothing", func(t *testing.T) {
		k, ms, del, rate, bank, ecoID, ctx := feeSetup(t)
		require.NoError(t, k.SetParams(ctx, types.DefaultParams()))
		rate.Err = xrtypes.ErrExchangeRateExpired
		_, err := ms.CreateCredentialSchema(ctx, createMsg(corporation, delegate, ecoID, declJSONSchema, 365, 365, 180, 180, 180))
		require.NoError(t, err)
		require.Empty(t, del.DebitCalls)
		require.Empty(t, bank.Sends)
		attrs := eventAttrs(ctx, types.EventTypeCreateCredentialSchema)
		require.Equal(t, "0", attrs["creation_fee"])
		require.NotContains(t, attrs, "funding_account")
	})

	refused := map[string]struct {
		setup func(*keepertest.MockDelegationKeeper, *keepertest.RateFake)
		err   error
	}{
		"a fee greater than 0 needs a usable rate": {func(_ *keepertest.MockDelegationKeeper, r *keepertest.RateFake) {
			r.Err = xrtypes.ErrExchangeRateExpired
		}, xrtypes.ErrExchangeRateExpired},
		"no funding account can pay": {func(d *keepertest.MockDelegationKeeper, _ *keepertest.RateFake) {
			d.DebitErr = detypes.ErrNoFundingAccount
		}, detypes.ErrNoFundingAccount},
	}
	for name, tc := range refused {
		t.Run(name, func(t *testing.T) {
			k, ms, del, rate, bank, ecoID, ctx := feeSetup(t)
			tc.setup(del, rate)
			_, err := ms.CreateCredentialSchema(ctx, createMsg(corporation, delegate, ecoID, declJSONSchema, 365, 365, 180, 180, 180))
			require.ErrorIs(t, err, tc.err)
			require.Empty(t, bank.Sends)
			_, err = k.GetCredentialSchemaById(ctx, 1)
			require.Error(t, err, "a refused creation stores no schema")
		})
	}
}
