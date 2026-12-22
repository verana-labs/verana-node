package keeper_test

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ec/types"
)

func TestMsgUpdateParams(t *testing.T) {
	k, ms, ctx := setupMsgServer(t)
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
			name: "no keys",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: params,
			},
			expErr:    true,
			expErrMsg: "keys must name at least one parameter",
		},
		{
			name: "key of another module",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: params,
				Keys:   []string{"corporation_creation_fee"},
			},
			expErr:    true,
			expErrMsg: "unknown parameter",
		},
		{
			name: "key named twice",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: params,
				Keys:   []string{"ecosystem_creation_fee", "ecosystem_creation_fee"},
			},
			expErr:    true,
			expErrMsg: "named twice",
		},
		{
			name: "all good",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: types.NewParams(70),
				Keys:   []string{"ecosystem_creation_fee"},
			},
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
				require.Equal(t, tc.input.Params, k.GetParams(wctx))
			}
		})
	}
}
