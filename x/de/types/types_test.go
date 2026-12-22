package types_test

import (
	"strings"
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/de/types"
)

func TestIsOwnPolicyAddress(t *testing.T) {
	policy := sdk.AccAddress([]byte("corp_policy_________")).String()
	other := sdk.AccAddress([]byte("delegate____________")).String()

	require.True(t, types.IsOwnPolicyAddress(policy, policy))
	require.True(t, types.IsOwnPolicyAddress(policy, strings.ToUpper(policy)))
	require.False(t, types.IsOwnPolicyAddress(policy, other))
	require.False(t, types.IsOwnPolicyAddress(policy, ""))
	require.False(t, types.IsOwnPolicyAddress(policy, "not-an-address"))
	require.False(t, types.IsOwnPolicyAddress("", ""))
}

func TestMsgGrantDelegateAuthorization_ValidateBasicMsgTypes(t *testing.T) {
	corp := sdk.AccAddress([]byte("corp_policy_________")).String()
	op := sdk.AccAddress([]byte("delegate____________")).String()
	for _, tc := range []struct {
		name string
		mts  []types.MsgType
		ok   bool
	}{
		{"delegable", []types.MsgType{types.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, types.MsgType_MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION}, true},
		{"empty", nil, false},
		{"issuance", []types.MsgType{types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE}, false},
		{"presentation", []types.MsgType{types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION}, false},
		{"cgf acceptance", []types.MsgType{types.MsgType_MSG_TYPE_ACCEPT_CORPORATION_GOVERNANCE_FRAMEWORK}, false},
		{"unspecified", []types.MsgType{types.MsgType_MSG_TYPE_UNSPECIFIED}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := &types.MsgGrantDelegateAuthorization{Corporation: corp, Signer: corp, Grantee: op, MsgTypes: tc.mts}
			err := msg.ValidateBasic()
			if tc.ok {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, types.ErrInvalidMsgType)
			}
		})
	}
}

func TestMsgGrantDelegateAuthorization_ValidateBasicLimits(t *testing.T) {
	corp := sdk.AccAddress([]byte("corp_policy_________")).String()
	op := sdk.AccAddress([]byte("delegate____________")).String()
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
	zero := sdk.Coins{sdk.NewInt64Coin("uvna", 0)}
	exp := time.Now().Add(time.Hour)
	day, none, half := 24*time.Hour, time.Duration(0), 1500*time.Millisecond
	for _, tc := range []struct {
		name string
		edit func(*types.MsgGrantDelegateAuthorization)
		err  error
	}{
		{"no limits", func(*types.MsgGrantDelegateAuthorization) {}, nil},
		{"authz limit", func(m *types.MsgGrantDelegateAuthorization) { m.AuthzSpendLimit = limit }, nil},
		{"authz limit zero", func(m *types.MsgGrantDelegateAuthorization) { m.AuthzSpendLimit = zero }, types.ErrInvalidSpendLimit},
		{"authz cycle", func(m *types.MsgGrantDelegateAuthorization) {
			m.AuthzSpendLimit, m.AuthzSpendLimitPeriod, m.Expiration = limit, &day, &exp
		}, nil},
		{"authz period zero", func(m *types.MsgGrantDelegateAuthorization) {
			m.AuthzSpendLimit, m.AuthzSpendLimitPeriod, m.Expiration = limit, &none, &exp
		}, sdkerrors.ErrInvalidRequest},
		{"authz period without expiration", func(m *types.MsgGrantDelegateAuthorization) {
			m.AuthzSpendLimit, m.AuthzSpendLimitPeriod = limit, &day
		}, sdkerrors.ErrInvalidRequest},
		{"authz period alone without expiration", func(m *types.MsgGrantDelegateAuthorization) { m.AuthzSpendLimitPeriod = &day }, sdkerrors.ErrInvalidRequest},
		{"authz period sub-second", func(m *types.MsgGrantDelegateAuthorization) {
			m.AuthzSpendLimit, m.AuthzSpendLimitPeriod, m.Expiration = limit, &half, &exp
		}, sdkerrors.ErrInvalidRequest},
		{"feegrant limit", func(m *types.MsgGrantDelegateAuthorization) { m.FeegrantSpendLimit = limit }, nil},
		{"feegrant limit zero", func(m *types.MsgGrantDelegateAuthorization) { m.FeegrantSpendLimit = zero }, types.ErrInvalidSpendLimit},
		{"feegrant cycle", func(m *types.MsgGrantDelegateAuthorization) {
			m.AuthzSpendLimit, m.AuthzSpendLimitPeriod, m.Expiration = limit, &day, &exp
			m.FeegrantSpendLimit, m.FeegrantSpendLimitPeriod = limit, &day
		}, nil},
		{"feegrant period zero", func(m *types.MsgGrantDelegateAuthorization) {
			m.AuthzSpendLimit, m.AuthzSpendLimitPeriod, m.Expiration = limit, &day, &exp
			m.FeegrantSpendLimit, m.FeegrantSpendLimitPeriod = limit, &none
		}, sdkerrors.ErrInvalidRequest},
		{"feegrant period sub-second", func(m *types.MsgGrantDelegateAuthorization) {
			m.AuthzSpendLimit, m.AuthzSpendLimitPeriod, m.Expiration = limit, &day, &exp
			m.FeegrantSpendLimit, m.FeegrantSpendLimitPeriod = limit, &half
		}, sdkerrors.ErrInvalidRequest},
		{"feegrant period without expiration", func(m *types.MsgGrantDelegateAuthorization) {
			m.FeegrantSpendLimit, m.FeegrantSpendLimitPeriod = limit, &day
		}, sdkerrors.ErrInvalidRequest},
		{"feegrant period without authz limit", func(m *types.MsgGrantDelegateAuthorization) {
			m.Expiration, m.FeegrantSpendLimit, m.FeegrantSpendLimitPeriod = &exp, limit, &day
		}, sdkerrors.ErrInvalidRequest},
		{"feegrant period without authz period", func(m *types.MsgGrantDelegateAuthorization) {
			m.AuthzSpendLimit, m.Expiration = limit, &exp
			m.FeegrantSpendLimit, m.FeegrantSpendLimitPeriod = limit, &day
		}, sdkerrors.ErrInvalidRequest},
		{"feegrant period with authz period only", func(m *types.MsgGrantDelegateAuthorization) {
			m.AuthzSpendLimitPeriod, m.Expiration = &day, &exp
			m.FeegrantSpendLimit, m.FeegrantSpendLimitPeriod = limit, &day
		}, sdkerrors.ErrInvalidRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := &types.MsgGrantDelegateAuthorization{
				Corporation: corp, Signer: corp, Grantee: op,
				MsgTypes: []types.MsgType{types.MsgType_MSG_TYPE_CREATE_ECOSYSTEM},
			}
			tc.edit(msg)
			err := msg.ValidateBasic()
			if tc.err == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.err)
			}
		})
	}
}

// [MOD-DE-MSG-10-2] the stateless checks of Grant Sponsorship.
func TestMsgGrantSponsorship_ValidateBasic(t *testing.T) {
	signer := sdk.AccAddress([]byte("corp_policy_________")).String()
	exp, period, zero, half := time.Unix(100, 0), time.Hour, time.Duration(0), 1500*time.Millisecond
	uvna := sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))
	invalid := sdk.Coins{sdk.Coin{Denom: "uvna", Amount: sdkmath.ZeroInt()}}
	for _, tc := range []struct {
		name string
		mut  func(*types.MsgGrantSponsorship)
		want error
	}{
		{"valid", nil, nil},
		{"cycling", func(m *types.MsgGrantSponsorship) { m.SpendLimit, m.Period, m.Expiration = uvna, &period, &exp }, nil},
		{"invalid signer", func(m *types.MsgGrantSponsorship) { m.Signer = "not-an-address" }, sdkerrors.ErrInvalidAddress},
		{"no sponsored corporation", func(m *types.MsgGrantSponsorship) { m.SponsoredCorporationId = 0 }, types.ErrInvalidSponsorship},
		{"msg type outside the sponsorship list", func(m *types.MsgGrantSponsorship) {
			m.MsgTypes = []types.MsgType{types.MsgType_MSG_TYPE_ARCHIVE_CREDENTIAL_SCHEMA}
		}, types.ErrInvalidMsgType},
		{"invalid spend limit", func(m *types.MsgGrantSponsorship) { m.SpendLimit = invalid }, types.ErrInvalidSpendLimit},
		{"invalid fee spend limit", func(m *types.MsgGrantSponsorship) { m.FeeSpendLimit = invalid }, types.ErrInvalidSpendLimit},
		{"zero period", func(m *types.MsgGrantSponsorship) { m.SpendLimit, m.Period, m.Expiration = uvna, &zero, &exp }, types.ErrInvalidSponsorship},
		{"sub-second period", func(m *types.MsgGrantSponsorship) { m.SpendLimit, m.Period, m.Expiration = uvna, &half, &exp }, types.ErrInvalidSponsorship},
		{"period without spend limit", func(m *types.MsgGrantSponsorship) { m.Period, m.Expiration = &period, &exp }, types.ErrInvalidSponsorship},
		{"period without expiration", func(m *types.MsgGrantSponsorship) { m.Period, m.SpendLimit = &period, uvna }, types.ErrInvalidSponsorship},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := &types.MsgGrantSponsorship{Signer: signer, SponsoredCorporationId: 2}
			if tc.mut != nil {
				tc.mut(msg)
			}
			err := msg.ValidateBasic()
			if tc.want == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestMsgRevokeSponsorship_ValidateBasic(t *testing.T) {
	corp := sdk.AccAddress([]byte("corp_policy_________")).String()
	for _, tc := range []struct {
		name string
		msg  types.MsgRevokeSponsorship
		want error
	}{
		{"valid", types.MsgRevokeSponsorship{Corporation: corp, Signer: corp, SponsoredCorporationId: 2}, nil},
		{"invalid corporation", types.MsgRevokeSponsorship{Corporation: "x", Signer: corp, SponsoredCorporationId: 2}, sdkerrors.ErrInvalidAddress},
		{"invalid signer", types.MsgRevokeSponsorship{Corporation: corp, SponsoredCorporationId: 2}, sdkerrors.ErrInvalidAddress},
		{"no sponsored corporation", types.MsgRevokeSponsorship{Corporation: corp, Signer: corp}, types.ErrInvalidSponsorship},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.want == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestDelegateAuthorizationMsgs_ValidateBasicAddresses(t *testing.T) {
	addr := sdk.AccAddress([]byte("some_account________")).String()
	for name, msg := range map[string]sdk.HasValidateBasic{
		"grant corporation":  &types.MsgGrantDelegateAuthorization{Corporation: "bad", Signer: addr, Grantee: addr},
		"grant signer":       &types.MsgGrantDelegateAuthorization{Corporation: addr, Signer: "bad", Grantee: addr},
		"grant grantee":      &types.MsgGrantDelegateAuthorization{Corporation: addr, Signer: addr, Grantee: "bad"},
		"revoke corporation": &types.MsgRevokeDelegateAuthorization{Corporation: "bad", Signer: addr, Grantee: addr},
		"revoke signer":      &types.MsgRevokeDelegateAuthorization{Corporation: addr, Signer: "bad", Grantee: addr},
		"revoke grantee":     &types.MsgRevokeDelegateAuthorization{Corporation: addr, Signer: addr, Grantee: "bad"},
	} {
		require.ErrorIs(t, msg.ValidateBasic(), sdkerrors.ErrInvalidAddress, name)
	}
}
