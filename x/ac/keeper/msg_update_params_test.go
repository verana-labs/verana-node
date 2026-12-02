package keeper_test

import (
	"strings"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/keeper"
	"github.com/verana-labs/verana-node/x/ac/types"
)

func TestMsgUpdateParams(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	authority := f.authority(t)

	testCases := []struct {
		name   string
		input  *types.MsgUpdateParams
		expErr error
	}{
		{name: "invalid signer", input: &types.MsgUpdateParams{Signer: "invalid", Params: types.NewParams(4)}, expErr: types.ErrInvalidSigner},
		{name: "not the council", input: &types.MsgUpdateParams{Signer: sdk.AccAddress("someone_____________").String(), Params: types.NewParams(4)}, expErr: types.ErrInvalidSigner},
		{name: "below the range", input: &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(1)}, expErr: types.ErrInvalidParams},
		{name: "above the range", input: &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(65)}, expErr: types.ErrInvalidParams},
		{name: "lowest", input: &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(2)}},
		{name: "highest", input: &types.MsgUpdateParams{Signer: authority, Params: types.NewParams(64)}},
		{name: "council in upper case", input: &types.MsgUpdateParams{Signer: strings.ToUpper(authority), Params: types.NewParams(5)}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := events.WithProposal(f.ctx.WithEventManager(sdk.NewEventManager()))
			before, err := f.keeper.Params.Get(ctx)
			require.NoError(t, err)
			_, err = ms.UpdateParams(ctx, tc.input)
			after, gerr := f.keeper.Params.Get(ctx)
			require.NoError(t, gerr)
			if tc.expErr != nil {
				require.ErrorIs(t, err, tc.expErr)
				require.Equal(t, before, after)
				require.Empty(t, ctx.EventManager().Events())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.input.Params, after)
			evs := ctx.EventManager().Events()
			require.Len(t, evs, 1)
			require.Equal(t, "update_accreditation_module_parameters", evs[0].Type)
			attrs := map[string]string{}
			for _, a := range evs[0].Attributes {
				attrs[a.Key] = a.Value
			}
			require.Contains(t, attrs["msg"], `"accreditation_max_entries_per_participation"`)
		})
	}
}
