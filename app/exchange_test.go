package app

import (
	"bytes"
	"testing"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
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

// exchangeApp is corporation 4, controlling ecosystem 5 and holding the root
// entry of schema 11 (100 per issuance, 50 per verification), and corporation
// 9, holding an ISSUER entry under it (40 per verification) on service entry
// issuerVS, whose VS account exec records the exchanges. 1 USD is 3uvna and
// 1stake 2uvna.
type exchangeApp struct {
	*feeGranterEnv
	issuerVS, issuerID uint64
}

// newExchangeApp commits the world of exchangeApp with schema 11 priced in
// asset and the VS account limits of issuerVS.
func newExchangeApp(t *testing.T, assetType cstypes.PricingAssetType, asset string, spendLimit, feeSpendLimit sdk.Coins) *exchangeApp {
	t.Helper()
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	past := e.now.Add(-time.Hour).Unix()
	for id, r := range map[uint64]xrtypes.ExchangeRateRecord{
		1:  {BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD", Rate: 3},
		78: {BaseAssetType: cstypes.PricingAssetType_COIN, BaseAsset: sdk.DefaultBondDenom, Rate: 2},
	} {
		r.QuoteAssetType, r.QuoteAsset, r.State = cstypes.PricingAssetType_COIN, "uvna", true
		r.ValidityDuration, r.Updated, r.Expires = 3600, e.now.Unix(), e.now.Add(time.Hour).Unix()
		require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, id, r))
	}
	issuerCo := cotypes.Corporation{Id: 9, PolicyAddress: e.other.String(), AcceptedNgfVersion: 1}
	require.NoError(t, a.CoKeeper.SetCorporation(ctx, issuerCo))
	require.NoError(t, a.CoKeeper.CorporationByPolicyAddr.Set(ctx, e.other, issuerCo.Id))

	corp, other := e.corp.String(), e.other.String()
	rootVS, err := vskeeper.NewMsgServerImpl(a.VsKeeper).RegisterVerifiableService(ctx,
		&vstypes.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:root.example"})
	require.NoError(t, err)
	issuerVS, err := a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 9, PolicyAddress: other}, e.other, "did:web:issuer.example", "", math.ZeroInt())
	require.NoError(t, err)
	period := time.Hour
	_, err = vskeeper.NewMsgServerImpl(a.VsKeeper).UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{
		Corporation: other, Signer: other, VsId: issuerVS, VsAccount: e.execAddr().String(),
		VsAccountMsgTypes: []detypes.MsgType{
			detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE, detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_PRESENTATION,
		},
		VsAccountSpendLimit: spendLimit, VsAccountPeriod: &period, VsAccountFeeSpendLimit: feeSpendLimit,
	})
	require.NoError(t, err)
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 5, ectypes.EcosystemRecord{VsId: rootVS.Id, Created: past, Language: "en", ActiveVersion: 1}))
	require.NoError(t, a.CredentialschemaKeeper.CredentialSchema.Set(ctx, 11, cstypes.CredentialSchemaRecord{
		EcosystemId:                       5,
		IssuerOnboardingMode:              cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS,
		VerifierOnboardingMode:            cstypes.VerifierOnboardingMode_VERIFIER_ONBOARDING_MODE_OPEN,
		PricingAssetType:                  assetType,
		PricingAsset:                      asset,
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
	e.finalize(t)
	return &exchangeApp{feeGranterEnv: e, issuerVS: issuerVS, issuerID: issuerID}
}

// Corporation 9 issues under the root of schema 11 and verifies without an
// entry, through the VS account of its service entry.
func TestCredentialExchanges_App(t *testing.T) {
	x := newExchangeApp(t, cstypes.PricingAssetType_COIN, "uvna", sdk.NewCoins(sdk.NewInt64Coin("uvna", 1000)), nil)
	e, a := x.feeGranterEnv, x.app
	ctx := e.nextBlockCtx()
	other, vsAccount := e.other.String(), e.execAddr().String()
	issuerVS, issuerID := x.issuerVS, x.issuerID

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
	_, err := ms.RecordCredentialIssuance(ctx, &actypes.MsgRecordCredentialIssuance{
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
	byPolicy := &actypes.MsgRecordCredentialPresentation{
		Corporation: other, Signer: other, ExchangeId: "8a1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
		SchemaId: 11, VerifierVsId: issuerVS, IssuerAccreditationId: issuerID,
	}
	_, err = ms.RecordCredentialPresentation(ctx, byPolicy)
	require.ErrorIs(t, err, detypes.ErrVSAccountNotAuthorized)

	// A VS account the entry does not authorize for the message type.
	cctx, _ = ctx.CacheContext()
	vs, err := a.VsKeeper.VerifiableServices.Get(cctx, issuerVS)
	require.NoError(t, err)
	vs.MsgTypes = []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE}
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(cctx, issuerVS, vs))
	_, err = ms.RecordCredentialPresentation(cctx, &actypes.MsgRecordCredentialPresentation{
		Corporation: other, Signer: vsAccount, ExchangeId: "8a1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
		SchemaId: 11, VerifierVsId: issuerVS, IssuerAccreditationId: issuerID,
	})
	require.ErrorIs(t, err, detypes.ErrAuthzMsgTypeNotFound)
	_, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, detypes.ErrAuthzMsgTypeNotFound.ABCICode(), code)

	// The corporation account records no exchange, even as the VS account of
	// the entry, which only a genesis can set.
	cctx, _ = ctx.CacheContext()
	vs, err = a.VsKeeper.VerifiableServices.Get(cctx, issuerVS)
	require.NoError(t, err)
	vs.VsAccount = e.other
	require.NoError(t, a.VsKeeper.VerifiableServices.Set(cctx, issuerVS, vs))
	_, err = ms.RecordCredentialPresentation(cctx, byPolicy)
	require.ErrorIs(t, err, detypes.ErrVSAccountNotAuthorized)
}

// recordIssuance delivers a Record Credential Issuance of the issuer entry in
// a transaction of exec whose fee corporation 9 grants. It returns the result,
// the fee the VS fee allowance paid, and the balance deltas of corporation 4,
// corporation 9 (as amounts paid) and the pool with the fee collector.
func (x *exchangeApp) recordIssuance(t *testing.T, digest []byte) (*abci.ExecTxResult, sdk.Coins, [3]sdk.Coins) {
	t.Helper()
	e, a := x.feeGranterEnv, x.app
	collected := []sdk.AccAddress{authtypes.NewModuleAddress(dstypes.ModuleName), authtypes.NewModuleAddress(authtypes.FeeCollectorName)}
	balances := func() [3]sdk.Coins {
		ctx := a.NewContext(true)
		return [3]sdk.Coins{
			a.BankKeeper.GetAllBalances(ctx, e.corp), a.BankKeeper.GetAllBalances(ctx, e.other),
			a.BankKeeper.GetAllBalances(ctx, collected[0]).Add(a.BankKeeper.GetAllBalances(ctx, collected[1])...),
		}
	}
	canSpend := func() sdk.Coins {
		got, err := a.FeeGrantKeeper.GetAllowance(a.NewContext(true), e.other, e.execAddr())
		require.NoError(t, err)
		inner, err := got.(*feegrant.AllowedMsgAllowance).GetAllowance()
		require.NoError(t, err)
		return inner.(*feegrant.PeriodicAllowance).PeriodCanSpend
	}
	validUntil := e.now.Add(24 * time.Hour)
	before, spendable := balances(), canSpend()
	res := e.finalize(t, e.signedTx(t, e.exec, e.other, &actypes.MsgRecordCredentialIssuance{
		Corporation: e.other.String(), Signer: e.execAddr().String(), ExchangeId: "6f1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
		SchemaId: 11, IssuerAccreditationId: x.issuerID, CredentialDigest: digest, CredentialValidUntil: &validUntil,
	}))[0]
	after, fee := balances(), spendable.Sub(canSpend()...)
	require.True(t, fee.IsAllPositive())
	return res, fee, [3]sdk.Coins{after[0].Sub(before[0]...), before[1].Sub(after[1]...), after[2].Sub(before[2]...)}
}

// An issuance priced in a fiat currency or in another coin, delivered in a
// transaction of the VS account whose fee corporation 9 grants.
func TestCredentialExchanges_PricedOffNative_App(t *testing.T) {
	tests := []struct {
		name      string
		assetType cstypes.PricingAssetType
		asset     string
		budget    string
		native    int64
		toRoot    string
		refused   bool
	}{
		// The root's 100 USD is 300uvna; only the deposit-bound amounts move.
		{"fiat", cstypes.PricingAssetType_FIAT, "USD", "1000uvna", 300, "", false},
		// The root's 100stake is 200uvna; it receives 95stake, its deposit-bound 5stake paid in uvna.
		{"another coin", cstypes.PricingAssetType_COIN, sdk.DefaultBondDenom, "1000stake,1000uvna", 200, "95stake", false},
		// The root is credited its 95stake before the budget refuses: all of it is undone.
		{"budget short", cstypes.PricingAssetType_COIN, sdk.DefaultBondDenom, "1uvna", 200, "95stake", true},
		// Every consumed denom must be listed by the budget.
		{"budget omits the pricing coin", cstypes.PricingAssetType_COIN, sdk.DefaultBondDenom, "1000uvna", 200, "95stake", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			budget, err := sdk.ParseCoinsNormalized(tc.budget)
			require.NoError(t, err)
			x := newExchangeApp(t, tc.assetType, tc.asset, budget, sdk.NewCoins(sdk.NewInt64Coin("uvna", 1e11)))
			a := x.app
			deposit := math.LegacyNewDec(tc.native).Mul(a.TrustdepositKeeper.GetParams(a.NewContext(true)).TrustDepositRate).TruncateInt()
			require.True(t, deposit.IsPositive())
			digest := bytes.Repeat([]byte{9}, 48)

			res, fee, delta := x.recordIssuance(t, digest)
			ctx := a.NewContext(true)
			b, _, err := a.VsKeeper.GetVsAccountBudget(ctx, x.issuerVS)
			require.NoError(t, err)
			_, _, anchored, err := a.DiKeeper.DigestAnchor(ctx, digest)
			require.NoError(t, err)
			if tc.refused {
				require.Equal(t, detypes.ModuleName, res.Codespace, res.Log)
				require.Equal(t, detypes.ErrAuthzSpendLimitExceeded.ABCICode(), res.Code)
				// Only the transaction fee left corporation 9.
				require.Empty(t, delta[0])
				require.Equal(t, fee.String(), delta[1].String())
				require.Equal(t, fee.String(), delta[2].String())
				require.Equal(t, budget, b.RemainingSpend)
				require.False(t, anchored)
				return
			}
			require.Zero(t, res.Code, res.Log)
			toRoot, err := sdk.ParseCoinsNormalized(tc.toRoot)
			require.NoError(t, err)
			debit := toRoot.Add(sdk.NewCoin("uvna", deposit.MulRaw(2)))
			require.Equal(t, toRoot.String(), delta[0].String())
			require.Equal(t, debit.Add(fee...).String(), delta[1].String())
			require.Equal(t, fee.Add(sdk.NewCoin("uvna", deposit.MulRaw(2))).String(), delta[2].String())
			require.Equal(t, budget.Sub(debit...).String(), b.RemainingSpend.String())
			require.True(t, anchored)
		})
	}
}

// root returns the root entry of schema 11, the validator of the issuer entry.
func (x *exchangeApp) root(t *testing.T, ctx sdk.Context) actypes.AccreditationRecord {
	t.Helper()
	issuer, err := x.app.AcKeeper.GetStoredAccreditation(ctx, x.issuerID)
	require.NoError(t, err)
	root, err := x.app.AcKeeper.GetStoredAccreditation(ctx, issuer.ValidatorAccreditationId)
	require.NoError(t, err)
	return root
}

// An exchange rate that is absent, disabled or expired refuses an exchange
// priced in another coin or in FIAT, before any debit.
func TestCredentialExchanges_RateNotUsable_App(t *testing.T) {
	for _, pricing := range []struct {
		name      string
		assetType cstypes.PricingAssetType
		asset     string
		rateID    uint64
	}{
		{"fiat", cstypes.PricingAssetType_FIAT, "USD", 1},
		{"another coin", cstypes.PricingAssetType_COIN, sdk.DefaultBondDenom, 78},
	} {
		for _, tc := range []struct {
			name string
			edit func(r *xrtypes.ExchangeRateRecord, now time.Time)
			err  error
		}{
			{"absent", nil, xrtypes.ErrExchangeRateNotFound},
			{"disabled", func(r *xrtypes.ExchangeRateRecord, _ time.Time) { r.State = false }, xrtypes.ErrExchangeRateNotActive},
			{"expired", func(r *xrtypes.ExchangeRateRecord, now time.Time) { r.Expires = now.Unix() }, xrtypes.ErrExchangeRateExpired},
		} {
			t.Run(pricing.name+"/"+tc.name, func(t *testing.T) {
				budget := sdk.NewCoins(sdk.NewInt64Coin("uvna", 1000), sdk.NewInt64Coin(sdk.DefaultBondDenom, 1000))
				x := newExchangeApp(t, pricing.assetType, pricing.asset, budget, nil)
				e, a := x.feeGranterEnv, x.app
				ctx := e.nextBlockCtx()
				r, err := a.XrKeeper.ExchangeRates.Get(ctx, pricing.rateID)
				require.NoError(t, err)
				if tc.edit == nil {
					require.NoError(t, a.XrKeeper.ExchangeRates.Remove(ctx, pricing.rateID))
				} else {
					tc.edit(&r, ctx.BlockTime())
					require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, pricing.rateID, r))
				}
				funds := a.BankKeeper.GetAllBalances(ctx, e.other)
				digest := bytes.Repeat([]byte{9}, 48)
				validUntil := e.now.Add(24 * time.Hour)
				_, err = ackeeper.NewMsgServerImpl(a.AcKeeper).RecordCredentialIssuance(ctx, &actypes.MsgRecordCredentialIssuance{
					Corporation: e.other.String(), Signer: e.execAddr().String(), ExchangeId: "6f1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
					SchemaId: 11, IssuerAccreditationId: x.issuerID, CredentialDigest: digest, CredentialValidUntil: &validUntil,
				})
				require.ErrorIs(t, err, tc.err)
				require.Equal(t, funds, a.BankKeeper.GetAllBalances(ctx, e.other))
				b, _, err := a.VsKeeper.GetVsAccountBudget(ctx, x.issuerVS)
				require.NoError(t, err)
				require.Equal(t, budget, b.RemainingSpend)
			})
		}
	}
}

// A barred beneficiary is left out of the settlement and does not abort it:
// the presentation pays the issuer entry only.
func TestCredentialExchanges_BarredBeneficiary_App(t *testing.T) {
	x := newExchangeApp(t, cstypes.PricingAssetType_COIN, "uvna", sdk.NewCoins(sdk.NewInt64Coin("uvna", 1000)), nil)
	e, a := x.feeGranterEnv, x.app
	ctx := e.nextBlockCtx()
	root := x.root(t, ctx)
	_, err := a.TrustdepositKeeper.SetParticipationExclusion(ctx, root.Participation(), true)
	require.NoError(t, err)
	tu := func(p tdtypes.Participation) math.LegacyDec {
		d, err := a.TrustdepositKeeper.GetParticipation(ctx, p)
		require.NoError(t, err)
		return d.Tu
	}
	issuer := tdtypes.Participation{VsId: x.issuerVS, SchemaId: 11, Role: tdtypes.AccreditationRole_ISSUER}
	rootTu, rootFunds := tu(root.Participation()), a.BankKeeper.GetBalance(ctx, e.corp, "uvna")

	_, err = ackeeper.NewMsgServerImpl(a.AcKeeper).RecordCredentialPresentation(ctx, &actypes.MsgRecordCredentialPresentation{
		Corporation: e.other.String(), Signer: e.execAddr().String(), ExchangeId: "7a1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
		SchemaId: 11, VerifierVsId: x.issuerVS, IssuerAccreditationId: x.issuerID,
	})
	require.NoError(t, err)
	require.Equal(t, rootTu, tu(root.Participation()))
	require.Equal(t, rootFunds, a.BankKeeper.GetBalance(ctx, e.corp, "uvna"))
	require.True(t, tu(issuer).IsPositive())
	bound := math.LegacyNewDec(40).Mul(a.TrustdepositKeeper.GetParams(ctx).TrustDepositRate).TruncateInt()
	b, _, err := a.VsKeeper.GetVsAccountBudget(ctx, x.issuerVS)
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewCoin("uvna", math.NewInt(1000-40).Sub(bound))), b.RemainingSpend)
}

// An exchange with no fee debits nothing, leaves the budget and still emits its event.
func TestCredentialExchanges_NoFee_App(t *testing.T) {
	budget := sdk.NewCoins(sdk.NewInt64Coin("uvna", 1000))
	x := newExchangeApp(t, cstypes.PricingAssetType_COIN, "uvna", budget, nil)
	e, a := x.feeGranterEnv, x.app
	ctx := e.nextBlockCtx()
	issuer, err := a.AcKeeper.GetStoredAccreditation(ctx, x.issuerID)
	require.NoError(t, err)
	root := x.root(t, ctx)
	root.IssuanceFees = 0
	require.NoError(t, a.AcKeeper.SetAccreditation(ctx, issuer.ValidatorAccreditationId, root))
	funds := a.BankKeeper.GetAllBalances(ctx, e.other)
	validUntil := e.now.Add(24 * time.Hour)

	_, err = ackeeper.NewMsgServerImpl(a.AcKeeper).RecordCredentialIssuance(ctx, &actypes.MsgRecordCredentialIssuance{
		Corporation: e.other.String(), Signer: e.execAddr().String(), ExchangeId: "6f1c2d3e-4b5a-4c6d-8e7f-9a0b1c2d3e4f",
		SchemaId: 11, IssuerAccreditationId: x.issuerID, CredentialDigest: bytes.Repeat([]byte{9}, 48), CredentialValidUntil: &validUntil,
	})
	require.NoError(t, err)
	require.Equal(t, funds, a.BankKeeper.GetAllBalances(ctx, e.other))
	b, _, err := a.VsKeeper.GetVsAccountBudget(ctx, x.issuerVS)
	require.NoError(t, err)
	require.Equal(t, budget, b.RemainingSpend)
	var found bool
	for _, ev := range ctx.EventManager().Events() {
		found = found || ev.Type == actypes.EventTypeCredentialIssuance
	}
	require.True(t, found)
}

// AUTHZ-CHECK-4: corporation 9's fee allowance to exec, granted for another of
// its entries, does not pay for an exchange of an entry without a fee spend limit.
func TestCredentialExchanges_FeeGrantNeedsTheEntryFeeSpendLimit_App(t *testing.T) {
	x := newExchangeApp(t, cstypes.PricingAssetType_COIN, "uvna", sdk.NewCoins(sdk.NewInt64Coin("uvna", 1000)), nil)
	e, a := x.feeGranterEnv, x.app
	ctx := e.nextBlockCtx()
	other := e.other.String()
	vsID, err := a.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 9, PolicyAddress: other}, e.other, "did:web:issuer2.example", "", math.ZeroInt())
	require.NoError(t, err)
	_, err = vskeeper.NewMsgServerImpl(a.VsKeeper).UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{
		Corporation: other, Signer: other, VsId: vsID, VsAccount: e.execAddr().String(),
		VsAccountMsgTypes:      []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE},
		VsAccountFeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 1e11)),
	})
	require.NoError(t, err)
	e.finalize(t)

	digest := bytes.Repeat([]byte{9}, 48)
	res, fee, delta := x.recordIssuance(t, digest)
	require.Equal(t, detypes.ModuleName, res.Codespace, res.Log)
	require.Equal(t, detypes.ErrVSAccountFeeGrantNotEnabled.ABCICode(), res.Code)
	require.Empty(t, delta[0])
	require.Equal(t, fee.String(), delta[1].String())
	_, _, anchored, err := a.DiKeeper.DigestAnchor(a.NewContext(true), digest)
	require.NoError(t, err)
	require.False(t, anchored)
}
