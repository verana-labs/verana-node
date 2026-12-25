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
	t.Run("aborts for the authority: the module owns no parameter", func(t *testing.T) {
		k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})
		ms := keeper.NewMsgServerImpl(k)
		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: authtypes.NewModuleAddress(govtypes.ModuleName).String(),
			Params: types.DefaultParams(),
		})
		require.ErrorIs(t, err, types.ErrNoParams)
		_, err = ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: authtypes.NewModuleAddress(govtypes.ModuleName).String(),
			Params: types.DefaultParams(),
			Keys:   []string{"vs_registration_deposit"},
		})
		require.ErrorIs(t, err, types.ErrNoParams)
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
