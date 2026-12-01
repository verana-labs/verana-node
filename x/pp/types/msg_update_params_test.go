package types_test

import (
	"testing"

	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/pp/types"
)

func TestMsgUpdateParams_ValidateBasic(t *testing.T) {
	authority := authtypes.NewModuleAddress("council").String()

	require.Error(t, (&types.MsgUpdateParams{Authority: "invalid", Params: types.DefaultParams()}).ValidateBasic())
	require.NoError(t, (&types.MsgUpdateParams{Authority: authority, Params: types.DefaultParams()}).ValidateBasic())

	// ranges come after the signer check, in the handler
	p := types.DefaultParams()
	p.AccreditationMaxEntriesPerParticipation = 1
	require.NoError(t, (&types.MsgUpdateParams{Authority: authority, Params: p}).ValidateBasic())
}
