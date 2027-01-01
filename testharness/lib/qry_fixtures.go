package lib

import (
	"context"
	"fmt"
	"strings"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
)

// QryDocURL is the document URL QryAddDoc publishes for version and lang.
func QryDocURL(version uint32, lang string) string {
	return fmt.Sprintf("https://example.com/gf-v%d-%s.pdf", version, lang)
}

// QryAddDoc has the corporation's delegate add a document in lang to version of its own framework, or of ecosystem ecoID.
func QryAddDoc(client cosmosclient.Client, ctx context.Context, c *Corporation, ecoID uint64, version uint32, lang string) error {
	_, err := c.Send(client, ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: c.Policy, Signer: c.DelegateAddr, EcosystemId: ecoID,
		DocLanguage: lang, DocUrl: QryDocURL(version, lang), DocDigestSri: FixtureDocSRI, Version: version})
	if err != nil {
		return fmt.Errorf("add a %s document to version %d: %w", lang, version, err)
	}
	return nil
}

// QryActivate has the corporation's delegate activate the next version, with the minimum grace.
func QryActivate(client cosmosclient.Client, ctx context.Context, c *Corporation, ecoID uint64) error {
	p, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	_, err = c.Send(client, ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: c.Policy, Signer: c.DelegateAddr, EcosystemId: ecoID,
		AcceptanceGrace: p.Params.GfAcceptanceGraceMin})
	if err != nil {
		return fmt.Errorf("activate the next version: %w", err)
	}
	return nil
}

// QryThreeVersions gives the framework of the corporation, or of ecosystem ecoID, a version 2 in en and fr, activated,
// and a draft version 3 whose es document precedes its de document.
func QryThreeVersions(client cosmosclient.Client, ctx context.Context, c *Corporation, ecoID uint64) error {
	for _, step := range []func() error{
		func() error { return QryAddDoc(client, ctx, c, ecoID, 2, "en") },
		func() error { return QryAddDoc(client, ctx, c, ecoID, 2, "fr") },
		func() error { return QryActivate(client, ctx, c, ecoID) },
		func() error { return QryAddDoc(client, ctx, c, ecoID, 3, "es") },
		func() error { return QryAddDoc(client, ctx, c, ecoID, 3, "de") },
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// QryCreateEcosystem has the corporation's delegate create an ecosystem in lang on its own service entry.
func QryCreateEcosystem(client cosmosclient.Client, ctx context.Context, c *Corporation, lang string) (uint64, error) {
	evs, err := c.Send(client, ctx, &ectypes.MsgCreateEcosystem{Corporation: c.Policy, Signer: c.DelegateAddr, VsId: c.VsID, Language: lang,
		DocUrl: QryDocURL(1, lang), DocDigestSri: FixtureDocSRI})
	if err != nil {
		return 0, fmt.Errorf("create ecosystem: %w", err)
	}
	return evs.First("create_ecosystem").ID("ecosystem_id")
}

// QrySchemaMsg is the message of a schema like CreateSchema's, titled title, its JSON pretty-printed and not canonical.
func QrySchemaMsg(c *Corporation, ecoID uint64, title string) *cstypes.MsgCreateCredentialSchema {
	none := &cstypes.OptionalUInt32{Value: 0}
	msg := &cstypes.MsgCreateCredentialSchema{
		Corporation: c.Policy, Signer: c.DelegateAddr, EcosystemId: ecoID,
		JsonSchema:                                 strings.ReplaceAll(GenerateSimpleSchema(""), "ExampleCredential", title),
		IssuerGrantorAccreditationValidityPeriod:   none,
		VerifierGrantorAccreditationValidityPeriod: none,
		IssuerAccreditationValidityPeriod:          none,
		VerifierAccreditationValidityPeriod:        none,
		HolderAccreditationValidityPeriod:          none,
		IssuerOnboardingMode:                       uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_OPEN),
		VerifierOnboardingMode:                     uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN),
		HolderOnboardingMode:                       uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_NO_ONBOARDING_PROCESS),
		PricingAssetType:                           uint32(cstypes.PricingAssetType_COIN),
		PricingAsset:                               "uvna",
		DigestAlgorithm:                            "sha384",
	}
	setServiceDeclarations(msg)
	return msg
}
