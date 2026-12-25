package journeys

import (
	"context"

	"cosmossdk.io/math"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 320, Area: "de", Name: "FUND-CHECK through a delegate: sponsor, fallback, no funding account, credits and refunds", Run: RunDeFundCheckJourney, Needs: []string{"council"}})
}

// RunDeFundCheckJourney covers FUND-CHECK-1 and FUND-CHECK-2 for messages a delegate executes, and AUTHZ-CHECK-1
// step 3: the consumed amount is what the method debits for the corporation, whichever account funds it.
func RunDeFundCheckJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureRegistrationDeposit(client, ctx); err != nil {
		return err
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	a, err := lib.NewCorporation(client, ctx, "de320_a")
	if err != nil {
		return err
	}
	s, err := lib.NewCorporation(client, ctx, "de320_s")
	if err != nil {
		return err
	}
	d, dAddr, err := lib.DeNewDelegate(client, ctx, a, "de320_d", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	if _, err := lib.DeGrant(client, ctx, a, &detypes.MsgGrantDelegateAuthorization{Grantee: dAddr,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}, AuthzSpendLimit: lib.Uvna(deposit.MulRaw(4))}); err != nil {
		return err
	}
	remaining := func() math.Int {
		da, err := lib.DeAuthorization(client, ctx, a.ID, dAddr)
		if err != nil {
			return math.NewInt(-1)
		}
		return da.RemainingSpend.AmountOf("uvna")
	}
	type paid struct {
		evs         lib.Events
		err         error
		byA, byS    math.Int
		funder      string
		couldNotPay lib.Event
	}
	register := func() paid {
		a0, s0 := c.Balance(client, ctx, a.Policy), c.Balance(client, ctx, s.Policy)
		evs, err := lib.Send(client, ctx, d, &vstypes.MsgRegisterVerifiableService{Corporation: a.Policy, Signer: dAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
		return paid{evs: evs, err: err, byA: a0.Sub(c.Balance(client, ctx, a.Policy)), byS: s0.Sub(c.Balance(client, ctx, s.Policy)),
			funder: evs.First(vstypes.EventTypeRegisterVerifiableService)[vstypes.AttributeKeyFundingAccount], couldNotPay: evs.First(detypes.EventTypeSponsorCouldNotPay)}
	}
	alerted := func(p paid) bool {
		e := p.couldNotPay
		return e.Uint(detypes.AttributeKeySponsorCorporationID) == s.ID && e.Uint(detypes.AttributeKeySponsoredCorporationID) == a.ID &&
			e[detypes.AttributeKeyMsgType] == detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE.String() && e[detypes.AttributeKeyTotals] == lib.Uvna(deposit).String()
	}
	responsor := func(grant *detypes.MsgGrantSponsorship) error {
		if _, err := s.Propose(client, ctx, &detypes.MsgRevokeSponsorship{Corporation: s.Policy, Signer: s.Policy, SponsoredCorporationId: a.ID}); err != nil {
			return err
		}
		return s.Sponsor(client, ctx, a, grant)
	}
	drain := func(co *lib.Corporation, keep math.Int) error {
		bal := c.Balance(client, ctx, co.Policy)
		if bal.LTE(keep) {
			return nil
		}
		_, err := co.Propose(client, ctx, &banktypes.MsgSend{FromAddress: co.Policy, ToAddress: lib.PlatformFaucetAddress(client), Amount: lib.Uvna(bal.Sub(keep))})
		return err
	}

	// FUND-CHECK-1 step 1: the active sponsor pays a covered message, and the delegate's spend limit is debited all the same.
	if err := s.Sponsor(client, ctx, a, &detypes.MsgGrantSponsorship{MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE},
		SpendLimit: lib.Uvna(deposit)}); err != nil {
		return err
	}
	p := register()
	c.Check("the active sponsor pays a covered message", p.err == nil && p.funder == s.Policy && p.byS.Equal(deposit) && p.byA.IsZero(), p.err, p.funder, " ", p.byS, " ", p.byA)
	c.Check("the delegate's remaining spend is debited although the sponsor paid", remaining().Equal(deposit.MulRaw(3)), remaining())

	// Step 1 fails on the sponsorship's remaining spend: the corporation pays, the sponsor is alerted.
	p = register()
	c.Check("the corporation pays once the sponsorship is spent", p.err == nil && p.funder == a.Policy && p.byA.Equal(deposit) && p.byS.IsZero(), p.err, p.funder, " ", p.byA)
	c.Check("sponsor_could_not_pay names the sponsor, the sponsored corporation, the type and the totals", alerted(p), p.couldNotPay)
	c.Check("the delegate's remaining spend is debited", remaining().Equal(deposit.MulRaw(2)), remaining())

	// Step 1 fails on a type the sponsorship does not cover.
	if err := responsor(&detypes.MsgGrantSponsorship{MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}}); err != nil {
		return err
	}
	p = register()
	c.Check("the corporation pays a type the sponsorship does not cover", p.err == nil && p.funder == a.Policy && p.byA.Equal(deposit) && p.byS.IsZero() && alerted(p),
		p.err, p.funder, p.couldNotPay)

	// Step 1 fails on the sponsor's balance.
	if err := responsor(&detypes.MsgGrantSponsorship{}); err != nil {
		return err
	}
	if err := drain(s, deposit.QuoRaw(2)); err != nil {
		return err
	}
	p = register()
	c.Check("the corporation pays when the sponsor's balance is short", p.err == nil && p.funder == a.Policy && p.byA.Equal(deposit) && p.byS.IsZero() && alerted(p),
		p.err, p.funder, p.couldNotPay)

	// No account qualifies: the message aborts and nothing is debited.
	left := remaining()
	if err := drain(a, deposit.QuoRaw(2)); err != nil {
		return err
	}
	p = register()
	c.Check("neither the sponsor nor the corporation can pay: refused", lib.ErrIs(p.err, detypes.ErrNoFundingAccount), p.err)
	c.Check("the refused message debits no spend limit", remaining().Equal(left), remaining(), " != ", left)

	// FUND-CHECK-2: a credit goes to the active sponsor; an escrow refund to the account that funded it.
	e, err := lib.NewEcosystem(client, ctx, "de320_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_ECOSYSTEM_ONBOARDING_PROCESS)
		m.IssuerAccreditationValidityPeriod = &cstypes.OptionalUInt32{Value: 365}
	}, &actypes.MsgCreateRootAccreditation{ValidationFees: 1000}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	ap, err := lib.NewParticipant(client, ctx, "de320_p", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST)
	if err != nil {
		return err
	}
	s2, err := lib.NewCorporation(client, ctx, "de320_s2")
	if err != nil {
		return err
	}
	s3, err := lib.NewCorporation(client, ctx, "de320_s3")
	if err != nil {
		return err
	}
	if err := s2.Sponsor(client, ctx, e.Corporation, &detypes.MsgGrantSponsorship{}); err != nil {
		return err
	}
	if err := s3.Sponsor(client, ctx, ap, &detypes.MsgGrantSponsorship{MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_START_ONBOARDING}}); err != nil {
		return err
	}
	tdp, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	fees := math.NewInt(1000)
	feeDeposit := math.LegacyNewDecFromInt(fees).Mul(tdp.TrustDepositRate).TruncateInt()
	escrow := fees.Add(feeDeposit)
	start := func() (uint64, lib.Events, error) {
		evs, err := ap.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: ap.Policy, Signer: ap.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
			ValidatorAccreditationId: e.RootID, VsId: ap.VsID})
		if err != nil {
			return 0, evs, err
		}
		id, err := evs.First(actypes.EventTypeStartOnboarding).ID("accreditation_id")
		return id, evs, err
	}
	p0, s30 := c.Balance(client, ctx, ap.Policy), c.Balance(client, ctx, s3.Policy)
	id1, evs, err := start()
	c.Check("the applicant's sponsor funds the escrow and is its funder", err == nil && s30.Sub(c.Balance(client, ctx, s3.Policy)).Equal(escrow) &&
		c.Balance(client, ctx, ap.Policy).Equal(p0) && evs.First(actypes.EventTypeStartOnboarding)[actypes.AttributeKeyOnboardingFundingAccount] == s3.Policy, err)
	if _, err := s3.Propose(client, ctx, &detypes.MsgRevokeSponsorship{Corporation: s3.Policy, Signer: s3.Policy, SponsoredCorporationId: ap.ID}); err != nil {
		return err
	}
	s31 := c.Balance(client, ctx, s3.Policy)
	_, err = ap.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: ap.Policy, Signer: ap.DelegateAddr, Id: id1})
	c.Check("after the sponsorship ends, the withdrawal refunds the recorded funder", err == nil && c.Balance(client, ctx, s3.Policy).Sub(s31).Equal(escrow) &&
		c.Balance(client, ctx, ap.Policy).Equal(p0), err)
	id2, _, err := start()
	c.Check("the unsponsored applicant funds its own escrow", err == nil && p0.Sub(c.Balance(client, ctx, ap.Policy)).Equal(escrow), err)
	e0, s20 := c.Balance(client, ctx, e.Policy), c.Balance(client, ctx, s2.Policy)
	evs, err = e.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: e.Policy, Signer: e.DelegateAddr, Id: id2,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
	c.Check("the validator's fees are credited to its active sponsor", err == nil && c.Balance(client, ctx, s2.Policy).Sub(s20).Equal(fees.Sub(feeDeposit)) &&
		c.Balance(client, ctx, e.Policy).Equal(e0) && evs.First(actypes.EventTypeValidateOnboarding)[actypes.AttributeKeyValidatorFundingAccount] == s2.Policy, err,
		c.Balance(client, ctx, s2.Policy).Sub(s20))
	return c.Err()
}
