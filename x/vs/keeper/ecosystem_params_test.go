package keeper_test

import (
	"errors"
	"testing"
	"time"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"
)

func TestRegistrationFee(t *testing.T) {
	f := initFixture(t)

	// vs_creation_fee is 50 minor units of the main fiat currency, at the mock rate of 2 each
	got, err := f.keeper.RegistrationFee(f.ctx)
	require.NoError(t, err)
	require.Equal(t, math.NewInt(100), got)

	f.xr.rateErr = errors.New("genesis exchange rate expired")
	_, err = f.keeper.RegistrationFee(f.ctx)
	require.ErrorIs(t, err, f.xr.rateErr)

	// A fee of 0 reads no rate.
	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.VsCreationFee = 0
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))
	got, err = f.keeper.RegistrationFee(f.ctx)
	require.NoError(t, err)
	require.True(t, got.IsZero())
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
