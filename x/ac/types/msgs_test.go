package types_test

import (
	"strings"
	"testing"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestMsgsValidateBasic(t *testing.T) {
	addr := sdk.AccAddress("corporation_________").String()
	whole := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fraction := whole.Add(500 * time.Millisecond)
	const uuid = "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d"

	tests := []struct {
		name string
		msg  interface{ ValidateBasic() error }
		ok   bool
	}{
		{"root", &types.MsgCreateRootAccreditation{Corporation: addr, Signer: addr, SchemaId: 1, VsId: 1, EffectiveFrom: &whole}, true},
		{"root without schema", &types.MsgCreateRootAccreditation{Corporation: addr, Signer: addr, VsId: 1}, false},
		{"root without service", &types.MsgCreateRootAccreditation{Corporation: addr, Signer: addr, SchemaId: 1}, false},
		{"root with sub-second effective_from", &types.MsgCreateRootAccreditation{Corporation: addr, Signer: addr, SchemaId: 1, VsId: 1, EffectiveFrom: &fraction}, false},
		{"root with a bad corporation", &types.MsgCreateRootAccreditation{Corporation: "x", Signer: addr, SchemaId: 1, VsId: 1}, false},
		{"revoke with a bad signer", &types.MsgRevokeAccreditation{Corporation: addr, Signer: "x", Id: 1}, false},
		{"set until", &types.MsgSetAccreditationEffectiveUntil{Corporation: addr, Signer: addr, Id: 1, EffectiveUntil: &whole}, true},
		{"set until without a value", &types.MsgSetAccreditationEffectiveUntil{Corporation: addr, Signer: addr, Id: 1}, false},
		{"set until sub-second", &types.MsgSetAccreditationEffectiveUntil{Corporation: addr, Signer: addr, Id: 1, EffectiveUntil: &fraction}, false},
		{"revoke", &types.MsgRevokeAccreditation{Corporation: addr, Signer: addr, Id: 1}, true},
		{"revoke without id", &types.MsgRevokeAccreditation{Corporation: addr, Signer: addr}, false},
		{"self create issuer", &types.MsgSelfCreateAccreditation{Corporation: addr, Signer: addr, Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: 1, VsId: 1, VerificationFees: 3}, true},
		{"self create holder", &types.MsgSelfCreateAccreditation{Corporation: addr, Signer: addr, Role: tdtypes.AccreditationRole_HOLDER, ValidatorAccreditationId: 1, VsId: 1}, false},
		{"self create verifier with fees", &types.MsgSelfCreateAccreditation{Corporation: addr, Signer: addr, Role: tdtypes.AccreditationRole_VERIFIER, ValidatorAccreditationId: 1, VsId: 1, ValidationFees: 1}, false},
		{"self create without validator", &types.MsgSelfCreateAccreditation{Corporation: addr, Signer: addr, Role: tdtypes.AccreditationRole_ISSUER, VsId: 1}, false},
		{"issuance", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, IssuerVsId: 2, CredentialValidUntil: &whole}, true},
		{"issuance with an upper-case exchange id", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: strings.ToUpper(uuid), SchemaId: 1, IssuerVsId: 2}, false},
		{"issuance with a urn exchange id", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: "urn:uuid:" + uuid, SchemaId: 1, IssuerVsId: 2}, false},
		{"issuance without schema", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: uuid, IssuerVsId: 2}, false},
		{"issuance with two issuer references", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, IssuerAccreditationId: 1, IssuerVsId: 2}, false},
		{"issuance without issuer reference", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1}, false},
		{"issuance valid until sub-second", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, IssuerVsId: 2, CredentialValidUntil: &fraction}, false},
		{"issuance with a limit of 0", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, IssuerVsId: 2, MaxTrustFeesSet: true}, true},
		{"issuance with a limit", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, IssuerVsId: 2, MaxTrustFeesSet: true, MaxTrustFees: 7}, true},
		{"issuance with a limit value but no flag", &types.MsgRecordCredentialIssuance{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, IssuerVsId: 2, MaxTrustFees: 7}, false},
		{"presentation", &types.MsgRecordCredentialPresentation{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, VerifierVsId: 3, IssuerAccreditationId: 1}, true},
		{"presentation with a limit of 0", &types.MsgRecordCredentialPresentation{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, VerifierVsId: 3, IssuerAccreditationId: 1, MaxTrustFeesSet: true}, true},
		{"presentation with a limit value but no flag", &types.MsgRecordCredentialPresentation{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, VerifierVsId: 3, IssuerAccreditationId: 1, MaxTrustFees: 7}, false},
		{"presentation without verifier reference", &types.MsgRecordCredentialPresentation{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, IssuerAccreditationId: 1}, false},
		{"presentation with two verifier references", &types.MsgRecordCredentialPresentation{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, VerifierAccreditationId: 4, VerifierVsId: 3, IssuerAccreditationId: 1}, false},
		{"presentation without issuer reference", &types.MsgRecordCredentialPresentation{Corporation: addr, Signer: addr, ExchangeId: uuid, SchemaId: 1, VerifierVsId: 3}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.ok {
				require.NoError(t, err)
			} else {
				require.True(t, errorsmod.IsOf(err, sdkerrors.ErrInvalidRequest, sdkerrors.ErrInvalidAddress), err)
			}
		})
	}
}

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
		{"no validator", func(m *types.MsgStartOnboarding) { m.ValidatorAccreditationId = 0 }, sdkerrors.ErrInvalidRequest},
		{"no service entry", func(m *types.MsgStartOnboarding) { m.VsId = 0 }, sdkerrors.ErrInvalidRequest},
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
		err    error
	}{
		{"no id", func(m *types.MsgValidateOnboarding) { m.Id = 0 }, sdkerrors.ErrInvalidRequest},
		{"issuance discount above 1", func(m *types.MsgValidateOnboarding) {
			m.IssuanceFeeDiscount = math.LegacyMustNewDecFromStr("1.000000000000000001")
		}, types.ErrInvalidOnboarding},
		{"negative verification discount", func(m *types.MsgValidateOnboarding) {
			m.VerificationFeeDiscount = math.LegacyMustNewDecFromStr("-0.1")
		}, types.ErrInvalidOnboarding},
		{"missing discount", func(m *types.MsgValidateOnboarding) { m.VerificationFeeDiscount = math.LegacyDec{} }, types.ErrInvalidOnboarding},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := valid()
			tc.mutate(m)
			require.ErrorIs(t, m.ValidateBasic(), tc.err)
		})
	}
}

// With both discounts out of range the refusal names the first one, every time.
func TestMsgValidateOnboarding_ValidateBasicChecksInOrder(t *testing.T) {
	two := math.LegacyNewDec(2)
	m := &types.MsgValidateOnboarding{Corporation: corpAddr, Signer: signerAddr, Id: 1, IssuanceFeeDiscount: two, VerificationFeeDiscount: two}
	for range 100 {
		require.ErrorContains(t, m.ValidateBasic(), "issuance_fee_discount")
	}
}

func TestMsgValidateOnboarding_WholeSeconds(t *testing.T) {
	until := time.Date(2027, 1, 1, 0, 0, 0, 500, time.UTC)
	m := &types.MsgValidateOnboarding{
		Corporation: corpAddr, Signer: signerAddr, Id: 1, EffectiveUntil: &until,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec(),
	}
	require.ErrorIs(t, m.ValidateBasic(), sdkerrors.ErrInvalidRequest)
}

func TestMsgRenewAndWithdrawOnboarding_ValidateBasic(t *testing.T) {
	require.NoError(t, (&types.MsgRenewOnboarding{Corporation: corpAddr, Signer: signerAddr, Id: 1}).ValidateBasic())
	require.ErrorIs(t, (&types.MsgRenewOnboarding{Corporation: corpAddr, Signer: signerAddr}).ValidateBasic(), sdkerrors.ErrInvalidRequest)
	require.ErrorIs(t, (&types.MsgRenewOnboarding{Corporation: corpAddr, Signer: "x", Id: 1}).ValidateBasic(), sdkerrors.ErrInvalidAddress)
	require.NoError(t, (&types.MsgWithdrawOnboardingRequest{Corporation: corpAddr, Signer: signerAddr, Id: 1}).ValidateBasic())
	require.ErrorIs(t, (&types.MsgWithdrawOnboardingRequest{Corporation: corpAddr, Signer: signerAddr}).ValidateBasic(), sdkerrors.ErrInvalidRequest)
	require.ErrorIs(t, (&types.MsgWithdrawOnboardingRequest{Corporation: "x", Signer: signerAddr, Id: 1}).ValidateBasic(), sdkerrors.ErrInvalidAddress)
}
