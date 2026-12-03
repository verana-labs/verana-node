package types_test

import (
	"bytes"
	"testing"
	"time"

	"cosmossdk.io/math"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestRecordRoundTrip(t *testing.T) {
	ac := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	at := func(s int64) *time.Time { return ptr(time.Unix(s, 0).UTC()) }
	quarter := math.LegacyMustNewDecFromStr("0.25")
	digest := bytes.Repeat([]byte{9}, 48)
	a := types.Accreditation{
		Id: 4, SchemaId: 5, Role: tdtypes.AccreditationRole_VERIFIER, VsId: 6, Created: time.Unix(100, 0).UTC(),
		EffectiveFrom: at(200), EffectiveUntil: at(300), OnboardingExp: at(250),
		ValidationFees: 1, IssuanceFees: 2, VerificationFees: 3, OnboardingFees: 4, OnboardingDeposit: 5,
		ValidatorAccreditationId: 2, OnboardingState: types.OnboardingState_VALIDATED,
		OnboardingLastStateChange: time.Unix(150, 0).UTC(),
		OnboardingFundingAccount:  sdk.AccAddress("funding_account_____").String(),
		OnboardingSummaryDigest:   types.DigestSRI("sha384", digest),
		IssuanceFeeDiscount:       quarter, VerificationFeeDiscount: math.LegacyOneDec(), VuaRewardRate: &quarter,
	}
	r, err := a.Record(ac, "sha384")
	require.NoError(t, err)
	require.Equal(t, types.AccreditationRecord{
		SchemaId: 5, Role: tdtypes.AccreditationRole_VERIFIER, VsId: 6, Created: 100,
		EffectiveFrom: 200, EffectiveUntil: 300, OnboardingExp: 250,
		ValidationFees: 1, IssuanceFees: 2, VerificationFees: 3, OnboardingFees: 4, OnboardingDeposit: 5,
		ValidatorAccreditationId: 2, OnboardingState: types.OnboardingState_VALIDATED, OnboardingLastStateChange: 150,
		OnboardingFundingAccount: []byte("funding_account_____"), OnboardingSummaryDigest: digest,
		IssuanceFeeDiscount: 250_000_000_000_000_000, VerificationFeeDiscount: 1_000_000_000_000_000_000,
		VuaRewardRate: &types.Rate{Value: 250_000_000_000_000_000},
	}, r)
	back, err := r.Accreditation(ac, 4, "sha384")
	require.NoError(t, err)
	require.Equal(t, a, back)

	empty := types.AccreditationRecord{Created: 100, OnboardingLastStateChange: 100}
	view, err := empty.Accreditation(ac, 1, "")
	require.NoError(t, err)
	require.Nil(t, view.EffectiveFrom)
	require.Nil(t, view.EffectiveUntil)
	require.Nil(t, view.OnboardingExp)
	require.Nil(t, view.VuaRewardRate, "an absent rate is not a zero rate")
	require.True(t, view.IssuanceFeeDiscount.IsZero())
	require.Empty(t, view.OnboardingFundingAccount)
	require.Empty(t, view.OnboardingSummaryDigest)
}

func TestParseDigestSRI(t *testing.T) {
	sha384, sha512 := types.DigestSRI("sha384", bytes.Repeat([]byte{1}, 48)), types.DigestSRI("sha512", bytes.Repeat([]byte{1}, 64))
	for name, tc := range map[string]struct {
		in, alg string
		size    int
	}{
		"sha384":            {sha384, "sha384", 48},
		"sha512":            {sha512, "sha512", 64},
		"sha512 for sha384": {sha512, "sha384", 0},
		"sha384 for sha512": {sha384, "sha512", 0},
		"sha256 prefix":     {types.DigestSRI("sha256", bytes.Repeat([]byte{1}, 48)), "sha384", 0},
		"upper-case prefix": {types.DigestSRI("SHA384", bytes.Repeat([]byte{1}, 48)), "sha384", 0},
		"sha256":            {types.DigestSRI("sha256", bytes.Repeat([]byte{1}, 32)), "sha256", 0},
		"no algorithm":      {"abc", "sha384", 0},
		"not base64":        {"sha384-***", "sha384", 0},
		"short for sha384":  {types.DigestSRI("sha384", bytes.Repeat([]byte{1}, 47)), "sha384", 0},
		"line break":        {sha384[:20] + "\n" + sha384[20:], "sha384", 0},
		"padding bits set":  {sha512[:len(sha512)-3] + "R==", "sha512", 0},
	} {
		b, err := types.ParseDigestSRI(tc.in, tc.alg)
		if tc.size == 0 {
			require.Error(t, err, name)
			continue
		}
		require.NoError(t, err, name)
		require.Len(t, b, tc.size, name)
	}
}
