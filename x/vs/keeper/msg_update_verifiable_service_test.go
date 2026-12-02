package keeper_test

import (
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
	gs.NextVerifiableServiceId = 2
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
