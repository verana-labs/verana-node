package app

import (
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/log/v2"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/server"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	feegrantkeeper "github.com/cosmos/cosmos-sdk/x/feegrant/keeper"
	"github.com/stretchr/testify/require"

	cotypes "github.com/verana-labs/verana-node/x/co/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func feegrantTestApp(t *testing.T) (*App, sdk.Context) {
	t.Helper()
	appOptions := make(simtestutil.AppOptionsMap, 0)
	appOptions[flags.FlagHome] = DefaultNodeHome
	appOptions[server.FlagInvCheckPeriod] = uint(0)
	a, err := New(log.NewNopLogger(), dbm.NewMemDB(), true, appOptions)
	require.NoError(t, err)
	ctx := a.NewContextLegacy(true, cmtproto.Header{Height: 10, Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}).WithIsCheckTx(false)
	require.NoError(t, a.VsKeeper.Params.Set(ctx, vstypes.DefaultParams()))
	require.NoError(t, a.GfKeeper.InitGenesis(ctx, *gftypes.DefaultGenesis()))
	return a, ctx
}

func testAllowances(t *testing.T, now time.Time) map[string]feegrant.FeeAllowanceI {
	t.Helper()
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
	exp := now.Add(time.Hour)
	inner := map[string]feegrant.FeeAllowanceI{
		"periodic":        &feegrant.PeriodicAllowance{Period: 24 * time.Hour, PeriodSpendLimit: limit, PeriodCanSpend: limit, PeriodReset: now.Add(24 * time.Hour)},
		"basic_expiring":  &feegrant.BasicAllowance{SpendLimit: limit, Expiration: &exp},
		"basic_unlimited": &feegrant.BasicAllowance{},
	}
	out := map[string]feegrant.FeeAllowanceI{}
	for name, a := range inner {
		allowed, err := feegrant.NewAllowedMsgAllowance(a, []string{sdk.MsgTypeURL(&ectypes.MsgCreateEcosystem{})})
		require.NoError(t, err)
		out[name] = allowed
	}
	return out
}

func requireRevoked(t *testing.T, ctx sdk.Context, fk feegrantkeeper.Keeper, granter, grantee sdk.AccAddress, allowance feegrant.FeeAllowanceI) {
	t.Helper()
	_, err := fk.GetAllowance(ctx, granter, grantee)
	require.ErrorIs(t, err, collections.ErrNotFound)
	exp, err := allowance.ExpiresAt()
	require.NoError(t, err)
	if exp != nil {
		has, err := fk.FeeAllowanceQueue.Has(ctx, collections.Join3(*exp, grantee, granter))
		require.NoError(t, err)
		require.False(t, has)
	}
}

func TestDeFeegrantAdapter_RevokeSelfGrant(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	p := sdk.AccAddress([]byte("corp_policy_________"))
	adapter := newDeFeegrantAdapter(a.FeeGrantKeeper)

	for name, allowance := range testAllowances(t, ctx.BlockTime()) {
		t.Run(name, func(t *testing.T) {
			c, _ := ctx.CacheContext()
			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(c, p, p, allowance))

			c = c.WithEventManager(sdk.NewEventManager())
			require.NoError(t, adapter.RevokeAllowance(c, p, p))
			requireRevoked(t, c, a.FeeGrantKeeper, p, p, allowance)
			require.Equal(t, sdk.Events{sdk.NewEvent(feegrant.EventTypeRevokeFeeGrant,
				sdk.NewAttribute(feegrant.AttributeKeyGranter, p.String()),
				sdk.NewAttribute(feegrant.AttributeKeyGrantee, p.String()),
			)}, c.EventManager().Events())

			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(c, p, p, allowance))
		})
	}
}

func TestDeFeegrantAdapter_RevokeMatchesMsgServer(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	granter := sdk.AccAddress([]byte("corp_policy_________"))
	grantee := sdk.AccAddress([]byte("delegate____________"))
	adapter := newDeFeegrantAdapter(a.FeeGrantKeeper)
	msgServer := feegrantkeeper.NewMsgServerImpl(a.FeeGrantKeeper)

	for name, allowance := range testAllowances(t, ctx.BlockTime()) {
		t.Run(name, func(t *testing.T) {
			base, _ := ctx.CacheContext()
			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(base, granter, grantee, allowance))

			viaMsg, _ := base.CacheContext()
			viaMsg = viaMsg.WithGasMeter(storetypes.NewInfiniteGasMeter()).WithEventManager(sdk.NewEventManager())
			_, err := msgServer.RevokeAllowance(viaMsg, &feegrant.MsgRevokeAllowance{Granter: granter.String(), Grantee: grantee.String()})
			require.NoError(t, err)

			viaAdapter, _ := base.CacheContext()
			viaAdapter = viaAdapter.WithGasMeter(storetypes.NewInfiniteGasMeter()).WithEventManager(sdk.NewEventManager())
			require.NoError(t, adapter.RevokeAllowance(viaAdapter, granter, grantee))

			require.Equal(t, viaMsg.GasMeter().GasConsumed(), viaAdapter.GasMeter().GasConsumed())
			require.Equal(t, viaMsg.EventManager().Events(), viaAdapter.EventManager().Events())
			requireRevoked(t, viaMsg, a.FeeGrantKeeper, granter, grantee, allowance)
			requireRevoked(t, viaAdapter, a.FeeGrantKeeper, granter, grantee, allowance)
		})
	}
}

func TestDeFeegrantAdapter_RevokeNotFound(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	p := sdk.AccAddress([]byte("corp_policy_________"))
	o := sdk.AccAddress([]byte("delegate____________"))
	adapter := newDeFeegrantAdapter(a.FeeGrantKeeper)

	require.ErrorIs(t, adapter.RevokeAllowance(ctx, p, o), collections.ErrNotFound)
	require.ErrorIs(t, adapter.RevokeAllowance(ctx, p, p), collections.ErrNotFound)
}

type selfGrantEnv struct {
	a   *App
	ctx sdk.Context
	pX  sdk.AccAddress
	des detypes.MsgServer
}

// newSelfGrantEnv registers corporation X (id 2) whose policy address must never
// be its own fee grantee.
func newSelfGrantEnv(t *testing.T) selfGrantEnv {
	t.Helper()
	a, ctx := feegrantTestApp(t)
	e := selfGrantEnv{
		a: a, ctx: ctx,
		pX:  sdk.AccAddress([]byte("policy_corp_X_______")),
		des: dekeeper.NewMsgServerImpl(a.DeKeeper),
	}
	require.NoError(t, a.CoKeeper.Corporation.Set(ctx, 2, cotypes.Corporation{Id: 2, PolicyAddress: e.pX.String(), Did: "did:example:corpx", ActiveVersion: 1, AcceptedNgfVersion: 1}))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, e.pX.String(), 2))
	return e
}

func (e selfGrantEnv) requireNoSelfGrant(t *testing.T, ctx sdk.Context) {
	t.Helper()
	_, err := e.a.FeeGrantKeeper.GetAllowance(ctx, e.pX, e.pX)
	require.ErrorIs(t, err, collections.ErrNotFound)
	has, err := e.a.DeKeeper.FeeGrants.Has(ctx, collections.Join(uint64(2), e.pX.String()))
	require.NoError(t, err)
	require.False(t, has)
}

func TestSelfFeeGrant_DelegateAuthorization(t *testing.T) {
	e := newSelfGrantEnv(t)
	X, de := e.pX.String(), e.a.DeKeeper
	msgTypes := []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}

	// Stored before the handler refused the corporation as its own grantee.
	require.NoError(t, de.DelegateAuthorizations.Set(e.ctx, collections.Join(uint64(2), e.pX), detypes.DelegateAuthorization{MsgTypes: msgTypes}))
	require.NoError(t, de.GrantFeeAllowance(e.ctx, 2, X, msgTypes, nil, sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), nil))
	_, err := e.a.FeeGrantKeeper.GetAllowance(e.ctx, e.pX, e.pX)
	require.NoError(t, err)

	_, err = e.des.GrantDelegateAuthorization(e.ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: X, Signer: X, Grantee: X, MsgTypes: msgTypes})
	require.ErrorIs(t, err, detypes.ErrOwnPolicyAddress)

	_, err = e.des.RevokeDelegateAuthorization(e.ctx, &detypes.MsgRevokeDelegateAuthorization{Corporation: X, Signer: X, Grantee: X})
	require.NoError(t, err)
	e.requireNoSelfGrant(t, e.ctx)
}

// The delegate authorization handler refuses the corporation as its own fee grantee.
func TestSelfFeeGrant_Refused(t *testing.T) {
	e := newSelfGrantEnv(t)
	X := e.pX.String()
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))

	_, err := e.des.GrantDelegateAuthorization(e.ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: X, Signer: X, Grantee: X, MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM},
		FeegrantSpendLimit: limit,
	})
	require.ErrorIs(t, err, detypes.ErrOwnPolicyAddress)

	e.requireNoSelfGrant(t, e.ctx)
}

func TestDeFeegrantAdapter_RevokeExpiredSelfGrant(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	p := sdk.AccAddress([]byte("corp_policy_________"))
	adapter := newDeFeegrantAdapter(a.FeeGrantKeeper)

	for name, revokeAt := range map[string]time.Duration{"at_expiration": 0, "after_expiration": time.Hour} {
		t.Run(name, func(t *testing.T) {
			c, _ := ctx.CacheContext()
			exp := c.BlockTime()
			allowance := &feegrant.BasicAllowance{SpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), Expiration: &exp}
			require.NoError(t, a.FeeGrantKeeper.GrantAllowance(c, p, p, allowance))

			c = c.WithBlockTime(exp.Add(revokeAt))
			require.NoError(t, adapter.RevokeAllowance(c, p, p))
			requireRevoked(t, c, a.FeeGrantKeeper, p, p, allowance)
			require.NoError(t, a.FeeGrantKeeper.RemoveExpiredAllowances(c, 100))
		})
	}
}

// Grant Fee Allowance on the real x/feegrant keeper: grant, expiry and pruning,
// a new grant, and a slot holding an allowance the corporation granted itself.
func TestDeFeeAllowance_SlotOwnership(t *testing.T) {
	a, ctx := feegrantTestApp(t)
	p := sdk.AccAddress([]byte("policy_corp_X_______"))
	g := sdk.AccAddress([]byte("delegate_X__________"))
	m := sdk.AccAddress([]byte("member_X____________"))
	require.NoError(t, a.CoKeeper.Corporation.Set(ctx, 2, cotypes.Corporation{Id: 2, PolicyAddress: p.String(), Did: "did:example:corpx"}))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, p.String(), 2))
	de := a.DeKeeper
	mts := []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))

	exp := ctx.BlockTime().Add(time.Hour)
	require.NoError(t, de.GrantFeeAllowance(ctx, 2, g.String(), mts, &exp, limit, nil))
	_, err := a.FeeGrantKeeper.GetAllowance(ctx, p, g)
	require.NoError(t, err)

	later := ctx.WithBlockTime(exp)
	require.NoError(t, a.FeeGrantKeeper.RemoveExpiredAllowances(later, 200))
	_, err = a.FeeGrantKeeper.GetAllowance(later, p, g)
	require.ErrorIs(t, err, collections.ErrNotFound)
	next := exp.Add(time.Hour)
	require.NoError(t, de.GrantFeeAllowance(later, 2, g.String(), mts, &next, limit, nil))
	got, err := a.FeeGrantKeeper.GetAllowance(later, p, g)
	require.NoError(t, err)
	gotExp, err := got.ExpiresAt()
	require.NoError(t, err)
	require.True(t, gotExp.Equal(next))

	require.NoError(t, a.FeeGrantKeeper.GrantAllowance(later, p, m, &feegrant.BasicAllowance{SpendLimit: limit}))
	err = de.GrantFeeAllowance(later, 2, m.String(), mts, nil, limit, nil)
	require.ErrorIs(t, err, detypes.ErrFeeAllowanceNotOwned)
	require.ErrorContains(t, err, "granter "+p.String()+", grantee "+m.String())
	require.NoError(t, de.RevokeFeeAllowance(later, 2, m.String()))
	own, err := a.FeeGrantKeeper.GetAllowance(later, p, m)
	require.NoError(t, err)
	require.Equal(t, &feegrant.BasicAllowance{SpendLimit: limit}, own)
}
