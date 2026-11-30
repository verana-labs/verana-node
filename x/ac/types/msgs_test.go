package types_test

import (
	"testing"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

var (
	corpAddr   = sdk.AccAddress("corporation_________").String()
	signerAddr = sdk.AccAddress("signer______________").String()
)

func TestMsgStartOnboarding_ValidateBasic(t *testing.T) {
	rate := func(s string) *math.LegacyDec { d := math.LegacyMustNewDecFromStr(s); return &d }
	valid := func() *types.MsgStartOnboarding {
		return &types.MsgStartOnboarding{
			Corporation: corpAddr, Signer: signerAddr, Role: tdtypes.AccreditationRole_ISSUER,
			ValidatorAccreditationId: 1, VsId: 2, VuaRewardRate: rate("0.05"),
		}
	}
	require.NoError(t, valid().ValidateBasic())
	for _, tc := range []struct {
		name   string
		mutate func(m *types.MsgStartOnboarding)
		err    error
	}{
		{"bad corporation", func(m *types.MsgStartOnboarding) { m.Corporation = "x" }, sdkerrors.ErrInvalidAddress},
		{"bad signer", func(m *types.MsgStartOnboarding) { m.Signer = "x" }, sdkerrors.ErrInvalidAddress},
		{"ecosystem role", func(m *types.MsgStartOnboarding) { m.Role = tdtypes.AccreditationRole_ECOSYSTEM }, types.ErrInvalidOnboarding},
		{"no validator", func(m *types.MsgStartOnboarding) { m.ValidatorAccreditationId = 0 }, types.ErrInvalidOnboarding},
		{"no service entry", func(m *types.MsgStartOnboarding) { m.VsId = 0 }, types.ErrInvalidOnboarding},
		{"reward rate on a verifier", func(m *types.MsgStartOnboarding) { m.Role = tdtypes.AccreditationRole_VERIFIER }, types.ErrInvalidOnboarding},
		{"negative reward rate", func(m *types.MsgStartOnboarding) { m.VuaRewardRate = rate("-0.01") }, types.ErrInvalidOnboarding},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := valid()
			tc.mutate(m)
			require.ErrorIs(t, m.ValidateBasic(), tc.err)
		})
	}
}

func TestMsgValidateOnboarding_ValidateBasic(t *testing.T) {
	valid := func() *types.MsgValidateOnboarding {
		return &types.MsgValidateOnboarding{
			Corporation: corpAddr, Signer: signerAddr, Id: 1,
			IssuanceFeeDiscount: math.LegacyOneDec(), VerificationFeeDiscount: math.LegacyZeroDec(),
		}
	}
	require.NoError(t, valid().ValidateBasic())
	for _, tc := range []struct {
		name   string
		mutate func(m *types.MsgValidateOnboarding)
	}{
		{"no id", func(m *types.MsgValidateOnboarding) { m.Id = 0 }},
		{"issuance discount above 1", func(m *types.MsgValidateOnboarding) {
			m.IssuanceFeeDiscount = math.LegacyMustNewDecFromStr("1.000000000000000001")
		}},
		{"negative verification discount", func(m *types.MsgValidateOnboarding) {
			m.VerificationFeeDiscount = math.LegacyMustNewDecFromStr("-0.1")
		}},
		{"missing discount", func(m *types.MsgValidateOnboarding) { m.VerificationFeeDiscount = math.LegacyDec{} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := valid()
			tc.mutate(m)
			require.ErrorIs(t, m.ValidateBasic(), types.ErrInvalidOnboarding)
		})
	}
}

func TestMsgRenewAndWithdrawOnboarding_ValidateBasic(t *testing.T) {
	require.NoError(t, (&types.MsgRenewOnboarding{Corporation: corpAddr, Signer: signerAddr, Id: 1}).ValidateBasic())
	require.ErrorIs(t, (&types.MsgRenewOnboarding{Corporation: corpAddr, Signer: signerAddr}).ValidateBasic(), types.ErrInvalidOnboarding)
	require.ErrorIs(t, (&types.MsgRenewOnboarding{Corporation: corpAddr, Signer: "x", Id: 1}).ValidateBasic(), sdkerrors.ErrInvalidAddress)
	require.NoError(t, (&types.MsgWithdrawOnboardingRequest{Corporation: corpAddr, Signer: signerAddr, Id: 1}).ValidateBasic())
	require.ErrorIs(t, (&types.MsgWithdrawOnboardingRequest{Corporation: corpAddr, Signer: signerAddr}).ValidateBasic(), types.ErrInvalidOnboarding)
	require.ErrorIs(t, (&types.MsgWithdrawOnboardingRequest{Corporation: "x", Signer: signerAddr, Id: 1}).ValidateBasic(), sdkerrors.ErrInvalidAddress)
}
