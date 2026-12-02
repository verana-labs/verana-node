package keeper_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/vs/keeper"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestUpdateVerifiableService(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	first, second := addr(3, false), addr(4, false)
	id := f.register(t, 7, vid1, first.String())

	_, err := ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: id, VsAccount: second.String(),
	})
	require.NoError(t, err)
	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, second.String(), vs.VsAccount)
	f.requireIndexed(t, first, id, false)
	f.requireIndexed(t, second, id, true)
	attrs, ok := f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok)
	require.Equal(t, "1", attrs["vs_id"])
	require.Equal(t, second.String(), attrs["vs_account"])
	require.Contains(t, attrs, "msg")

	f.resetEvents()
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id})
	require.NoError(t, err)
	vs, err = f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Empty(t, vs.VsAccount)
	f.requireIndexed(t, second, id, false)
	attrs, ok = f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok)
	require.NotContains(t, attrs, "vs_account")

	// Nothing to change: no write, no event.
	f.resetEvents()
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id})
	require.NoError(t, err)
	_, ok = f.event(types.EventTypeUpdateVerifiableService)
	require.False(t, ok)
}

func TestUpdateVerifiableService_ClearsConfiguration(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	account := addr(3, false)
	period := time.Hour
	gs := types.DefaultGenesis()
	gs.VerifiableServices = []types.VerifiableService{{
		Id: 1, CorporationId: 7, Vid: vid1, VsAccount: account.String(),
		MsgTypes:      []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
		Period:        &period,
		FeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 5)),
		Created:       f.ctx.BlockTime(),
	}}
	end := f.ctx.BlockTime().Add(period)
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
	gs.VsAccountBudgets = []types.VsAccountBudget{{VsId: 1, SpendLimit: limit, RemainingSpend: limit, Expiration: &end}}
	gs.NextVerifiableServiceId = 2
	f.de.allowances[delegateKey{7, account.String()}] = gs.VerifiableServices[0].FeeSpendLimit
	require.NoError(t, f.keeper.InitGenesis(f.ctx, *gs))

	_, err := ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: 1, VsAccount: account.String(),
	})
	require.NoError(t, err)
	vs, err := f.keeper.GetVerifiableService(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, account.String(), vs.VsAccount)
	require.Empty(t, vs.MsgTypes)
	require.Nil(t, vs.Period)
	require.Empty(t, vs.FeeSpendLimit)
	require.Len(t, f.de.revokes, 1)
	require.Equal(t, detypes.VerifiableServiceView{
		Id: 1, CorporationId: 7, VsAccount: account.String(),
		MsgTypes: gs.VerifiableServices[0].MsgTypes, Period: &period, FeeSpendLimit: gs.VerifiableServices[0].FeeSpendLimit,
	}, f.de.revokes[0])
	require.Empty(t, f.de.sets)
}

func TestUpdateVerifiableService_Configuration(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	first, second := addr(3, false), addr(4, false)
	id := f.register(t, 7, vid1, first.String())
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5))
	period := time.Hour
	update := func(account string, mut func(*types.MsgUpdateVerifiableService)) error {
		msg := &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id, VsAccount: account}
		if mut != nil {
			mut(msg)
		}
		_, err := ms.UpdateVerifiableService(f.ctx, msg)
		return err
	}
	configure := func(m *types.MsgUpdateVerifiableService) {
		m.VsAccountMsgTypes, m.VsAccountFeeSpendLimit = digest, fee
		m.VsAccountSpendLimit, m.VsAccountPeriod = sdk.NewCoins(sdk.NewInt64Coin("uvna", 9)), &period
	}

	// Set: MOD-DE-MSG-5 sees the entry as it was, the entry takes the configuration.
	require.NoError(t, update(first.String(), configure))
	require.Len(t, f.de.sets, 1)
	require.Equal(t, uint64(7), f.de.sets[0].corporationID)
	require.Equal(t, detypes.VerifiableServiceView{Id: id, CorporationId: 7, VsAccount: first.String()}, f.de.sets[0].vs)
	require.Equal(t, first.String(), f.de.sets[0].cfg.VsAccount)
	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, digest, vs.MsgTypes)
	require.Equal(t, &period, vs.Period)
	require.Equal(t, fee, vs.FeeSpendLimit)

	// A changed spend limit alone is a change.
	require.NoError(t, update(first.String(), func(m *types.MsgUpdateVerifiableService) {
		configure(m)
		m.VsAccountSpendLimit = sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
	}))
	require.Len(t, f.de.sets, 2)
	f.de.sets = f.de.sets[:1]

	// Changing the account goes through Set with the former configuration.
	require.NoError(t, update(second.String(), configure))
	require.Len(t, f.de.sets, 2)
	require.Equal(t, first.String(), f.de.sets[1].vs.VsAccount)
	require.Equal(t, fee, f.de.sets[1].vs.FeeSpendLimit)
	f.requireIndexed(t, first, id, false)
	f.requireIndexed(t, second, id, true)

	// Without the group, the configuration is revoked and the account kept.
	require.NoError(t, update(second.String(), nil))
	require.Len(t, f.de.revokes, 1)
	require.Equal(t, digest, f.de.revokes[0].MsgTypes)
	vs, err = f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, second.String(), vs.VsAccount)
	require.Empty(t, vs.MsgTypes)

	// A refused Set leaves the entry as it was.
	f.de.setErr = errors.New("refused")
	require.ErrorIs(t, update(second.String(), configure), f.de.setErr)
	vs, err = f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Empty(t, vs.MsgTypes)
}

func TestUpdateVerifiableService_Refused(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	f.corporation(8, 2)
	own := f.register(t, 7, vid1, "")
	theirs := f.register(t, 8, "did:web:other.example", addr(5, false).String())
	delegate := addr(6, false).String()

	_, err := ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: 99})
	require.ErrorIs(t, err, types.ErrVerifiableServiceNotFound)
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: theirs})
	require.ErrorIs(t, err, types.ErrNotOwner)
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: own, VsAccount: addr(5, false).String(),
	})
	require.ErrorIs(t, err, types.ErrInvalidVsAccount)
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: own, VsAccount: corp,
	})
	require.ErrorIs(t, err, types.ErrInvalidVsAccount)
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: delegate, VsId: own})
	require.ErrorIs(t, err, errNotAuthorized)

	// A VS operator of the corporation cannot become its VS account; one of another corporation can.
	operator := addr(4, false)
	f.de.operators[delegateKey{7, operator.String()}] = true
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: own, VsAccount: operator.String()})
	require.ErrorIs(t, err, types.ErrInvalidVsAccount)
	f.de.operators = map[delegateKey]bool{{8, operator.String()}: true}
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: own, VsAccount: operator.String()})
	require.NoError(t, err)

	f.de.authz[delegateKey{7, delegate}] = true
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: delegate, VsId: own, VsAccount: addr(3, false).String(),
	})
	require.NoError(t, err)
	attrs, _ := f.event(types.EventTypeUpdateVerifiableService)
	require.NotContains(t, attrs, "msg")
}

func TestUpdateVerifiableService_EventCarriesCanonicalVsAccount(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	id := f.register(t, 7, vid1, "")
	account := addr(3, false).String()

	_, err := ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: id, VsAccount: strings.ToUpper(account),
	})
	require.NoError(t, err)
	attrs, ok := f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok)
	require.Equal(t, account, attrs["vs_account"])
}

func (f *fixture) requireIndexed(t *testing.T, account sdk.AccAddress, id uint64, want bool) {
	t.Helper()
	has, err := f.keeper.ByVsAccount.Has(f.ctx, collections.Join(account, id))
	require.NoError(t, err)
	require.Equal(t, want, has)
}
