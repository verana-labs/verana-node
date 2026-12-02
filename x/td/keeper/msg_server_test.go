package keeper_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/util/events"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/td/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
)

func setupMsgServer(t testing.TB) (keeper.Keeper, types.MsgServer, context.Context, *keepertest.TDMocks) {
	k, ctx, m := keepertest.TrustdepositKeeperWithMocks(t)
	return k, keeper.NewMsgServerImpl(k), ctx, m
}

func TestMsgSlashTrustDeposit(t *testing.T) {
	setup := func(t *testing.T) (keeper.Keeper, types.MsgServer, sdk.Context) {
		k, ms, goCtx, _ := setupMsgServer(t)
		ctx := sdk.UnwrapSDKContext(goCtx)
		setTD(t, k, ctx, types.TrustDeposit{CorporationId: 7, Tu: dec("10"), FiatCost: dec("12.5")})
		setDeposit(t, k, ctx, types.ParticipationTrustDeposit{VsId: 1, SchemaId: 1, Role: types.AccreditationRole_ISSUER, Tu: dec("10"), FiatCost: dec("12.5")})
		return k, ms, ctx
	}
	slash := func(k keeper.Keeper, percent string, exclude bool) *types.MsgSlashTrustDeposit {
		return &types.MsgSlashTrustDeposit{Signer: k.GetAuthority(), CorporationId: 7, Percent: dec(percent), Exclude: exclude}
	}

	t.Run("records the debt at its mint-time cost", func(t *testing.T) {
		k, ms, ctx := setup(t)
		ctx = events.WithProposal(ctx)
		_, err := ms.SlashTrustDeposit(ctx, slash(k, "0.4", false))
		require.NoError(t, err)

		td := getTD(t, k, ctx, 7)
		require.Equal(t, dec("6"), td.Tu)
		require.Equal(t, dec("7.5"), td.FiatCost)
		require.Equal(t, dec("4"), td.UnrepaidSlash)
		require.Equal(t, dec("5"), td.UnrepaidFiat)
		require.Equal(t, uint32(1), td.SlashCount)
		require.False(t, td.Excluded)
		require.Equal(t, dec("10"), getDeposit(t, k, ctx, types.Participation{VsId: 1, SchemaId: 1, Role: types.AccreditationRole_ISSUER}).Tu, "parts untouched")

		ev := eventAttrs(ctx, types.EventTypeSlashTrustDeposit)
		require.Len(t, ev, 1)
		require.Equal(t, "7", ev[0]["corporation_id"])
		require.Equal(t, "4.000000000000000000", ev[0]["tu_amount"])
		require.Equal(t, "5.000000000000000000", ev[0]["fiat_amount"])
		require.Equal(t, "false", ev[0]["exclude"])
		require.NotEmpty(t, ev[0]["now"])
		require.Contains(t, ev[0]["msg"], `"percent":"0.400000000000000000"`)
	})

	t.Run("a call outside a proposal carries no msg", func(t *testing.T) {
		k, ms, ctx := setup(t)
		_, err := ms.SlashTrustDeposit(ctx, slash(k, "0.4", false))
		require.NoError(t, err)
		keepertest.RequireEventMsg(t, ctx, types.EventTypeSlashTrustDeposit, nil)
	})

	t.Run("the council account in upper case is the council", func(t *testing.T) {
		k, ms, ctx := setup(t)
		msg := slash(k, "0", false)
		msg.Signer = strings.ToUpper(msg.Signer)
		_, err := ms.SlashTrustDeposit(ctx, msg)
		require.ErrorIs(t, err, types.ErrInvalidAmount)
	})

	t.Run("the cost basis follows the units actually removed", func(t *testing.T) {
		k, ms, ctx := setup(t)
		setTD(t, k, ctx, types.TrustDeposit{CorporationId: 7, Tu: dec("0.000000000000000003"), FiatCost: dec("3")})
		_, err := ms.SlashTrustDeposit(ctx, slash(k, "0.5", false))
		require.NoError(t, err)
		td := getTD(t, k, ctx, 7)
		require.Equal(t, dec("0.000000000000000001"), td.UnrepaidSlash)
		require.Equal(t, dec("1"), td.UnrepaidFiat, "fiat_cost × tu_amount / tu, not fiat_cost × percent")
	})

	t.Run("percent 1 takes everything exactly and an exclusion sticks", func(t *testing.T) {
		k, ms, ctx := setup(t)
		_, err := ms.SlashTrustDeposit(ctx, slash(k, "0.333333333333333333", true))
		require.NoError(t, err)
		td := getTD(t, k, ctx, 7)
		require.Equal(t, dec("3.33333333333333333"), td.UnrepaidSlash)
		require.Equal(t, dec("4.166666666666666662"), td.UnrepaidFiat)

		_, err = ms.SlashTrustDeposit(ctx, slash(k, "1", false))
		require.NoError(t, err)
		td = getTD(t, k, ctx, 7)
		require.True(t, td.Tu.IsZero())
		require.True(t, td.FiatCost.IsZero())
		require.Equal(t, dec("10"), td.UnrepaidSlash)
		require.Equal(t, dec("12.5"), td.UnrepaidFiat)
		require.Equal(t, uint32(2), td.SlashCount)
		require.True(t, td.Excluded, "a later slash without exclude keeps it")
	})

	for _, tc := range []struct {
		name  string
		msg   func(k keeper.Keeper) *types.MsgSlashTrustDeposit
		edit  func(t *testing.T, k keeper.Keeper, ctx sdk.Context)
		error error
	}{
		{
			name: "signer is not the council",
			msg: func(k keeper.Keeper) *types.MsgSlashTrustDeposit {
				m := slash(k, "0.5", false)
				m.Signer = sdk.AccAddress("not_the_council_____").String()
				return m
			},
			error: types.ErrInvalidSigner,
		},
		{
			name: "no trust deposit",
			msg: func(k keeper.Keeper) *types.MsgSlashTrustDeposit {
				m := slash(k, "0.5", false)
				m.CorporationId = 8
				return m
			},
			error: types.ErrTrustDepositNotFound,
		},
		{
			name: "no trust units",
			msg:  func(k keeper.Keeper) *types.MsgSlashTrustDeposit { return slash(k, "0.5", false) },
			edit: func(t *testing.T, k keeper.Keeper, ctx sdk.Context) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: 7, Excluded: true})
			},
			error: types.ErrInsufficientTrustDeposit,
		},
		{
			name: "slashed units round to 0",
			msg:  func(k keeper.Keeper) *types.MsgSlashTrustDeposit { return slash(k, "0.5", false) },
			edit: func(t *testing.T, k keeper.Keeper, ctx sdk.Context) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: 7, Tu: dec("0.000000000000000001"), FiatCost: dec("1")})
			},
			error: types.ErrInvalidAmount,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, ms, ctx := setup(t)
			if tc.edit != nil {
				tc.edit(t, k, ctx)
			}
			_, err := ms.SlashTrustDeposit(ctx, tc.msg(k))
			require.ErrorIs(t, err, tc.error)
			require.Empty(t, eventAttrs(ctx, types.EventTypeSlashTrustDeposit))
		})
	}

	t.Run("percent outside (0, 1] is refused after the signer", func(t *testing.T) {
		k, ms, ctx := setup(t)
		for _, p := range []string{"0", "-0.1", "1.000000000000000001"} {
			msg := slash(k, p, false)
			require.NoError(t, msg.ValidateBasic(), p)
			_, err := ms.SlashTrustDeposit(ctx, msg)
			require.ErrorIs(t, err, types.ErrInvalidAmount, p)
			msg.Signer = sdk.AccAddress("not_the_council_____").String()
			_, err = ms.SlashTrustDeposit(ctx, msg)
			require.ErrorIs(t, err, types.ErrInvalidSigner, p)
		}
		msg := slash(k, "0.5", false)
		msg.CorporationId = 0
		require.NoError(t, msg.ValidateBasic())
		_, err := ms.SlashTrustDeposit(ctx, msg)
		require.ErrorIs(t, err, types.ErrTrustDepositNotFound)
	})
}

func TestMsgRepaySlash(t *testing.T) {
	corp := sdk.AccAddress("corporation_policy_address______").String()
	delegate := sdk.AccAddress("delegate____________").String()
	funding := sdk.AccAddress("funding_account_____")
	setup := func(t *testing.T) (keeper.Keeper, types.MsgServer, sdk.Context, *keepertest.TDMocks, uint64) {
		k, ms, goCtx, m := setupMsgServer(t)
		ctx := sdk.UnwrapSDKContext(goCtx)
		id := m.Corporation.IDFor(corp)
		m.Service.Owners[testVsID] = id
		m.Schema.Ecosystems[testSchemaID] = testEcosystemID
		m.Delegation.DebitAccount = funding
		m.ExchangeRate.Rate, m.ExchangeRate.Scale = 2, 0 // P = 0.5
		return k, ms, ctx, m, id
	}
	coins := func(n int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin(types.BondDenom, n)) }

	t.Run("repays the network debt in full when the corporation signs", func(t *testing.T) {
		k, ms, ctx, m, id := setup(t)
		setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, Tu: dec("6"), FiatCost: dec("7.5"), UnrepaidSlash: dec("4"), UnrepaidFiat: dec("5.25"), SlashCount: 2, Excluded: true})

		_, err := ms.RepaySlash(ctx, &types.MsgRepaySlash{Corporation: corp, Signer: corp})
		require.NoError(t, err)

		td := getTD(t, k, ctx, id)
		require.Equal(t, dec("10"), td.Tu)
		require.Equal(t, dec("12.75"), td.FiatCost)
		require.True(t, td.UnrepaidSlash.IsZero())
		require.True(t, td.UnrepaidFiat.IsZero())
		require.Equal(t, uint32(2), td.SlashCount)
		require.True(t, td.Excluded)
		require.Equal(t, []sdk.Coins{coins(11)}, m.Delegation.DebitCalls, "5.25 / 0.5 = 10.5, rounded up")
		require.Equal(t, []detypes.MsgType{detypes.MsgType_MSG_TYPE_REPAY_SLASH}, m.Delegation.DebitMsgTypes)
		require.Equal(t, []keepertest.TDSend{{From: funding, Module: dstypes.ModuleName, Coins: coins(11)}}, m.Bank.Sends)
		require.Empty(t, m.Delegation.DelegateAuthCorpIDs, "no delegate authorization on the group path")
		require.Empty(t, m.Delegation.DelegateSpendCalls)

		ev := eventAttrs(ctx, types.EventTypeRepaySlash)
		require.Len(t, ev, 1)
		require.Equal(t, "4.000000000000000000", ev[0]["debt_tu"])
		require.Equal(t, "5.250000000000000000", ev[0]["debt_fiat"])
		require.NotContains(t, ev[0], "vs_id")
		require.Equal(t, "11", ev[0]["repay_amount"])
		require.Equal(t, funding.String(), ev[0]["funding_account"])
		require.Contains(t, ev[0], "msg")
	})

	t.Run("a delegate repays within its spend limit", func(t *testing.T) {
		k, ms, ctx, m, id := setup(t)
		setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, UnrepaidSlash: dec("1"), UnrepaidFiat: dec("2"), SlashCount: 1})

		_, err := ms.RepaySlash(ctx, &types.MsgRepaySlash{Corporation: corp, Signer: delegate})
		require.NoError(t, err)
		require.Equal(t, []uint64{id}, m.Delegation.DelegateAuthCorpIDs)
		require.Equal(t, []sdk.Coins{coins(4)}, m.Delegation.DelegateSpendCalls)
		require.NotContains(t, eventAttrs(ctx, types.EventTypeRepaySlash)[0], "msg")
	})

	t.Run("repays a participation debt and lifts the bar", func(t *testing.T) {
		k, ms, ctx, m, id := setup(t)
		setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, Tu: dec("8"), FiatCost: dec("16")})
		setDeposit(t, k, ctx, types.ParticipationTrustDeposit{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER, Tu: dec("8"), FiatCost: dec("16"), AccreditationIds: []uint64{4}})
		_, err := k.RecordEcosystemSlash(ctx, testParticipation, dec("2"), dec("4"), false)
		require.NoError(t, err)

		_, err = ms.RepaySlash(ctx, &types.MsgRepaySlash{Corporation: corp, Signer: corp, VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER})
		require.NoError(t, err)

		d := getDeposit(t, k, ctx, testParticipation)
		require.Equal(t, dec("8"), d.Tu)
		require.Equal(t, dec("16"), d.FiatCost)
		require.True(t, d.UnrepaidSlash.IsZero())
		require.Equal(t, uint32(1), d.SlashCount)
		td := getTD(t, k, ctx, id)
		require.Equal(t, dec("8"), td.Tu)
		require.Equal(t, dec("16"), td.FiatCost)
		require.NoError(t, k.CheckEcosystemBar(ctx, testEcosystemID, id))
		require.Equal(t, []keepertest.TDSend{{From: funding, Module: dstypes.ModuleName, Coins: coins(8)}}, m.Bank.Sends)

		ev := eventAttrs(ctx, types.EventTypeRepaySlash)
		require.Len(t, ev, 1)
		require.Equal(t, "11", ev[0]["vs_id"])
		require.Equal(t, "ISSUER", ev[0]["role"])
		require.Equal(t, "31", ev[0]["ecosystem_id"])
		require.Equal(t, types.BarChangeRemoved, ev[0]["bar_change"])
		n := 0
		for _, e := range ctx.EventManager().Events() {
			for _, a := range e.Attributes {
				if e.Type == types.EventTypeRepaySlash && a.Key == "corporation_id" {
					n++
				}
			}
		}
		require.Equal(t, 1, n, "corporation_id once")
	})

	t.Run("an excluded participation stays barred after repayment", func(t *testing.T) {
		k, ms, ctx, _, id := setup(t)
		setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, Tu: dec("8"), FiatCost: dec("16")})
		setDeposit(t, k, ctx, types.ParticipationTrustDeposit{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER, Tu: dec("8"), FiatCost: dec("16")})
		_, err := k.RecordEcosystemSlash(ctx, testParticipation, dec("2"), dec("4"), true)
		require.NoError(t, err)

		_, err = ms.RepaySlash(ctx, &types.MsgRepaySlash{Corporation: corp, Signer: corp, VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER})
		require.NoError(t, err)
		require.ErrorIs(t, k.CheckEcosystemBar(ctx, testEcosystemID, id), types.ErrEcosystemBarred)
		require.NotContains(t, eventAttrs(ctx, types.EventTypeRepaySlash)[0], "bar_change")
	})

	t.Run("a debt whose cost basis is 0 is cleared without a transfer", func(t *testing.T) {
		k, ms, ctx, m, id := setup(t)
		setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, UnrepaidSlash: dec("0.000000000000000001"), SlashCount: 1})
		_, err := ms.RepaySlash(ctx, &types.MsgRepaySlash{Corporation: corp, Signer: delegate})
		require.NoError(t, err)
		require.True(t, getTD(t, k, ctx, id).UnrepaidSlash.IsZero())
		require.Empty(t, m.Bank.Sends)
		require.Empty(t, m.Delegation.DebitCalls)
		require.Empty(t, m.Delegation.DelegateSpendCalls)
		ev := eventAttrs(ctx, types.EventTypeRepaySlash)[0]
		require.NotContains(t, ev, "repay_amount")
		require.NotContains(t, ev, "funding_account")
	})

	other := sdk.AccAddress("other_corporation_policy_address").String()
	for _, tc := range []struct {
		name  string
		msg   *types.MsgRepaySlash
		edit  func(t *testing.T, k keeper.Keeper, ctx sdk.Context, m *keepertest.TDMocks, id uint64)
		error error
	}{
		{
			name: "unregistered corporation",
			msg:  &types.MsgRepaySlash{Corporation: corp, Signer: corp},
			edit: func(t *testing.T, _ keeper.Keeper, _ sdk.Context, m *keepertest.TDMocks, _ uint64) {
				m.Corporation.Unregistered[corp] = true
			},
			error: cotypes.ErrCorporationNotRegistered,
		},
		{
			name: "delegate without authorization",
			msg:  &types.MsgRepaySlash{Corporation: corp, Signer: delegate},
			edit: func(t *testing.T, k keeper.Keeper, ctx sdk.Context, m *keepertest.TDMocks, id uint64) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, UnrepaidSlash: dec("1"), UnrepaidFiat: dec("1"), SlashCount: 1})
				m.Delegation.DelegateAuthErr = errors.New("not authorized")
			},
		},
		{
			name: "no network debt",
			msg:  &types.MsgRepaySlash{Corporation: corp, Signer: corp},
			edit: func(t *testing.T, k keeper.Keeper, ctx sdk.Context, _ *keepertest.TDMocks, id uint64) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, Excluded: true})
			},
			error: types.ErrNoDebt,
		},
		{
			name:  "no participation trust deposit",
			msg:   &types.MsgRepaySlash{Corporation: corp, Signer: corp, VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER},
			error: types.ErrParticipationTrustDepositNotFound,
		},
		{
			name: "participation without debt",
			msg:  &types.MsgRepaySlash{Corporation: corp, Signer: corp, VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER},
			edit: func(t *testing.T, k keeper.Keeper, ctx sdk.Context, _ *keepertest.TDMocks, id uint64) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, Tu: dec("1"), FiatCost: dec("1")})
				setDeposit(t, k, ctx, types.ParticipationTrustDeposit{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER, Tu: dec("1"), FiatCost: dec("1")})
			},
			error: types.ErrNoDebt,
		},
		{
			name: "participation of another corporation",
			msg:  &types.MsgRepaySlash{Corporation: other, Signer: other, VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER},
			edit: func(t *testing.T, k keeper.Keeper, ctx sdk.Context, _ *keepertest.TDMocks, _ uint64) {
				setDeposit(t, k, ctx, types.ParticipationTrustDeposit{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER, UnrepaidSlash: dec("1"), UnrepaidFiat: dec("1"), SlashCount: 1})
			},
			error: types.ErrParticipationOfAnotherCorporation,
		},
		{
			name: "exchange rate unavailable",
			msg:  &types.MsgRepaySlash{Corporation: corp, Signer: corp},
			edit: func(t *testing.T, k keeper.Keeper, ctx sdk.Context, m *keepertest.TDMocks, id uint64) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, UnrepaidSlash: dec("1"), UnrepaidFiat: dec("1"), SlashCount: 1})
				m.ExchangeRate.Err = errors.New("rate disabled")
			},
		},
		{
			name: "no funding account can pay",
			msg:  &types.MsgRepaySlash{Corporation: corp, Signer: corp},
			edit: func(t *testing.T, k keeper.Keeper, ctx sdk.Context, m *keepertest.TDMocks, id uint64) {
				setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, UnrepaidSlash: dec("1"), UnrepaidFiat: dec("1"), SlashCount: 1})
				m.Delegation.DebitErr = errors.New("neither the active sponsor nor the corporation can pay")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, ms, ctx, m, id := setup(t)
			if tc.edit != nil {
				tc.edit(t, k, ctx, m, id)
			}
			_, err := ms.RepaySlash(ctx, tc.msg)
			require.Error(t, err)
			if tc.error != nil {
				require.ErrorIs(t, err, tc.error)
			}
			require.Empty(t, m.Bank.Sends)
			require.Empty(t, eventAttrs(ctx, types.EventTypeRepaySlash))
		})
	}

	t.Run("a delegate refusal keeps the delegation module's code", func(t *testing.T) {
		k, ms, ctx, m, id := setup(t)
		setTD(t, k, ctx, types.TrustDeposit{CorporationId: id, UnrepaidSlash: dec("1"), UnrepaidFiat: dec("1"), SlashCount: 1})
		m.Delegation.DelegateAuthErr = detypes.ErrAuthzNotFound
		_, err := ms.RepaySlash(ctx, &types.MsgRepaySlash{Corporation: corp, Signer: delegate})
		codespace, code, _ := errorsmod.ABCIInfo(err, false)
		require.Equal(t, detypes.ModuleName, codespace)
		require.Equal(t, detypes.ErrAuthzNotFound.ABCICode(), code)
		require.ErrorContains(t, err, "authorization check failed")
	})

	t.Run("participation fields are all present or all absent", func(t *testing.T) {
		require.ErrorIs(t, (&types.MsgRepaySlash{Corporation: corp, Signer: corp, VsId: testVsID}).ValidateBasic(), types.ErrInvalidParticipation)
		require.ErrorIs(t, (&types.MsgRepaySlash{Corporation: corp, Signer: corp, VsId: testVsID, SchemaId: testSchemaID, Role: 7}).ValidateBasic(), types.ErrInvalidParticipation)
		require.NoError(t, (&types.MsgRepaySlash{Corporation: corp, Signer: corp}).ValidateBasic())
	})
}

func TestMsgSetCorporationExclusion(t *testing.T) {
	k, ms, goCtx, m := setupMsgServer(t)
	ctx := events.WithProposal(sdk.UnwrapSDKContext(goCtx))
	set := func(id uint64, excluded bool) error {
		_, err := ms.SetCorporationExclusion(ctx, &types.MsgSetCorporationExclusion{Signer: k.GetAuthority(), CorporationId: id, Excluded: excluded})
		return err
	}

	require.ErrorIs(t, set(3, false), types.ErrNoChange, "nothing to lift without a trust deposit")
	require.NoError(t, set(3, true))
	td := getTD(t, k, ctx, 3)
	require.True(t, td.Excluded)
	require.True(t, td.Tu.IsZero())
	require.ErrorIs(t, set(3, true), types.ErrNoChange)
	ev := eventAttrs(ctx, types.EventTypeSetCorporationExclusion)
	require.Len(t, ev, 1)
	require.Equal(t, "3", ev[0]["corporation_id"])
	require.Equal(t, "true", ev[0]["excluded"])
	require.Contains(t, ev[0], "msg")

	require.NoError(t, set(3, false))
	require.False(t, getTD(t, k, ctx, 3).Excluded)

	m.Corporation.Missing = map[uint64]bool{0: true, 4: true}
	require.ErrorIs(t, set(4, true), types.ErrCorporationNotFound)
	require.ErrorIs(t, set(0, true), types.ErrCorporationNotFound)
	msg := &types.MsgSetCorporationExclusion{Signer: sdk.AccAddress("not_the_council_____").String(), CorporationId: 0, Excluded: true}
	require.NoError(t, msg.ValidateBasic(), "the signer is checked first, in the handler")
	_, err := ms.SetCorporationExclusion(ctx, msg)
	require.ErrorIs(t, err, types.ErrInvalidSigner)

	msg.Signer = strings.ToUpper(k.GetAuthority())
	_, err = ms.SetCorporationExclusion(ctx, msg)
	require.ErrorIs(t, err, types.ErrCorporationNotFound, "the council account in upper case is the council")

	direct := sdk.UnwrapSDKContext(goCtx)
	_, err = ms.SetCorporationExclusion(direct, &types.MsgSetCorporationExclusion{Signer: k.GetAuthority(), CorporationId: 3, Excluded: true})
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, direct, types.EventTypeSetCorporationExclusion, nil)
}

func TestQueries(t *testing.T) {
	k, ctx, _ := setupLedger(t)
	_, _, err := k.MintTrustUnits(ctx, testParticipation, sdk.AccAddress("payer_______________"), math.NewInt(50))
	require.NoError(t, err)

	td, err := k.GetTrustDeposit(ctx, &types.QueryGetTrustDepositRequest{CorporationId: testCorpID})
	require.NoError(t, err)
	require.Equal(t, testCorpID, td.TrustDeposit.CorporationId)
	require.Equal(t, dec("0.5"), td.TrustDeposit.Tu)
	require.Equal(t, types.DefaultTuPegValueGenesis, td.TuPegValue)
	_, err = k.GetTrustDeposit(ctx, &types.QueryGetTrustDepositRequest{CorporationId: 2})
	require.ErrorContains(t, err, "NotFound")

	d, err := k.GetParticipationTrustDeposit(ctx, &types.QueryGetParticipationTrustDepositRequest{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_ISSUER})
	require.NoError(t, err)
	require.Equal(t, testParticipation, d.ParticipationTrustDeposit.Participation())
	require.Equal(t, dec("50"), d.ParticipationTrustDeposit.FiatCost)
	_, err = k.GetParticipationTrustDeposit(ctx, &types.QueryGetParticipationTrustDepositRequest{VsId: testVsID, SchemaId: testSchemaID})
	require.ErrorContains(t, err, "InvalidArgument")
	_, err = k.GetParticipationTrustDeposit(ctx, &types.QueryGetParticipationTrustDepositRequest{VsId: testVsID, SchemaId: testSchemaID, Role: types.AccreditationRole_HOLDER})
	require.ErrorContains(t, err, "NotFound")

	_, err = k.GetEcosystemBar(ctx, &types.QueryGetEcosystemBarRequest{EcosystemId: testEcosystemID, CorporationId: testCorpID})
	require.ErrorContains(t, err, "NotFound")
	_, err = k.SetParticipationExclusion(ctx, testParticipation, true)
	require.NoError(t, err)
	bar, err := k.GetEcosystemBar(ctx, &types.QueryGetEcosystemBarRequest{EcosystemId: testEcosystemID, CorporationId: testCorpID})
	require.NoError(t, err)
	require.Equal(t, types.EcosystemBar{EcosystemId: testEcosystemID, CorporationId: testCorpID, Participations: []types.Participation{testParticipation}}, bar.EcosystemBar)
}
