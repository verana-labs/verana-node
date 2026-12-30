package keeper_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/xr/types"
)

func TestCreationFee(t *testing.T) {
	f := initFixture(t)

	// a fee of 0 reads no rate, there is none yet
	fee, err := f.keeper.CreationFee(f.ctx, 0)
	require.NoError(t, err)
	require.True(t, fee.IsZero())

	_, err = f.keeper.CreationFee(f.ctx, 7)
	require.ErrorIs(t, err, types.ErrExchangeRateNotFound)

	id := createRate(t, f, genesisPairMsg(t, f), false)
	fee, err = f.keeper.CreationFee(f.ctx, 0)
	require.NoError(t, err)
	require.True(t, fee.IsZero())
	_, err = f.keeper.CreationFee(f.ctx, 7)
	require.ErrorIs(t, err, types.ErrExchangeRateNotActive)

	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	xr.State = true
	require.NoError(t, f.keeper.ExchangeRates.Set(f.ctx, id, xr))
	fee, err = f.keeper.CreationFee(f.ctx, 7)
	require.NoError(t, err)
	require.Equal(t, math.NewInt(7_000_000), fee)

	// expired: a fee of 0 still costs nothing, any other is refused
	f.at(testNow.Add(2 * time.Hour))
	fee, err = f.keeper.CreationFee(f.ctx, 0)
	require.NoError(t, err)
	require.True(t, fee.IsZero())
	_, err = f.keeper.CreationFee(f.ctx, 7)
	require.ErrorIs(t, err, types.ErrExchangeRateExpired)
}
