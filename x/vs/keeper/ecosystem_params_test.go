package keeper_test

import (
	"errors"
	"testing"
	"time"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"
)

func TestNativeDeposit(t *testing.T) {
	f := initFixture(t)

	// 70 minor units of the main fiat currency at the mock rate of 2 base units each
	got, err := f.keeper.NativeDeposit(f.ctx, 70)
	require.NoError(t, err)
	require.Equal(t, math.NewInt(140), got)

	f.xr.rateErr = errors.New("genesis exchange rate expired")
	_, err = f.keeper.NativeDeposit(f.ctx, 70)
	require.ErrorIs(t, err, f.xr.rateErr)

	// A zero deposit still needs a usable genesis exchange rate.
	_, err = f.keeper.NativeDeposit(f.ctx, 0)
	require.ErrorIs(t, err, f.xr.rateErr)
}

func TestVidRotationMaxTransition(t *testing.T) {
	f := initFixture(t)
	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.VidRotationMaxTransition = 90 * 24 * time.Hour
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	got, err := f.keeper.VidRotationMaxTransition(f.ctx)
	require.NoError(t, err)
	require.Equal(t, 90*24*time.Hour, got)
}
