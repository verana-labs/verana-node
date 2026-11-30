package app

import (
	"bytes"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	ackeeper "github.com/verana-labs/verana-node/x/ac/keeper"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// Corporation 4 controls ecosystem 5 and holds the root entry of schema 11;
// corporation 9 issues under it and verifies without an entry, through the VS
// account of its service entry.
func TestCredentialExchanges_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	past := e.now.Add(-time.Hour).Unix()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 77, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	issuerCo := cotypes.Corporation{Id: 9, PolicyAddress: e.other.String(), AcceptedNgfVersion: 1}
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, issuerCo))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, e.other, issuerCo.Id))

	corp, other, vsAccount := e.corp.String(), e.other.String(), e.execAddr().String()
	rootVS, err := vskeeper.NewMsgServerImpl(a.VsKeeper).RegisterVerifiableService(ctx,
		&vstypes.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:root.example"})
	require.NoError(t, err)
	issuerVS, err := a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 9, PolicyAddress: other}, e.other, "did:web:issuer.example", "", math.ZeroInt())
	require.NoError(t, err)
	period := time.Hour
	_, err = vskeeper.NewMsgServerImpl(a.VsKeeper).UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{
		Corporation: other, Signer: other, VsId: issuerVS, VsAccount: vsAccount,
		VsAccountMsgTypes: []detypes.MsgType{
			detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION,
		},
		VsAccountSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 1000)), VsAccountPeriod: &period,
	})
	require.NoError(t, err)
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 5, ectypes.EcosystemRecord{VsId: rootVS.Id, Created: past, Language: "en", ActiveVersion: 1}))
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 11, cstypes.CredentialSchemaRecord{
		EcosystemId:                       5,
		IssuerOnboardingMode:              cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
		VerifierOnboardingMode:            cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN,
		PricingAssetType:                  cstypes.PricingAssetType_COIN,
		PricingAsset:                      "uvna",
		IssuerAccreditationValidityPeriod: 365,
		CredentialAnchoring:               cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_REVOCABLE_DIGEST,
		DigestAlgorithm:                   cstypes.DigestAlgorithm_DIGEST_ALGORITHM_SHA384,
	}))
	require.NoError(t, a.GfKeeper.EcosystemAcceptances.Set(ctx, collections.Join(uint64(5), uint64(9)),
		gftypes.EcosystemAcceptance{EcosystemId: 5, CorporationId: 9, Version: 1, Accepted: e.now}))
	rootID, err := a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: rootVS.Id,
		Created: past, EffectiveFrom: past, OnboardingState: actypes.OnboardingState_VALIDATED,
		OnboardingLastStateChange: past, IssuanceFees: 100, VerificationFees: 50,
	})
	require.NoError(t, err)
	issuerID, err := a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER, VsId: issuerVS, ValidatorAccreditationId: rootID,
		Created: past, EffectiveFrom: past, OnboardingState: actypes.OnboardingState_VALIDATED,
		OnboardingLastStateChange: past, VerificationFees: 40,
	})
	require.NoError(t, err)

	ms := ackeeper.NewMsgServerImpl(a.AcKeeper)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	balance := func(addr sdk.AccAddress) math.Int { return a.BankKeeper.GetBalance(ctx, addr, "uvna").Amount }
	remaining := func() sdk.Coins {
		b, found, err := a.VsKeeper.GetVsAccountBudget(ctx, issuerVS)
		require.NoError(t, err)
		require.True(t, found)
		return b.RemainingSpend
	}
	rate := a.TrustdepositKeeper.GetParams(ctx).TrustDepositRate
	bound := func(v int64) math.Int { return math.LegacyNewDec(v).Mul(rate).TruncateInt() }
	require.True(t, bound(50).IsPositive())

	// The issuance pays the root its fee net of its deposit-bound portion, mints
	// both deposit-bound amounts and anchors the digest under the issuer's entry.
	digest := bytes.Repeat([]byte{9}, 48)
	validUntil := e.now.Add(24 * time.Hour)
	rootFunds, issuerFunds, poolFunds := balance(e.corp), balance(e.other), balance(pool)
	_, err = ms.RecordCredentialIssuance(ctx, &actypes.MsgRecordCredentialIssuance{
		Corporation: other, Signer: vsAccount, ExchangeId: "6f1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
		SchemaId: 11, IssuerAccreditationId: issuerID, CredentialDigest: digest, CredentialValidUntil: &validUntil,
	})
	require.NoError(t, err)
	issuance := bound(100).AddRaw(100)
	require.Equal(t, math.NewInt(100).Sub(bound(100)), balance(e.corp).Sub(rootFunds))
	require.Equal(t, issuance, issuerFunds.Sub(balance(e.other)))
	require.Equal(t, bound(100).MulRaw(2), balance(pool).Sub(poolFunds))
	require.Equal(t, sdk.NewCoins(sdk.NewCoin("uvna", math.NewInt(1000).Sub(issuance))), remaining())
	vsID, schemaID, found, err := a.DiKeeper.DigestAnchor(ctx, digest)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, [2]uint64{issuerVS, 11}, [2]uint64{vsID, schemaID})
	d, err := a.TrustdepositKeeper.GetParticipation(ctx, tdtypes.Participation{VsId: issuerVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER})
	require.NoError(t, err)
	require.True(t, d.Tu.IsPositive())

	// A presentation without a verifier entry pays the issuer entry and the root.
	before := remaining()
	rootFunds, poolFunds = balance(e.corp), balance(pool)
	_, err = ms.RecordCredentialPresentation(ctx, &actypes.MsgRecordCredentialPresentation{
		Corporation: other, Signer: vsAccount, ExchangeId: "7a1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
		SchemaId: 11, VerifierVsId: issuerVS, IssuerAccreditationId: issuerID,
	})
	require.NoError(t, err)
	require.Equal(t, math.NewInt(50).Sub(bound(50)), balance(e.corp).Sub(rootFunds))
	deposits := bound(40).Add(bound(50))
	require.Equal(t, deposits.MulRaw(2), balance(pool).Sub(poolFunds))
	require.Equal(t, before.Sub(sdk.NewCoin("uvna", deposits.AddRaw(90))), remaining())

	// The budget refuses an exchange it cannot cover, and the signer must be
	// the VS account.
	cctx, _ := ctx.CacheContext()
	b, _, err := a.VsKeeper.GetVsAccountBudget(cctx, issuerVS)
	require.NoError(t, err)
	b.RemainingSpend = sdk.NewCoins(sdk.NewInt64Coin("uvna", 1))
	require.NoError(t, a.VsKeeper.SetVsAccountBudget(cctx, issuerVS, b))
	_, err = ms.RecordCredentialPresentation(cctx, &actypes.MsgRecordCredentialPresentation{
		Corporation: other, Signer: vsAccount, ExchangeId: "8a1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
		SchemaId: 11, VerifierVsId: issuerVS, IssuerAccreditationId: issuerID,
	})
	require.ErrorIs(t, err, detypes.ErrAuthzSpendLimitExceeded)
	_, err = ms.RecordCredentialPresentation(ctx, &actypes.MsgRecordCredentialPresentation{
		Corporation: other, Signer: other, ExchangeId: "8a1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
		SchemaId: 11, VerifierVsId: issuerVS, IssuerAccreditationId: issuerID,
	})
	require.ErrorIs(t, err, detypes.ErrVSAccountNotAuthorized)
}
