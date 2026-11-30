package app

import (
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
// corporation 9 onboards as its issuer.
func TestOnboardingEscrowAndMint_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	past := e.now.Add(-time.Hour).Unix()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 77, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	applicant := cotypes.Corporation{Id: 9, PolicyAddress: e.other.String(), AcceptedNgfVersion: 1}
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, applicant))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, sdk.MustAccAddressFromBech32(applicant.PolicyAddress), applicant.Id))

	corp, other := e.corp.String(), e.other.String()
	validatorVS, err := vskeeper.NewMsgServerImpl(a.VsKeeper).RegisterVerifiableService(ctx,
		&vstypes.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:validator.example"})
	require.NoError(t, err)
	applicantVS, err := a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 9, PolicyAddress: other}, e.other, "did:web:applicant.example", "", math.ZeroInt())
	require.NoError(t, err)
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 5, ectypes.EcosystemRecord{VsId: validatorVS.Id, Created: past, Language: "en", ActiveVersion: 1}))
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 11, cstypes.CredentialSchemaRecord{
		EcosystemId:                         5,
		IssuerOnboardingMode:                cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
		VerifierOnboardingMode:              cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
		PricingAssetType:                    cstypes.PricingAssetType_COIN,
		PricingAsset:                        "uvna",
		IssuerAccreditationValidityPeriod:   365,
		VerifierAccreditationValidityPeriod: 365,
	}))
	require.NoError(t, a.GfKeeper.EcosystemAcceptances.Set(ctx, collections.Join(uint64(5), uint64(9)),
		gftypes.EcosystemAcceptance{EcosystemId: 5, CorporationId: 9, Version: 1, Accepted: e.now}))
	rootID, err := a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: validatorVS.Id,
		Created: past, EffectiveFrom: past, OnboardingState: actypes.OnboardingState_VALIDATED,
		OnboardingLastStateChange: past, ValidationFees: 1000,
	})
	require.NoError(t, err)

	ms := ackeeper.NewMsgServerImpl(a.AcKeeper)
	escrow := authtypes.NewModuleAddress(actypes.ModuleName)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	balance := func(addr sdk.AccAddress) math.Int { return a.BankKeeper.GetBalance(ctx, addr, "uvna").Amount }
	rate := a.TrustdepositKeeper.GetParams(ctx).TrustDepositRate
	bound := math.LegacyNewDec(1000).Mul(rate).TruncateInt()
	require.True(t, bound.IsPositive())

	// Start escrows the fee and the applicant's deposit-bound amount.
	funds := balance(e.other)
	start, err := ms.StartOnboarding(ctx, &actypes.MsgStartOnboarding{
		Corporation: other, Signer: other, Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: rootID, VsId: applicantVS,
	})
	require.NoError(t, err)
	require.Equal(t, bound.AddRaw(1000), balance(escrow))
	require.Equal(t, funds.Sub(bound.AddRaw(1000)), balance(e.other))
	r, err := a.AcKeeper.GetAccreditation(ctx, start.Id)
	require.NoError(t, err)
	require.Equal(t, actypes.OnboardingState_PENDING, r.OnboardingState)
	require.Equal(t, []byte(e.other), r.OnboardingFundingAccount)

	// Validate pays the fee net of the validator's deposit-bound portion and
	// mints both deposit-bound amounts into the pool.
	validatorFunds, poolFunds := balance(e.corp), balance(pool)
	_, err = ms.ValidateOnboarding(ctx, &actypes.MsgValidateOnboarding{
		Corporation: corp, Signer: corp, Id: start.Id, IssuanceFees: 20,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec(),
	})
	require.NoError(t, err)
	require.True(t, balance(escrow).IsZero())
	require.Equal(t, math.NewInt(1000).Sub(bound), balance(e.corp).Sub(validatorFunds))
	require.Equal(t, bound.Add(bound), balance(pool).Sub(poolFunds))
	for _, p := range []tdtypes.Participation{
		{VsId: validatorVS.Id, SchemaId: 11, Role: tdtypes.AccreditationRole_ECOSYSTEM},
		{VsId: applicantVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER},
	} {
		d, err := a.TrustdepositKeeper.GetParticipation(ctx, p)
		require.NoError(t, err)
		require.True(t, d.Tu.IsPositive(), p.String())
	}
	r, err = a.AcKeeper.GetAccreditation(ctx, start.Id)
	require.NoError(t, err)
	require.Equal(t, actypes.OnboardingState_VALIDATED, r.OnboardingState)
	require.Equal(t, e.now.Unix(), r.EffectiveFrom)
	require.Equal(t, e.now.Add(365*24*time.Hour).Unix(), r.EffectiveUntil)
	require.Equal(t, uint64(20), r.IssuanceFees)

	// Under a sponsorship the sponsor funds the escrow and gets the refund.
	require.NoError(t, a.DeKeeper.Sponsorships.Set(ctx, collections.Join(uint64(4), uint64(9)),
		detypes.Sponsorship{SponsorCorporationId: 4, SponsoredCorporationId: 9, Created: e.now}))
	applicant.SponsorCorporationId = 4
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, applicant))
	sponsorFunds, applicantFunds := balance(e.corp), balance(e.other)
	start, err = ms.StartOnboarding(ctx, &actypes.MsgStartOnboarding{
		Corporation: other, Signer: other, Role: tdtypes.AccreditationRole_VERIFIER,
		ValidatorAccreditationId: rootID, VsId: applicantVS,
	})
	require.NoError(t, err)
	require.Equal(t, sponsorFunds.Sub(bound.AddRaw(1000)), balance(e.corp))
	require.Equal(t, applicantFunds, balance(e.other))
	_, err = ms.WithdrawOnboardingRequest(ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: other, Signer: other, Id: start.Id})
	require.NoError(t, err)
	require.Equal(t, sponsorFunds, balance(e.corp))
	require.True(t, balance(escrow).IsZero())
	_, err = a.AcKeeper.GetAccreditation(ctx, start.Id)
	require.ErrorIs(t, err, actypes.ErrAccreditationNotFound)
}
