package keeper_test

import (
	"encoding/json"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/cs/types"
)

func TestQueries(t *testing.T) {
	k, _, ctx := keepertest.CredentialschemaKeeper(t)

	validJsonSchema := `{
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "$id": "vpr:verana:vna-test:cs:1",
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

				// the stored $id, whatever the chain id of the context
				var schemaDoc map[string]interface{}
				require.NoError(t, json.Unmarshal([]byte(resp.Schema), &schemaDoc))
				require.Equal(t, "vpr:verana:vna-test:cs:1", schemaDoc["$id"])
			})
		}
	})
}
