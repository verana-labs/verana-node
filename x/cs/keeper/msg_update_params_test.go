package keeper_test

import (
	"strings"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/cs/types"
)

func TestMsgUpdateParams(t *testing.T) {
	k, ms, _, ctx := setupMsgServer(t)
	params := types.DefaultParams()
	require.NoError(t, k.SetParams(ctx, params))
	wctx := sdk.UnwrapSDKContext(ctx)

	// default params
	testCases := []struct {
		name      string
		input     *types.MsgUpdateParams
		expErr    bool
		expErrMsg string
	}{
		{
			name: "invalid signer",
			input: &types.MsgUpdateParams{
				Signer: "invalid",
				Params: params,
			},
			expErr:    true,
			expErrMsg: "invalid signer",
		},
		{
			name: "zero values",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: types.Params{},
			},
			expErr:    true,
			expErrMsg: "must be positive",
		},
		{
			name: "all good",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: params,
			},
			expErr: false,
		},
		{
			name: "the council account in upper case",
			input: &types.MsgUpdateParams{
				Signer: strings.ToUpper(k.GetAuthority()),
				Params: params,
			},
			expErr: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ms.UpdateParams(wctx, tc.input)

			if tc.expErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.expErrMsg)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestMsgUpdateParams_EmitsMsg(t *testing.T) {
	k, ms, _, ctx := setupMsgServer(t)
	wctx := events.WithProposal(sdk.UnwrapSDKContext(ctx))
	params := types.DefaultParams()
	params.CredentialSchemaPresentationValidityPeriodMaxDays = 30

	_, err := ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: params})
	require.NoError(t, err)
	require.Equal(t, params, k.GetParams(wctx))

	attrs := eventAttrs(wctx, types.EventTypeUpdateModuleParameters)
	require.Equal(t, types.ModuleName, attrs["module"])
	require.Contains(t, attrs["msg"], `"credential_schema_presentation_validity_period_max_days":30`)
	require.Len(t, attrs, 2)
}
