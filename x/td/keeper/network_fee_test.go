package keeper_test

import (
	"errors"
	stdmath "math"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/stretchr/testify/require"
	protov2 "google.golang.org/protobuf/proto"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/td/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
)

type feeTx struct {
	msgs           []sdk.Msg
	gas            uint64
	fee            sdk.Coins
	payer, granter sdk.AccAddress
}

func (tx feeTx) GetMsgs() []sdk.Msg                    { return tx.msgs }
func (tx feeTx) GetMsgsV2() ([]protov2.Message, error) { return nil, nil }
func (tx feeTx) GetGas() uint64                        { return tx.gas }
func (tx feeTx) GetFee() sdk.Coins                     { return tx.fee }
func (tx feeTx) FeePayer() []byte                      { return tx.payer }
func (tx feeTx) FeeGranter() []byte                    { return tx.granter }

var (
	feePayer   = sdk.AccAddress("fee_payer___________")
	feeGranter = sdk.AccAddress("fee_granter_________")
	sendMsg    = &banktypes.MsgSend{}
	updateMsg  = &types.MsgUpdateParams{}
)

func uvna(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin(types.BondDenom, n)) }

// The test keeper prices gas at 0.25 uvna; Update Module Parameters is capped at 1000, MsgSend is absent.
func setupFees(t *testing.T) (keeper.Keeper, sdk.Context) {
	k, ctx := keepertest.TrustdepositKeeper(t)
	params := k.GetParams(ctx)
	params.MaxGasPerMsgType = []types.MaxGasEntry{{MsgTypeUrl: sdk.MsgTypeURL(updateMsg), MaxGas: 1000}}
	require.NoError(t, k.SetParams(ctx, params))
	return k, ctx
}

func TestCheckTxFee(t *testing.T) {
	cases := []struct {
		name    string
		tx      feeTx
		deliver bool
		want    sdk.Coins
		err     error
	}{
		{"exact fee", feeTx{gas: 1000, fee: uvna(250), payer: feePayer}, false, uvna(250), nil},
		{"declared excess is not deducted", feeTx{gas: 1000, fee: uvna(9999), payer: feePayer}, false, uvna(250), nil},
		{"rounded up", feeTx{gas: 1001, fee: uvna(251), payer: feePayer}, false, uvna(251), nil},
		{"short by one", feeTx{gas: 1001, fee: uvna(250), payer: feePayer}, false, nil, sdkerrors.ErrInsufficientFee},
		{"checked at execution too", feeTx{gas: 1000, fee: uvna(249), payer: feePayer}, true, nil, sdkerrors.ErrInsufficientFee},
		{"no fee", feeTx{gas: 1000, payer: feePayer}, false, nil, sdkerrors.ErrInsufficientFee},
		{"foreign denom only", feeTx{gas: 1000, fee: sdk.NewCoins(sdk.NewInt64Coin("stake", 1000)), payer: feePayer}, false, nil, sdkerrors.ErrInvalidCoins},
		{"foreign denom beside native", feeTx{gas: 1000, fee: uvna(250).Add(sdk.NewInt64Coin("stake", 1)), payer: feePayer}, false, nil, sdkerrors.ErrInvalidCoins},
		{"own fee has no gas cap", feeTx{msgs: []sdk.Msg{sendMsg}, gas: 4000, fee: uvna(1000), payer: feePayer}, false, uvna(1000), nil},
		{"granter equal to payer has no gas cap", feeTx{msgs: []sdk.Msg{sendMsg}, gas: 4000, fee: uvna(1000), payer: feePayer, granter: feePayer}, false, uvna(1000), nil},
		{"granted within the cap", feeTx{msgs: []sdk.Msg{updateMsg}, gas: 1000, fee: uvna(250), payer: feePayer, granter: feeGranter}, false, uvna(250), nil},
		{"granted over the cap", feeTx{msgs: []sdk.Msg{updateMsg}, gas: 1001, fee: uvna(251), payer: feePayer, granter: feeGranter}, true, nil, sdkerrors.ErrInvalidGasLimit},
		{"caps add up per message", feeTx{msgs: []sdk.Msg{updateMsg, updateMsg}, gas: 2000, fee: uvna(500), payer: feePayer, granter: feeGranter}, false, uvna(500), nil},
		{"an unlisted type counts 0", feeTx{msgs: []sdk.Msg{updateMsg, sendMsg}, gas: 1001, fee: uvna(251), payer: feePayer, granter: feeGranter}, false, nil, sdkerrors.ErrInvalidGasLimit},
		{"an unlisted type alone cannot be granted", feeTx{msgs: []sdk.Msg{sendMsg}, gas: 1, fee: uvna(1), payer: feePayer, granter: feeGranter}, false, nil, sdkerrors.ErrInvalidGasLimit},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			k, ctx := setupFees(t)
			ctx = ctx.WithIsCheckTx(!tc.deliver)
			fee, err := k.CheckTxFee(ctx, tc.tx, false)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				// simulation rejects nothing and still returns the fee to deduct
				fee, err = k.CheckTxFee(ctx, tc.tx, true)
				require.NoError(t, err)
				require.False(t, fee.IsZero())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, fee)
			sim, err := k.CheckTxFee(ctx, tc.tx, true)
			require.NoError(t, err)
			require.Equal(t, tc.want, sim)
		})
	}
}

// A simulation at gas 0 still deducts one base unit, so the debit is charged as at delivery.
func TestCheckTxFeeSimulationAtZeroGas(t *testing.T) {
	k, ctx := setupFees(t)
	fee, err := k.CheckTxFee(ctx, feeTx{payer: feePayer, granter: feeGranter, msgs: []sdk.Msg{sendMsg}}, true)
	require.NoError(t, err)
	require.Equal(t, uvna(1), fee)
}

// Validators apply no local minimum gas price, higher or lower.
func TestCheckTxFeeIgnoresMinGasPrices(t *testing.T) {
	k, ctx := setupFees(t)
	ctx = ctx.WithIsCheckTx(true)
	tx := feeTx{gas: 1000, fee: uvna(250), payer: feePayer}
	for _, p := range []string{"1uvna", "0.0001uvna", "5stake"} {
		prices, err := sdk.ParseDecCoins(p)
		require.NoError(t, err)
		fee, err := k.CheckTxFee(ctx.WithMinGasPrices(prices), tx, false)
		require.NoError(t, err, p)
		require.Equal(t, uvna(250), fee)
	}
}

func TestGasCap(t *testing.T) {
	k, ctx := setupFees(t)
	require.Equal(t, uint64(0), k.GasCap(ctx, nil))
	require.Equal(t, uint64(0), k.GasCap(ctx, []sdk.Msg{sendMsg}))
	require.Equal(t, uint64(3000), k.GasCap(ctx, []sdk.Msg{updateMsg, sendMsg, updateMsg, updateMsg}))

	// the sum saturates rather than wraps
	params := k.GetParams(ctx)
	params.MaxGasPerMsgType = []types.MaxGasEntry{{MsgTypeUrl: sdk.MsgTypeURL(updateMsg), MaxGas: stdmath.MaxUint64 - 1}}
	require.NoError(t, k.SetParams(ctx, params))
	require.Equal(t, uint64(stdmath.MaxUint64), k.GasCap(ctx, []sdk.Msg{updateMsg, updateMsg}))
}

func requireGasPrice(t *testing.T, ctx sdk.Context, k keeper.Keeper, want string) {
	t.Helper()
	got, err := k.NetworkGasPriceNative.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, math.LegacyMustNewDecFromStr(want), got)
}

// [NET-FEE-1] step (5): the next epoch's price at the genesis rate, clamped to [half, twice] the ending one.
func TestEpochBoundary_RecomputesNetworkGasPrice(t *testing.T) {
	cases := []struct {
		name   string
		rate   uint64
		scale  uint32
		want   string
		target string
	}{
		{"same rate", 1_000_000, 0, "0.25", "0.25"},
		{"rate up 1.6x", 1_600_000, 0, "0.4", "0.4"},
		{"rate up 10x is clamped to twice", 10_000_000, 0, "0.5", "2.5"},
		{"rate down 10x is clamped to half", 100_000, 0, "0.125", "0.025"},
		{"rate_scale divides", 123_456_789, 2, "0.3086419725", "0.3086419725"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			k, ctx, xr, _ := setupIndex(t)
			xr.Rate, xr.Scale = tc.rate, tc.scale
			ctx = blockAt(ctx, day)
			require.NoError(t, k.ProcessEpochBoundaries(ctx))
			requireGasPrice(t, ctx, k, tc.want)
			ev := closeEpochEvents(ctx)
			require.Len(t, ev, 1)
			v, ok := ev[0].GetAttribute(types.AttributeKeyNetworkGasPriceNative)
			require.True(t, ok)
			require.Equal(t, math.LegacyMustNewDecFromStr(tc.want).String(), v.Value)
			v, ok = ev[0].GetAttribute(types.AttributeKeyGasPriceTarget)
			require.True(t, ok)
			require.Equal(t, math.LegacyMustNewDecFromStr(tc.target).String(), v.Value)
		})
	}
}

// Fee computation never aborts: a step (5) that fails or panics keeps the ending price, says why in close_epoch,
// and the epoch still closes.
func TestEpochBoundary_GasPriceFailureKeepsPrice(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spoil func(k keeper.Keeper, ctx sdk.Context, xr *keepertest.MockGenesisRateKeeper)
		err   string
	}{
		{"no genesis exchange rate entry", func(_ keeper.Keeper, _ sdk.Context, xr *keepertest.MockGenesisRateKeeper) {
			xr.LastErr = types.ErrInvalidParams
		}, types.ErrInvalidParams.Error()},
		{"network_gas_price overflows", func(k keeper.Keeper, ctx sdk.Context, _ *keepertest.MockGenesisRateKeeper) {
			params := k.GetParams(ctx)
			params.NetworkGasPrice = math.LegacyMustNewDecFromStr("1" + strings.Repeat("0", 72))
			require.NoError(t, k.SetParams(ctx, params))
		}, "gas price panicked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, ctx, xr, _ := setupIndex(t)
			xr.Rate = 1_000_000
			tc.spoil(k, ctx, xr)
			ctx = blockAt(ctx, day)
			require.NoError(t, k.ProcessEpochBoundaries(ctx))
			requireLastClosed(t, ctx, k, 0)
			requirePeg(t, ctx, k, "99.9")
			requireGasPrice(t, ctx, k, "0.25")
			ev := closeEpochEvents(ctx)
			require.Len(t, ev, 1)
			v, ok := ev[0].GetAttribute(types.AttributeKeyGasPriceError)
			require.True(t, ok)
			require.Contains(t, v.Value, tc.err)
			require.NotContains(t, v.Value, "/go/pkg/mod/")
			v, ok = ev[0].GetAttribute(types.AttributeKeyNetworkGasPriceNative)
			require.True(t, ok)
			require.Equal(t, keepertest.TestNetworkGasPriceNative.String(), v.Value, "the ending price is kept")
			_, ok = ev[0].GetAttribute(types.AttributeKeyGasPriceTarget)
			require.False(t, ok)
		})
	}
}

// An expired or disabled rate still prices gas: fee computation never aborts for lack of a rate.
func TestEpochBoundary_GasPriceUsesExpiredRate(t *testing.T) {
	k, ctx, xr, _ := setupIndex(t)
	xr.Rate, xr.Err = 1_600_000, types.ErrInvalidParams
	ctx = blockAt(ctx, day)
	require.NoError(t, k.ProcessEpochBoundaries(ctx))
	requireGasPrice(t, ctx, k, "0.4")
}

// A missed run of boundaries moves the price by at most a factor of two per boundary.
func TestEpochBoundary_GasPriceClampPerBoundary(t *testing.T) {
	k, ctx, xr, _ := setupIndex(t)
	xr.Rate = 8_000_000
	ctx = blockAt(ctx, 2*day)
	require.NoError(t, k.ProcessEpochBoundaries(ctx))
	requireLastClosed(t, ctx, k, 1)
	requireGasPrice(t, ctx, k, "1")
	ctx = blockAt(ctx, 3*day)
	require.NoError(t, k.ProcessEpochBoundaries(ctx))
	requireGasPrice(t, ctx, k, "2")
}

// A governance change of network_gas_price applies at the next boundary only.
func TestEpochBoundary_NetworkGasPriceChange(t *testing.T) {
	k, ctx, xr, _ := setupIndex(t)
	xr.Rate = 1_000_000
	params := k.GetParams(ctx)
	params.NetworkGasPrice = math.LegacyMustNewDecFromStr("0.0000003")
	require.NoError(t, k.SetParams(ctx, params))
	ctx = blockAt(ctx, day-time.Nanosecond)
	require.NoError(t, k.ProcessEpochBoundaries(ctx))
	requireGasPrice(t, ctx, k, "0.25")
	ctx = blockAt(ctx, day)
	require.NoError(t, k.ProcessEpochBoundaries(ctx))
	requireGasPrice(t, ctx, k, "0.3")
}

func TestGetNetworkGasPrice(t *testing.T) {
	k, ctx, xr, _ := setupIndex(t)
	xr.Rate = 1_200_000
	params := k.GetParams(ctx)

	_, err := k.GetNetworkGasPrice(ctx, nil)
	require.Error(t, err)

	res, err := k.GetNetworkGasPrice(ctx, &types.QueryGetNetworkGasPriceRequest{})
	require.NoError(t, err)
	require.Equal(t, &types.QueryGetNetworkGasPriceResponse{
		NetworkGasPrice:       params.NetworkGasPrice,
		NetworkGasPriceNative: keepertest.TestNetworkGasPriceNative,
		Epoch:                 0,
		EpochEnds:             epochOrigin.Add(day),
		MaxGasPerMsgType:      params.MaxGasPerMsgType,
	}, res)

	ctx = blockAt(ctx, day+time.Hour)
	require.NoError(t, k.ProcessEpochBoundaries(ctx))
	res, err = k.GetNetworkGasPrice(ctx, &types.QueryGetNetworkGasPriceRequest{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), res.Epoch)
	require.Equal(t, epochOrigin.Add(2*day), res.EpochEnds)
	require.Equal(t, math.LegacyMustNewDecFromStr("0.3"), res.NetworkGasPriceNative)
}

// [NET-FEE-1] the first genesis prices gas at the genesis exchange rate; an exported price is kept.
func TestInitNetworkGasPriceNative(t *testing.T) {
	k, ctx, xr, _ := setupIndex(t)
	require.NoError(t, k.NetworkGasPriceNative.Remove(ctx))

	notActive := errors.New("exchange rate is not active")
	xr.Rate, xr.Err = 1_000_000, notActive
	err := k.InitNetworkGasPriceNative(ctx)
	require.ErrorIs(t, err, notActive)
	require.EqualError(t, err, "the genesis exchange rate entry is required to compute network_gas_price_native and must be enabled and unexpired at the first genesis: exchange rate is not active")
	// 0.00000025 × 1 / 10^12 rounds to 0 at 18 decimals
	xr.Rate, xr.Scale, xr.Err = 1, 12, nil
	err = k.InitNetworkGasPriceNative(ctx)
	require.ErrorIs(t, err, types.ErrInvalidParams)
	require.EqualError(t, err, "network_gas_price 0.000000250000000000 at the genesis exchange rate rounds to 0: invalid parameters")

	xr.Rate, xr.Scale = 1_000_000, 0
	require.NoError(t, k.InitNetworkGasPriceNative(ctx))
	requireGasPrice(t, ctx, k, "0.25")

	xr.Rate = 7
	require.NoError(t, k.InitNetworkGasPriceNative(ctx))
	requireGasPrice(t, ctx, k, "0.25")
}

// A target that rounds to 0 halves the price down to one ledger unit, never to 0, and it climbs back.
func TestEpochBoundary_GasPriceNeverReachesZero(t *testing.T) {
	k, ctx, xr, _ := setupIndex(t)
	// 0.00000025 × 3 / 10^18 rounds to 0
	xr.Rate, xr.Scale = 3, 18
	ctx = blockAt(ctx, 70*day)
	require.NoError(t, k.ProcessEpochBoundaries(ctx))
	requireGasPrice(t, ctx, k, "0.000000000000000001")
	fee, err := k.CheckTxFee(ctx, feeTx{gas: 10_000_000, fee: uvna(1), payer: feePayer}, false)
	require.NoError(t, err)
	require.Equal(t, uvna(1), fee)

	xr.Rate, xr.Scale = 1_000_000, 0
	ctx = blockAt(ctx, 200*day)
	require.NoError(t, k.ProcessEpochBoundaries(ctx))
	requireGasPrice(t, ctx, k, "0.25")
}
