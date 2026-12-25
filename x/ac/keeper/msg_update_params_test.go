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
	const key = "accreditation_max_entries_per_participation"
	update := func(signer string, n uint32, keys ...string) *types.MsgUpdateParams {
		return &types.MsgUpdateParams{Signer: signer, Params: types.NewParams(n), Keys: keys}
	}

	testCases := []struct {
		name   string
		input  *types.MsgUpdateParams
		expErr error
	}{
		{name: "invalid signer", input: update("invalid", 4, key), expErr: types.ErrInvalidSigner},
		{name: "not the council", input: update(sdk.AccAddress("someone_____________").String(), 4, key), expErr: types.ErrInvalidSigner},
		{name: "no keys", input: update(authority, 4), expErr: types.ErrInvalidParams},
		{name: "unknown key", input: update(authority, 4, "accreditation_max_entries"), expErr: types.ErrInvalidParams},
		{name: "key named twice", input: update(authority, 4, key, key), expErr: types.ErrInvalidParams},
		{name: "below the range", input: update(authority, 1, key), expErr: types.ErrInvalidParams},
		{name: "above the range", input: update(authority, 65, key), expErr: types.ErrInvalidParams},
		{name: "lowest", input: update(authority, 2, key)},
		{name: "highest", input: update(authority, 64, key)},
		{name: "council in upper case", input: update(strings.ToUpper(authority), 5, key)},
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
