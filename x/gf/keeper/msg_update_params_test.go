package keeper_test

import (
	"testing"
	"time"

	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/gf/keeper"
	"github.com/verana-labs/verana-node/x/gf/types"
)

func TestMsgUpdateParams(t *testing.T) {
	govAuthority := authtypes.NewModuleAddress(govtypes.ModuleName).String()
	key := []string{"gf_acceptance_grace_min"}
	allKeys := []string{"gf_acceptance_grace_min", "gf_document_creation_fee"}

	t.Run("happy path with gov authority", func(t *testing.T) {
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ms := keeper.NewMsgServerImpl(k)

		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: govAuthority,
			Params: types.DefaultParams(),
			Keys:   key,
		})
		require.NoError(t, err)
	})

	t.Run("rejects another signer", func(t *testing.T) {
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ms := keeper.NewMsgServerImpl(k)

		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: authtypes.NewModuleAddress("other").String(),
			Params: types.DefaultParams(),
			Keys:   key,
		})
		require.ErrorIs(t, err, types.ErrInvalidSigner)
	})

	t.Run("rejects zero gf_acceptance_grace_min", func(t *testing.T) {
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ms := keeper.NewMsgServerImpl(k)

		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: govAuthority,
			Params: types.NewParams(0, 0),
			Keys:   key,
		})
		require.ErrorIs(t, err, types.ErrInvalidParams)
	})

	t.Run("updates the document creation fee", func(t *testing.T) {
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ms := keeper.NewMsgServerImpl(k)

		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: govAuthority,
			Params: types.NewParams(7*24*time.Hour, 60),
			Keys:   allKeys,
		})
		require.NoError(t, err)
		require.Equal(t, types.NewParams(7*24*time.Hour, 60), k.GetParams(ctx))
	})

	t.Run("rejects no keys and unknown keys", func(t *testing.T) {
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ms := keeper.NewMsgServerImpl(k)

		for _, keys := range [][]string{nil, {"gf_acceptance_grace_min", "ngf_version"}, {"council_account"}} {
			_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
				Signer: govAuthority,
				Params: types.NewParams(7*24*time.Hour, 0),
				Keys:   keys,
			})
			require.ErrorIs(t, err, types.ErrInvalidParams, keys)
		}
		require.Equal(t, types.DefaultParams(), k.GetParams(ctx))
	})

	t.Run("stores the value and emits the message", func(t *testing.T) {
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ms := keeper.NewMsgServerImpl(k)

		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: govAuthority,
			Params: types.NewParams(7*24*time.Hour, 0),
			Keys:   key,
		})
		require.NoError(t, err)
		require.Equal(t, types.NewParams(7*24*time.Hour, 0), k.GetParams(ctx))

		attrs := eventAttrs(ctx, types.EventTypeUpdateModuleParameters)
		require.Equal(t, types.ModuleName, attrs["module"])
		require.JSONEq(t, `{"signer":"`+govAuthority+`","params":{"gf_acceptance_grace_min":"604800s","gf_document_creation_fee":"0"},"keys":["gf_acceptance_grace_min"]}`, attrs["msg"])
	})

	t.Run("rejects non-authority signer", func(t *testing.T) {
		k, ctx := keepertest.GfKeeperWithDelegation(t, mockDelegation{}, &mockEcosystem{}, &mockCorporation{})
		ms := keeper.NewMsgServerImpl(k)

		_, err := ms.UpdateParams(ctx, &types.MsgUpdateParams{
			Signer: testCorp, // not the gov module address
			Params: types.DefaultParams(),
			Keys:   key,
		})
		require.Error(t, err)
	})
}
