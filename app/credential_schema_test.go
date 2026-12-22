package app_test

import (
	"strings"
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// eventAttrs returns the attributes of the last event of type typ in res.
func eventAttrs(res *abci.ExecTxResult, typ string) map[string]string {
	var attrs map[string]string
	for _, ev := range res.Events {
		if ev.Type == typ {
			attrs = map[string]string{}
			for _, a := range ev.Attributes {
				attrs[a.Key] = a.Value
			}
		}
	}
	return attrs
}

// The credential schema messages through the wired keepers: the corporation's
// own group proposal, a delegate's transaction, and another corporation's group.
func TestCredentialSchema_App(t *testing.T) {
	c, corps := seatedChain(t)
	owner, policy := corps[0], corps[0].policy.String()
	group := func(co corp, msgs ...sdk.Msg) *abci.ExecTxResult {
		t.Helper()
		res := c.block(t, c.asCorp(t, co, msgs...))
		require.Zero(t, res.TxResults[0].Code, res.TxResults[0].Log)
		return res.TxResults[0]
	}
	execOK := func(res *abci.ExecTxResult) bool {
		_, ok := lastProposal(t, res)
		return ok
	}
	// Register Verifiable Service prices its deposit with the genesis rate.
	require.NoError(t, c.app.XrKeeper.ExchangeRates.Set(c.app.NewUncachedContext(false, cmtproto.Header{Height: c.height, Time: c.now}), 1, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD", QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 1, ValidityDuration: 3600, Updated: c.now.Unix(), Expires: c.now.Add(time.Hour).Unix(), State: true,
	}))

	require.True(t, execOK(group(owner, &vstypes.MsgRegisterVerifiableService{Corporation: policy, Signer: policy, Vid: "did:web:cs.example"})))
	require.True(t, execOK(group(owner, &ectypes.MsgCreateEcosystem{
		Corporation: policy, Signer: policy, VsId: 1, Language: "en", DocUrl: "https://cs.example/gf.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb",
	})))
	ctx := c.app.NewContext(true)
	co, err := c.app.CoKeeper.ResolveCorporationByPolicyAddress(ctx, policy)
	require.NoError(t, err)
	ecOwner, err := c.app.EcosystemKeeper.EcosystemCorporationID(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, co.Id, ecOwner)

	// Create through the corporation's group: the event carries the message.
	day := 24 * time.Hour
	create := &cstypes.MsgCreateCredentialSchema{
		Corporation: policy, Signer: policy, EcosystemId: 1,
		JsonSchema:                                 `{"$schema":"https://json-schema.org/draft/2020-12/schema","title":"T","description":"d","type":"object","properties":{"name":{"type":"string"}}}`,
		IssuerGrantorAccreditationValidityPeriod:   &cstypes.OptionalUInt32{Value: 365},
		VerifierGrantorAccreditationValidityPeriod: &cstypes.OptionalUInt32{Value: 365},
		IssuerAccreditationValidityPeriod:          &cstypes.OptionalUInt32{Value: 180},
		VerifierAccreditationValidityPeriod:        &cstypes.OptionalUInt32{Value: 180},
		HolderAccreditationValidityPeriod:          &cstypes.OptionalUInt32{Value: 90},
		IssuerOnboardingMode:                       uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS),
		VerifierOnboardingMode:                     uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS),
		HolderOnboardingMode:                       uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS),
		SubjectKind:                                uint32(cstypes.SubjectKind_SUBJECT_KIND_SERVICE),
		PresentationMode:                           uint32(cstypes.PresentationMode_PRESENTATION_MODE_ON_REQUEST),
		CredentialFormat:                           uint32(cstypes.CredentialFormat_CREDENTIAL_FORMAT_W3C_JSONLD),
		CredentialAnchoring:                        uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_DIGEST),
		PresentationValidityPeriod:                 &day,
		PricingAssetType:                           uint32(cstypes.PricingAssetType_COIN),
		PricingAsset:                               "uvna",
		DigestAlgorithm:                            "sha384",
	}
	res := group(owner, create)
	require.True(t, execOK(res), res.Log)
	attrs := eventAttrs(res, cstypes.EventTypeCreateCredentialSchema)
	require.Equal(t, "1", attrs["schema_id"])
	require.Contains(t, attrs["msg"], `"ecosystem_id":"1"`)
	cs, err := c.app.CredentialschemaKeeper.GetCredentialSchemaById(c.app.NewContext(true), 1)
	require.NoError(t, err)
	require.Equal(t, day, cs.PresentationValidityPeriod)

	// A delegate without an authorization gets the delegation module's code.
	delegate := corps[1]
	update := &cstypes.MsgUpdateCredentialSchema{
		Corporation: policy, Signer: delegate.member().String(), Id: 1,
		IssuerGrantorAccreditationValidityPeriod:   &cstypes.OptionalUInt32{Value: 10},
		VerifierGrantorAccreditationValidityPeriod: &cstypes.OptionalUInt32{Value: 20},
		IssuerAccreditationValidityPeriod:          &cstypes.OptionalUInt32{Value: 30},
		VerifierAccreditationValidityPeriod:        &cstypes.OptionalUInt32{Value: 40},
		HolderAccreditationValidityPeriod:          &cstypes.OptionalUInt32{Value: 50},
	}
	tx := c.block(t, c.signed(t, delegate.key, update)).TxResults[0]
	require.Equal(t, detypes.ModuleName, tx.Codespace, tx.Log)
	require.Equal(t, detypes.ErrAuthzNotFound.ABCICode(), tx.Code, tx.Log)

	// Once authorized, it updates; the event has no message.
	require.True(t, execOK(group(owner, &detypes.MsgGrantDelegateAuthorization{
		Corporation: policy, Signer: policy, Grantee: delegate.member().String(),
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_UPDATE_CREDENTIAL_SCHEMA},
	})))
	accept := &gftypes.MsgAcceptCorporationGovernanceFramework{Signer: delegate.member().String(), CorporationId: co.Id, Version: 1}
	tx = c.block(t, c.signed(t, delegate.key, accept)).TxResults[0]
	require.Zero(t, tx.Code, tx.Log)
	tx = c.block(t, c.signed(t, delegate.key, update)).TxResults[0]
	require.Zero(t, tx.Code, tx.Log)
	attrs = eventAttrs(tx, cstypes.EventTypeUpdateCredentialSchema)
	require.Equal(t, "50", attrs[cstypes.AttributeKeyHolderAccreditationValidityPeriod])
	require.NotContains(t, attrs, "msg")

	// Another corporation's group cannot archive it.
	other := corps[2]
	otherPolicy := other.policy.String()
	res = group(other, &cstypes.MsgArchiveCredentialSchema{Corporation: otherPolicy, Signer: otherPolicy, Id: 1, Archive: true})
	require.False(t, execOK(res))
	require.True(t, strings.Contains(eventAttrs(res, "cosmos.group.v1.EventExec")["logs"], cstypes.ErrEcosystemNotControlled.Error()), res.Events)
	cs, err = c.app.CredentialschemaKeeper.GetCredentialSchemaById(c.app.NewContext(true), 1)
	require.NoError(t, err)
	require.False(t, cs.Archived)
	require.Equal(t, uint32(50), cs.HolderAccreditationValidityPeriod)
}
