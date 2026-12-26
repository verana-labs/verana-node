package keeper_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	"github.com/verana-labs/verana-node/x/xr/keeper"
	"github.com/verana-labs/verana-node/x/xr/types"
)

func rescaleMsg(f *fixture, t *testing.T, id uint64, rateScale uint32) *types.MsgRescaleExchangeRate {
	return &types.MsgRescaleExchangeRate{Signer: f.authority(t), Id: id, RateScale: rateScale, RateScaleSet: true}
}

func TestRescaleExchangeRate_Up(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)
	f.at(testNow.Add(time.Minute))
	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 20_000))
	require.NoError(t, err)
	before, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)

	f.at(testNow.Add(2 * time.Minute))
	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 6))
	require.NoError(t, err)

	after, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	want := before
	want.Rate, want.AnchorRate, want.RateScale = 2_000_000, 1_000_000, 6
	require.Equal(t, want, after, "updated, expires, anchor_epoch and state are kept")

	require.Equal(t, map[string]string{
		"module":                          types.ModuleName,
		types.AttributeKeyXrID:            "1",
		types.AttributeKeyFormerRateScale: "4",
		types.AttributeKeyRateScale:       "6",
		types.AttributeKeyRate:            "2000000",
		types.AttributeKeyAnchorRate:      "1000000",
	}, eventAttrs(t, f, types.EventTypeRescaleExchangeRate))

	// a feeder that has not seen the rescale is refused, one that has is bounded by the scaled anchor
	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 2_100_000))
	require.ErrorIs(t, err, types.ErrRateScaleMismatch)
	_, err = ms.UpdateExchangeRate(f.ctx, &types.MsgUpdateExchangeRate{Signer: feeder, Id: id, Rate: 2_100_000, RateScale: 6, RateScaleSet: true})
	require.NoError(t, err)
}

func TestRescaleExchangeRate_KeepsThePrice(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	msg := createMsg(t, f)
	msg.Rate, msg.RateScale = 123_450, 4
	id := createRate(t, f, msg, true)
	price := func() math.Int {
		p, err := f.keeper.GetPrice(f.ctx, cstypes.PricingAssetType_COIN, "uverana", cstypes.PricingAssetType_FIAT, "USD", math.NewInt(1_000_000))
		require.NoError(t, err)
		return p
	}
	want := price()

	_, err := ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 8))
	require.NoError(t, err)
	require.Equal(t, want, price())
	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 4))
	require.NoError(t, err)
	require.Equal(t, want, price())
}

func TestRescaleExchangeRate_Down(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	msg := createMsg(t, f)
	msg.Rate, msg.RateScale = 123_456_789, 6
	id := createRate(t, f, msg, true)

	// each of rate and anchor_rate rounds down
	_, err := ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 2))
	require.NoError(t, err)
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(12_345), xr.Rate)
	require.Equal(t, uint64(12_345), xr.AnchorRate)
	require.Equal(t, uint32(2), xr.RateScale)

	// 12,345 / 10 is below 10,000
	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 1))
	require.ErrorIs(t, err, types.ErrInvalidRescale)
	xr, err = f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(12_345), xr.Rate)
}

func TestRescaleExchangeRate_DownChecksTheAnchorToo(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	msg := createMsg(t, f)
	msg.Rate, msg.RateScale = 10_000_000, 4
	id := createRate(t, f, msg, true)
	feeder := testAccount("feeder")
	f.at(testNow.Add(epochLength))
	grantAuthz(t, f, id, feeder, 0, 0)
	_, err := ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, id, 1_000_000_000))
	require.NoError(t, err)

	// the rate would stay at 100,000, the anchor falls to 1,000
	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 0))
	require.ErrorIs(t, err, types.ErrInvalidRescale)
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(1_000_000_000), xr.Rate)
	require.Equal(t, uint64(10_000_000), xr.AnchorRate)
	require.Equal(t, uint32(4), xr.RateScale)

	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 1))
	require.NoError(t, err)
	xr, err = f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(1_000_000), xr.Rate)
	require.Equal(t, uint64(10_000), xr.AnchorRate)
	require.Equal(t, uint64(1), xr.AnchorEpoch)
}

func TestRescaleExchangeRate_ToScaleZero(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	msg := createMsg(t, f)
	msg.Rate, msg.RateScale = 10_000_000, 3
	id := createRate(t, f, msg, true)

	_, err := ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 0))
	require.NoError(t, err)
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(10_000), xr.Rate)
	require.Equal(t, uint32(0), xr.RateScale)
}

func TestRescaleExchangeRate_UpMustFitUint64(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	msg := createMsg(t, f)
	msg.Rate, msg.RateScale = 1_000_000_000_000_000_000, 0
	id := createRate(t, f, msg, true)

	// 10^18 x 10 = 10^19 fits, x 100 does not
	_, err := ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 2))
	require.ErrorIs(t, err, types.ErrInvalidRescale)
	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 1))
	require.NoError(t, err)
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(10_000_000_000_000_000_000), xr.Rate)
}

func TestRescaleExchangeRate_UpChecksTheAnchorToo(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	msg := createMsg(t, f)
	msg.Rate, msg.RateScale = 1_000_000_000_000_000_000, 0
	id := createRate(t, f, msg, true)
	feeder := testAccount("feeder")
	grantAuthz(t, f, id, feeder, 0, 0)
	_, err := ms.UpdateExchangeRate(f.ctx, &types.MsgUpdateExchangeRate{Signer: feeder, Id: id, Rate: 10_000, RateScale: 0, RateScaleSet: true})
	require.NoError(t, err)

	// the rate fits at 10^2, the anchor of 10^18 does not
	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 2))
	require.ErrorIs(t, err, types.ErrInvalidRescale)
	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(10_000), xr.Rate)
	require.Equal(t, uint32(0), xr.RateScale)
}

func TestRescaleExchangeRate_Refusals(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	id := createRate(t, f, createMsg(t, f), true)

	_, err := ms.RescaleExchangeRate(f.ctx, &types.MsgRescaleExchangeRate{Signer: f.authority(t), Id: id})
	require.ErrorIs(t, err, types.ErrMissingRateScale)
	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 4))
	require.ErrorIs(t, err, types.ErrInvalidRescale)
	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 19))
	require.ErrorIs(t, err, types.ErrInvalidRateScale)
	_, err = ms.RescaleExchangeRate(f.ctx, rescaleMsg(f, t, 999, 5))
	require.ErrorIs(t, err, types.ErrExchangeRateNotFound)
	_, err = ms.RescaleExchangeRate(f.ctx, &types.MsgRescaleExchangeRate{Signer: testAccount("not_council"), Id: id, RateScale: 5, RateScaleSet: true})
	require.ErrorIs(t, err, types.ErrInvalidSigner)

	xr, err := f.keeper.ExchangeRates.Get(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint32(4), xr.RateScale)
}

func TestRescaleExchangeRate_WorksOnADisabledEntry(t *testing.T) {
	f := initFixture(t)
	id := createRate(t, f, createMsg(t, f), false)
	_, err := keeper.NewMsgServerImpl(f.keeper).RescaleExchangeRate(f.ctx, rescaleMsg(f, t, id, 5))
	require.NoError(t, err)
}
