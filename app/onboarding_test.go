package app

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsign "github.com/cosmos/cosmos-sdk/x/auth/signing"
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
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// onboardingEnv: corporation 4 (corp) controls ecosystem 5 and holds the root
// entry of schema 11, priced in pricing and charging 1000 validation fees;
// corporation 9 (other) owns service entry applicantVS and accepted the framework.
type onboardingEnv struct {
	*feeGranterEnv
	ms                       actypes.MsgServer
	root                     uint64
	validatorVS, applicantVS uint64
}

func newOnboardingEnv(t *testing.T, pricing cstypes.PricingAssetType, asset string, validityDays uint32) *onboardingEnv {
	t.Helper()
	e := &onboardingEnv{feeGranterEnv: newFeeGranterEnv(t)}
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
	e.validatorVS = validatorVS.Id
	e.applicantVS, err = a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 9, PolicyAddress: other}, e.other, "did:web:applicant.example", "", math.ZeroInt())
	require.NoError(t, err)
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 5, ectypes.EcosystemRecord{VsId: e.validatorVS, Created: past, Language: "en", ActiveVersion: 1}))
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 11, cstypes.CredentialSchemaRecord{
		EcosystemId:                         5,
		IssuerOnboardingMode:                cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
		VerifierOnboardingMode:              cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
		PricingAssetType:                    pricing,
		PricingAsset:                        asset,
		IssuerAccreditationValidityPeriod:   validityDays,
		VerifierAccreditationValidityPeriod: validityDays,
	}))
	require.NoError(t, a.GfKeeper.EcosystemAcceptances.Set(ctx, collections.Join(uint64(5), uint64(9)),
		gftypes.EcosystemAcceptance{EcosystemId: 5, CorporationId: 9, Version: 1, Accepted: e.now}))
	e.root, err = a.AcKeeper.AddAccreditation(ctx, actypes.AccreditationRecord{
		SchemaId: 11, Role: tdtypes.AccreditationRole_ECOSYSTEM, VsId: e.validatorVS,
		Created: past, EffectiveFrom: past, OnboardingState: actypes.OnboardingState_VALIDATED,
		OnboardingLastStateChange: past, ValidationFees: 1000,
	})
	require.NoError(t, err)
	e.finalize(t)
	e.ms = ackeeper.NewMsgServerImpl(a.AcKeeper)
	return e
}

func (e *onboardingEnv) start(role tdtypes.AccreditationRole) *actypes.MsgStartOnboarding {
	other := e.other.String()
	return &actypes.MsgStartOnboarding{Corporation: other, Signer: other, Role: role, ValidatorAccreditationId: e.root, VsId: e.applicantVS}
}

func (e *onboardingEnv) validate(id uint64) *actypes.MsgValidateOnboarding {
	corp := e.corp.String()
	return &actypes.MsgValidateOnboarding{Corporation: corp, Signer: corp, Id: id,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()}
}

func TestOnboardingEscrowAndMint_App(t *testing.T) {
	e := newOnboardingEnv(t, cstypes.PricingAssetType_COIN, "uvna", 365)
	a, ms := e.app, e.ms
	ctx := e.nextBlockCtx()
	corp, other := e.corp.String(), e.other.String()
	rootID, applicantVS, validatorVS := e.root, e.applicantVS, e.validatorVS
	applicant, err := a.CoKeeper.GetCorporation(ctx, 9)
	require.NoError(t, err)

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
	r, err := a.AcKeeper.GetStoredAccreditation(ctx, start.Id)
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
		{VsId: validatorVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ECOSYSTEM},
		{VsId: applicantVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER},
	} {
		d, err := a.TrustdepositKeeper.GetParticipation(ctx, p)
		require.NoError(t, err)
		require.True(t, d.Tu.IsPositive(), p.String())
	}
	r, err = a.AcKeeper.GetStoredAccreditation(ctx, start.Id)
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
	_, err = a.AcKeeper.GetStoredAccreditation(ctx, start.Id)
	require.ErrorIs(t, err, actypes.ErrAccreditationNotFound)
}

// The onboarding decimals sign in their wire form through the app's decoder and
// sign handler, an unset vua_reward_rate is left out and a zero discount is kept.
func TestOnboardingSignBytes_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	txCfg := e.app.TxConfig()
	corp, signer := e.corp.String(), e.execAddr().String()
	half, quarter := math.LegacyMustNewDecFromStr("0.5"), math.LegacyMustNewDecFromStr("0.25")
	rate := math.LegacyMustNewDecFromStr("0.05")
	b := txCfg.NewTxBuilder()
	require.NoError(t, b.SetMsgs(
		&actypes.MsgStartOnboarding{Corporation: corp, Signer: signer, Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: 3, ValidationFees: 5, VuaRewardRate: &rate, VsId: 2},
		&actypes.MsgStartOnboarding{Corporation: corp, Signer: signer, Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: 3, VsId: 2},
		&actypes.MsgValidateOnboarding{Corporation: corp, Signer: signer, Id: 7, IssuanceFeeDiscount: half, VerificationFeeDiscount: quarter},
		&actypes.MsgValidateOnboarding{Corporation: corp, Signer: signer, Id: 7, IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()},
	))
	bz, err := txCfg.TxEncoder()(b.GetTx())
	require.NoError(t, err)
	decoded, err := txCfg.TxDecoder()(bz)
	require.NoError(t, err)
	signBytes, err := authsign.GetSignBytesAdapter(t.Context(), txCfg.SignModeHandler(), signing.SignMode_SIGN_MODE_LEGACY_AMINO_JSON,
		authsign.SignerData{Address: signer, ChainID: feeGranterChainID}, decoded)
	require.NoError(t, err)
	var doc struct {
		Msgs []json.RawMessage `json:"msgs"`
	}
	require.NoError(t, json.Unmarshal(signBytes, &doc))
	start := `{"type":"verana/x/ac/MsgStartOnboarding","value":{"corporation":"` + corp + `","role":1,"signer":"` + signer + `",`
	validate := `{"type":"verana/x/ac/MsgValidateOnboarding","value":{"corporation":"` + corp + `","id":"7",`
	require.Equal(t, []string{
		start + `"validation_fees":"5","validator_accreditation_id":"3","vs_id":"2","vua_reward_rate":"50000000000000000"}}`,
		start + `"validator_accreditation_id":"3","vs_id":"2"}}`,
		validate + `"issuance_fee_discount":"500000000000000000","signer":"` + signer + `","verification_fee_discount":"250000000000000000"}}`,
		validate + `"issuance_fee_discount":"0","signer":"` + signer + `","verification_fee_discount":"0"}}`,
	}, []string{string(doc.Msgs[0]), string(doc.Msgs[1]), string(doc.Msgs[2]), string(doc.Msgs[3])})
}

// A renewal may write onboarding_exp up to the last second of 9999, which the
// genesis export holds; a later one is refused and the export stays sound.
func TestOnboardingExpirationWithinTheTimestampRange_App(t *testing.T) {
	e := newOnboardingEnv(t, cstypes.PricingAssetType_COIN, "uvna", 365)
	a, ms := e.app, e.ms
	other := e.other.String()
	last := time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	ctx := e.nextBlockCtx()
	start, err := ms.StartOnboarding(ctx, e.start(tdtypes.AccreditationRole_ISSUER))
	require.NoError(t, err)
	_, err = ms.ValidateOnboarding(ctx, e.validate(start.Id))
	require.NoError(t, err)
	r, err := a.AcKeeper.GetStoredAccreditation(ctx, start.Id)
	require.NoError(t, err)
	r.OnboardingExp = last.Add(-365 * 24 * time.Hour).Unix()
	require.NoError(t, a.AcKeeper.SetAccreditation(ctx, start.Id, r))

	renew := &actypes.MsgRenewOnboarding{Corporation: other, Signer: other, Id: start.Id}
	_, err = ms.RenewOnboarding(ctx, renew)
	require.NoError(t, err)
	_, err = ms.ValidateOnboarding(ctx, e.validate(start.Id))
	require.NoError(t, err)
	r, err = a.AcKeeper.GetStoredAccreditation(ctx, start.Id)
	require.NoError(t, err)
	require.Equal(t, [2]int64{last.Unix(), last.Unix()}, [2]int64{r.OnboardingExp, r.EffectiveUntil})

	_, err = ms.RenewOnboarding(ctx, renew)
	require.NoError(t, err)
	_, err = ms.ValidateOnboarding(ctx, e.validate(start.Id))
	require.ErrorIs(t, err, actypes.ErrInvalidWindow)
	e.finalize(t)

	_, err = a.ExportAppStateAndValidators(false, nil, nil)
	require.NoError(t, err)
	resp, err := ackeeper.NewQueryServerImpl(a.AcKeeper).GetAccreditation(a.NewContext(true), &actypes.QueryGetAccreditationRequest{Id: start.Id})
	require.NoError(t, err)
	require.Equal(t, last, *resp.Accreditation.OnboardingExp)
}

// Under FIAT pricing the escrow is the deposit-bound value at the x/xr rate, twice:
// 1000 USD at 3uvna is 3000uvna, times the trust deposit rate, times 2; the
// validator receives no fee and both halves are minted.
func TestOnboardingFiatPricing_App(t *testing.T) {
	e := newOnboardingEnv(t, cstypes.PricingAssetType_FIAT, "USD", 365)
	a, ms := e.app, e.ms
	ctx := e.nextBlockCtx()
	escrow := authtypes.NewModuleAddress(actypes.ModuleName)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	balance := func(addr sdk.AccAddress) math.Int { return a.BankKeeper.GetBalance(ctx, addr, "uvna").Amount }
	deposit := math.LegacyNewDec(3000).Mul(a.TrustdepositKeeper.GetParams(ctx).TrustDepositRate).MulInt64(2).TruncateInt()
	require.Equal(t, math.NewInt(300), deposit)

	funds := balance(e.other)
	start, err := ms.StartOnboarding(ctx, e.start(tdtypes.AccreditationRole_ISSUER))
	require.NoError(t, err)
	require.Equal(t, deposit, balance(escrow))
	require.Equal(t, funds.Sub(deposit), balance(e.other))

	validatorFunds, poolFunds := balance(e.corp), balance(pool)
	_, err = ms.ValidateOnboarding(ctx, e.validate(start.Id))
	require.NoError(t, err)
	require.True(t, balance(escrow).IsZero())
	require.Equal(t, validatorFunds, balance(e.corp))
	require.Equal(t, deposit, balance(pool).Sub(poolFunds))
	for _, p := range []tdtypes.Participation{
		{VsId: e.validatorVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ECOSYSTEM},
		{VsId: e.applicantVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER},
	} {
		d, err := a.TrustdepositKeeper.GetParticipation(ctx, p)
		require.NoError(t, err)
		require.True(t, d.Tu.IsPositive(), p.String())
	}
}

// The real entry paths: corporation 1 starts through its group's proposal, the
// VS account of the root entry validates in a signed transaction once its
// message types list the method, and a delegate of corporation 9 starts within
// its spend limit, then is refused beyond it.
func TestOnboardingEntryPaths_App(t *testing.T) {
	e := newOnboardingEnv(t, cstypes.PricingAssetType_COIN, "uvna", 365)
	a := e.app
	group := &slashResolverEnv{feeGranterEnv: e.feeGranterEnv, controller: poatypes.GroupPolicyAddress(2)}
	policy, delegate := group.controller.String(), e.opAddr()
	ctx := e.nextBlockCtx()
	past := e.now.Add(-time.Hour).Unix()
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.corp, group.controller, sdk.NewCoins(sdk.NewInt64Coin("uvna", 10_000))))
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(ctx, 101, vstypes.VerifiableServiceRecord{CorporationId: 1, Vid: "did:web:group.example", Created: past}))
	require.NoError(t, a.GfKeeper.EcosystemAcceptances.Set(ctx, collections.Join(uint64(5), uint64(1)),
		gftypes.EcosystemAcceptance{EcosystemId: 5, CorporationId: 1, Version: 1, Accepted: e.now}))
	vs, err := a.VsKeeper.VerifiableServices.Get(ctx, e.validatorVS)
	require.NoError(t, err)
	vs.VsAccount, vs.MsgTypes = e.execAddr(), []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(ctx, e.validatorVS, vs))
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 2000))
	require.NoError(t, a.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(9), delegate), detypes.DelegateAuthorization{
		CorporationId: 9, Delegate: delegate.String(), MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_START_ONBOARDING},
		SpendLimit: limit, RemainingSpend: limit,
	}))
	e.finalize(t)

	start := &actypes.MsgStartOnboarding{Corporation: policy, Signer: policy, Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: e.root, VsId: 101}
	attrs := group.requireProposalMsg(t, group.execProposal(t, start), actypes.EventTypeStartOnboarding, start)
	require.Equal(t, policy, attrs[actypes.AttributeKeyOnboardingFundingAccount])
	id, err := strconv.ParseUint(attrs["accreditation_id"], 10, 64)
	require.NoError(t, err)

	validate := e.validate(id)
	validate.Signer = e.execAddr().String()
	res := e.finalize(t, e.signedTx(t, e.exec, nil, validate))[0]
	require.Equal(t, detypes.ModuleName, res.Codespace, res.Log)
	require.Equal(t, detypes.ErrAuthzMsgTypeNotFound.ABCICode(), res.Code, res.Log)
	ctx = e.nextBlockCtx()
	vs.MsgTypes = append(vs.MsgTypes, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(ctx, e.validatorVS, vs))
	e.finalize(t)
	res = e.finalize(t, e.signedTx(t, e.exec, nil, validate))[0]
	require.Zero(t, res.Code, res.Log)
	require.NotContains(t, eventAttrs(res, actypes.EventTypeValidateOnboarding), "msg")
	r, err := a.AcKeeper.GetStoredAccreditation(e.nextBlockCtx(), id)
	require.NoError(t, err)
	require.Equal(t, actypes.OnboardingState_VALIDATED, r.OnboardingState)

	// 1000 fees and their 50 deposit-bound surcharge at the default rate.
	remaining := func() sdk.Coins {
		da, err := a.DeKeeper.DelegateAuthorizations.Get(e.nextBlockCtx(), collections.Join(uint64(9), delegate))
		require.NoError(t, err)
		return da.RemainingSpend
	}
	byDelegate := e.start(tdtypes.AccreditationRole_ISSUER)
	byDelegate.Signer = delegate.String()
	res = e.finalize(t, e.signedTx(t, e.op, nil, byDelegate))[0]
	require.Zero(t, res.Code, res.Log)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 950)), remaining())
	byDelegate.Role = tdtypes.AccreditationRole_VERIFIER
	res = e.finalize(t, e.signedTx(t, e.op, nil, byDelegate))[0]
	require.Equal(t, detypes.ModuleName, res.Codespace, res.Log)
	require.Equal(t, detypes.ErrAuthzSpendLimitExceeded.ABCICode(), res.Code, res.Log)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 950)), remaining())
}

// Under another coin's pricing the escrow takes two denoms: a delegate whose
// spend limit lists only uvna does not cover the fee and is refused.
func TestOnboardingDelegateSpendInTwoDenoms_App(t *testing.T) {
	coin := sdk.DefaultBondDenom
	e := newOnboardingEnv(t, cstypes.PricingAssetType_COIN, coin, 365)
	a := e.app
	delegate := e.opAddr()
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 78, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_COIN, BaseAsset: coin,
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 2, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	grant := func(limit sdk.Coins) {
		require.NoError(t, a.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(9), delegate), detypes.DelegateAuthorization{
			CorporationId: 9, Delegate: delegate.String(), MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_START_ONBOARDING},
			SpendLimit: limit, RemainingSpend: limit,
		}))
	}
	grant(sdk.NewCoins(sdk.NewInt64Coin("uvna", 1_000_000)))
	e.finalize(t)

	start := e.start(tdtypes.AccreditationRole_ISSUER)
	start.Signer = delegate.String()
	res := e.finalize(t, e.signedTx(t, e.op, nil, start))[0]
	require.Equal(t, detypes.ModuleName, res.Codespace, res.Log)
	require.Equal(t, detypes.ErrAuthzSpendLimitExceeded.ABCICode(), res.Code, res.Log)

	ctx = e.nextBlockCtx()
	grant(sdk.NewCoins(sdk.NewInt64Coin("uvna", 1_000_000), sdk.NewInt64Coin(coin, 1_000_000)))
	e.finalize(t)
	res = e.finalize(t, e.signedTx(t, e.op, nil, start))[0]
	require.Zero(t, res.Code, res.Log)
	da, err := a.DeKeeper.DelegateAuthorizations.Get(e.nextBlockCtx(), collections.Join(uint64(9), delegate))
	require.NoError(t, err)
	require.True(t, da.RemainingSpend.AmountOf(coin).LT(math.NewInt(1_000_000)), da.RemainingSpend.String())
	require.True(t, da.RemainingSpend.AmountOf("uvna").LT(math.NewInt(1_000_000)), da.RemainingSpend.String())
}
