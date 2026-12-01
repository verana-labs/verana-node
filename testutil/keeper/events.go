package keeper

import (
	"context"
	"testing"

	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/events"
)

// RequireEventMsg checks that the last event of eventType carries the proto JSON
// of msg in "msg", or carries no "msg" when msg is nil.
func RequireEventMsg(t testing.TB, ctx context.Context, eventType string, msg proto.Message) {
	t.Helper()
	evs := sdk.UnwrapSDKContext(ctx).EventManager().Events()
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Type != eventType {
			continue
		}
		got, found := evs[i].GetAttribute(events.AttrMsg)
		if msg == nil {
			require.False(t, found, "%s carries msg", eventType)
			return
		}
		require.True(t, found, "%s carries no msg", eventType)
		want, err := codec.NewProtoCodec(codectypes.NewInterfaceRegistry()).MarshalJSON(msg)
		require.NoError(t, err)
		require.Equal(t, string(want), got.Value)
		return
	}
	t.Fatalf("no %s event", eventType)
}
