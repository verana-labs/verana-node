package journeys

import (
	"context"
	"time"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 706, Area: "ac", Name: "Onboarding escrow, settlement and trust units at native pricing", Run: RunAcEscrowJourney})
}

// acSameTransfers reports whether got holds exactly want, in order.
func acSameTransfers(got []lib.AcTransfer, want ...lib.AcTransfer) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// acIssuerEcosystem sets an issuer onboarding run by the root, valid for a year.
func acIssuerEcosystem(m *cstypes.MsgCreateCredentialSchema) {
	m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
	m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 365}
}

// RunAcEscrowJourney follows every coin of an onboarding priced in native denom: escrow, settlement, trust
// units, refunds, the delegate spend limit, an uncovered start and an onboarding without fees.
func RunAcEscrowJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	const fees = 1999
	bound := math.LegacyNewDec(fees).Mul(params.TrustDepositRate).TruncateInt()
	escrow := math.NewInt(fees).Add(bound)
	feesCoin, boundCoin, escrowCoin := lib.Uvna(math.NewInt(fees)).String(), lib.Uvna(bound).String(), lib.Uvna(escrow).String()
	paidCoin := lib.Uvna(math.NewInt(fees).Sub(bound)).String()
	e, err := lib.NewEcosystem(client, ctx, "ace_e", acIssuerEcosystem, &actypes.MsgCreateRootAccreditation{ValidationFees: fees},
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "ace_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING,
		detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST)
	if err != nil {
		return err
	}
	esc, pool := lib.AcEscrowAddress(), lib.AcPoolAddress()
	bal := func(addr string) math.Int { return c.Balance(client, ctx, addr) }
	// tu returns the trust units and their fiat cost basis of a participation.
	tu := func(vsID, schemaID uint64, role tdtypes.AccreditationRole) (math.LegacyDec, math.LegacyDec) {
		d, err := lib.AcDeposit(client, ctx, vsID, schemaID, role)
		if err != nil || d == nil {
			return math.LegacyZeroDec(), math.LegacyZeroDec()
		}
		return d.Tu, d.FiatCost
	}
	corporationTu := func(id uint64) (math.LegacyDec, math.LegacyDec) {
		r, err := tdtypes.NewQueryClient(client.Context()).GetTrustDeposit(ctx, &tdtypes.QueryGetTrustDepositRequest{CorporationId: id})
		if err != nil {
			return math.LegacyZeroDec(), math.LegacyZeroDec()
		}
		return r.TrustDeposit.Tu, r.TrustDeposit.FiatCost
	}
	get := func(id uint64) *actypes.Accreditation {
		r, err := lib.AcGet(client, ctx, id)
		if err != nil {
			c.Check("query accreditation", false, err)
		}
		return r
	}
	validate := func(id uint64) (lib.Events, error) {
		return e.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: e.Policy, Signer: e.DelegateAddr, Id: id,
			IssuanceFees: 10, VerificationFees: 20, IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
	}
	at := func(ev lib.Event) time.Time {
		t, _ := time.Parse(time.RFC3339, ev["now"])
		return t
	}

	// Start escrows the fees and their deposit-bound amount from the applicant and mints nothing.
	aBefore := bal(a.Policy)
	vua := math.LegacyMustNewDecFromStr("0.03")
	evs, err := a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer,
		ValidatorAccreditationId: e.RootID, VsId: a.VsID, ValidationFees: 11, IssuanceFees: 12, VerificationFees: 13, VuaRewardRate: &vua})
	ev := evs.First(actypes.EventTypeStartOnboarding)
	id := ev.Uint("accreditation_id")
	c.Check("start onboarding: event carries the escrow and its funder", err == nil && id > 0 && ev[actypes.AttributeKeyOnboardingFees] == feesCoin &&
		ev[actypes.AttributeKeyOnboardingDeposit] == boundCoin && ev[actypes.AttributeKeyOnboardingFundingAccount] == a.Policy && ev["now"] != "", err, ev)
	c.Check("start moves fees + deposit-bound amount from the applicant to the escrow only",
		acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: a.Policy, To: esc, Amount: escrowCoin}), lib.AcFormat(lib.AcTransfers(evs)))
	c.Check("applicant debited exactly", aBefore.Sub(bal(a.Policy)).Equal(escrow), aBefore.Sub(bal(a.Policy)))
	c.Check("no trust unit minted while pending", len(evs.Of(tdtypes.EventTypeMintTrustUnits)) == 0, evs.Of(tdtypes.EventTypeMintTrustUnits))
	acc := get(id)
	created := at(ev)
	c.Check("pending entry holds the requested fees and the escrow", acc != nil && acc.OnboardingState == actypes.OnboardingState_PENDING &&
		acc.ValidationFees == 11 && acc.IssuanceFees == 12 && acc.VerificationFees == 13 && acc.VuaRewardRate != nil && acc.VuaRewardRate.Equal(vua) &&
		acc.OnboardingFees == fees && acc.OnboardingDeposit == bound.Uint64() && acc.OnboardingFundingAccount == a.Policy &&
		acc.EffectiveFrom == nil && acc.EffectiveUntil == nil && acc.OnboardingExp == nil && acc.IssuanceFeeDiscount.IsZero() && acc.VerificationFeeDiscount.IsZero() &&
		acc.Created.Equal(created) && acc.OnboardingLastStateChange.Equal(created) && acc.OnboardingSummaryDigest == "", acc)
	d, err := lib.AcDeposit(client, ctx, a.VsID, e.SchemaID, acIssuer)
	c.Check("participation lists the pending entry, with no trust unit", err == nil && d != nil && len(d.AccreditationIds) == 1 && d.AccreditationIds[0] == id && d.Tu.IsZero(), err, d)

	// Validate settles the escrow: fees net of the validator's deposit-bound portion to the validator,
	// both deposit-bound amounts minted as trust units into the distribution pool.
	eBefore := bal(e.Policy)
	rootTu, rootFiat := tu(e.VsID, e.SchemaID, acEcosystem)
	aTu, aFiat := tu(a.VsID, e.SchemaID, acIssuer)
	eCoTu, eCoFiat := corporationTu(e.Corporation.ID)
	aCoTu, aCoFiat := corporationTu(a.ID)
	unit, err := lib.AcUnitPrice(client, ctx)
	if err != nil {
		return err
	}
	evs, err = validate(id)
	ev = evs.First(actypes.EventTypeValidateOnboarding)
	c.Check("validate: event carries what the escrow paid", err == nil && ev[actypes.AttributeKeyValidatorFees] == paidCoin &&
		ev[actypes.AttributeKeyValidatorFundingAccount] == e.Policy && ev[actypes.AttributeKeyValidatorDeposit] == boundCoin &&
		ev[actypes.AttributeKeyApplicantDeposit] == boundCoin, err, ev)
	c.Check("escrow pays the validator its net fees and the pool both deposit-bound amounts", acSameTransfers(lib.AcTransfers(evs),
		lib.AcTransfer{From: esc, To: e.Policy, Amount: paidCoin}, lib.AcTransfer{From: esc, To: pool, Amount: boundCoin}, lib.AcTransfer{From: esc, To: pool, Amount: boundCoin}),
		lib.AcFormat(lib.AcTransfers(evs)))
	c.Check("validator credited exactly", bal(e.Policy).Sub(eBefore).Equal(math.NewInt(fees).Sub(bound)), bal(e.Policy).Sub(eBefore))
	vm, am := lib.AcMints(evs, e.VsID, e.SchemaID, acEcosystem), lib.AcMints(evs, a.VsID, e.SchemaID, acIssuer)
	unitAfter, err := lib.AcUnitPrice(client, ctx)
	if err != nil {
		return err
	}
	c.Check("validator's deposit-bound amount minted at the peg value", len(vm) == 1 && lib.AcMintHolds(vm[0], bound, unit, unitAfter), vm)
	c.Check("applicant's deposit-bound amount minted at the peg value", len(am) == 1 && lib.AcMintHolds(am[0], bound, unit, unitAfter), am)
	if len(vm) == 1 && len(am) == 1 {
		gains := func(tuBefore, fiatBefore, tuAfter, fiatAfter math.LegacyDec, m lib.AcMint) bool {
			return tuAfter.Sub(tuBefore).Equal(m.MintedTu) && fiatAfter.Sub(fiatBefore).Equal(m.MintedFiat)
		}
		rt, rf := tu(e.VsID, e.SchemaID, acEcosystem)
		et, ef := corporationTu(e.Corporation.ID)
		c.Check("root participation and validator's trust deposit gain its trust units at their fiat cost", gains(rootTu, rootFiat, rt, rf, vm[0]) &&
			gains(eCoTu, eCoFiat, et, ef, vm[0]), rt.Sub(rootTu), " ", et.Sub(eCoTu))
		pt, pf := tu(a.VsID, e.SchemaID, acIssuer)
		ct, cf := corporationTu(a.ID)
		c.Check("applicant participation and trust deposit gain its trust units at their fiat cost", gains(aTu, aFiat, pt, pf, am[0]) &&
			gains(aCoTu, aCoFiat, ct, cf, am[0]), pt.Sub(aTu), " ", ct.Sub(aCoTu))
	}
	acc = get(id)
	validatedAt := at(ev)
	c.Check("entry validated with the agreed fees, its escrow cleared", acc != nil && acc.OnboardingState == actypes.OnboardingState_VALIDATED &&
		acc.ValidationFees == 0 && acc.IssuanceFees == 10 && acc.VerificationFees == 20 && acc.VuaRewardRate != nil && acc.VuaRewardRate.Equal(vua) &&
		acc.OnboardingFees == 0 && acc.OnboardingDeposit == 0 && acc.OnboardingFundingAccount == "" && acc.EffectiveFrom != nil && acc.EffectiveFrom.Equal(validatedAt) &&
		acc.OnboardingLastStateChange.Equal(validatedAt) && acc.Created.Equal(created), acc)

	// Renew escrows the validator's fees again; the entry stays active; withdrawing it refunds the funder.
	aBefore = bal(a.Policy)
	evs, err = a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id})
	ev = evs.First(actypes.EventTypeRenewOnboarding)
	c.Check("renew: event carries the escrow and its funder", err == nil && ev.Uint("accreditation_id") == id && ev[actypes.AttributeKeyOnboardingFees] == feesCoin &&
		ev[actypes.AttributeKeyOnboardingDeposit] == boundCoin && ev[actypes.AttributeKeyOnboardingFundingAccount] == a.Policy && ev["now"] != "", err, ev)
	c.Check("renew moves fees + deposit-bound amount to the escrow", acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: a.Policy, To: esc, Amount: escrowCoin}) &&
		aBefore.Sub(bal(a.Policy)).Equal(escrow), lib.AcFormat(lib.AcTransfers(evs)))
	acc = get(id)
	c.Check("renewal pending with its escrow, window unchanged", acc != nil && acc.OnboardingState == actypes.OnboardingState_PENDING && acc.OnboardingFees == fees &&
		acc.OnboardingDeposit == bound.Uint64() && acc.OnboardingFundingAccount == a.Policy && acc.EffectiveFrom.Equal(validatedAt) &&
		acc.OnboardingLastStateChange.Equal(at(ev)), acc)
	list, err := actypes.NewQueryClient(client.Context()).ListAccreditations(ctx, &actypes.QueryListAccreditationsRequest{VsId: a.VsID, OnlyValid: true})
	c.Check("an entry under renewal stays active", err == nil && len(list.Accreditations) == 1 && list.Accreditations[0].Id == id, err, list)
	evs, err = a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id})
	ev = evs.First(actypes.EventTypeWithdrawOnboardingRequest)
	c.Check("withdraw the renewal: outcome validated, escrow named", err == nil && ev[actypes.AttributeKeyOutcome] == actypes.OutcomeValidated &&
		ev[actypes.AttributeKeyOnboardingFees] == feesCoin && ev[actypes.AttributeKeyOnboardingDeposit] == boundCoin &&
		ev[actypes.AttributeKeyOnboardingFundingAccount] == a.Policy, err, ev)
	c.Check("escrow refunded to its funder", acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: esc, To: a.Policy, Amount: escrowCoin}) &&
		bal(a.Policy).Equal(aBefore), lib.AcFormat(lib.AcTransfers(evs)))
	acc = get(id)
	c.Check("entry back to validated, escrow cleared", acc != nil && acc.OnboardingState == actypes.OnboardingState_VALIDATED && acc.OnboardingFees == 0 &&
		acc.OnboardingDeposit == 0 && acc.OnboardingFundingAccount == "" && acc.OnboardingLastStateChange.Equal(at(ev)), acc)

	// A delegate's spend limit bounds the escrow it commits; a refund does not restore it.
	spender, spenderAddr, err := lib.Account(client, ctx, lib.Unique("ace_spender"))
	if err != nil {
		return err
	}
	limit := escrow.MulRaw(3).QuoRaw(2)
	if err := lib.GrantDelegateAuthorizationWithSpendViaGroup(client, ctx, a.Admin, a.Member, a.Policy, spenderAddr, spenderAddr,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST}, lib.Uvna(limit), nil); err != nil {
		return err
	}
	remaining := func() math.Int {
		r, err := detypes.NewQueryClient(client.Context()).GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: a.ID, Delegate: spenderAddr})
		if err != nil {
			return math.ZeroInt()
		}
		return r.DelegateAuthorization.RemainingSpend.AmountOf("uvna")
	}
	startBy := func() (uint64, error) {
		evs, err := lib.Send(client, ctx, spender, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: spenderAddr, Role: acIssuer,
			ValidatorAccreditationId: e.RootID, VsId: a.VsID})
		return evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id"), err
	}
	next, err := startBy()
	c.Check("a successor onboarding started by a delegate with a spend limit", err == nil && next > id, err)
	c.Check("the escrow is consumed from the delegate's spend limit", remaining().Equal(limit.Sub(escrow)), remaining())
	_, err = startBy()
	c.Check("a second pending process under the same validator refused", lib.ErrIs(err, actypes.ErrOverlap, "already pending"), err)
	_, err = lib.Send(client, ctx, spender, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: spenderAddr, Id: next})
	c.Check("withdrawn, the never-validated entry is deleted", err == nil && get(next) == nil && remaining().Equal(limit.Sub(escrow)), err, remaining())
	_, err = startBy()
	c.Check("an escrow beyond the remaining spend limit refused", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded), err)

	// A start the funding account cannot cover is refused; an onboarding without fees escrows and mints nothing.
	dear, err := e.CreateSchema(client, ctx, e.ID, acIssuerEcosystem)
	if err != nil {
		return err
	}
	dearRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: dear, ValidationFees: 100_000_000_000_000})
	if err != nil {
		return err
	}
	_, err = a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer, ValidatorAccreditationId: dearRoot, VsId: a.VsID})
	c.Check("an escrow the funding account cannot cover refused", lib.ErrIs(err, detypes.ErrNoFundingAccount), err)
	free, err := e.CreateSchema(client, ctx, e.ID, acIssuerEcosystem)
	if err != nil {
		return err
	}
	freeRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: free})
	if err != nil {
		return err
	}
	evs, err = a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer, ValidatorAccreditationId: freeRoot, VsId: a.VsID})
	ev = evs.First(actypes.EventTypeStartOnboarding)
	freeID := ev.Uint("accreditation_id")
	c.Check("a free start escrows nothing and names no funder", err == nil && freeID > 0 && ev[actypes.AttributeKeyOnboardingFees] == "0uvna" &&
		ev[actypes.AttributeKeyOnboardingDeposit] == "0uvna" && ev[actypes.AttributeKeyOnboardingFundingAccount] == "" && len(lib.AcTransfers(evs)) == 0 &&
		get(freeID) != nil && get(freeID).OnboardingFundingAccount == "", err, ev, lib.AcFormat(lib.AcTransfers(evs)))
	evs, err = validate(freeID)
	ev = evs.First(actypes.EventTypeValidateOnboarding)
	c.Check("a free validation pays and mints nothing", err == nil && ev[actypes.AttributeKeyValidatorFees] == "0uvna" && ev[actypes.AttributeKeyValidatorDeposit] == "0uvna" &&
		ev[actypes.AttributeKeyApplicantDeposit] == "0uvna" && ev[actypes.AttributeKeyValidatorFundingAccount] == "" && len(lib.AcTransfers(evs)) == 0 &&
		len(evs.Of(tdtypes.EventTypeMintTrustUnits)) == 0, err, ev, lib.AcFormat(lib.AcTransfers(evs)))
	vsFree, err := a.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}
	evs, err = a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer, ValidatorAccreditationId: freeRoot, VsId: vsFree})
	lone := evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id")
	d, derr := lib.AcDeposit(client, ctx, vsFree, free, acIssuer)
	c.Check("a first entry creates its participation's deposit", err == nil && derr == nil && d != nil && len(d.AccreditationIds) == 1 && d.AccreditationIds[0] == lone, err, derr, d)
	evs, err = a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: lone})
	d, derr = lib.AcDeposit(client, ctx, vsFree, free, acIssuer)
	c.Check("withdrawn, the entry is deleted with its deposit left empty", err == nil && derr == nil && d == nil && get(lone) == nil &&
		evs.First(actypes.EventTypeWithdrawOnboardingRequest)[actypes.AttributeKeyOutcome] == actypes.OutcomeDeleted && len(lib.AcTransfers(evs)) == 0, err, derr, d)
	return c.Err()
}
