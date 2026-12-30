package keeper_test

import (
	"testing"

	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
)

func TestMsgUpdateParams_AuthorityGating(t *testing.T) {
	t.Run("the authority updates the creation fee", func(t *testing.T) {
		k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: authtypes.NewModuleAddress(govtypes.ModuleName).String(),
			Params: types.NewParams(70),
			Keys:   []string{"corporation_creation_fee"},
		})
		require.NoError(t, err)
		require.Equal(t, types.NewParams(70), k.GetParams(ctx))
	})

	t.Run("refuses no key, an unknown key, a repeated key and a key of another module", func(t *testing.T) {
		k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
		ms := keeper.NewMsgServerImpl(k)
		signer := authtypes.NewModuleAddress(govtypes.ModuleName).String()
		for _, keys := range [][]string{nil, {"epoch_length"}, {"corporation_creation_fee", "corporation_creation_fee"}, {"vs_creation_fee"}, {"ecosystem_creation_fee"}} {
			_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{Signer: signer, Params: types.NewParams(70), Keys: keys})
			require.ErrorIs(t, err, types.ErrInvalidParams, keys)
		}
		require.Equal(t, types.DefaultParams(), k.GetParams(ctx))
	})

	t.Run("rejects non-gov authority", func(t *testing.T) {
		k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: "cosmos1somebodyelse",
			Params: types.DefaultParams(),
		})
		require.Error(t, err)
	})

	t.Run("rejects a valid account that is not the council", func(t *testing.T) {
		k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{Signer: tkOp, Params: types.DefaultParams()})
		require.ErrorIs(t, err, types.ErrInvalidSigner)
	})

	t.Run("rejects empty authority", func(t *testing.T) {
		k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{Params: types.DefaultParams()})
		require.Error(t, err)
	})
}
