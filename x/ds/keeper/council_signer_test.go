package keeper_test

import (
	"testing"

	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ds/keeper"
	module "github.com/verana-labs/verana-node/x/ds/module"
	"github.com/verana-labs/verana-node/x/ds/types"
)

// The council account is spelled by the keeper's address codec, not by the
// global bech32 configuration.
func TestUpdateParams_CouncilSpelledByTheAddressCodec(t *testing.T) {
	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx
	codec := addresscodec.NewBech32Codec("verana")
	authority := authtypes.NewModuleAddress("council")
	k := keeper.NewKeeper(runtime.NewKVStoreService(storeKey), encCfg.Codec, codec, authority, newMockAccount(), &mockBank{blocked: map[string]bool{}}, &mockStaking{}, &mockXr{})
	require.NoError(t, k.Params.Set(ctx, types.DefaultParams()))

	signer, err := codec.BytesToString(authority)
	require.NoError(t, err)
	_, err = keeper.NewMsgServerImpl(k).UpdateParams(ctx, &types.MsgUpdateParams{Signer: signer, Params: types.DefaultParams(), Keys: []string{"bonding_enabled"}})
	require.NoError(t, err)
}
