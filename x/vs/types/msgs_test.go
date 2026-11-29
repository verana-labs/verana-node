package types_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestMsgRegisterVerifiableService_ValidateBasicConfiguration(t *testing.T) {
	acc := sdk.AccAddress(make([]byte, 20)).String()
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	uvna := func(n int64) sdk.Coins { return sdk.Coins{sdk.NewInt64Coin("uvna", n)} }
	hour, half := time.Hour, 1500*time.Millisecond
	testCases := []struct {
		name  string
		mut   func(*types.MsgRegisterVerifiableService)
		valid bool
	}{
		{"no group", func(*types.MsgRegisterVerifiableService) {}, true},
		{"full group", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountSpendLimit, m.VsAccountPeriod, m.VsAccountFeeSpendLimit = digest, uvna(9), &hour, uvna(2)
		}, true},
		{"parameter without msg types", func(m *types.MsgRegisterVerifiableService) { m.VsAccountFeeSpendLimit = uvna(2) }, false},
		{"msg types without vs_account", func(m *types.MsgRegisterVerifiableService) { m.VsAccount, m.VsAccountMsgTypes = "", digest }, false},
		{"msg type not permitted", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION}
		}, false},
		{"zero fee contribution", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountFeeSpendLimit = digest, uvna(0)
		}, false},
		{"period without spend limit", func(m *types.MsgRegisterVerifiableService) { m.VsAccountMsgTypes, m.VsAccountPeriod = digest, &hour }, false},
		{"fractional period", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountSpendLimit, m.VsAccountPeriod = digest, uvna(9), &half
		}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m := &types.MsgRegisterVerifiableService{Corporation: acc, Signer: acc, Vid: "did:web:a.example", VsAccount: acc}
			tc.mut(m)
			if tc.valid {
				require.NoError(t, m.ValidateBasic())
			} else {
				require.Error(t, m.ValidateBasic())
			}
		})
	}
	u := &types.MsgUpdateVerifiableService{Corporation: acc, Signer: acc, VsId: 1, VsAccountFeeSpendLimit: uvna(2)}
	require.Error(t, u.ValidateBasic())
}
