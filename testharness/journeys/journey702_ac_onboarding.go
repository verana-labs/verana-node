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
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// RunOnboardingJourney covers Start, Withdraw, Validate and Renew Onboarding: the escrow of the
// validation fees and deposit, its refund, and its settlement to the validator and as trust units.
func RunOnboardingJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "onb_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 365}
	}, &actypes.MsgCreateRootAccreditation{ValidationFees: 1000},
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "onb_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING,
		detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST)
	if err != nil {
		return err
	}
	acQ := actypes.NewQueryClient(client.Context())
	tdQ := tdtypes.NewQueryClient(client.Context())
	get := func(id uint64) *actypes.Accreditation {
		r, err := acQ.GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{Id: id})
		if c.Absent(err) {
			return nil
		}
		if err != nil {
			return &actypes.Accreditation{}
		}
		return &r.Accreditation
	}
	unitsOf := func(schema, vsID uint64, role tdtypes.AccreditationRole) math.LegacyDec {
		r, err := tdQ.GetParticipationTrustDeposit(ctx, &tdtypes.QueryGetParticipationTrustDepositRequest{VsId: vsID, SchemaId: schema, Role: role})
		if err != nil {
			return math.LegacyZeroDec()
		}
		return r.ParticipationTrustDeposit.Tu
	}
	units := func(vsID uint64, role tdtypes.AccreditationRole) math.LegacyDec {
		return unitsOf(e.SchemaID, vsID, role)
	}
	params, err := tdQ.Params(ctx, &tdtypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	fees := math.NewInt(1000)
	deposit := math.LegacyNewDecFromInt(fees).Mul(params.Params.TrustDepositRate).TruncateInt()
	escrow := fees.Add(deposit)
	start := func() (lib.Events, error) {
		return a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
			ValidatorAccreditationId: e.RootID, VsId: a.VsID})
	}
	validate := func(id uint64, issuance uint64) (lib.Events, error) {
		return e.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: e.Policy, Signer: e.DelegateAddr, Id: id, IssuanceFees: issuance, VerificationFees: 5,
			IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
	}
	withdraw := func(id uint64) (lib.Events, error) {
		return a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id})
	}

	// Start escrows the validation fees and the deposit; withdrawing refunds them.
	before := c.Balance(client, ctx, a.Policy)
	evs, err := start()
	ev := evs.First(actypes.EventTypeStartOnboarding)
	id1 := ev.Uint("accreditation_id")
	c.Check("start onboarding", err == nil && ev[actypes.AttributeKeyOnboardingFees] == fees.String()+"uvna" && ev[actypes.AttributeKeyOnboardingDeposit] == deposit.String()+"uvna", err, ev)
	c.Check("applicant escrowed fees and deposit", before.Sub(c.Balance(client, ctx, a.Policy)).Equal(escrow), before.Sub(c.Balance(client, ctx, a.Policy)))
	acc := get(id1)
	c.Check("entry pending with its escrow", acc != nil && acc.OnboardingState == actypes.OnboardingState_PENDING && acc.EffectiveFrom == nil &&
		acc.OnboardingFundingAccount == a.Policy, acc)
	_, err = start()
	c.Check("a second request under the same validator refused", lib.ErrHas(err, "already pending"), err)
	evs, err = withdraw(id1)
	c.Check("withdraw the request", err == nil && evs.First(actypes.EventTypeWithdrawOnboardingRequest)[actypes.AttributeKeyOutcome] == actypes.OutcomeDeleted, err)
	c.Check("escrow refunded and entry deleted", c.Balance(client, ctx, a.Policy).Equal(before) && get(id1) == nil)

	// Validate pays the fees net of the validator's deposit and mints both deposits.
	evs, err = start()
	id2 := evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id")
	c.Check("start again", err == nil && id2 > 0, err)
	validatorBefore := c.Balance(client, ctx, e.Policy)
	evs, err = validate(id2, 10)
	paid := fees.Sub(deposit)
	c.Check("validator validates the entry", err == nil && evs.First(actypes.EventTypeValidateOnboarding)[actypes.AttributeKeyValidatorFees] == paid.String()+"uvna", err, evs.First(actypes.EventTypeValidateOnboarding))
	c.Check("validator paid the fees net of its deposit", c.Balance(client, ctx, e.Policy).Sub(validatorBefore).Equal(paid), c.Balance(client, ctx, e.Policy).Sub(validatorBefore))
	acc = get(id2)
	c.Check("entry validated with its fees and window", acc != nil && acc.OnboardingState == actypes.OnboardingState_VALIDATED && acc.EffectiveFrom != nil &&
		acc.EffectiveUntil != nil && acc.OnboardingExp != nil && acc.IssuanceFees == 10 && acc.OnboardingFees == 0, acc)
	c.Check("both deposits minted as trust units", units(a.VsID, tdtypes.AccreditationRole_ISSUER).IsPositive() && units(e.VsID, tdtypes.AccreditationRole_ECOSYSTEM).IsPositive())
	_, err = validate(id2, 10)
	c.Check("validating a validated entry refused", lib.ErrHas(err, "wrong onboarding state"), err)

	// Renew escrows again and keeps the fees of the entry.
	before = c.Balance(client, ctx, a.Policy)
	_, err = a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id2})
	c.Check("renew the entry", err == nil && get(id2).OnboardingState == actypes.OnboardingState_PENDING && before.Sub(c.Balance(client, ctx, a.Policy)).Equal(escrow), err)
	_, err = validate(id2, 20)
	c.Check("a renewal with other fees refused", lib.ErrHas(err, "keeps the fees"), err)
	exp := get(id2).OnboardingExp
	_, err = validate(id2, 10)
	acc = get(id2)
	c.Check("validate the renewal", err == nil && acc.OnboardingState == actypes.OnboardingState_VALIDATED && acc.OnboardingExp.After(*exp), err, acc)

	// Withdrawing a renewal refunds it and keeps the entry.
	before = c.Balance(client, ctx, a.Policy)
	_, err = a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id2})
	c.Check("renew again", err == nil, err)
	evs, err = withdraw(id2)
	c.Check("withdrawing a renewal keeps the validated entry", err == nil && evs.First(actypes.EventTypeWithdrawOnboardingRequest)[actypes.AttributeKeyOutcome] == actypes.OutcomeValidated &&
		get(id2).OnboardingState == actypes.OnboardingState_VALIDATED && c.Balance(client, ctx, a.Policy).Equal(before), err)
	_, err = withdraw(id2)
	c.Check("withdrawing a validated entry refused", lib.ErrHas(err, "wrong onboarding state"), err)

	// A renewal whose window ended is not validated: its applicant withdraws it, which deletes the entry.
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	setUntil := func(until time.Time) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetAccreditationEffectiveUntil{Corporation: e.Policy, Signer: e.DelegateAddr, Id: id2, EffectiveUntil: &until})
		return err
	}
	pastErr := setUntil(now.Truncate(time.Second))
	c.Check("an end in the past refused", lib.ErrHas(pastErr, "later than now"), pastErr)
	end := now.Add(20 * time.Second).Truncate(time.Second)
	c.Check("shorten the window of the entry", setUntil(end) == nil)
	before = c.Balance(client, ctx, a.Policy)
	_, err = a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id2})
	c.Check("renew before the window ends", err == nil && get(id2).OnboardingState == actypes.OnboardingState_PENDING, err)
	if err := lib.WaitForBlockTime(client, ctx, end.Add(2*time.Second)); err != nil {
		return err
	}
	acc = get(id2)
	c.Check("the pending renewal is not swept", acc != nil && acc.OnboardingState == actypes.OnboardingState_PENDING, acc)
	_, err = validate(id2, 10)
	c.Check("a renewal validated after its window ended refused", lib.ErrHas(err, "withdraw the request"), err)
	c.Check("the window of the pending renewal is not reopened", lib.ErrHas(setUntil(end.Add(time.Hour)), "not reopened"))
	evs, err = withdraw(id2)
	c.Check("withdrawing the renewal deletes the entry", err == nil && evs.First(actypes.EventTypeWithdrawOnboardingRequest)[actypes.AttributeKeyOutcome] == actypes.OutcomeDeleted &&
		get(id2) == nil && c.Balance(client, ctx, a.Policy).Equal(before), err)

	// Under FIAT or another coin, the applicant escrows twice the deposit-bound value of the fees,
	// halved at validation between the validator and itself; coin fees go to the validator net of that portion.
	currency, err := lib.MainFiatCurrency(client, ctx)
	if err != nil {
		return err
	}
	denom, err := otherCoin(ctx, client)
	if err != nil {
		return err
	}
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, a.Policy, sdk.NewCoins(sdk.NewInt64Coin(denom, 1_000_000))); err != nil {
		return err
	}
	rate := params.Params.TrustDepositRate
	depositOf := func(assetType cstypes.PricingAssetType, asset string, fees int64) (math.Int, error) {
		native, err := lib.NativePrice(client, ctx, assetType, asset, math.NewInt(fees))
		if err != nil {
			return math.Int{}, err
		}
		return math.LegacyNewDecFromInt(native).Mul(rate).MulInt64(2).TruncateInt(), nil
	}
	// fiat fees whose deposit-bound amount is odd, so that its halves differ
	fiatFees := int64(10)
	for f := int64(10); f < 60; f++ {
		if d, err := depositOf(cstypes.PricingAssetType_FIAT, currency, f); err == nil && d.IsPositive() && d.Int64()%2 == 1 {
			fiatFees = f
			break
		}
	}
	esc, pool := lib.AcEscrowAddress(), lib.AcPoolAddress()
	for _, tc := range []struct {
		name      string
		assetType cstypes.PricingAssetType
		asset     string
		fees      int64
	}{
		{"FIAT", cstypes.PricingAssetType_FIAT, currency, fiatFees},
		{"another coin", cstypes.PricingAssetType_COIN, denom, 1000},
	} {
		schema, err := e.CreateSchema(client, ctx, e.ID, func(m *cstypes.MsgCreateCredentialSchema) {
			m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
			m.PricingAssetType, m.PricingAsset = uint32(tc.assetType), tc.asset
		})
		if err != nil {
			return err
		}
		root, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: schema, ValidationFees: uint64(tc.fees)})
		if err != nil {
			return err
		}
		deposit, err := depositOf(tc.assetType, tc.asset, tc.fees)
		if err != nil {
			return err
		}
		coinFees := math.ZeroInt()
		if tc.assetType == cstypes.PricingAssetType_COIN {
			coinFees = math.NewInt(tc.fees).Sub(math.LegacyNewDec(tc.fees).Mul(rate).TruncateInt())
		}
		startHere := func() (uint64, lib.Events, error) {
			evs, err := a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
				ValidatorAccreditationId: root, VsId: a.VsID})
			return evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id"), evs, err
		}
		uvnaBefore, coinBefore := c.Balance(client, ctx, a.Policy), c.BalanceOf(client, ctx, a.Policy, denom)
		id, evs, err := startHere()
		// a feeder may move the rate around the transaction: the price read after it also stands
		if after, derr := depositOf(tc.assetType, tc.asset, tc.fees); derr == nil && evs.First(actypes.EventTypeStartOnboarding)[actypes.AttributeKeyOnboardingDeposit] == lib.Uvna(after).String() {
			deposit = after
		}
		escrowed := lib.Uvna(deposit).Add(sdk.NewCoin(denom, coinFees))
		c.Check(tc.name+": escrow of twice the deposit-bound value at Get Price", err == nil && uvnaBefore.Sub(c.Balance(client, ctx, a.Policy)).Equal(deposit), err,
			uvnaBefore.Sub(c.Balance(client, ctx, a.Policy)), " != ", deposit)
		c.Check(tc.name+": escrow of the fees net of their deposit-bound portion", coinBefore.Sub(c.BalanceOf(client, ctx, a.Policy, denom)).Equal(coinFees),
			coinBefore.Sub(c.BalanceOf(client, ctx, a.Policy, denom)), " != ", coinFees)
		c.Check(tc.name+": one transfer from the applicant to the escrow", acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: a.Policy, To: esc, Amount: escrowed.String()}),
			lib.AcFormat(lib.AcTransfers(evs)))
		if tc.assetType == cstypes.PricingAssetType_COIN {
			evs, err = a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id})
			c.Check(tc.name+": withdrawal refunds both denoms to the funder", err == nil && acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: esc, To: a.Policy, Amount: escrowed.String()}) &&
				c.Balance(client, ctx, a.Policy).Equal(uvnaBefore) && c.BalanceOf(client, ctx, a.Policy, denom).Equal(coinBefore), err, lib.AcFormat(lib.AcTransfers(evs)))
			if id, _, err = startHere(); err != nil {
				return err
			}
		}
		validatorUvna, validatorCoin := c.Balance(client, ctx, e.Policy), c.BalanceOf(client, ctx, e.Policy, denom)
		unit, err := lib.AcUnitPrice(client, ctx)
		if err != nil {
			return err
		}
		evs, err = validate(id, 0)
		unitAfter, uerr := lib.AcUnitPrice(client, ctx)
		if uerr != nil {
			return uerr
		}
		half := deposit.QuoRaw(2)
		ev := evs.First(actypes.EventTypeValidateOnboarding)
		c.Check(tc.name+": validation halves the deposit, the applicant taking the remainder", err == nil &&
			ev[actypes.AttributeKeyValidatorDeposit] == lib.Uvna(half).String() && ev[actypes.AttributeKeyApplicantDeposit] == lib.Uvna(deposit.Sub(half)).String(), err, ev)
		c.Check(tc.name+": validator credited the escrowed fees only", c.Balance(client, ctx, e.Policy).Equal(validatorUvna) &&
			c.BalanceOf(client, ctx, e.Policy, denom).Sub(validatorCoin).Equal(coinFees), c.BalanceOf(client, ctx, e.Policy, denom).Sub(validatorCoin))
		want := []lib.AcTransfer{{From: esc, To: pool, Amount: lib.Uvna(half).String()}, {From: esc, To: pool, Amount: lib.Uvna(deposit.Sub(half)).String()}}
		if coinFees.IsPositive() {
			want = append([]lib.AcTransfer{{From: esc, To: e.Policy, Amount: sdk.NewCoin(denom, coinFees).String()}}, want...)
		}
		c.Check(tc.name+": the escrow pays the validator its coin fees and the pool both halves", acSameTransfers(lib.AcTransfers(evs), want...), lib.AcFormat(lib.AcTransfers(evs)))
		vm, am := lib.AcMints(evs, e.VsID, schema, tdtypes.AccreditationRole_ECOSYSTEM), lib.AcMints(evs, a.VsID, schema, tdtypes.AccreditationRole_ISSUER)
		c.Check(tc.name+": both halves minted as trust units at the peg value", len(vm) == 1 && len(am) == 1 && lib.AcMintHolds(vm[0], half, unit, unitAfter) &&
			lib.AcMintHolds(am[0], deposit.Sub(half), unit, unitAfter) && unitsOf(schema, e.VsID, tdtypes.AccreditationRole_ECOSYSTEM).IsPositive() &&
			unitsOf(schema, a.VsID, tdtypes.AccreditationRole_ISSUER).IsPositive(), vm, am)
	}
	return c.Err()
}

// otherCoin returns a coin other than the native denom that cooluser holds, priced against the native
// denom by an enabled exchange rate the council creates when missing.
func otherCoin(ctx context.Context, client cosmosclient.Client) (string, error) {
	balances, err := banktypes.NewQueryClient(client.Context()).AllBalances(ctx, &banktypes.QueryAllBalancesRequest{Address: lib.COOLUSER_ADDRESS})
	if err != nil {
		return "", err
	}
	denom := ""
	for _, b := range balances.Balances {
		if b.Denom != "uvna" {
			denom = b.Denom
			break
		}
	}
	if denom == "" {
		return "", fmt.Errorf("cooluser holds no coin other than uvna: start the chain with scripts/setup_primary_validator.sh")
	}
	council := lib.CouncilAuthority()
	pair := &xrtypes.QueryGetExchangeRateRequest{BaseAssetType: cstypes.PricingAssetType_COIN, BaseAsset: denom, QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna"}
	xrQ := xrtypes.NewQueryClient(client.Context())
	if _, err := xrQ.GetExchangeRate(ctx, pair); err != nil {
		if err := lib.CouncilAct(client, ctx, "price "+denom, &xrtypes.MsgCreateExchangeRate{Signer: council, BaseAssetType: pair.BaseAssetType, BaseAsset: denom,
			QuoteAssetType: pair.QuoteAssetType, QuoteAsset: pair.QuoteAsset, Rate: 20_000, RateScale: 4, ValidityDuration: 24 * time.Hour}); err != nil {
			return "", err
		}
	}
	r, err := xrQ.GetExchangeRate(ctx, pair)
	if err != nil {
		return "", err
	}
	if !r.ExchangeRate.State {
		err = lib.CouncilAct(client, ctx, "enable "+denom, &xrtypes.MsgSetExchangeRateState{Signer: council, Id: r.ExchangeRate.Id, State: true})
	}
	return denom, err
}
