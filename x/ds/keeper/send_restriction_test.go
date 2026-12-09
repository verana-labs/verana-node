package keeper_test

import (
	"context"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ds/keeper"
)

func TestPoolSendRestriction(t *testing.T) {
	other := sdk.AccAddress([]byte("other_______________"))
	for _, tc := range []struct {
		name string
		to   sdk.AccAddress
		amt  string
		ok   bool
	}{
		{"native denom to the pool", poolAddr, "5uvna", true},
		{"other denom to the pool", poolAddr, "7uusdc", false},
		{"native and other denom to the pool", poolAddr, "5uvna,7uusdc", false},
		{"other denom elsewhere", other, "7uusdc", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			amt, err := sdk.ParseCoinsNormalized(tc.amt)
			require.NoError(t, err)
			to, err := keeper.PoolSendRestriction(context.Background(), foundationAddr, tc.to, amt)
			require.Equal(t, tc.to, to)
			if tc.ok {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, sdkerrors.ErrInvalidCoins)
		})
	}
}
