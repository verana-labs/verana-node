package app

import (
	"fmt"
	"testing"
	"time"

	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	authzkeeper "github.com/cosmos/cosmos-sdk/x/authz/keeper"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/stretchr/testify/require"
)

// authzStore returns the x/authz store of the committed state, key by key.
func (e *feeGranterEnv) authzStore(ctx sdk.Context) map[string][]byte {
	kv := map[string][]byte{}
	it := ctx.KVStore(e.app.GetKey(authzkeeper.StoreKey)).Iterator(nil, nil)
	defer it.Close()
	for ; it.Valid(); it.Next() {
		kv[string(it.Key())] = it.Value()
	}
	return kv
}

// grantQueueLen counts the grant queue entries of the committed state.
func (e *feeGranterEnv) grantQueueLen() int {
	n := 0
	it := storetypes.KVStorePrefixIterator(e.app.NewContext(true).KVStore(e.app.GetKey(authzkeeper.StoreKey)), authzkeeper.GrantQueuePrefix)
	defer it.Close()
	for ; it.Valid(); it.Next() {
		n++
	}
	return n
}

// Grants sharing one expiration are pruned over several blocks, at most MaxExpiredGrantsPerBlock
// queue entries per block, to the state the uncapped pruning reaches in one; an expired grant
// waiting for its turn is refused on use.
func TestAuthzPrune_CappedPerBlock(t *testing.T) {
	e := newFeeGranterEnv(t)
	send := authz.NewGenericAuthorization(sdk.MsgTypeURL(&banktypes.MsgSend{}))
	expiry, later := e.now.Add(time.Hour), e.now.Add(10*time.Hour)
	bulk := sdk.AccAddress("bulk_granter________")
	const grants = 2*MaxExpiredGrantsPerBlock + 50

	ctx := e.nextBlockCtx()
	for i := 0; i < grants; i++ {
		require.NoError(t, e.app.AuthzKeeper.SaveGrant(ctx, sdk.AccAddress(fmt.Sprintf("grantee_%012d", i)), bulk, send, &expiry))
	}
	// e.other's queue entry sorts after every bulk one: it waits for the third pruning block.
	require.NoError(t, e.app.AuthzKeeper.SaveGrant(ctx, e.execAddr(), e.other, send, &expiry))
	require.NoError(t, e.app.AuthzKeeper.SaveGrant(ctx, e.opAddr(), e.other, send, &later))
	require.NoError(t, e.app.AuthzKeeper.SaveGrant(ctx, e.opAddr(), bulk, send, nil))
	e.finalize(t)
	require.Equal(t, grants+2, e.grantQueueLen())

	e.now = expiry.Add(time.Second)
	uncapped, _ := e.app.NewContextLegacy(true, e.nextBlockCtx().BlockHeader()).CacheContext()
	require.NoError(t, e.app.AuthzKeeper.DequeueAndDeleteExpiredGrants(uncapped))
	want := e.authzStore(uncapped)

	e.finalize(t)
	require.Equal(t, grants+2-MaxExpiredGrantsPerBlock, e.grantQueueLen())

	other := e.uvna(e.other)
	exec := authz.NewMsgExec(e.execAddr(), []sdk.Msg{&banktypes.MsgSend{FromAddress: e.other.String(), ToAddress: e.execAddr().String(), Amount: uvnaCoins(1)}})
	res := e.finalize(t, e.signedTxWith(t, e.exec, nil, envGas, uvnaCoins(envFee), &exec))[0]
	require.Equal(t, authz.ErrAuthorizationExpired.ABCICode(), res.Code, res.Log)
	require.Equal(t, other, e.uvna(e.other))
	require.Equal(t, grants+2-2*MaxExpiredGrantsPerBlock, e.grantQueueLen())

	e.finalize(t)
	require.Equal(t, 1, e.grantQueueLen())
	require.Equal(t, want, e.authzStore(e.app.NewContext(true)))
}
