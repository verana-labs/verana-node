package types_test

import (
	"testing"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/xr/types"
)

func TestValidateBasic_RegisteredErrors(t *testing.T) {
	account := sdk.AccAddress([]byte("xr_signer___________")).String()
	for name, msg := range map[string]sdk.HasValidateBasic{
		"create signer":    &types.MsgCreateExchangeRate{Signer: "x"},
		"update signer":    &types.MsgUpdateExchangeRate{Signer: "x"},
		"update id":        &types.MsgUpdateExchangeRate{Signer: account, Rate: 1},
		"state signer":     &types.MsgSetExchangeRateState{Signer: "x"},
		"state id":         &types.MsgSetExchangeRateState{Signer: account},
		"grant signer":     &types.MsgGrantExchangeRateAuthorization{Signer: "x"},
		"grant feeder":     &types.MsgGrantExchangeRateAuthorization{Signer: account, Feeder: "x"},
		"grant xr_id":      &types.MsgGrantExchangeRateAuthorization{Signer: account, Feeder: account},
		"grant expiration": &types.MsgGrantExchangeRateAuthorization{Signer: account, Feeder: account, XrId: 1},
		"revoke signer":    &types.MsgRevokeExchangeRateAuthorization{Signer: "x"},
		"revoke feeder":    &types.MsgRevokeExchangeRateAuthorization{Signer: account, Feeder: "x"},
		"revoke xr_id":     &types.MsgRevokeExchangeRateAuthorization{Signer: account, Feeder: account},
	} {
		err := msg.ValidateBasic()
		require.Error(t, err, name)
		codespace, code, _ := errorsmod.ABCIInfo(err, false)
		require.NotEqual(t, errorsmod.UndefinedCodespace, codespace, name)
		require.NotEqual(t, uint32(1), code, name)
	}
}
