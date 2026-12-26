package types_test

import (
	"testing"

	errorsmod "cosmossdk.io/errors"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/de/types"
)

func TestMsgTypeNumbers(t *testing.T) {
	want := map[string]int32{
		"MSG_TYPE_UNSPECIFIED":                                  0,
		"MSG_TYPE_UPDATE_CORPORATION":                           1,
		"MSG_TYPE_CREATE_ECOSYSTEM":                             2,
		"MSG_TYPE_UPDATE_ECOSYSTEM":                             3,
		"MSG_TYPE_ARCHIVE_ECOSYSTEM":                            4,
		"MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT":            5,
		"MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION": 6,
		"MSG_TYPE_CREATE_CREDENTIAL_SCHEMA":                     7,
		"MSG_TYPE_UPDATE_CREDENTIAL_SCHEMA":                     8,
		"MSG_TYPE_ARCHIVE_CREDENTIAL_SCHEMA":                    9,
		"MSG_TYPE_START_ONBOARDING":                             10,
		"MSG_TYPE_RENEW_ONBOARDING":                             11,
		"MSG_TYPE_VALIDATE_ONBOARDING":                          12,
		"MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST":                  13,
		"MSG_TYPE_CREATE_ROOT_ACCREDITATION":                    14,
		"MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL":            15,
		"MSG_TYPE_REVOKE_ACCREDITATION":                         16,
		"MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE":                   17,
		"MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT":            18,
		"MSG_TYPE_SELF_CREATE_ACCREDITATION":                    19,
		"MSG_TYPE_TRIGGER_RESOLVER":                             20,
		"MSG_TYPE_REPAY_SLASH":                                  21,
		"MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION":                 22,
		"MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION":                23,
		"MSG_TYPE_STORE_DIGEST":                                 24,
		"MSG_TYPE_REVOKE_DIGEST":                                25,
		"MSG_TYPE_REGISTER_VERIFIABLE_SERVICE":                  26,
		"MSG_TYPE_UPDATE_VERIFIABLE_SERVICE":                    27,
		"MSG_TYPE_SET_PARTICIPATION_EXCLUSION":                  28,
		"MSG_TYPE_REVOKE_SPONSORSHIP":                           29,
		"MSG_TYPE_ACCEPT_GOVERNANCE_FRAMEWORK_VERSION":          30,
		"MSG_TYPE_ACCEPT_CORPORATION_GOVERNANCE_FRAMEWORK":      31,
		"MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION":               32,
	}
	require.Equal(t, want, types.MsgType_value)
}

func msgTypes(nums ...int32) []types.MsgType {
	out := make([]types.MsgType, len(nums))
	for i, n := range nums {
		out[i] = types.MsgType(n)
	}
	return out
}

func msgTypeRange(from, to int32, except ...int32) []types.MsgType {
	skip := map[int32]bool{}
	for _, n := range except {
		skip[n] = true
	}
	var out []types.MsgType
	for n := from; n <= to; n++ {
		if !skip[n] {
			out = append(out, types.MsgType(n))
		}
	}
	return out
}

func setValues(s types.MsgTypeSet) []types.MsgType {
	var out []types.MsgType
	for n := int32(0); n <= 64; n++ {
		if s[types.MsgType(n)] {
			out = append(out, types.MsgType(n))
		}
	}
	return out
}

func TestMsgTypeSets(t *testing.T) {
	require.Equal(t, msgTypeRange(1, 32, 17, 31, 32), setValues(types.DelegateAuthorizationMsgTypes))
	require.Equal(t, msgTypeRange(1, 32), setValues(types.FeeGrantMsgTypes))
	require.Equal(t, msgTypes(12, 17, 20, 24, 25, 32), setValues(types.VerifiableServiceMsgTypes))
	require.Equal(t, msgTypes(2, 5, 7, 10, 11, 17, 21, 24, 26, 27, 32), setValues(types.SponsorshipMsgTypes))
}

func TestMsgTypeURL(t *testing.T) {
	want := map[types.MsgType][]string{
		types.MsgType_MSG_TYPE_UPDATE_CORPORATION:                           {"/verana.co.v1.MsgUpdateCorporation"},
		types.MsgType_MSG_TYPE_CREATE_ECOSYSTEM:                             {"/verana.ec.v1.MsgCreateEcosystem"},
		types.MsgType_MSG_TYPE_UPDATE_ECOSYSTEM:                             {"/verana.ec.v1.MsgUpdateEcosystem"},
		types.MsgType_MSG_TYPE_ARCHIVE_ECOSYSTEM:                            {"/verana.ec.v1.MsgArchiveEcosystem"},
		types.MsgType_MSG_TYPE_ADD_GOVERNANCE_FRAMEWORK_DOCUMENT:            {"/verana.gf.v1.MsgAddGovernanceFrameworkDocument"},
		types.MsgType_MSG_TYPE_INCREASE_ACTIVE_GOVERNANCE_FRAMEWORK_VERSION: {"/verana.gf.v1.MsgIncreaseActiveGovernanceFrameworkVersion"},
		types.MsgType_MSG_TYPE_CREATE_CREDENTIAL_SCHEMA:                     {"/verana.cs.v1.MsgCreateCredentialSchema"},
		types.MsgType_MSG_TYPE_UPDATE_CREDENTIAL_SCHEMA:                     {"/verana.cs.v1.MsgUpdateCredentialSchema"},
		types.MsgType_MSG_TYPE_ARCHIVE_CREDENTIAL_SCHEMA:                    {"/verana.cs.v1.MsgArchiveCredentialSchema"},
		types.MsgType_MSG_TYPE_START_ONBOARDING:                             {"/verana.ac.v1.MsgStartOnboarding"},
		types.MsgType_MSG_TYPE_RENEW_ONBOARDING:                             {"/verana.ac.v1.MsgRenewOnboarding"},
		types.MsgType_MSG_TYPE_VALIDATE_ONBOARDING:                          {"/verana.ac.v1.MsgValidateOnboarding"},
		types.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST:                  {"/verana.ac.v1.MsgWithdrawOnboardingRequest"},
		types.MsgType_MSG_TYPE_REPAY_SLASH:                                  {"/verana.td.v1.MsgRepaySlash"},
		types.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT:            {"/verana.ac.v1.MsgSlashParticipationTrustDeposit"},
		types.MsgType_MSG_TYPE_TRIGGER_RESOLVER:                             {"/verana.ac.v1.MsgTriggerResolver"},
		types.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION:                  {"/verana.ac.v1.MsgSetParticipationExclusion"},
		types.MsgType_MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION:                 {"/verana.de.v1.MsgGrantDelegateAuthorization"},
		types.MsgType_MSG_TYPE_REVOKE_DELEGATE_AUTHORIZATION:                {"/verana.de.v1.MsgRevokeDelegateAuthorization"},
		types.MsgType_MSG_TYPE_STORE_DIGEST:                                 {"/verana.di.v1.MsgStoreDigest"},
		types.MsgType_MSG_TYPE_REVOKE_DIGEST:                                {"/verana.di.v1.MsgRevokeDigest"},
		types.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE:                  {"/verana.vs.v1.MsgRegisterVerifiableService"},
		types.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE:                    {"/verana.vs.v1.MsgUpdateVerifiableService"},
		types.MsgType_MSG_TYPE_REVOKE_SPONSORSHIP:                           {"/verana.de.v1.MsgRevokeSponsorship"},
		types.MsgType_MSG_TYPE_ACCEPT_GOVERNANCE_FRAMEWORK_VERSION:          {"/verana.gf.v1.MsgAcceptGovernanceFrameworkVersion"},
		types.MsgType_MSG_TYPE_ACCEPT_CORPORATION_GOVERNANCE_FRAMEWORK:      {"/verana.gf.v1.MsgAcceptCorporationGovernanceFramework"},
		types.MsgType_MSG_TYPE_CREATE_ROOT_ACCREDITATION:                    {"/verana.ac.v1.MsgCreateRootAccreditation"},
		types.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL:            {"/verana.ac.v1.MsgSetAccreditationEffectiveUntil"},
		types.MsgType_MSG_TYPE_REVOKE_ACCREDITATION:                         {"/verana.ac.v1.MsgRevokeAccreditation"},
		types.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION:                    {"/verana.ac.v1.MsgSelfCreateAccreditation"},
		types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE:                   {"/verana.ac.v1.MsgRecordCredentialIssuance"},
		types.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION:               {"/verana.ac.v1.MsgRecordCredentialPresentation"},
	}
	for n := range types.MsgType_name {
		mt := types.MsgType(n)
		require.Equal(t, want[mt], mt.URLs(), mt.String())
	}
	require.Empty(t, types.MsgType(33).URLs())
}

func TestMsgTypeURLs(t *testing.T) {
	urls, err := types.MsgTypeURLs(msgTypes(21, 1, 2, 1))
	require.NoError(t, err)
	require.Equal(t, []string{
		"/verana.td.v1.MsgRepaySlash",
		"/verana.co.v1.MsgUpdateCorporation",
		"/verana.ec.v1.MsgCreateEcosystem",
	}, urls)

	_, err = types.MsgTypeURLs(msgTypes(1, 33))
	requireMsgTypeCode(t, err)
}

// requireMsgTypeCode checks that err reaches the client as the registered msg type error.
func requireMsgTypeCode(t *testing.T, err error) {
	t.Helper()
	require.ErrorIs(t, err, types.ErrInvalidMsgType)
	codespace, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, types.ModuleName, codespace)
	require.Equal(t, types.ErrInvalidMsgType.ABCICode(), code)
}

// Sponsorship lists are matched by value: every permitted value is accepted, with or without a message.
func TestValidatePermittedMsgTypes(t *testing.T) {
	for mt := range types.SponsorshipMsgTypes {
		require.NoError(t, types.ValidatePermittedMsgTypes([]types.MsgType{mt}, types.SponsorshipMsgTypes), mt.String())
	}
	for _, list := range [][]types.MsgType{nil, msgTypes(12)} {
		requireMsgTypeCode(t, types.ValidatePermittedMsgTypes(list, types.SponsorshipMsgTypes))
	}
}

func TestValidateMsgTypes(t *testing.T) {
	cases := []struct {
		name string
		list []types.MsgType
		set  types.MsgTypeSet
		ok   bool
	}{
		{"delegate ok", msgTypes(1, 2, 24), types.DelegateAuthorizationMsgTypes, true},
		{"empty", nil, types.DelegateAuthorizationMsgTypes, false},
		{"unspecified", msgTypes(0), types.FeeGrantMsgTypes, false},
		{"unknown value", msgTypes(33), types.FeeGrantMsgTypes, false},
		{"issuance not delegable", msgTypes(1, 17), types.DelegateAuthorizationMsgTypes, false},
		{"presentation not delegable", msgTypes(32), types.DelegateAuthorizationMsgTypes, false},
		{"cgf acceptance not delegable", msgTypes(31), types.DelegateAuthorizationMsgTypes, false},
		{"fee grant corporation framework", msgTypes(1, 31), types.FeeGrantMsgTypes, true},
		{"vs ok", msgTypes(24), types.VerifiableServiceMsgTypes, true},
		{"vs issuance", msgTypes(17), types.VerifiableServiceMsgTypes, true},
		{"vs other value", msgTypes(10), types.VerifiableServiceMsgTypes, false},
		{"vs presentation", msgTypes(32), types.VerifiableServiceMsgTypes, true},
		{"cgf acceptance in a fee grant", msgTypes(31), types.FeeGrantMsgTypes, true},
		{"gf acceptance delegable", msgTypes(30), types.DelegateAuthorizationMsgTypes, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := types.ValidateMsgTypes(tc.list, tc.set)
			if tc.ok {
				require.NoError(t, err)
			} else {
				requireMsgTypeCode(t, err)
			}
		})
	}
}
