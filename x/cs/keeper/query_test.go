package keeper_test

import (
	"encoding/json"
	"fmt"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/cs/types"
)

func TestQueries(t *testing.T) {
	k, _, ctx := keepertest.CredentialschemaKeeper(t)

	validJsonSchema := `{
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": "/dtr/v1/cs/js/1",
        "type": "object",
        "$defs": {},
        "properties": {
            "name": {
                "type": "string"
            }
        },
        "required": ["name"],
        "additionalProperties": false
    }`

	for id, r := range map[uint64]types.CredentialSchemaRecord{
		1: {EcosystemId: 1, JsonSchema: validJsonSchema},
		2: {EcosystemId: 2, JsonSchema: validJsonSchema, Archived: true},
		3: {EcosystemId: 1, JsonSchema: validJsonSchema},
	} {
		require.NoError(t, k.CredentialSchema.Set(ctx, id, r))
	}

	t.Run("ListCredentialSchemas", func(t *testing.T) {
		testCases := []struct {
			name      string
			request   *types.QueryListCredentialSchemasRequest
			ids       []uint64
			expectErr bool
		}{
			{name: "all, ordered by id", request: &types.QueryListCredentialSchemasRequest{}, ids: []uint64{1, 2, 3}},
			{name: "by ecosystem", request: &types.QueryListCredentialSchemasRequest{EcosystemId: 1}, ids: []uint64{1, 3}},
			{name: "only active", request: &types.QueryListCredentialSchemasRequest{OnlyActive: true}, ids: []uint64{1, 3}},
			{name: "response max size", request: &types.QueryListCredentialSchemasRequest{ResponseMaxSize: 2}, ids: []uint64{1, 2}},
			{name: "max size over 1024", request: &types.QueryListCredentialSchemasRequest{ResponseMaxSize: 2000}, expectErr: true},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				resp, err := k.ListCredentialSchemas(ctx, tc.request)
				if tc.expectErr {
					require.Equal(t, codes.InvalidArgument, status.Code(err))
					return
				}
				require.NoError(t, err)
				var ids []uint64
				for _, cs := range resp.Schemas {
					ids = append(ids, cs.Id)
				}
				require.Equal(t, tc.ids, ids)
			})
		}
	})

	t.Run("GetCredentialSchema", func(t *testing.T) {
		testCases := []struct {
			name      string
			request   *types.QueryGetCredentialSchemaRequest
			expectErr bool
		}{
			{
				name: "Get Existing Schema",
				request: &types.QueryGetCredentialSchemaRequest{
					Id: 1,
				},
				expectErr: false,
			},
			{
				name: "Get Non-existent Schema",
				request: &types.QueryGetCredentialSchemaRequest{
					Id: 999,
				},
				expectErr: true,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				resp, err := k.GetCredentialSchema(sdk.WrapSDKContext(ctx), tc.request)
				if tc.expectErr {
					require.Error(t, err)
					return
				}
				require.NoError(t, err)
				require.NotNil(t, resp)
				require.Equal(t, tc.request.Id, resp.Schema.Id)
			})
		}
	})

	t.Run("RenderJsonSchema", func(t *testing.T) {
		testCases := []struct {
			name      string
			request   *types.QueryRenderJsonSchemaRequest
			expectErr bool
		}{
			{
				name: "Render Existing Schema",
				request: &types.QueryRenderJsonSchemaRequest{
					Id: 1,
				},
				expectErr: false,
			},
			{
				name: "Render Non-existent Schema",
				request: &types.QueryRenderJsonSchemaRequest{
					Id: 999,
				},
				expectErr: true,
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				resp, err := k.RenderJsonSchema(sdk.WrapSDKContext(ctx), tc.request)
				if tc.expectErr {
					require.Error(t, err)
					return
				}
				require.NoError(t, err)
				require.NotNil(t, resp)

				// Verify the schema has canonical $id
				// Parse the JSON to extract and verify $id
				var schemaDoc map[string]interface{}
				err = json.Unmarshal([]byte(resp.Schema), &schemaDoc)
				require.NoError(t, err)

				// Verify canonical $id is present
				canonicalId, ok := schemaDoc["$id"].(string)
				require.True(t, ok, "$id field should be present")
				expectedId := fmt.Sprintf("vpr:verana:%s:cs:%d", ctx.ChainID(), tc.request.Id)
				require.Equal(t, expectedId, canonicalId, "Schema should have canonical $id")
			})
		}
	})
}
