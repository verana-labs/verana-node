package types

import (
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"
	"time"

	"cosmossdk.io/core/address"
	"cosmossdk.io/math"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// digestSizes are the raw lengths of the digest algorithms a schema can use.
var digestSizes = map[string]int{"sha384": 48, "sha512": 64}

// Participation returns the participation of the entry.
func (r *AccreditationRecord) Participation() tdtypes.Participation {
	return tdtypes.Participation{VsId: r.VsId, SchemaId: r.SchemaId, Role: r.Role}
}

// InWindow is the time part of an active accreditation: effective_from set and
// not after now, effective_until absent or after now.
func (r *AccreditationRecord) InWindow(now time.Time) bool {
	t := now.Unix()
	return r.EffectiveFrom != 0 && r.EffectiveFrom <= t && (r.EffectiveUntil == 0 || r.EffectiveUntil > t)
}

// InFutureWindow is the time part of a future accreditation.
func (r *AccreditationRecord) InFutureWindow(now time.Time) bool {
	return r.EffectiveFrom > now.Unix() && (r.EffectiveUntil == 0 || r.EffectiveUntil > r.EffectiveFrom)
}

// Expires reports whether the entry is swept at its effective_until: VALIDATED with one set.
func (r *AccreditationRecord) Expires() bool {
	return r.OnboardingState == OnboardingState_VALIDATED && r.EffectiveUntil != 0
}

// Due reports an entry the expiry sweep deletes at now, which every read treats as absent.
func (r *AccreditationRecord) Due(now time.Time) bool {
	return r.Expires() && r.EffectiveUntil <= now.Unix()
}

// Record returns the stored form of a, without its id. digestAlgorithm is the
// token of its schema's digest algorithm, which its summary digest must use.
func (a *Accreditation) Record(ac address.Codec, digestAlgorithm string) (AccreditationRecord, error) {
	r := AccreditationRecord{
		SchemaId:                  a.SchemaId,
		Role:                      a.Role,
		VsId:                      a.VsId,
		Created:                   a.Created.Unix(),
		EffectiveFrom:             Unix(a.EffectiveFrom),
		EffectiveUntil:            Unix(a.EffectiveUntil),
		ValidationFees:            a.ValidationFees,
		IssuanceFees:              a.IssuanceFees,
		VerificationFees:          a.VerificationFees,
		ValidatorAccreditationId:  a.ValidatorAccreditationId,
		OnboardingState:           a.OnboardingState,
		OnboardingExp:             Unix(a.OnboardingExp),
		OnboardingLastStateChange: a.OnboardingLastStateChange.Unix(),
		OnboardingFees:            a.OnboardingFees,
		OnboardingDeposit:         a.OnboardingDeposit,
	}
	var err error
	if r.IssuanceFeeDiscount, err = RateValue(a.IssuanceFeeDiscount); err != nil {
		return AccreditationRecord{}, fmt.Errorf("issuance_fee_discount: %w", err)
	}
	if r.VerificationFeeDiscount, err = RateValue(a.VerificationFeeDiscount); err != nil {
		return AccreditationRecord{}, fmt.Errorf("verification_fee_discount: %w", err)
	}
	if a.VuaRewardRate != nil {
		v, err := RateValue(*a.VuaRewardRate)
		if err != nil {
			return AccreditationRecord{}, fmt.Errorf("vua_reward_rate: %w", err)
		}
		r.VuaRewardRate = &Rate{Value: v}
	}
	if a.OnboardingFundingAccount != "" {
		if r.OnboardingFundingAccount, err = ac.StringToBytes(a.OnboardingFundingAccount); err != nil {
			return AccreditationRecord{}, fmt.Errorf("onboarding_funding_account: %w", err)
		}
	}
	if a.OnboardingSummaryDigest != "" {
		if r.OnboardingSummaryDigest, err = ParseDigestSRI(a.OnboardingSummaryDigest, digestAlgorithm); err != nil {
			return AccreditationRecord{}, fmt.Errorf("onboarding_summary_digest: %w", err)
		}
	}
	return r, nil
}

// Accreditation returns the entry stored under id. digestAlgorithm is the token of
// its schema's digest algorithm, which renders the summary digest.
func (r *AccreditationRecord) Accreditation(ac address.Codec, id uint64, digestAlgorithm string) (Accreditation, error) {
	a := Accreditation{
		Id:                        id,
		SchemaId:                  r.SchemaId,
		Role:                      r.Role,
		VsId:                      r.VsId,
		Created:                   time.Unix(r.Created, 0).UTC(),
		EffectiveFrom:             TimeOf(r.EffectiveFrom),
		EffectiveUntil:            TimeOf(r.EffectiveUntil),
		ValidationFees:            r.ValidationFees,
		IssuanceFees:              r.IssuanceFees,
		VerificationFees:          r.VerificationFees,
		ValidatorAccreditationId:  r.ValidatorAccreditationId,
		OnboardingState:           r.OnboardingState,
		OnboardingExp:             TimeOf(r.OnboardingExp),
		OnboardingLastStateChange: time.Unix(r.OnboardingLastStateChange, 0).UTC(),
		OnboardingFees:            r.OnboardingFees,
		OnboardingDeposit:         r.OnboardingDeposit,
		IssuanceFeeDiscount:       RateDec(r.IssuanceFeeDiscount),
		VerificationFeeDiscount:   RateDec(r.VerificationFeeDiscount),
	}
	if r.VuaRewardRate != nil {
		d := RateDec(r.VuaRewardRate.Value)
		a.VuaRewardRate = &d
	}
	if len(r.OnboardingFundingAccount) > 0 {
		s, err := ac.BytesToString(r.OnboardingFundingAccount)
		if err != nil {
			return Accreditation{}, err
		}
		a.OnboardingFundingAccount = s
	}
	if len(r.OnboardingSummaryDigest) > 0 {
		a.OnboardingSummaryDigest = DigestSRI(digestAlgorithm, r.OnboardingSummaryDigest)
	}
	return a, nil
}

// ParseDigestSRI decodes an SRI digest of algorithm alg, sha384 or sha512, to its raw bytes.
func ParseDigestSRI(s, alg string) ([]byte, error) {
	prefix, body, ok := strings.Cut(s, "-")
	size, known := digestSizes[alg]
	if !ok || !known || prefix != alg {
		return nil, fmt.Errorf("%q is not a %s SRI digest", s, alg)
	}
	b, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil, fmt.Errorf("%q: %w", s, err)
	}
	if base64.StdEncoding.EncodeToString(b) != body {
		return nil, fmt.Errorf("%q is not canonical base64", s)
	}
	if len(b) != size {
		return nil, fmt.Errorf("%q: %s digest must be %d bytes, got %d", s, alg, size, len(b))
	}
	return b, nil
}

// CheckDigestSize refuses a digest that is not the output size of algorithm.
func CheckDigestSize(algorithm string, b []byte) error {
	if size, known := digestSizes[algorithm]; !known || len(b) != size {
		return fmt.Errorf("a %s digest must be %d bytes, got %d", algorithm, size, len(b))
	}
	return nil
}

// DigestSRI renders raw digest bytes in SRI form.
func DigestSRI(algorithm string, b []byte) string {
	return algorithm + "-" + base64.StdEncoding.EncodeToString(b)
}

// RateValue is the stored form, scaled by 10^18, of a rate between 0 and 1.
func RateValue(d math.LegacyDec) (uint64, error) {
	if d.IsNil() {
		return 0, nil
	}
	if d.IsNegative() || d.GT(math.LegacyOneDec()) {
		return 0, fmt.Errorf("%s is not between 0 and 1", d)
	}
	return d.BigInt().Uint64(), nil
}

// RateDec is the API form of a stored rate.
func RateDec(v uint64) math.LegacyDec {
	return math.LegacyNewDecFromBigIntWithPrec(new(big.Int).SetUint64(v), math.LegacyPrecision)
}

// Unix gives the stored seconds of t, 0 when unset.
func Unix(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return t.Unix()
}

// TimeOf is the API form of stored seconds s, nil when unset.
func TimeOf(s int64) *time.Time {
	if s == 0 {
		return nil
	}
	t := time.Unix(s, 0).UTC()
	return &t
}
