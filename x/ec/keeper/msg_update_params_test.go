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
			name: "aborts for the authority: the module owns no parameter",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: params,
			},
			expErr:    true,
			expErrMsg: types.ErrNoParams.Error(),
		},
		{
			name: "any key aborts",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: params,
				Keys:   []string{"ecosystem_creation_deposit"},
			},
			expErr:    true,
			expErrMsg: types.ErrNoParams.Error(),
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
