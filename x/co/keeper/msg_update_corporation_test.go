package keeper_test

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/co/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// updateFixture creates corporation 1 (entry 1) and gives it a second entry 2;
// entry 3 belongs to corporation 9.
func updateFixture(t *testing.T, del *mockDelegation) (keeper.Keeper, sdk.Context, types.MsgServer) {
	t.Helper()
	vs := keepertest.NewVerifiableServiceFake()
	k, ctx := keepertest.CoKeeperWithVS(t, del, &mockGroup{policy: tkPolicy}, &mockGF{}, vs)
	ms := keeper.NewMsgServerImpl(k)
	_, err := ms.CreateCorporation(ctx, validCreateMsg(t))
	require.NoError(t, err)
	vs.Owners[2], vs.Owners[3] = 1, 9
	return k, ctx.WithEventManager(sdk.NewEventManager()), ms
}

func TestUpdateCorporation_DelegatePath(t *testing.T) {
	del := &mockDelegation{}
	k, ctx, ms := updateFixture(t, del)

	_, err := ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{Corporation: tkPolicy, Signer: tkOp, VsId: 2})
	require.NoError(t, err)
	require.Equal(t, 1, del.calls)
	require.Equal(t, uint64(1), del.gotCorpID)
	require.Equal(t, detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION, del.gotMsgType)

	co, err := k.GetCorporation(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, uint64(2), co.VsId)
	require.Equal(t, map[string]string{"module": types.ModuleName, "corporation_id": "1", "former_vs_id": "1", "vs_id": "2"},
		eventAttrs(ctx, types.EventTypeUpdateCorporation))
}

func TestUpdateCorporation_GroupPath(t *testing.T) {
	del := &mockDelegation{}
	_, ctx, ms := updateFixture(t, del)

	_, err := ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{Corporation: tkPolicy, Signer: tkPolicy, VsId: 2})
	require.NoError(t, err)
	require.Zero(t, del.calls, "the group path needs no delegate authorization")
	require.Contains(t, eventAttrs(ctx, types.EventTypeUpdateCorporation)["msg"], `"vs_id":"2"`)
}

func TestUpdateCorporation_SameEntryIsNoOp(t *testing.T) {
	_, ctx, ms := updateFixture(t, &mockDelegation{})
	_, err := ms.UpdateCorporation(ctx, &types.MsgUpdateCorporation{Corporation: tkPolicy, Signer: tkPolicy, VsId: 1})
	require.NoError(t, err)
	require.Empty(t, eventAttrs(ctx, types.EventTypeUpdateCorporation))
}

func TestUpdateCorporation_Refused(t *testing.T) {
	tests := []struct {
		name    string
		msg     types.MsgUpdateCorporation
		del     mockDelegation
		wantErr error
	}{
		{"unregistered corporation", types.MsgUpdateCorporation{Corporation: tkCorp, Signer: tkCorp, VsId: 2}, mockDelegation{}, types.ErrCorporationNotRegistered},
		{"delegate without authorization", types.MsgUpdateCorporation{Corporation: tkPolicy, Signer: tkOp, VsId: 2}, mockDelegation{err: errAuthDenied}, errAuthDenied},
		{"unknown entry", types.MsgUpdateCorporation{Corporation: tkPolicy, Signer: tkPolicy, VsId: 4}, mockDelegation{}, vstypes.ErrVerifiableServiceNotFound},
		{"entry of another corporation", types.MsgUpdateCorporation{Corporation: tkPolicy, Signer: tkPolicy, VsId: 3}, mockDelegation{}, types.ErrVerifiableServiceNotOwned},
		{"no vs_id", types.MsgUpdateCorporation{Corporation: tkPolicy, Signer: tkPolicy}, mockDelegation{}, types.ErrInvalidVsID},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			k, ctx, ms := updateFixture(t, &tc.del)
			_, err := ms.UpdateCorporation(ctx, &tc.msg)
			require.ErrorIs(t, err, tc.wantErr)
			co, err := k.GetCorporation(ctx, 1)
			require.NoError(t, err)
			require.Equal(t, uint64(1), co.VsId)
		})
	}
}
