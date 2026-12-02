package keeper_test

import (
	"errors"
	"testing"
	"time"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"
)

func TestEcosystemCreationDeposit(t *testing.T) {
	f := initFixture(t)
	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.VsRegistrationDeposit = 50
	params.EcosystemCreationDeposit = 70
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	// 70 minor units of the main fiat currency at the mock rate of 2 base units each
	got, err := f.keeper.EcosystemCreationDeposit(f.ctx)
	require.NoError(t, err)
	require.Equal(t, math.NewInt(140), got)

	f.xr.rateErr = errors.New("genesis exchange rate expired")
	_, err = f.keeper.EcosystemCreationDeposit(f.ctx)
	require.ErrorIs(t, err, f.xr.rateErr)

	// A zero deposit still needs a usable genesis exchange rate.
	params.EcosystemCreationDeposit = 0
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))
	_, err = f.keeper.EcosystemCreationDeposit(f.ctx)
	require.ErrorIs(t, err, f.xr.rateErr)
}

func TestVidRotationMaxTransition(t *testing.T) {
	f := initFixture(t)
	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.VidRotationMaxTransition = 90 * 24 * time.Hour
	params.VsAccountFeePeriod = 12 * time.Hour
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	got, err := f.keeper.VidRotationMaxTransition(f.ctx)
	require.NoError(t, err)
	require.Equal(t, 90*24*time.Hour, got)
}
