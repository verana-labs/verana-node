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
	all := []string{
		"credential_schema_schema_max_size",
		"credential_schema_issuer_grantor_accreditation_validity_period_max_days",
		"credential_schema_verifier_grantor_accreditation_validity_period_max_days",
		"credential_schema_issuer_accreditation_validity_period_max_days",
		"credential_schema_verifier_accreditation_validity_period_max_days",
		"credential_schema_holder_accreditation_validity_period_max_days",
		"credential_schema_presentation_validity_period_max_days",
	}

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
				Keys:   all,
			},
			expErr:    true,
			expErrMsg: "invalid signer",
		},
		{
			name: "zero values",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: types.Params{},
				Keys:   all,
			},
			expErr:    true,
			expErrMsg: "must be positive",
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
			name: "unknown key",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: params,
				Keys:   []string{"credential_schema_schema_max_size", "epoch_length"},
			},
			expErr:    true,
			expErrMsg: "unknown parameter",
		},
		{
			name: "all good",
			input: &types.MsgUpdateParams{
				Signer: k.GetAuthority(),
				Params: params,
				Keys:   all,
			},
			expErr: false,
		},
		{
			name: "the council account in upper case",
			input: &types.MsgUpdateParams{
				Signer: strings.ToUpper(k.GetAuthority()),
				Params: params,
				Keys:   all,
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

func TestMsgUpdateParams_TwoUpdatesFromOneSnapshot(t *testing.T) {
	k, ms, _, ctx := setupMsgServer(t)
	wctx := sdk.UnwrapSDKContext(ctx)
	require.NoError(t, k.SetParams(wctx, types.DefaultParams()))

	snapshot := k.GetParams(wctx)
	size := snapshot
	size.CredentialSchemaSchemaMaxSize = 4096
	days := snapshot
	days.CredentialSchemaPresentationValidityPeriodMaxDays = 30

	_, err := ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: size, Keys: []string{"credential_schema_schema_max_size"}})
	require.NoError(t, err)
	_, err = ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: days, Keys: []string{"credential_schema_presentation_validity_period_max_days"}})
	require.NoError(t, err)

	want := snapshot
	want.CredentialSchemaSchemaMaxSize = 4096
	want.CredentialSchemaPresentationValidityPeriodMaxDays = 30
	require.Equal(t, want, k.GetParams(wctx))
}

func TestMsgUpdateParams_EmitsMsg(t *testing.T) {
	k, ms, _, ctx := setupMsgServer(t)
	wctx := events.WithProposal(sdk.UnwrapSDKContext(ctx))
	params := types.DefaultParams()
	params.CredentialSchemaPresentationValidityPeriodMaxDays = 30

	_, err := ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: params, Keys: []string{"credential_schema_presentation_validity_period_max_days"}})
	require.NoError(t, err)
	require.Equal(t, params, k.GetParams(wctx))

	attrs := eventAttrs(wctx, types.EventTypeUpdateModuleParameters)
	require.Equal(t, types.ModuleName, attrs["module"])
	require.Contains(t, attrs["msg"], `"credential_schema_presentation_validity_period_max_days":30`)
	require.Len(t, attrs, 2)
}

func TestMsgUpdateParams_CreationFee(t *testing.T) {
	k, ms, _, ctx := setupMsgServer(t)
	wctx := sdk.UnwrapSDKContext(ctx)
	require.NoError(t, k.SetParams(wctx, types.DefaultParams()))

	fee := types.DefaultParams()
	fee.CredentialSchemaCreationFee = 250
	_, err := ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: fee, Keys: []string{"credential_schema_creation_fee"}})
	require.NoError(t, err)
	require.Equal(t, fee, k.GetParams(wctx))

	_, err = ms.UpdateParams(wctx, &types.MsgUpdateParams{Signer: k.GetAuthority(), Params: fee, Keys: []string{"gf_document_creation_fee"}})
	require.ErrorIs(t, err, types.ErrInvalidParams)
}
