package types_test

import (
	"testing"

	"cosmossdk.io/math"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
)

func TestTuValue(t *testing.T) {
	for _, s := range []string{"0", "0.000000000000000001", "99.9", "1000", "123456789012345678901234567890.123456789012345678"} {
		d := math.LegacyMustNewDecFromStr(s)
		bz, err := types.TuValue.Encode(d)
		require.NoError(t, err)
		got, err := types.TuValue.Decode(bz)
		require.NoError(t, err)
		require.True(t, d.Equal(got), s)
	}

	bz, err := types.TuValue.Encode(math.LegacyNewDec(1000))
	require.NoError(t, err)
	require.Len(t, bz, 9)

	_, err = types.TuValue.Encode(math.LegacyNewDec(-1))
	require.Error(t, err)
}

func TestTsValue(t *testing.T) {
	for _, v := range []int64{0, 1_700_000_000, -62_135_596_800} {
		bz, err := types.TsValue.Encode(v)
		require.NoError(t, err)
		got, err := types.TsValue.Decode(bz)
		require.NoError(t, err)
		require.Equal(t, v, got)
	}

	bz, err := types.TsValue.Encode(1_700_000_000)
	require.NoError(t, err)
	require.Len(t, bz, 5)
}

func TestU64Value(t *testing.T) {
	for _, v := range []uint64{0, 41, 1<<64 - 1} {
		bz, err := types.U64Value.Encode(v)
		require.NoError(t, err)
		got, err := types.U64Value.Decode(bz)
		require.NoError(t, err)
		require.Equal(t, v, got)
	}

	bz, err := types.U64Value.Encode(41)
	require.NoError(t, err)
	require.Equal(t, []byte{41}, bz)
}

func TestU64Value_Invalid(t *testing.T) {
	for _, bz := range [][]byte{nil, {0x80}, {0x01, 0x00}, {0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02}} {
		_, err := types.U64Value.Decode(bz)
		require.Error(t, err, "%x", bz)
		_, err = types.TsValue.Decode(bz)
		require.Error(t, err, "%x", bz)
	}
}

func TestLedgerEntryValues(t *testing.T) {
	dec := math.LegacyMustNewDecFromStr
	td := types.TrustDeposit{Tu: dec("1000"), FiatCost: dec("0.000000000000000001"), UnrepaidSlash: dec("99.9"), UnrepaidFiat: math.LegacyZeroDec(), SlashCount: 2, Excluded: true}
	bz, err := types.TrustDepositValue.Encode(td)
	require.NoError(t, err)
	got, err := types.TrustDepositValue.Decode(bz)
	require.NoError(t, err)
	require.Equal(t, td, got)

	d := types.ParticipationTrustDeposit{Tu: math.LegacyZeroDec(), FiatCost: math.LegacyZeroDec(), UnrepaidSlash: dec("3"), UnrepaidFiat: dec("4.5"), SlashCount: 1, AccreditationIds: []uint64{3, 9}}
	bz, err = types.ParticipationTrustDepositValue.Encode(d)
	require.NoError(t, err)
	gotD, err := types.ParticipationTrustDepositValue.Decode(bz)
	require.NoError(t, err)
	require.Equal(t, d, gotD)

	bar := types.EcosystemBar{Participations: []types.Participation{{VsId: 1, SchemaId: 2, Role: types.AccreditationRole_HOLDER}, {VsId: 3, SchemaId: 4, Role: types.AccreditationRole_ISSUER}}}
	bz, err = types.EcosystemBarValue.Encode(bar)
	require.NoError(t, err)
	require.Len(t, bz, 2*(2+17))
	gotBar, err := types.EcosystemBarValue.Decode(bz)
	require.NoError(t, err)
	require.Equal(t, bar, gotBar)

	zero := types.TrustDeposit{Tu: math.LegacyZeroDec(), FiatCost: math.LegacyZeroDec(), UnrepaidSlash: math.LegacyZeroDec(), UnrepaidFiat: math.LegacyZeroDec()}
	bz, err = types.TrustDepositValue.Encode(zero)
	require.NoError(t, err)
	require.Empty(t, bz)

	td.Tu = math.LegacyNewDec(-1)
	_, err = types.TrustDepositValue.Encode(td)
	require.Error(t, err)
}

func TestParticipationKey(t *testing.T) {
	p := types.Participation{VsId: 1<<40 + 7, SchemaId: 2, Role: types.AccreditationRole_VERIFIER_GRANTOR}
	k := p.Key()
	require.Len(t, k, 17)
	got, err := types.ParseParticipationKey(k)
	require.NoError(t, err)
	require.Equal(t, p, got)
	_, err = types.ParseParticipationKey(k[:16])
	require.Error(t, err)
}

func TestPendingTuDecayRateStoredAsTuValue(t *testing.T) {
	k, ctx := keepertest.TrustdepositKeeper(t)
	rate := math.LegacyMustNewDecFromStr("0.002")
	require.NoError(t, k.PendingTuDecayRate.Set(ctx, rate))

	want, err := types.TuValue.Encode(rate)
	require.NoError(t, err)
	keys := ctx.MultiStore().(interface {
		StoreKeysByName() map[string]storetypes.StoreKey
	}).StoreKeysByName()
	require.Equal(t, want, ctx.KVStore(keys[types.StoreKey]).Get(types.PendingTuDecayRateKey))
}
