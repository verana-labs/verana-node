package types_test

import (
	"testing"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/di/types"
)

func TestRegisterLegacyAminoCodec(t *testing.T) {
	cdc := codec.NewLegacyAmino()
	types.RegisterLegacyAminoCodec(cdc)
	for name, msg := range map[string]sdk.Msg{
		"verana/x/di/MsgStoreDigest":  &types.MsgStoreDigest{},
		"verana/x/di/MsgRevokeDigest": &types.MsgRevokeDigest{},
		"verana/x/di/MsgUpdateParams": &types.MsgUpdateParams{},
	} {
		bz, err := cdc.MarshalJSON(msg)
		require.NoError(t, err)
		require.Contains(t, string(bz), `"type":"`+name+`"`)
	}
}
