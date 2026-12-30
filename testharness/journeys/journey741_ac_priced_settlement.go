package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

func init() {
	Register(Journey{ID: 741, Area: "ex", Name: "Exchange settlement priced in another coin and in fiat; service-entry references under OPEN and CREDENTIAL modes",
		Run: RunExPricedSettlementJourney, Needs: []string{"council", "local"}})
}

// exOtherCoin returns a coin other than the native denom that cooluser holds, priced against the native denom by an
// enabled exchange rate the council creates when missing.
func exOtherCoin(ctx context.Context, client cosmosclient.Client) (string, error) {
	balances, err := banktypes.NewQueryClient(client.Context()).AllBalances(ctx, &banktypes.QueryAllBalancesRequest{Address: lib.COOLUSER_ADDRESS})
	if err != nil {
		return "", err
	}
	denom := ""
	for _, b := range balances.Balances {
		if b.Denom != tdtypes.BondDenom {
			denom = b.Denom
			break
		}
	}
	if denom == "" {
		return "", fmt.Errorf("cooluser holds no coin other than uvna: start the chain with scripts/setup_primary_validator.sh")
	}
	pair := &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_COIN, BaseAsset: denom, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: tdtypes.BondDenom}
	xrQ := xrtypes.NewQueryClient(client.Context())
	if _, err := xrQ.GetExchangeRate(ctx, pair); err != nil {
		if err := lib.CouncilAct(client, ctx, "price "+denom, &xrtypes.MsgCreateExchangeRate{Signer: lib.CouncilAuthority(), BaseAssetType: pair.BaseAssetType, BaseAsset: denom,
			QuoteAssetType: pair.QuoteAssetType, QuoteAsset: pair.QuoteAsset, Rate: 20_000, RateScale: 4, ValidityDuration: 24 * time.Hour}); err != nil {
			return "", err
		}
	}
	r, err := xrQ.GetExchangeRate(ctx, pair)
	if err != nil {
		return "", err
	}
	if !r.ExchangeRate.State {
		if err := lib.CouncilAct(client, ctx, "enable "+denom, &xrtypes.MsgSetExchangeRateState{Signer: lib.CouncilAuthority(), Id: r.ExchangeRate.Id, State: true}); err != nil {
			return "", err
		}
	}
	// A rate about to expire is fed again by cooluser, authorized by the council when needed.
	now, err := lib.BlockTime(client, ctx)
	if err != nil || r.ExchangeRate.Expires.After(now.Add(time.Hour)) {
		return denom, err
	}
	feeder := false
	for _, a := range r.Authorizations {
		feeder = feeder || (a.Feeder == lib.COOLUSER_ADDRESS && a.Expiration.After(now.Add(time.Hour)))
	}
	if !feeder {
		until := now.Add(365 * 24 * time.Hour).Truncate(time.Second)
		if err := lib.CouncilAct(client, ctx, "feed "+denom, &xrtypes.MsgGrantExchangeRateAuthorization{Signer: lib.CouncilAuthority(), XrId: r.ExchangeRate.Id,
			Feeder: lib.COOLUSER_ADDRESS, Expiration: &until, MaxDeviationBps: 1000}); err != nil {
			return "", err
		}
	}
	cool, err := client.Account(lib.COOLUSER_NAME)
	if err != nil {
		return "", err
	}
	_, err = lib.Send(client, ctx, cool, &xrtypes.MsgUpdateExchangeRate{Signer: lib.COOLUSER_ADDRESS, Id: r.ExchangeRate.Id, Rate: r.ExchangeRate.Rate,
		RateScale: r.ExchangeRate.RateScale, RateScaleSet: true})
	return denom, err
}

// RunExPricedSettlementJourney covers [MOD-AC-MSG-17] Cases B and C: fees paid in the pricing coin net of their
// deposit-bound portion, deposits and rewards converted to the native denom through Get Price, and fiat fees settled
// off-chain. It also covers the service-entry references of parties without an entry under OPEN and CREDENTIAL
// modes, the deposit created by a first mint, zero-fee exchanges, GF-CHECK-3 and the guards on a barred participation.
func RunExPricedSettlementJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	denom, err := exOtherCoin(ctx, client)
	if err != nil {
		return err
	}
	fiat, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	coin := lib.ExPricing{Type: cstypes.PricingAssetType_COIN, Asset: denom}
	fiatPricing := lib.ExPricing{Type: cstypes.PricingAssetType_FIAT, Asset: fiat}
	e, err := lib.NewEcosystem(client, ctx, "x741_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.PricingAssetType, m.PricingAsset = uint32(coin.Type), coin.Asset
	}, &actypes.MsgCreateRootAccreditation{IssuanceFees: 1001, VerificationFees: 333}, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION,
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	coinSchema, coinRoot := e.SchemaID, e.RootID
	fiatSchema, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.PricingAssetType, m.PricingAsset = uint32(fiatPricing.Type), fiatPricing.Asset
		m.PresentationMode = uint32(cstypes.PresentationMode_PRESENTATION_MODE_PUBLIC)
	})
	if err != nil {
		return err
	}
	fiatRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: fiatSchema, IssuanceFees: 3, VerificationFees: 2})
	if err != nil {
		return err
	}
	plainSchema, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
		m.CredentialFormat = uint32(cstypes.CredentialFormat_CREDENTIAL_FORMAT_SD_JWT)
		m.CredentialAnchoring = uint32(cstypes.CredentialAnchoring_CREDENTIAL_ANCHORING_NO_DIGEST)
		m.VerifierOnboardingMode = uint32(cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_CREDENTIAL)
		m.VerifierCredentialSchemaIds = []uint64{fiatSchema}
	})
	if err != nil {
		return err
	}
	plainRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: plainSchema, VerificationFees: 40})
	if err != nil {
		return err
	}
	is, err := lib.NewParticipant(client, ctx, "x741_i", e.ID, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION, detypes.MsgType_MSG_TYPE_START_ONBOARDING)
	if err != nil {
		return err
	}
	ve, err := lib.NewParticipant(client, ctx, "x741_v", e.ID, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
	if err != nil {
		return err
	}
	z, err := lib.NewCorporation(client, ctx, "x741_z", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	budget := sdk.NewCoins(sdk.NewInt64Coin(tdtypes.BondDenom, 100_000_000), sdk.NewInt64Coin(denom, 1_000_000))
	iVS, iAcct, iAddr, err := is.NewVSAccount(client, ctx, "x741_ivs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	vVS, vAcct, vAddr, err := ve.NewVSAccount(client, ctx, "x741_vvs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION)
	if err != nil {
		return err
	}
	zVS, zAcct, zAddr, err := z.NewVSAccount(client, ctx, "x741_zvs", budget, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE)
	if err != nil {
		return err
	}
	for _, payer := range []string{is.Policy, ve.Policy} {
		if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, payer, sdk.NewCoins(sdk.NewInt64Coin(denom, 1_000_000))); err != nil {
			return err
		}
	}
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	price, err := lib.ExPrice(client, ctx)
	if err != nil {
		return err
	}
	rate := params.TrustDepositRate
	rec := &lib.ExRecorder{C: &c, Client: client, Ctx: ctx, Price: price}
	rootOf := func(schema, id uint64, fee uint64) lib.ExBeneficiary {
		return lib.ExBeneficiary{ID: id, Fee: fee, Part: tdtypes.Participation{VsId: e.VsID, SchemaId: schema, Role: tdtypes.AccreditationRole_ECOSYSTEM}, Account: e.Policy}
	}
	payerOf := func(vsID, schema uint64, role tdtypes.AccreditationRole) tdtypes.Participation {
		return tdtypes.Participation{VsId: vsID, SchemaId: schema, Role: role}
	}
	digest := func(seed string) []byte { return lib.Digest(lib.Unique(seed)) }
	zero := math.LegacyZeroDec()

	// Case B, an issuer without an entry: the root is paid in the pricing coin, the deposits in uvna at Get Price.
	got, err := lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: coinSchema, IssuerVsId: iVS})
	c.Check("Find Beneficiaries of an issuer without an entry: the root", err == nil && lib.ExSameIDs(got, coinRoot), err, got)
	s, err := lib.ExSettle(client, ctx, coin, zero, rate, nil, rootOf(coinSchema, coinRoot, 1001))
	if err != nil {
		return err
	}
	native, err := lib.NativePrice(client, ctx, coin.Type, coin.Asset, math.NewInt(1001))
	if err != nil {
		return err
	}
	c.Check("Case B share: the coin fee net of its deposit-bound portion, the deposit on its Get Price value",
		s.Shares[0].ToAccount.AmountOf(denom).Equal(math.NewInt(1001).Sub(lib.ExFloor(math.NewInt(1001), rate))) && s.Shares[0].Deposit.Equal(lib.ExFloor(native, rate)), s)
	d0, _, err := lib.ExParticipation(client, ctx, payerOf(iVS, coinSchema, tdtypes.AccreditationRole_ISSUER))
	c.Check("no deposit before the issuer's first exchange", err == nil && d0 == nil, err, d0)
	msg := &actypes.MsgRecordCredentialIssuance{Corporation: is.Policy, Signer: iAddr, ExchangeId: lib.ExchangeID(), SchemaId: coinSchema, IssuerVsId: iVS,
		CredentialDigest: digest("x741-b1")}
	evs := rec.Record("Case B issuance by a service entry", iAcct, msg, s, is.Policy, iVS, payerOf(iVS, coinSchema, tdtypes.AccreditationRole_ISSUER), nil)
	ev := evs.First(actypes.EventTypeCredentialIssuance)
	c.Check("the issuance event names the service entry, no entry", ev.Uint("issuer_vs_id") == iVS && ev["issuer_accreditation_id"] == "", ev)
	d0, _, err = lib.ExParticipation(client, ctx, payerOf(iVS, coinSchema, tdtypes.AccreditationRole_ISSUER))
	c.Check("the first mint creates the participation's deposit, with no entry", err == nil && d0 != nil && len(d0.AccreditationIds) == 0 && d0.Tu.IsPositive() &&
		d0.SlashCount == 0 && !d0.Excluded, err, d0)

	// Case B presentation by a verifier without an entry of a credential of an issuer entry.
	evs, err = is.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: is.Policy, Signer: is.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: coinRoot, VsId: iVS, VerificationFees: 77})
	if err != nil {
		return err
	}
	iID, err := evs.First(actypes.EventTypeSelfCreateAccreditation).ID("accreditation_id")
	if err != nil {
		return err
	}
	issuerB := lib.ExBeneficiary{ID: iID, Fee: 77, Part: payerOf(iVS, coinSchema, tdtypes.AccreditationRole_ISSUER), Account: is.Policy}
	presentation := func(schema uint64) *actypes.MsgRecordCredentialPresentation {
		return &actypes.MsgRecordCredentialPresentation{Corporation: ve.Policy, Signer: vAddr, ExchangeId: lib.ExchangeID(), SchemaId: schema, VerifierVsId: vVS}
	}
	got, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: coinSchema, Verification: true, IssuerAccreditationId: iID, VerifierVsId: vVS})
	c.Check("Find Beneficiaries of a presentation by a verifier without an entry: the root once and the issuer", err == nil && lib.ExSameIDs(got, coinRoot, iID), err, got)
	s, err = lib.ExSettle(client, ctx, coin, zero, rate, nil, rootOf(coinSchema, coinRoot, 333), issuerB)
	if err != nil {
		return err
	}
	pmsg := presentation(coinSchema)
	pmsg.IssuerAccreditationId = iID
	evs = rec.Record("Case B presentation by a service entry", vAcct, pmsg, s, ve.Policy, vVS, payerOf(vVS, coinSchema, tdtypes.AccreditationRole_VERIFIER), nil)
	ev = evs.First(actypes.EventTypeCredentialPresentation)
	c.Check("the presentation event names the verifier's service entry", ev.Uint("verifier_vs_id") == vVS && ev["verifier_accreditation_id"] == "", ev)

	// Case B VUA reward: per share, in uvna, on the Get Price value.
	vuaB := lib.ExBeneficiary{ID: iID, Part: issuerB.Part, Account: is.Policy}
	s, err = lib.ExSettle(client, ctx, coin, zero, rate, &params.VuaRewardRate, rootOf(coinSchema, coinRoot, 333), issuerB)
	if err != nil {
		return err
	}
	pmsg = presentation(coinSchema)
	pmsg.IssuerAccreditationId, pmsg.VuaIssuerAccreditationId = iID, iID
	rec.Record("Case B presentation with a VUA reward", vAcct, pmsg, s, ve.Policy, vVS, payerOf(vVS, coinSchema, tdtypes.AccreditationRole_VERIFIER), &vuaB)

	// An entry whose window has not opened is a beneficiary branch for Find Beneficiaries, but no exchange may name it.
	later := lib.ChainNow(client, ctx).Add(time.Hour).Truncate(time.Second)
	evs, err = ve.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: ve.Policy, Signer: ve.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: coinRoot, VsId: ve.VsID, EffectiveFrom: &later, VerificationFees: 55})
	if err != nil {
		return err
	}
	futureID, err := evs.First(actypes.EventTypeSelfCreateAccreditation).ID("accreditation_id")
	if err != nil {
		return err
	}
	got, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: coinSchema, Verification: true, IssuerAccreditationId: futureID, VerifierVsId: vVS})
	c.Check("Find Beneficiaries accepts a future issuer entry and lists it", err == nil && lib.ExSameIDs(got, coinRoot, futureID), err, got)
	pmsg = presentation(coinSchema)
	pmsg.IssuerAccreditationId = futureID
	_, err = lib.Send(client, ctx, vAcct, pmsg)
	c.Check("a presentation naming an issuer entry not yet effective refused", lib.ErrIs(err, actypes.ErrNotEffective), err)
	pmsg = presentation(coinSchema)
	pmsg.IssuerAccreditationId, pmsg.VuaIssuerAccreditationId = iID, futureID
	_, err = lib.Send(client, ctx, vAcct, pmsg)
	c.Check("a VUA issuer entry not yet effective refused", lib.ErrIs(err, actypes.ErrNotEffective), err)

	// Case C: only the deposits and the reward move, in uvna at Get Price.
	s, err = lib.ExSettle(client, ctx, fiatPricing, zero, rate, nil, rootOf(fiatSchema, fiatRoot, 3))
	if err != nil {
		return err
	}
	fiatNative, err := lib.NativePrice(client, ctx, fiatPricing.Type, fiatPricing.Asset, math.NewInt(3))
	if err != nil {
		return err
	}
	c.Check("Case C share: nothing to the payee's account, the deposit on the Get Price value", s.Shares[0].ToAccount.IsZero() && s.Shares[0].Deposit.Equal(lib.ExFloor(fiatNative, rate)), s)
	rec.Record("Case C issuance by a service entry", iAcct, &actypes.MsgRecordCredentialIssuance{Corporation: is.Policy, Signer: iAddr, ExchangeId: lib.ExchangeID(),
		SchemaId: fiatSchema, IssuerVsId: iVS, CredentialDigest: digest("x741-c1")}, s, is.Policy, iVS, payerOf(iVS, fiatSchema, tdtypes.AccreditationRole_ISSUER), nil)
	s, err = lib.ExSettle(client, ctx, fiatPricing, zero, rate, &params.VuaRewardRate, rootOf(fiatSchema, fiatRoot, 2))
	if err != nil {
		return err
	}
	got, err = lib.ExBeneficiaries(client, ctx, &actypes.QueryFindBeneficiariesRequest{SchemaId: fiatSchema, Verification: true, IssuerVsId: iVS, VerifierVsId: vVS})
	c.Check("Find Beneficiaries when both parties have no entry: the root once", err == nil && lib.ExSameIDs(got, fiatRoot), err, got)
	pmsg = presentation(fiatSchema)
	pmsg.IssuerVsId, pmsg.VuaIssuerAccreditationId = iVS, iID
	rec.Record("Case C presentation with a VUA issuer entry of another schema", vAcct, pmsg, s, ve.Policy, vVS, payerOf(vVS, fiatSchema, tdtypes.AccreditationRole_VERIFIER), &vuaB)

	// The discount of the issuer's entry applies in the pricing asset, rounded down, before the conversion.
	for _, tc := range []struct {
		name     string
		pricing  lib.ExPricing
		fee      uint64
		discount string
	}{
		{"Case B", coin, 1001, "0.25"},
		{"Case C", fiatPricing, 3, "0.5"},
	} {
		schema, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
			m.PricingAssetType, m.PricingAsset = uint32(tc.pricing.Type), tc.pricing.Asset
			m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		})
		if err != nil {
			return err
		}
		root, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: schema, IssuanceFees: tc.fee})
		if err != nil {
			return err
		}
		discount := math.LegacyMustNewDecFromStr(tc.discount)
		entry, err := lib.ExOnboard(client, ctx, is, e.Corporation, tdtypes.AccreditationRole_ISSUER, root, iVS, nil, &actypes.MsgValidateOnboarding{IssuanceFeeDiscount: discount})
		if err != nil {
			return err
		}
		s, err := lib.ExSettle(client, ctx, tc.pricing, discount, rate, nil, rootOf(schema, root, tc.fee))
		if err != nil {
			return err
		}
		c.Check(tc.name+": the discounted fee is rounded down in the pricing asset", s.Shares[0].Priced.Equal(lib.ExFloor(math.NewIntFromUint64(tc.fee), math.LegacyOneDec().Sub(discount))), s)
		rec.Record(tc.name+" issuance discounted by the issuer's entry", iAcct, &actypes.MsgRecordCredentialIssuance{Corporation: is.Policy, Signer: iAddr,
			ExchangeId: lib.ExchangeID(), SchemaId: schema, IssuerAccreditationId: entry, CredentialDigest: digest("x741-d")}, s, is.Policy, iVS,
			payerOf(iVS, schema, tdtypes.AccreditationRole_ISSUER), nil)
	}

	// NO_DIGEST, CREDENTIAL verifier mode, zero fees.
	_, err = lib.Send(client, ctx, iAcct, &actypes.MsgRecordCredentialIssuance{Corporation: is.Policy, Signer: iAddr, ExchangeId: lib.ExchangeID(), SchemaId: plainSchema,
		IssuerVsId: iVS, CredentialDigest: digest("x741-n")})
	c.Check("a credential digest refused under NO_DIGEST", lib.ErrIs(err, actypes.ErrInvalidExchange, "credential_digest"), err)
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootOf(plainSchema, plainRoot, 0))
	if err != nil {
		return err
	}
	evs = rec.Record("a zero-fee issuance under NO_DIGEST", iAcct, &actypes.MsgRecordCredentialIssuance{Corporation: is.Policy, Signer: iAddr, ExchangeId: lib.ExchangeID(),
		SchemaId: plainSchema, IssuerVsId: iVS}, s, is.Policy, iVS, payerOf(iVS, plainSchema, tdtypes.AccreditationRole_ISSUER), nil)
	ev = evs.First(actypes.EventTypeCredentialIssuance)
	c.Check("the zero-fee issuance is recorded, with no digest and no mint", ev["exchange_id"] != "" && ev["credential_digest"] == "" && len(lib.ExMints(evs)) == 0, ev)
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootOf(plainSchema, plainRoot, 40))
	if err != nil {
		return err
	}
	pmsg = presentation(plainSchema)
	pmsg.IssuerVsId = iVS
	rec.Record("a verifier's service entry accepted under CREDENTIAL mode", vAcct, pmsg, s, ve.Policy, vVS, payerOf(vVS, plainSchema, tdtypes.AccreditationRole_VERIFIER), nil)
	_, err = lib.Send(client, ctx, iAcct, &actypes.MsgRecordCredentialPresentation{Corporation: is.Policy, Signer: iAddr, ExchangeId: lib.ExchangeID(), SchemaId: plainSchema,
		VerifierVsId: iVS, IssuerVsId: vVS})
	c.Check("a VS account not authorized for presentations refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)

	// GF-CHECK-3: a corporation that has not accepted the ecosystem's governance framework records nothing.
	_, err = lib.Send(client, ctx, zAcct, &actypes.MsgRecordCredentialIssuance{Corporation: z.Policy, Signer: zAddr, ExchangeId: lib.ExchangeID(), SchemaId: coinSchema,
		IssuerVsId: zVS, CredentialDigest: digest("x741-z")})
	c.Check("an issuer that has not accepted the ecosystem governance framework refused", lib.ErrIs(err, gftypes.ErrGFNotAccepted), err)

	// A barred participation records no entry-less exchange, and its corporation none in the ecosystem.
	exclude := func(excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: vVS, SchemaId: coinSchema,
			Role: tdtypes.AccreditationRole_VERIFIER, Excluded: excluded})
		return err
	}
	if err := exclude(true); err != nil {
		return err
	}
	pmsg = presentation(coinSchema)
	pmsg.IssuerAccreditationId = iID
	_, err = lib.Send(client, ctx, vAcct, pmsg)
	c.Check("an excluded participation's service entry refused", lib.ErrIs(err, actypes.ErrBarred, "participation"), err)
	pmsg = presentation(plainSchema)
	pmsg.IssuerVsId = iVS
	_, err = lib.Send(client, ctx, vAcct, pmsg)
	c.Check("its corporation refused under another schema of the ecosystem", lib.ErrIs(err, tdtypes.ErrEcosystemBarred), err)
	if err := exclude(false); err != nil {
		return err
	}
	s, err = lib.ExSettle(client, ctx, lib.ExNative, zero, rate, nil, rootOf(plainSchema, plainRoot, 40))
	if err != nil {
		return err
	}
	pmsg = presentation(plainSchema)
	pmsg.IssuerVsId = iVS
	rec.Record("the lifted participation records again", vAcct, pmsg, s, ve.Policy, vVS, payerOf(vVS, plainSchema, tdtypes.AccreditationRole_VERIFIER), nil)
	return c.Err()
}
