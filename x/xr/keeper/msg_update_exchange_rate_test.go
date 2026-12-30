package keeper_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/xr/keeper"
	"github.com/verana-labs/verana-node/x/xr/types"
)

func TestUpdateExchangeRate_HappyPath(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)

	f.at(testNow.Add(time.Minute))
	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 20_000))
	require.NoError(t, err)

	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(20_000), xr.Rate)
	require.Equal(t, uint64(10_000), xr.AnchorRate)
	require.Equal(t, uint64(0), xr.AnchorEpoch)
	require.Equal(t, testNow.Unix()+60, xr.Updated)
	require.Equal(t, testNow.Unix()+60+600, xr.Expires)
	require.True(t, xr.State)

	attrs := eventAttrs(t, f, types.EventTypeUpdateExchangeRate)
	require.Equal(t, map[string]string{
		"module":                      types.ModuleName,
		types.AttributeKeyXrID:        "1",
		types.AttributeKeyAnchorRate:  "10000",
		types.AttributeKeyAnchorEpoch: "0",
		types.AttributeKeyUpdated:     "2023-11-14T22:14:20Z",
		types.AttributeKeyExpires:     "2023-11-14T22:24:20Z",
	}, attrs)
}

func TestUpdateExchangeRate_NotFound(t *testing.T) {
	f := initFixture(t)
	_, err := keeper.NewMsgServerImpl(f.keeper).UpdateExchangeRate(f.ctx, updateMsg(testAccount("feeder"), 999, 20_000))
	require.ErrorIs(t, err, types.ErrExchangeRateNotFound)
}

func TestUpdateExchangeRate_NotAuthorized(t *testing.T) {
	f := initFixture(t)
	id := createRate(t, f, createMsg(t, f), true)
	grantAuthz(t, f, id, testAccount("feeder"), 0, 0)

	_, err := keeper.NewMsgServerImpl(f.keeper).UpdateExchangeRate(f.ctx, updateMsg(testAccount("other"), id, 20_000))
	require.ErrorIs(t, err, types.ErrAuthorizationNotFound)
}

func TestUpdateExchangeRate_NotActive(t *testing.T) {
	f := initFixture(t)
	id := createRate(t, f, createMsg(t, f), false)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)

	_, err := keeper.NewMsgServerImpl(f.keeper).UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 20_000))
	require.ErrorIs(t, err, types.ErrExchangeRateNotActive)
}

func TestUpdateExchangeRate_InvalidRate(t *testing.T) {
	f := initFixture(t)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)

	_, err := keeper.NewMsgServerImpl(f.keeper).UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 0))
	require.ErrorIs(t, err, types.ErrInvalidRate)
}

func TestUpdateExchangeRate_ExpiredStillUpdatable(t *testing.T) {
	f := initFixture(t)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)

	f.at(testNow.Add(30 * time.Minute))
	_, err := keeper.NewMsgServerImpl(f.keeper).UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 20_000))
	require.NoError(t, err)

	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, testNow.Add(40*time.Minute).Unix(), xr.Expires)
}

func TestUpdateExchangeRate_AuthzExpired(t *testing.T) {
	f := initFixture(t)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)

	f.at(testNow.Add(time.Hour))
	_, err := keeper.NewMsgServerImpl(f.keeper).UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 20_000))
	require.ErrorIs(t, err, types.ErrAuthorizationExpired)
}

func TestUpdateExchangeRate_MinIntervalAntiSpam(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 5*time.Minute, 0)

	f.at(testNow.Add(5*time.Minute - time.Second))
	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 20_000))
	require.ErrorIs(t, err, types.ErrUpdateTooSoon)

	f.at(testNow.Add(5 * time.Minute))
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 20_000))
	require.NoError(t, err)
}

func TestUpdateExchangeRate_MinIntervalAnyFeeder(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	first, second := testAccount("feeder"), testAccount("second_feeder")
	grantAuthz(t, f, id, first, 0, 0)
	grantAuthz(t, f, id, second, 5*time.Minute, 0)

	f.at(testNow.Add(10 * time.Minute))
	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(first, id, 20_000))
	require.NoError(t, err)

	f.at(testNow.Add(14 * time.Minute))
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(second, id, 21_000))
	require.ErrorIs(t, err, types.ErrUpdateTooSoon)
}

func TestUpdateExchangeRate_StateChangeKeepsUpdated(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 5*time.Minute, 0)

	f.at(testNow.Add(4 * time.Minute))
	_, err := ms.SetExchangeRateState(f.ctx, &types.MsgSetExchangeRateState{Signer: f.authority(t), Id: id, State: false})
	require.NoError(t, err)
	_, err = ms.SetExchangeRateState(f.ctx, &types.MsgSetExchangeRateState{Signer: f.authority(t), Id: id, State: true})
	require.NoError(t, err)

	f.at(testNow.Add(5 * time.Minute))
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 20_000))
	require.NoError(t, err)
}

func TestUpdateExchangeRate_MaxDeviationCircuitBreaker(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 1000)

	for _, rate := range []uint64{11_001, 9_090} {
		_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, rate))
		require.ErrorIs(t, err, types.ErrRateDeviationExceeded, "rate %d", rate)
	}
	for _, rate := range []uint64{11_000, 9_091} {
		_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, rate))
		require.NoError(t, err, "rate %d", rate)
	}
}

func TestUpdateExchangeRate_MaxDeviationNoOverflow(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	msg := createMsg(t, f)
	msg.Rate = math.MaxUint64 / 2
	id := createRate(t, f, msg, true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 10000)

	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, math.MaxUint64-1))
	require.NoError(t, err)
}

func TestUpdateExchangeRate_RateScaleIsMandatory(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)

	_, err := ms.UpdateExchangeRate(f.ctx, &types.MsgUpdateExchangeRate{Signer: feeder, Id: id, Rate: 10_100})
	require.ErrorIs(t, err, types.ErrMissingRateScale)
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(10_000), xr.Rate)
}

func TestUpdateExchangeRate_RateScaleMustEqualTheEntrys(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)

	for _, s := range []uint32{0, 3, 5} {
		msg := updateMsg(feeder, id, 10_100)
		msg.RateScale, msg.RateScaleSet = s, true
		_, err := ms.UpdateExchangeRate(f.ctx, msg)
		require.ErrorIs(t, err, types.ErrRateScaleMismatch, "rate_scale %d", s)
	}
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(10_000), xr.Rate)
}

func TestUpdateExchangeRate_ZeroRateScaleIsAValue(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, genesisPairMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, time.Minute, 1000)
	f.at(testNow.Add(time.Minute))

	_, err := ms.UpdateExchangeRate(f.ctx, &types.MsgUpdateExchangeRate{Signer: feeder, Id: id, Rate: 1_050_000})
	require.ErrorIs(t, err, types.ErrMissingRateScale)
	_, err = ms.UpdateExchangeRate(f.ctx, &types.MsgUpdateExchangeRate{Signer: feeder, Id: id, Rate: 1_050_000, RateScale: 1, RateScaleSet: true})
	require.ErrorIs(t, err, types.ErrRateScaleMismatch)
	_, err = ms.UpdateExchangeRate(f.ctx, &types.MsgUpdateExchangeRate{Signer: feeder, Id: id, Rate: 1_050_000, RateScale: 0, RateScaleSet: true})
	require.NoError(t, err)
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(1_050_000), xr.Rate)
}

// The band is around the rate at the start of the epoch, whatever the updates already made in it.
func TestUpdateExchangeRate_BoundedByTheAnchorWithinAnEpoch(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 1000)

	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 11_000))
	require.NoError(t, err)
	// +10% from the last rate would be 12,100: the anchor is still 10,000
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 12_100))
	require.ErrorIs(t, err, types.ErrRateDeviationExceeded)
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 11_001))
	require.ErrorIs(t, err, types.ErrRateDeviationExceeded)
	// the way back is bounded by the same anchor
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 9_091))
	require.NoError(t, err)
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 9_090))
	require.ErrorIs(t, err, types.ErrRateDeviationExceeded)

	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(9_091), xr.Rate)
	require.Equal(t, uint64(10_000), xr.AnchorRate)
	require.Equal(t, uint64(0), xr.AnchorEpoch)
}

func TestUpdateExchangeRate_NewEpochMovesTheAnchor(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 1000)

	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 11_000))
	require.NoError(t, err)

	// the first update of epoch 1 starts from the rate it replaces
	f.at(testNow.Add(epochLength))
	grantAuthz(t, f, id, feeder, 0, 1000)
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 12_101))
	require.ErrorIs(t, err, types.ErrRateDeviationExceeded)
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 12_100))
	require.NoError(t, err)
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(12_100), xr.Rate)
	require.Equal(t, uint64(11_000), xr.AnchorRate)
	require.Equal(t, uint64(1), xr.AnchorEpoch)
	attrs := eventAttrs(t, f, types.EventTypeUpdateExchangeRate)
	require.Equal(t, "11000", attrs[types.AttributeKeyAnchorRate])
	require.Equal(t, "1", attrs[types.AttributeKeyAnchorEpoch])

	// the anchor holds for the rest of epoch 1
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 12_101))
	require.ErrorIs(t, err, types.ErrRateDeviationExceeded)
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 10_000))
	require.NoError(t, err)

	// epochs without an update are skipped: the anchor is the rate of the last update
	f.at(testNow.Add(4*epochLength + time.Hour))
	grantAuthz(t, f, id, feeder, 0, 1000)
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 11_000))
	require.NoError(t, err)
	xr, err = f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(10_000), xr.AnchorRate)
	require.Equal(t, uint64(4), xr.AnchorEpoch)
}

func TestUpdateExchangeRate_NoBreakerLeavesTheRateFree(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)

	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 1_000_000))
	require.NoError(t, err)
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(10_000), xr.AnchorRate)
}
