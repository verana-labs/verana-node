package keeper_test

import (
	"errors"
	"testing"

	"cosmossdk.io/log/v2"
	"cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/util/events"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/td/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

const (
	testCorpID      = uint64(1)
	testVsID        = uint64(11)
	testSchemaID    = uint64(21)
	testEcosystemID = uint64(31)
)

var testParticipation = types.Participation{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER}

func dec(s string) math.LegacyDec { return math.LegacyMustNewDecFromStr(s) }

func setupLedger(t *testing.T) (keeper.Keeper, sdk.Context, *keepertest.TDMocks) {
	k, ctx, m := keepertest.TrustdepositKeeperWithMocks(t)
	m.Service.Owners[testVsID] = testCorpID
	m.Schema.Ecosystems[testSchemaID] = testEcosystemID
	return k, ctx, m
}

func setTD(t *testing.T, k keeper.Keeper, ctx sdk.Context, td types.TrustDeposit) {
	for _, v := range []*math.LegacyDec{&td.Tu, &td.FiatCost, &td.UnrepaidSlash, &td.UnrepaidFiat} {
		if v.IsNil() {
			*v = math.LegacyZeroDec()
		}
	}
	require.NoError(t, k.TrustDeposit.Set(ctx, td.CorporationId, td))
}

func setDeposit(t *testing.T, k keeper.Keeper, ctx sdk.Context, d types.ParticipationTrustDeposit) {
	for _, v := range []*math.LegacyDec{&d.Tu, &d.FiatCost, &d.UnrepaidSlash, &d.UnrepaidFiat} {
		if v.IsNil() {
			*v = math.LegacyZeroDec()
		}
	}
	require.NoError(t, k.ParticipationTrustDeposit.Set(ctx, d.Participation().Key(), d))
}

func getTD(t *testing.T, k keeper.Keeper, ctx sdk.Context, id uint64) types.TrustDeposit {
	resp, err := k.GetTrustDeposit(ctx, &types.QueryGetTrustDepositRequest{CorporationId: id})
	require.NoError(t, err)
	return resp.TrustDeposit
}

func getDeposit(t *testing.T, k keeper.Keeper, ctx sdk.Context, p types.Participation) types.ParticipationTrustDeposit {
	d, err := k.GetParticipation(ctx, p)
	require.NoError(t, err)
	return d
}

func eventAttrs(ctx sdk.Context, eventType string) []map[string]string {
	var out []map[string]string
	for _, e := range ctx.EventManager().Events() {
		if e.Type != eventType {
			continue
		}
		attrs := map[string]string{}
		for _, a := range e.Attributes {
			attrs[a.Key] = a.Value
		}
		out = append(out, attrs)
	}
	return out
}

func TestMintTrustUnits(t *testing.T) {
	source := sdk.AccAddress("payer_______________")

	t.Run("credits the participation and its corporation and pays the pool", func(t *testing.T) {
		k, ctx, m := setupLedger(t)
		m.ExchangeRate.Rate, m.ExchangeRate.Scale = 4, 3 // P = 1000/4 = 250 minor units per base unit

		tu, fiat, err := k.MintTrustUnits(ctx, testParticipation, source, math.NewInt(3))
		require.NoError(t, err)
		require.Equal(t, dec("750"), fiat)
		require.Equal(t, dec("7.5"), tu) // tu_peg_value 100

		td := getTD(t, k, ctx, testCorpID)
		require.Equal(t, dec("7.5"), td.Tu)
		require.Equal(t, dec("750"), td.FiatCost)
		d := getDeposit(t, k, ctx, testParticipation)
		require.Equal(t, dec("7.5"), d.Tu)
		require.Equal(t, dec("750"), d.FiatCost)
		require.Empty(t, d.AccreditationIds)
		require.Equal(t, []keepertest.TDSend{{From: source, Module: dstypes.ModuleName, Coins: sdk.NewCoins(sdk.NewInt64Coin(types.BondDenom, 3))}}, m.Bank.Sends)

		ev := eventAttrs(ctx, types.EventTypeMintTrustUnits)
		require.Len(t, ev, 1)
		require.Equal(t, map[string]string{
			"module": types.ModuleName, "corporation_id": "1", "vs_id": "11", "schema_id": "21", "role": "ISSUER",
			"amount": "3", "minted_tu": "7.500000000000000000", "minted_fiat": "750.000000000000000000",
			"tu_peg_value": "100.000000000000000000",
		}, ev[0])

		_, _, err = k.MintTrustUnits(ctx, testParticipation, source, math.NewInt(1))
		require.NoError(t, err)
		require.Equal(t, dec("10"), getTD(t, k, ctx, testCorpID).Tu)
		require.Equal(t, dec("10"), getDeposit(t, k, ctx, testParticipation).Tu)
	})

	t.Run("rounds the trust units down to the ledger precision", func(t *testing.T) {
		k, ctx, m := setupLedger(t)
		m.ExchangeRate.Rate, m.ExchangeRate.Scale = 3, 0 // P = 0.333333333333333333
		require.NoError(t, k.TuPegValue.Set(ctx, dec("7")))

		tu, fiat, err := k.MintTrustUnits(ctx, testParticipation, source, math.NewInt(2))
		require.NoError(t, err)
		require.Equal(t, dec("0.666666666666666666"), fiat)
		require.Equal(t, dec("0.095238095238095238"), tu)
	})

	for _, tc := range []struct {
		name  string
		edit  func(k keeper.Keeper, ctx sdk.Context, m *keepertest.TDMocks)
		p     types.Participation
		amt   int64
		error error
	}{
		{name: "participation without role", p: types.Participation{VsId: testVsID, SchemaId: testSchemaID}, amt: 1, error: types.ErrInvalidParticipation},
		{name: "zero amount", p: testParticipation, amt: 0, error: types.ErrInvalidAmount},
		{name: "unknown service entry", p: types.Participation{VsId: 99, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER}, amt: 1, error: vstypes.ErrVerifiableServiceNotFound},
		{
			name: "excluded corporation",
			edit: func(k keeper.Keeper, ctx sdk.Context, _ *keepertest.TDMocks) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: testCorpID, Excluded: true})
			},
			p: testParticipation, amt: 1, error: types.ErrBarred,
		},
		{
			name: "corporation with a network debt",
			edit: func(k keeper.Keeper, ctx sdk.Context, _ *keepertest.TDMocks) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: testCorpID, UnrepaidSlash: dec("1"), SlashCount: 1})
			},
			p: testParticipation, amt: 1, error: types.ErrBarred,
		},
		{
			name: "participation with an ecosystem debt",
			edit: func(k keeper.Keeper, ctx sdk.Context, _ *keepertest.TDMocks) {
				setDeposit(t, k, ctx, types.ParticipationTrustDeposit{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER, UnrepaidSlash: dec("1"), SlashCount: 1})
			},
			p: testParticipation, amt: 1, error: types.ErrBarred,
		},
		{
			name: "exchange rate unavailable",
			edit: func(_ keeper.Keeper, _ sdk.Context, m *keepertest.TDMocks) {
				m.ExchangeRate.Err = errors.New("rate expired")
			},
			p: testParticipation, amt: 1,
		},
		{
			name: "source cannot pay",
			edit: func(_ keeper.Keeper, _ sdk.Context, m *keepertest.TDMocks) {
				m.Bank.Err = errors.New("insufficient funds")
			},
			p: testParticipation, amt: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, ctx, m := setupLedger(t)
			if tc.edit != nil {
				tc.edit(k, ctx, m)
			}
			_, _, err := k.MintTrustUnits(ctx, tc.p, source, math.NewInt(tc.amt))
			require.Error(t, err)
			if tc.error != nil {
				require.ErrorIs(t, err, tc.error)
			}
			require.Empty(t, m.Bank.Sends)
			require.Empty(t, eventAttrs(ctx, types.EventTypeMintTrustUnits))
		})
	}
}

func TestRecordEcosystemSlash(t *testing.T) {
	setup := func(t *testing.T) (keeper.Keeper, sdk.Context) {
		k, ctx, _ := setupLedger(t)
		setTD(t, k, ctx, types.TrustDeposit{CorporationId: testCorpID, Tu: dec("10"), FiatCost: dec("20")})
		setDeposit(t, k, ctx, types.ParticipationTrustDeposit{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER, Tu: dec("6"), FiatCost: dec("12"), AccreditationIds: []uint64{4}})
		return k, ctx
	}

	t.Run("an exclusion stays when a later slash does not exclude", func(t *testing.T) {
		k, ctx := setup(t)
		_, err := k.RecordEcosystemSlash(ctx, testParticipation, dec("1"), dec("1"), true)
		require.NoError(t, err)
		_, err = k.RecordEcosystemSlash(ctx, testParticipation, dec("1"), dec("1"), false)
		require.NoError(t, err)
		require.True(t, getDeposit(t, k, ctx, testParticipation).Excluded)
	})

	t.Run("moves the units into the participation debt and bars it", func(t *testing.T) {
		k, ctx := setup(t)
		change, err := k.RecordEcosystemSlash(ctx, testParticipation, dec("2"), dec("4"), false)
		require.NoError(t, err)
		require.Equal(t, &types.BarChange{EcosystemID: testEcosystemID, CorporationID: testCorpID, Added: true}, change)

		td := getTD(t, k, ctx, testCorpID)
		require.Equal(t, dec("8"), td.Tu)
		require.Equal(t, dec("16"), td.FiatCost)
		require.True(t, td.UnrepaidSlash.IsZero())
		d := getDeposit(t, k, ctx, testParticipation)
		require.Equal(t, dec("4"), d.Tu)
		require.Equal(t, dec("8"), d.FiatCost)
		require.Equal(t, dec("2"), d.UnrepaidSlash)
		require.Equal(t, dec("4"), d.UnrepaidFiat)
		require.Equal(t, uint32(1), d.SlashCount)
		require.False(t, d.Excluded)
		require.Empty(t, ctx.EventManager().Events())

		bar, err := k.GetEcosystemBar(ctx, &types.QueryGetEcosystemBarRequest{EcosystemId: testEcosystemID, CorporationId: testCorpID})
		require.NoError(t, err)
		require.Equal(t, []types.Participation{testParticipation}, bar.EcosystemBar.Participations)

		change, err = k.RecordEcosystemSlash(ctx, testParticipation, dec("1"), math.LegacyZeroDec(), true)
		require.NoError(t, err)
		require.Nil(t, change, "already listed")
		d = getDeposit(t, k, ctx, testParticipation)
		require.Equal(t, dec("3"), d.UnrepaidSlash)
		require.Equal(t, dec("4"), d.UnrepaidFiat)
		require.Equal(t, uint32(2), d.SlashCount)
		require.True(t, d.Excluded)
	})

	for _, tc := range []struct {
		name     string
		edit     func(k keeper.Keeper, ctx sdk.Context)
		tu, fiat string
		error    error
	}{
		{name: "zero trust units", tu: "0", fiat: "0", error: types.ErrInvalidAmount},
		{name: "negative cost basis", tu: "1", fiat: "-1", error: types.ErrInvalidAmount},
		{name: "more units than the trust deposit", tu: "11", fiat: "1", error: types.ErrInsufficientTrustDeposit},
		{name: "more cost than the trust deposit", tu: "1", fiat: "21", error: types.ErrInsufficientTrustDeposit},
		{name: "more units than the participation", tu: "7", fiat: "1", error: types.ErrInsufficientTrustDeposit},
		{name: "more cost than the participation", tu: "1", fiat: "13", error: types.ErrInsufficientTrustDeposit},
		{
			name: "open network debt",
			edit: func(k keeper.Keeper, ctx sdk.Context) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: testCorpID, Tu: dec("10"), FiatCost: dec("20"), UnrepaidSlash: dec("1"), UnrepaidFiat: dec("1"), SlashCount: 1})
			},
			tu: "1", fiat: "1", error: types.ErrOpenNetworkDebt,
		},
		{
			name: "no trust deposit",
			edit: func(k keeper.Keeper, ctx sdk.Context) { require.NoError(t, k.TrustDeposit.Remove(ctx, testCorpID)) },
			tu:   "1", fiat: "1", error: types.ErrTrustDepositNotFound,
		},
		{
			name: "no participation trust deposit",
			edit: func(k keeper.Keeper, ctx sdk.Context) {
				require.NoError(t, k.ParticipationTrustDeposit.Remove(ctx, testParticipation.Key()))
			},
			tu: "1", fiat: "1", error: types.ErrParticipationTrustDepositNotFound,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, ctx := setup(t)
			if tc.edit != nil {
				tc.edit(k, ctx)
			}
			_, err := k.RecordEcosystemSlash(ctx, testParticipation, dec(tc.tu), dec(tc.fiat), false)
			require.ErrorIs(t, err, tc.error)
		})
	}
}

func TestParticipationAccreditations(t *testing.T) {
	k, ctx, _ := setupLedger(t)

	require.NoError(t, k.AddParticipationAccreditation(ctx, testParticipation, 4))
	require.NoError(t, k.AddParticipationAccreditation(ctx, testParticipation, 9))
	require.ErrorIs(t, k.AddParticipationAccreditation(ctx, testParticipation, 9), types.ErrInvalidAccreditationID)
	require.ErrorIs(t, k.AddParticipationAccreditation(ctx, testParticipation, 0), types.ErrInvalidAccreditationID)
	require.Equal(t, []uint64{4, 9}, getDeposit(t, k, ctx, testParticipation).AccreditationIds)

	err := k.RemoveParticipationAccreditation(ctx, testParticipation, 5)
	require.ErrorIs(t, err, types.ErrInvalidAccreditationID)
	require.False(t, errors.Is(err, types.ErrParticipationTrustDepositNotFound), "the deposit exists")
	require.NoError(t, k.RemoveParticipationAccreditation(ctx, testParticipation, 4))
	require.NoError(t, k.RemoveParticipationAccreditation(ctx, testParticipation, 9))
	_, err = k.GetParticipation(ctx, testParticipation)
	require.ErrorIs(t, err, types.ErrParticipationTrustDepositNotFound, "an empty deposit is deleted")

	t.Run("a deposit holding trust units outlives its entries", func(t *testing.T) {
		require.NoError(t, k.AddParticipationAccreditation(ctx, testParticipation, 5))
		_, _, err := k.MintTrustUnits(ctx, testParticipation, sdk.AccAddress("payer_______________"), math.NewInt(10))
		require.NoError(t, err)
		require.NoError(t, k.RemoveParticipationAccreditation(ctx, testParticipation, 5))
		d := getDeposit(t, k, ctx, testParticipation)
		require.Empty(t, d.AccreditationIds)
		require.True(t, d.Tu.IsPositive())
	})
}

func TestSetParticipationExclusion(t *testing.T) {
	k, ctx, _ := setupLedger(t)
	other := types.Participation{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_VERIFIER}

	_, err := k.SetParticipationExclusion(ctx, testParticipation, false)
	require.ErrorIs(t, err, types.ErrNoChange)

	change, err := k.SetParticipationExclusion(ctx, testParticipation, true)
	require.NoError(t, err)
	require.Equal(t, &types.BarChange{EcosystemID: testEcosystemID, CorporationID: testCorpID, Added: true}, change)
	require.True(t, getDeposit(t, k, ctx, testParticipation).Excluded)
	_, err = k.SetParticipationExclusion(ctx, other, true)
	require.NoError(t, err)
	require.ErrorIs(t, k.CheckEcosystemBar(ctx, testEcosystemID, testCorpID), types.ErrEcosystemBarred)

	change, err = k.SetParticipationExclusion(ctx, testParticipation, false)
	require.NoError(t, err)
	require.Equal(t, &types.BarChange{EcosystemID: testEcosystemID, CorporationID: testCorpID, Added: false}, change)
	_, err = k.GetParticipation(ctx, testParticipation)
	require.ErrorIs(t, err, types.ErrParticipationTrustDepositNotFound, "lifting leaves the deposit empty")
	bar, err := k.GetEcosystemBar(ctx, &types.QueryGetEcosystemBarRequest{EcosystemId: testEcosystemID, CorporationId: testCorpID})
	require.NoError(t, err)
	require.Equal(t, []types.Participation{other}, bar.EcosystemBar.Participations)

	_, err = k.SetParticipationExclusion(ctx, other, false)
	require.NoError(t, err)
	require.NoError(t, k.CheckEcosystemBar(ctx, testEcosystemID, testCorpID), "the bar is deleted with its last key")

	t.Run("lifting keeps an indebted participation barred", func(t *testing.T) {
		setDeposit(t, k, ctx, types.ParticipationTrustDeposit{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_HOLDER, UnrepaidSlash: dec("1"), SlashCount: 1, Excluded: true})
		holder := types.Participation{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_HOLDER}
		change, err := k.SetParticipationExclusion(ctx, holder, false)
		require.NoError(t, err)
		require.Equal(t, &types.BarChange{EcosystemID: testEcosystemID, CorporationID: testCorpID, Added: true}, change)
		barred, err := k.ParticipationBarred(ctx, holder)
		require.NoError(t, err)
		require.True(t, barred)
	})
}

func TestBarredPredicates(t *testing.T) {
	k, ctx, _ := setupLedger(t)

	barred, err := k.CorporationBarred(ctx, testCorpID)
	require.NoError(t, err)
	require.False(t, barred, "no trust deposit")
	setTD(t, k, ctx, types.TrustDeposit{CorporationId: testCorpID, Tu: dec("1"), FiatCost: dec("1")})
	barred, err = k.CorporationBarred(ctx, testCorpID)
	require.NoError(t, err)
	require.False(t, barred)
	setTD(t, k, ctx, types.TrustDeposit{CorporationId: testCorpID, Excluded: true})
	barred, err = k.CorporationBarred(ctx, testCorpID)
	require.NoError(t, err)
	require.True(t, barred)

	debt, err := k.OpenNetworkDebt(ctx, testCorpID+1)
	require.NoError(t, err)
	require.False(t, debt, "no trust deposit")
	debt, err = k.OpenNetworkDebt(ctx, testCorpID)
	require.NoError(t, err)
	require.False(t, debt)
	setTD(t, k, ctx, types.TrustDeposit{CorporationId: testCorpID, UnrepaidSlash: dec("1")})
	debt, err = k.OpenNetworkDebt(ctx, testCorpID)
	require.NoError(t, err)
	require.True(t, debt)

	barred, err = k.ParticipationBarred(ctx, testParticipation)
	require.NoError(t, err)
	require.False(t, barred, "no deposit")

	require.NoError(t, k.CheckEcosystemBar(ctx, testEcosystemID, testCorpID))
	_, err = k.SetParticipationExclusion(ctx, testParticipation, true)
	require.NoError(t, err)
	err = k.CheckEcosystemBar(ctx, testEcosystemID, testCorpID)
	require.ErrorIs(t, err, types.ErrEcosystemBarred)
	require.ErrorContains(t, err, "ecosystem 31, corporation 1: (11, 21, ISSUER): ")
	require.NoError(t, k.CheckEcosystemBar(ctx, testEcosystemID+1, testCorpID))
}

func TestBarChangeAttributes(t *testing.T) {
	change := &types.BarChange{EcosystemID: 5, CorporationID: 9, Added: true}
	attrs := func(e *events.Event) map[string][]string {
		out := map[string][]string{}
		for _, a := range e.Event().Attributes {
			out[a.Key] = append(out[a.Key], a.Value)
		}
		return out
	}
	got := attrs(change.Attributes(events.New(types.ModuleName, "set_participation_exclusion")))
	require.Equal(t, []string{"9"}, got["corporation_id"])
	require.Equal(t, []string{"5"}, got["ecosystem_id"])
	require.Equal(t, []string{types.BarChangeAdded}, got["bar_change"])

	got = attrs(change.Attributes(events.New(types.ModuleName, "repay_slash").Uint("corporation_id", 9)))
	require.Equal(t, []string{"9"}, got["corporation_id"])

	var none *types.BarChange
	require.Empty(t, attrs(none.Attributes(events.New(types.ModuleName, "repay_slash")))["bar_change"])
}

func TestMintRoundingToZeroKeepsTheCostBasis(t *testing.T) {
	k, ctx, m := setupLedger(t)
	m.ExchangeRate.Rate, m.ExchangeRate.Scale = 1_000_000_000_000_000_000, 0 // P = 10^-18
	require.NoError(t, k.AddParticipationAccreditation(ctx, testParticipation, 4))
	tu, fiat, err := k.MintTrustUnits(ctx, testParticipation, sdk.AccAddress("payer_______________"), math.NewInt(1))
	require.NoError(t, err)
	require.True(t, tu.IsZero())
	require.Equal(t, dec("0.000000000000000001"), fiat)

	require.NoError(t, k.RemoveParticipationAccreditation(ctx, testParticipation, 4))
	d := getDeposit(t, k, ctx, testParticipation)
	require.Equal(t, fiat, d.FiatCost, "the deposit keeps its cost basis")
}

func TestWalkServiceParticipations(t *testing.T) {
	k, ctx, _ := setupLedger(t)
	verifier := types.Participation{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_VERIFIER}
	otherSchema := types.Participation{VsId: testVsID, SchemaId: testSchemaID + 1, Role: types.AccreditationRole_ISSUER}
	before := types.Participation{VsId: testVsID - 1, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER}
	after := types.Participation{VsId: testVsID + 1, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER}
	for i, p := range []types.Participation{otherSchema, after, verifier, before, testParticipation} {
		require.NoError(t, k.AddParticipationAccreditation(ctx, p, uint64(i+1)))
	}

	walk := func(schemaID uint64) []types.Participation {
		var got []types.Participation
		require.NoError(t, k.WalkServiceParticipations(ctx, testVsID, schemaID, func(d types.ParticipationTrustDeposit) (bool, error) {
			if d.VsId == testParticipation.VsId && d.SchemaId == testParticipation.SchemaId && d.Role == testParticipation.Role {
				require.Equal(t, []uint64{5}, d.AccreditationIds)
			}
			got = append(got, types.Participation{VsId: d.VsId, SchemaId: d.SchemaId, Role: d.Role})
			return false, nil
		}))
		return got
	}
	require.Equal(t, []types.Participation{testParticipation, verifier, otherSchema}, walk(0), "key order, keys filled in")
	require.Equal(t, []types.Participation{testParticipation, verifier}, walk(testSchemaID), "the schema's deposits only")

	n := 0
	require.NoError(t, k.WalkServiceParticipations(ctx, testVsID, 0, func(types.ParticipationTrustDeposit) (bool, error) {
		n++
		return true, nil
	}))
	require.Equal(t, 1, n, "the walk stops when asked")
}

func TestParticipationKeyRefusesAnInvalidParticipation(t *testing.T) {
	k, ctx, _ := setupLedger(t)
	require.NoError(t, k.AddParticipationAccreditation(ctx, testParticipation, 5))
	alias := types.Participation{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER + 256}

	_, err := k.GetParticipation(ctx, alias)
	require.ErrorIs(t, err, types.ErrInvalidParticipation)
	_, err = k.ParticipationBarred(ctx, alias)
	require.ErrorIs(t, err, types.ErrInvalidParticipation)
	require.ErrorIs(t, k.RemoveParticipationAccreditation(ctx, alias, 5), types.ErrInvalidParticipation)
	require.Equal(t, []uint64{5}, getDeposit(t, k, ctx, testParticipation).AccreditationIds)

	for _, p := range []types.Participation{{SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER}, alias} {
		require.ErrorIs(t, k.AddParticipationAccreditation(ctx, p, 6), types.ErrInvalidParticipation)
		_, err = k.SetParticipationExclusion(ctx, p, true)
		require.ErrorIs(t, err, types.ErrInvalidParticipation)
		_, err = k.RecordEcosystemSlash(ctx, p, dec("1"), dec("1"), false)
		require.ErrorIs(t, err, types.ErrInvalidParticipation)
	}
}

func TestKeeper_UnwiredCredentialSchemaKeeper(t *testing.T) {
	key := storetypes.NewKVStoreKey(types.StoreKey)
	ctx := testutil.DefaultContextWithDB(t, key, storetypes.NewTransientStoreKey("transient_test")).Ctx
	cdc := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
	k := keeper.NewKeeper(cdc, runtime.NewKVStoreService(key), log.NewNopLogger(), sdk.AccAddress("council_____________").String(), nil, nil, nil, nil, nil)
	k.SetVerifiableServiceKeeper(&keepertest.MockTDServiceKeeper{Owners: map[uint64]uint64{testVsID: testCorpID}})
	require.PanicsWithValue(t, "x/td: SetCredentialSchemaKeeper was not called", func() {
		_, _ = k.SetParticipationExclusion(ctx, testParticipation, true)
	})
}
