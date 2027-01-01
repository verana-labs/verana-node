package types_test

import (
	"testing"
	"time"

	"github.com/cosmos/cosmos-sdk/x/tx/signing/aminojson"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	acv1 "github.com/verana-labs/verana-node/api/verana/ac/v1"
	tdv1 "github.com/verana-labs/verana-node/api/verana/td/v1"
)

// The decimal fields sign in their wire form, as the ts converters send them
// (ts-proto/test/scripts/checkSigningSurface.ts pins the same bytes).
func TestOnboardingAminoJSON(t *testing.T) {
	enc := aminojson.NewEncoder(aminojson.EncoderOptions{})
	for _, tc := range []struct {
		msg  proto.Message
		want string
	}{
		{
			&acv1.MsgValidateOnboarding{
				Corporation: "verana1corporation", Signer: "verana1signer", Id: 7,
				EffectiveUntil: timestamppb.New(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)), IssuanceFees: 3,
				OnboardingSummaryDigest: "sha384-abc", IssuanceFeeDiscount: "500000000000000000", VerificationFeeDiscount: "250000000000000000",
			},
			`{"type":"verana/x/ac/MsgValidateOnboarding","value":{"corporation":"verana1corporation","effective_until":"2027-01-01T00:00:00Z","id":"7","issuance_fee_discount":"500000000000000000","issuance_fees":"3","onboarding_summary_digest":"sha384-abc","signer":"verana1signer","verification_fee_discount":"250000000000000000"}}`,
		},
		{
			&acv1.MsgStartOnboarding{
				Corporation: "verana1corporation", Signer: "verana1signer", Role: tdv1.AccreditationRole_ISSUER,
				ValidatorAccreditationId: 3, ValidationFees: 5, VuaRewardRate: "50000000000000000", VsId: 2,
			},
			`{"type":"verana/x/ac/MsgStartOnboarding","value":{"corporation":"verana1corporation","role":1,"signer":"verana1signer","validation_fees":"5","validator_accreditation_id":"3","vs_id":"2","vua_reward_rate":"50000000000000000"}}`,
		},
		{
			&acv1.MsgRecordCredentialIssuance{
				Corporation: "verana1corporation", Signer: "verana1signer", ExchangeId: "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d",
				SchemaId: 5, IssuerAccreditationId: 2, VuaIssuerAccreditationId: 9, CredentialDigest: []byte{1, 2, 3},
				CredentialValidUntil: timestamppb.New(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)),
			},
			`{"type":"verana/x/ac/MsgRecordIssuance","value":{"corporation":"verana1corporation","credential_digest":"AQID","credential_valid_until":"2027-01-01T00:00:00Z","exchange_id":"0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d","issuer_accreditation_id":"2","schema_id":"5","signer":"verana1signer","vua_issuer_accreditation_id":"9"}}`,
		},
		{
			&acv1.MsgRecordCredentialPresentation{
				Corporation: "verana1corporation", Signer: "verana1signer", ExchangeId: "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d",
				SchemaId: 5, VerifierVsId: 3, IssuerAccreditationId: 2, PresentationDigest: []byte{1, 2, 3},
			},
			`{"type":"verana/x/ac/MsgRecordPresentation","value":{"corporation":"verana1corporation","exchange_id":"0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d","issuer_accreditation_id":"2","presentation_digest":"AQID","schema_id":"5","signer":"verana1signer","verifier_vs_id":"3"}}`,
		},
		{
			&acv1.MsgRecordCredentialIssuance{
				Corporation: "verana1corporation", Signer: "verana1signer", ExchangeId: "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d",
				SchemaId: 5, IssuerVsId: 2, MaxTrustFeesSet: true, MaxTrustFees: 7,
			},
			`{"type":"verana/x/ac/MsgRecordIssuance","value":{"corporation":"verana1corporation","exchange_id":"0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d","issuer_vs_id":"2","max_trust_fees":"7","max_trust_fees_set":true,"schema_id":"5","signer":"verana1signer"}}`,
		},
		{
			&acv1.MsgRecordCredentialPresentation{
				Corporation: "verana1corporation", Signer: "verana1signer", ExchangeId: "0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d",
				SchemaId: 5, VerifierVsId: 3, IssuerVsId: 2, MaxTrustFeesSet: true,
			},
			`{"type":"verana/x/ac/MsgRecordPresentation","value":{"corporation":"verana1corporation","exchange_id":"0b4e2a3c-5d6f-4a1b-9c8d-7e6f5a4b3c2d","issuer_vs_id":"2","max_trust_fees_set":true,"schema_id":"5","signer":"verana1signer","verifier_vs_id":"3"}}`,
		},
	} {
		bz, err := enc.Marshal(tc.msg)
		require.NoError(t, err)
		require.Equal(t, tc.want, string(bz))
	}
}
