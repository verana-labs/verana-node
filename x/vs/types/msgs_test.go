package types_test

import (
	"testing"
	"time"

	errorsmod "cosmossdk.io/errors"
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
	inFlagOrder := sdk.Coins{sdk.NewInt64Coin("uvna", 10), sdk.NewInt64Coin("uatom", 3)}
	twoUvna := sdk.Coins{sdk.NewInt64Coin("uvna", 1), sdk.NewInt64Coin("uvna", 2)}
	zero := time.Duration(0)
	testCases := []struct {
		name string
		mut  func(*types.MsgRegisterVerifiableService)
		err  *errorsmod.Error
		text string
	}{
		{"no group", func(*types.MsgRegisterVerifiableService) {}, nil, ""},
		{"full group", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountSpendLimit, m.VsAccountPeriod, m.VsAccountFeeSpendLimit = digest, uvna(9), &hour, uvna(2)
		}, nil, ""},
		{"limits in the order of repeated flags", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountSpendLimit, m.VsAccountFeeSpendLimit = digest, inFlagOrder, inFlagOrder
		}, nil, ""},
		{"parameter without msg types", func(m *types.MsgRegisterVerifiableService) { m.VsAccountFeeSpendLimit = uvna(2) },
			types.ErrInvalidRequest, "vs_account parameters require vs_account_msg_types"},
		{"msg types without vs_account", func(m *types.MsgRegisterVerifiableService) { m.VsAccount, m.VsAccountMsgTypes = "", digest },
			types.ErrInvalidRequest, "vs_account_msg_types require vs_account"},
		{"msg type not permitted", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION}
		}, detypes.ErrInvalidMsgType, "MSG_TYPE_UPDATE_CORPORATION is not permitted in this list"},
		{"zero fee contribution", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountFeeSpendLimit = digest, uvna(0)
		}, detypes.ErrInvalidVSAccountConfig, "fee_spend_limit: coin 0uvna amount is not positive"},
		{"duplicate denom in the fee contribution", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountFeeSpendLimit = digest, twoUvna
		}, detypes.ErrInvalidVSAccountConfig, "fee_spend_limit: duplicate denomination uvna"},
		{"duplicate denom in the spend limit", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountSpendLimit = digest, twoUvna
		}, detypes.ErrInvalidSpendLimit, "spend_limit: duplicate denomination uvna"},
		{"period without spend limit", func(m *types.MsgRegisterVerifiableService) { m.VsAccountMsgTypes, m.VsAccountPeriod = digest, &hour },
			detypes.ErrInvalidVSAccountConfig, "a period requires a spend_limit"},
		{"zero period", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountSpendLimit, m.VsAccountPeriod = digest, uvna(9), &zero
		}, detypes.ErrInvalidVSAccountConfig, "must be a positive whole number of seconds"},
		{"fractional period", func(m *types.MsgRegisterVerifiableService) {
			m.VsAccountMsgTypes, m.VsAccountSpendLimit, m.VsAccountPeriod = digest, uvna(9), &half
		}, detypes.ErrInvalidVSAccountConfig, "must be a positive whole number of seconds"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m := &types.MsgRegisterVerifiableService{Corporation: acc, Signer: acc, Vid: "did:web:a.example", VsAccount: acc}
			tc.mut(m)
			err := m.ValidateBasic()
			if tc.err == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.err)
			require.ErrorContains(t, err, tc.text)
			codespace, code, _ := errorsmod.ABCIInfo(err, false)
			require.Equal(t, tc.err.Codespace(), codespace)
			require.Equal(t, tc.err.ABCICode(), code)
		})
	}
	u := &types.MsgUpdateVerifiableService{Corporation: acc, Signer: acc, VsId: 1, VsAccountFeeSpendLimit: uvna(2)}
	require.Error(t, u.ValidateBasic())
}

// Repeated CLI coin flags keep their order; the configuration sorts them and
// leaves the message as signed.
func TestVsAccountConfig_SortsLimits(t *testing.T) {
	acc := sdk.AccAddress(make([]byte, 20)).String()
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	inFlagOrder := func() sdk.Coins { return sdk.Coins{sdk.NewInt64Coin("uvna", 10), sdk.NewInt64Coin("uatom", 3)} }
	sorted := sdk.NewCoins(inFlagOrder()...)

	r := &types.MsgRegisterVerifiableService{VsAccount: acc, VsAccountMsgTypes: digest, VsAccountSpendLimit: inFlagOrder(), VsAccountFeeSpendLimit: inFlagOrder()}
	u := &types.MsgUpdateVerifiableService{VsAccount: acc, VsAccountMsgTypes: digest, VsAccountSpendLimit: inFlagOrder(), VsAccountFeeSpendLimit: inFlagOrder()}
	for _, cfg := range []detypes.VSAccountConfig{r.VsAccountConfig(), u.VsAccountConfig()} {
		require.Equal(t, sorted, cfg.SpendLimit)
		require.Equal(t, sorted, cfg.FeeSpendLimit)
	}
	require.Equal(t, inFlagOrder(), r.VsAccountSpendLimit)
	require.Equal(t, inFlagOrder(), u.VsAccountFeeSpendLimit)
}

func TestMsgUpdateVerifiableService_ValidateBasicReservedVid(t *testing.T) {
	acc := sdk.AccAddress(make([]byte, 20)).String()
	testCases := []struct {
		name string
		mut  func(*types.MsgUpdateVerifiableService)
		err  *errorsmod.Error
	}{
		{"neither", func(*types.MsgUpdateVerifiableService) {}, nil},
		{"reserve", func(m *types.MsgUpdateVerifiableService) { m.ReservedVid = "did:web:a.example" }, nil},
		{"release", func(m *types.MsgUpdateVerifiableService) { m.ReleaseReservedVid = true }, nil},
		{"both", func(m *types.MsgUpdateVerifiableService) {
			m.ReservedVid, m.ReleaseReservedVid = "did:web:a.example", true
		}, types.ErrInvalidRequest},
		{"not a DID", func(m *types.MsgUpdateVerifiableService) { m.ReservedVid = "https://example.com" }, types.ErrInvalidVid},
		{"a DID URL", func(m *types.MsgUpdateVerifiableService) { m.ReservedVid = "did:web:a.example#k" }, types.ErrInvalidVid},
		{"upper-case scheme", func(m *types.MsgUpdateVerifiableService) { m.ReservedVid = "DID:web:a.example" }, types.ErrInvalidVid},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m := &types.MsgUpdateVerifiableService{Corporation: acc, Signer: acc, VsId: 1}
			tc.mut(m)
			err := m.ValidateBasic()
			if tc.err == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.err)
		})
	}
}

func TestMsgUpdateVerifiableService_ValidateBasicClearVsAccount(t *testing.T) {
	acc := sdk.AccAddress(make([]byte, 20)).String()
	coins := sdk.NewCoins(sdk.NewInt64Coin("uvna", 2))
	hour := time.Hour
	for name, mut := range map[string]func(*types.MsgUpdateVerifiableService){
		"alone":      func(*types.MsgUpdateVerifiableService) {},
		"vs_account": func(m *types.MsgUpdateVerifiableService) { m.VsAccount = acc },
		"msg_types": func(m *types.MsgUpdateVerifiableService) {
			m.VsAccountMsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
		},
		"spend_limit":     func(m *types.MsgUpdateVerifiableService) { m.VsAccountSpendLimit = coins },
		"fee_spend_limit": func(m *types.MsgUpdateVerifiableService) { m.VsAccountFeeSpendLimit = coins },
		"period":          func(m *types.MsgUpdateVerifiableService) { m.VsAccountPeriod = &hour },
	} {
		t.Run(name, func(t *testing.T) {
			m := &types.MsgUpdateVerifiableService{Corporation: acc, Signer: acc, VsId: 1, ClearVsAccount: true}
			mut(m)
			if name == "alone" {
				require.NoError(t, m.ValidateBasic())
				return
			}
			require.ErrorContains(t, m.ValidateBasic(), "clear_vs_account is not given with")
		})
	}
}
