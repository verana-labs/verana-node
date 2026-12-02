package keeper_test

import (
	"testing"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/cs/types"
)

// requireCode asserts that err reaches the client with the codespace and code of want.
func requireCode(t *testing.T, err error, want *errorsmod.Error) {
	t.Helper()
	codespace, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, want.Codespace(), codespace, "%v", err)
	require.Equal(t, want.ABCICode(), code, "%v", err)
}

// eventAttrs returns the attributes of the last event of type typ.
func eventAttrs(ctx sdk.Context, typ string) map[string]string {
	var attrs map[string]string
	for _, ev := range ctx.EventManager().Events() {
		if ev.Type == typ {
			attrs = map[string]string{}
			for _, a := range ev.Attributes {
				attrs[a.Key] = a.Value
			}
		}
	}
	return attrs
}

// createMsg is a valid create message for a SERVICE, ON_REQUEST, W3C_JSONLD
// schema anchored by DIGEST and priced in uvna.
func createMsg(corporation, signer string, ecosystemID uint64, jsonSchema string, issuerGrantor, verifierGrantor, issuer, verifier, holder uint32) *types.MsgCreateCredentialSchema {
	return &types.MsgCreateCredentialSchema{
		Corporation:                              corporation,
		Signer:                                   signer,
		EcosystemId:                              ecosystemID,
		JsonSchema:                               jsonSchema,
		IssuerGrantorAccreditationValidityPeriod: &types.OptionalUInt32{Value: issuerGrantor},
		VerifierGrantorAccreditationValidityPeriod: &types.OptionalUInt32{Value: verifierGrantor},
		IssuerAccreditationValidityPeriod:          &types.OptionalUInt32{Value: issuer},
		VerifierAccreditationValidityPeriod:        &types.OptionalUInt32{Value: verifier},
		HolderAccreditationValidityPeriod:          &types.OptionalUInt32{Value: holder},
		IssuerOnboardingMode:                       uint32(types.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS),
		VerifierOnboardingMode:                     uint32(types.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS),
		HolderOnboardingMode:                       uint32(types.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS),
		SubjectKind:                                uint32(types.SubjectKind_SUBJECT_KIND_SERVICE),
		PresentationMode:                           uint32(types.PresentationMode_PRESENTATION_MODE_ON_REQUEST),
		CredentialFormat:                           uint32(types.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD),
		CredentialAnchoring:                        uint32(types.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST),
		PricingAssetType:                           uint32(types.PricingAssetType_COIN),
		PricingAsset:                               "uvna",
		DigestAlgorithm:                            "sha384",
	}
}

func updateMsg(corporation, signer string, id uint64, issuerGrantor, verifierGrantor, issuer, verifier, holder uint32) *types.MsgUpdateCredentialSchema {
	return &types.MsgUpdateCredentialSchema{
		Corporation:                              corporation,
		Signer:                                   signer,
		Id:                                       id,
		IssuerGrantorAccreditationValidityPeriod: &types.OptionalUInt32{Value: issuerGrantor},
		VerifierGrantorAccreditationValidityPeriod: &types.OptionalUInt32{Value: verifierGrantor},
		IssuerAccreditationValidityPeriod:          &types.OptionalUInt32{Value: issuer},
		VerifierAccreditationValidityPeriod:        &types.OptionalUInt32{Value: verifier},
		HolderAccreditationValidityPeriod:          &types.OptionalUInt32{Value: holder},
	}
}
