package types_test

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/de/types"
)

func TestVSAccountConfig_Normalized(t *testing.T) {
	inFlagOrder := func() sdk.Coins { return sdk.Coins{sdk.NewInt64Coin("uvna", 10), sdk.NewInt64Coin("uatom", 3)} }
	cfg := types.VSAccountConfig{MsgTypes: []types.MsgType{types.MsgType_MSG_TYPE_STORE_DIGEST}, SpendLimit: inFlagOrder(), FeeSpendLimit: inFlagOrder()}
	got := cfg.Normalized()
	require.Equal(t, sdk.NewCoins(inFlagOrder()...), got.SpendLimit)
	require.Equal(t, sdk.NewCoins(inFlagOrder()...), got.FeeSpendLimit)
	require.Equal(t, inFlagOrder(), cfg.SpendLimit)
	require.Equal(t, inFlagOrder(), cfg.FeeSpendLimit)
	require.Nil(t, types.VSAccountConfig{}.Normalized().SpendLimit)
}
