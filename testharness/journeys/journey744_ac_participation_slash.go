package journeys

import (
	"context"
	"fmt"
	"math/big"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 744, Area: "ex", Name: "Participation slash: authority, amounts, ledgers, revocations, ecosystem bar and repayment",
		Run: RunExParticipationSlashJourney})
}

// exSlashedFiat is fiat_cost × tu_amount / tu rounded down to the ledger precision.
func exSlashedFiat(fiat, tuAmount, tu math.LegacyDec) math.LegacyDec {
	n := new(big.Int).Mul(fiat.BigInt(), tuAmount.BigInt())
	return math.LegacyNewDecFromBigIntWithPrec(n.Quo(n, tu.BigInt()), math.LegacyPrecision)
}

// exRepayAmount is debt_fiat / P rounded up to a whole base unit.
func exRepayAmount(debtFiat, price math.LegacyDec) math.Int {
	q, r := new(big.Int).QuoRem(debtFiat.BigInt(), price.BigInt(), new(big.Int))
	if r.Sign() != 0 {
		q.Add(q, big.NewInt(1))
	}
	return math.NewIntFromBigInt(q)
}

// RunExParticipationSlashJourney covers Slash Participation Trust Deposit ([MOD-AC-MSG-12]) with Record Ecosystem
// Slash ([MOD-TD-MSG-7]), Repay Slash of a participation ([MOD-TD-MSG-6]) and the ecosystem bar ([BAR-CHECK]): who may
// slash, the exact trust units and debt, the ledgers of the participation and of the corporation, the revocation of
// validated entries with the refund of a pending renewal, the bar on the corporation's other acts, and repayment.
func RunExParticipationSlashJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	year := &cstypes.OptionalUInt32{Value: 365}
	e, err := lib.NewEcosystem(client, ctx, "x744_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		m.IssuerGrantorAccreditationValidityPeriod, m.IssuerAccreditationValidityPeriod = year, year
	}, &actypes.MsgCreateRootAccreditation{ValidationFees: 2000}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING,
		detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT, detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION)
	if err != nil {
		return err
	}
	f, err := lib.NewEcosystem(client, ctx, "x744_f", nil, &actypes.MsgCreateRootAccreditation{})
	if err != nil {
		return err
	}
	g, err := lib.NewParticipant(client, ctx, "x744_g", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING,
		detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
	if err != nil {
		return err
	}
	g2, err := lib.NewParticipant(client, ctx, "x744_g2", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING,
		detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "x744_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING,
		detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST, detypes.MsgType_MSG_TYPE_REPAY_SLASH, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION,
		detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER, detypes.MsgType_MSG_TYPE_SLASH_PARTICIPATION_TRUST_DEPOSIT)
	if err != nil {
		return err
	}
	if err := a.AcceptEcosystem(client, ctx, f.ID); err != nil {
		return err
	}
	b, err := lib.NewParticipant(client, ctx, "x744_b", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING)
	if err != nil {
		return err
	}
	price, err := lib.ExPrice(client, ctx)
	if err != nil {
		return err
	}
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	part := func(vsID uint64, role tdtypes.AccreditationRole) tdtypes.Participation {
		return tdtypes.Participation{VsId: vsID, SchemaId: e.SchemaID, Role: role}
	}
	aIssuer, gVerifier := part(a.VsID, tdtypes.AccreditationRole_ISSUER), part(g.VsID, tdtypes.AccreditationRole_VERIFIER)
	deposit := func(p tdtypes.Participation) *tdtypes.ParticipationTrustDeposit {
		d, _, err := lib.ExParticipation(client, ctx, p)
		if err != nil {
			c.Check("query deposit "+p.String(), false, err)
		}
		return d
	}
	corporation := func(id uint64) *tdtypes.TrustDeposit {
		td, err := lib.ExTrustDeposit(client, ctx, id)
		if err != nil {
			c.Check("query the trust deposit of corporation "+fmt.Sprint(id), false, err)
		}
		return td
	}
	bar := func(corp uint64) *tdtypes.EcosystemBar {
		r, err := lib.ExEcosystemBar(client, ctx, e.ID, corp)
		if err != nil {
			c.Check("query the ecosystem bar", false, err)
		}
		return r
	}
	exists := func(id uint64) bool {
		acc, err := lib.ExAccreditation(client, ctx, id)
		return err == nil && acc != nil
	}
	// The corporation's trust deposit holds the sum of its participations' (no network debt here).
	whole := func(name string) {
		td, d := corporation(a.ID), deposit(aIssuer)
		c.Check(name+": the trust deposit equals the sum of its parts", td != nil && d != nil && td.UnrepaidSlash.IsZero() &&
			td.Tu.Equal(d.Tu) && td.FiatCost.Equal(d.FiatCost), td, d)
	}
	slash := func(by *lib.Corporation, p tdtypes.Participation, percent string, exclude bool) (lib.Events, error) {
		return by.Send(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: by.Policy, Signer: by.DelegateAddr, VsId: p.VsId, SchemaId: p.SchemaId,
			Role: p.Role, Percent: math.LegacyMustNewDecFromStr(percent), Exclude: exclude})
	}
	exclude := func(p tdtypes.Participation, excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: p.VsId, SchemaId: p.SchemaId,
			Role: p.Role, Excluded: excluded})
		return err
	}

	// A's issuer entry under G's grantor entry, renewed; a second request of A pending under G2's.
	igID, err := lib.ExOnboard(client, ctx, g, e.Corporation, tdtypes.AccreditationRole_ISSUER_GRANTOR, e.RootID, g.VsID, nil, &actypes.MsgValidateOnboarding{ValidationFees: 1000})
	if err != nil {
		return err
	}
	ig2ID, err := lib.ExOnboard(client, ctx, g2, e.Corporation, tdtypes.AccreditationRole_ISSUER_GRANTOR, e.RootID, g2.VsID, nil, &actypes.MsgValidateOnboarding{ValidationFees: 500})
	if err != nil {
		return err
	}
	iID, err := lib.ExOnboard(client, ctx, a, g, tdtypes.AccreditationRole_ISSUER, igID, a.VsID, nil, nil)
	if err != nil {
		return err
	}
	if _, err := lib.ExOnboard(client, ctx, b, g, tdtypes.AccreditationRole_ISSUER, igID, b.VsID, nil, nil); err != nil {
		return err
	}
	if _, err := g.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: g.Policy, Signer: g.DelegateAddr, Role: tdtypes.AccreditationRole_VERIFIER,
		ValidatorAccreditationId: e.RootID, VsId: g.VsID}); err != nil {
		return err
	}
	beforeRenew := c.Balance(client, ctx, a.Policy)
	if _, err := a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: iID}); err != nil {
		return err
	}
	renewal := beforeRenew.Sub(c.Balance(client, ctx, a.Policy))
	i2ID, err := lib.ExStartOnboarding(client, ctx, a, tdtypes.AccreditationRole_ISSUER, ig2ID, a.VsID, nil)
	if err != nil {
		return err
	}
	d0 := deposit(aIssuer)
	c.Check("A's participation lists its renewed entry and its pending request, with trust units", d0 != nil && lib.ExSameIDs(d0.AccreditationIds, iID, i2ID) &&
		d0.Tu.IsPositive() && d0.UnrepaidSlash.IsZero() && d0.SlashCount == 0, d0)
	if d0 == nil {
		return c.Err()
	}
	whole("before the slash")

	// Who may slash, and what.
	_, err = slash(e.Corporation, aIssuer, "0", false)
	c.Check("percent 0 refused", lib.ErrIs(err, actypes.ErrInvalidSlash), err)
	_, err = slash(e.Corporation, aIssuer, "1.000000000000000001", false)
	c.Check("percent above 1 refused", lib.ErrIs(err, actypes.ErrInvalidSlash), err)
	_, err = slash(e.Corporation, gVerifier, "0.5", false)
	c.Check("a participation holding no trust units refused", lib.ErrIs(err, actypes.ErrInvalidSlash, "holds no trust units"), err)
	_, err = slash(e.Corporation, part(a.VsID, tdtypes.AccreditationRole_HOLDER), "0.5", false)
	c.Check("a participation without deposit refused", lib.ErrIs(err, tdtypes.ErrParticipationTrustDepositNotFound), err)
	_, err = slash(g, aIssuer, "0.5", true)
	c.Check("a validator ancestor may not exclude", lib.ErrIs(err, actypes.ErrNotEcosystemController), err)
	_, err = slash(g2, aIssuer, "0.5", false)
	c.Check("the validator of a pending request has no authority", lib.ErrIs(err, actypes.ErrNotAuthorized, "neither an active validator ancestor"), err)
	_, err = slash(a, part(b.VsID, tdtypes.AccreditationRole_ISSUER), "0.5", false)
	c.Check("a sibling under the same grantor has no authority", lib.ErrIs(err, actypes.ErrNotAuthorized), err)

	// The grantor slashes a third: trust units rounded down, debt at the mint-time cost, entries revoked.
	third := math.LegacyMustNewDecFromStr("0.333333333333333333")
	tuAmount := d0.Tu.MulTruncate(third)
	slashedFiat := exSlashedFiat(d0.FiatCost, tuAmount, d0.Tu)
	td0 := corporation(a.ID)
	before := c.Balance(client, ctx, a.Policy)
	evs, err := slash(g, aIssuer, third.String(), false)
	ev := evs.First(actypes.EventTypeSlashParticipationTrustDeposit)
	c.Check("the validator ancestor slashes a third", err == nil, err)
	c.Check("slash event: the participation, its corporation, the trust units, the debt, no exclusion, the bar added", ev.Uint("vs_id") == a.VsID &&
		ev.Uint("schema_id") == e.SchemaID && ev["role"] == "ISSUER" && ev.Uint("corporation_id") == a.ID && lib.ExDec(ev["tu_amount"]).Equal(tuAmount) &&
		lib.ExDec(ev["slashed_fiat"]).Equal(slashedFiat) && ev["exclude"] == "false" && ev["now"] != "" && ev.Uint("ecosystem_id") == e.ID &&
		ev[tdtypes.AttributeKeyBarChange] == tdtypes.BarChangeAdded, ev, " expected ", tuAmount, " ", slashedFiat)
	d1 := deposit(aIssuer)
	c.Check("participation ledger: trust units and cost basis moved to the unrepaid debt, one slash", d1 != nil && d1.Tu.Equal(d0.Tu.Sub(tuAmount)) &&
		d1.FiatCost.Equal(d0.FiatCost.Sub(slashedFiat)) && d1.UnrepaidSlash.Equal(tuAmount) && d1.UnrepaidFiat.Equal(slashedFiat) && d1.SlashCount == 1 && !d1.Excluded, d1)
	td1 := corporation(a.ID)
	c.Check("corporation trust deposit lowered by the same, no network debt", td0 != nil && td1 != nil && td1.Tu.Equal(td0.Tu.Sub(tuAmount)) &&
		td1.FiatCost.Equal(td0.FiatCost.Sub(slashedFiat)) && td1.UnrepaidSlash.IsZero() && td1.SlashCount == 0, td1)
	whole("after the slash")
	revoked := map[uint64]lib.Event{}
	for _, r := range evs.Of(actypes.EventTypeRevokeAccreditation) {
		revoked[r.Uint("accreditation_id")] = r
	}
	coin := func(s string) math.Int {
		co, err := sdk.ParseCoinNormalized(s)
		if err != nil {
			return math.ZeroInt()
		}
		return co.Amount
	}
	c.Check("the validated entry revoked, its pending renewal refunded to its funder", len(revoked) == 1 && revoked[iID] != nil && !exists(iID) &&
		c.Balance(client, ctx, a.Policy).Sub(before).Equal(renewal) &&
		coin(revoked[iID]["onboarding_fees"]).Add(coin(revoked[iID]["onboarding_deposit"])).Equal(renewal), revoked, " refund ", renewal)
	c.Check("the request still under its initial onboarding stays", exists(i2ID) && d1 != nil && lib.ExSameIDs(d1.AccreditationIds, i2ID), d1)
	c.Check("Get Ecosystem Bar lists the participation", lib.ExBarLists(bar(a.ID), aIssuer), bar(a.ID))

	// The bar stops A's other acts in the ecosystem, not those it keeps, nor its acts elsewhere.
	_, err = a.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Role: tdtypes.AccreditationRole_VERIFIER,
		ValidatorAccreditationId: e.RootID, VsId: a.VsID})
	c.Check("a barred corporation acts under no other participation of the ecosystem", lib.ErrIs(err, tdtypes.ErrEcosystemBarred), err)
	_, err = g2.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: g2.Policy, Signer: g2.DelegateAddr, Id: i2ID,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
	c.Check("a request of the barred participation cannot be validated", lib.ErrIs(err, actypes.ErrBarred), err)
	_, err = a.Send(client, ctx, &actypes.MsgTriggerResolver{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: a.VsID})
	c.Check("a barred corporation still triggers a resolution", err == nil, err)
	before = c.Balance(client, ctx, a.Policy)
	escrow := math.NewInt(500).Add(lib.ExFloor(math.NewInt(500), params.TrustDepositRate))
	_, err = a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: i2ID})
	c.Check("a barred corporation withdraws its request and is refunded its escrow", err == nil && !exists(i2ID) &&
		c.Balance(client, ctx, a.Policy).Sub(before).Equal(escrow), err, c.Balance(client, ctx, a.Policy).Sub(before), " expected ", escrow)
	_, err = a.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
		ValidatorAccreditationId: f.RootID, VsId: a.VsID})
	c.Check("the bar binds one ecosystem: A acts in another", err == nil, err)

	// A barred validator ancestor does not slash.
	if err := exclude(gVerifier, true); err != nil {
		return err
	}
	_, err = slash(g, part(b.VsID, tdtypes.AccreditationRole_ISSUER), "0.5", false)
	c.Check("a validator ancestor barred in the ecosystem does not slash", lib.ErrIs(err, tdtypes.ErrEcosystemBarred), err)
	if err := exclude(gVerifier, false); err != nil {
		return err
	}
	c.Check("lifting keeps a deposit that lists an entry", deposit(gVerifier) != nil && bar(g.ID) == nil)

	// Repayment: the debt's cost basis at the current price, rounded up, to the pool; trust units restored, bar lifted.
	d1 = deposit(aIssuer)
	td1 = corporation(a.ID)
	repay := exRepayAmount(d1.UnrepaidFiat, price)
	before = c.Balance(client, ctx, a.Policy)
	evs, err = a.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: a.VsID, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ISSUER})
	ev = evs.First(tdtypes.EventTypeRepaySlash)
	c.Check("A repays the participation's debt", err == nil, err)
	c.Check("repay event: the debt, the amount, the funding account, the bar removed", ev.Uint("corporation_id") == a.ID && ev.Uint("vs_id") == a.VsID &&
		lib.ExDec(ev["debt_tu"]).Equal(d1.UnrepaidSlash) && lib.ExDec(ev["debt_fiat"]).Equal(d1.UnrepaidFiat) && ev["repay_amount"] == repay.String() &&
		ev["funding_account"] == a.Policy && ev.Uint("ecosystem_id") == e.ID && ev[tdtypes.AttributeKeyBarChange] == tdtypes.BarChangeRemoved, ev, " expected ", repay)
	c.Check("the repayment debited and sent to the pool", before.Sub(c.Balance(client, ctx, a.Policy)).Equal(repay) &&
		lib.ExTransferred(evs, a.Policy, lib.ExPool(), tdtypes.BondDenom).Equal(repay), before.Sub(c.Balance(client, ctx, a.Policy)))
	d2 := deposit(aIssuer)
	td2 := corporation(a.ID)
	c.Check("participation restored, its slash count kept", d2 != nil && d2.Tu.Equal(d1.Tu.Add(d1.UnrepaidSlash)) && d2.FiatCost.Equal(d1.FiatCost.Add(d1.UnrepaidFiat)) &&
		d2.UnrepaidSlash.IsZero() && d2.UnrepaidFiat.IsZero() && d2.SlashCount == 1, d2)
	c.Check("corporation trust deposit restored", td2 != nil && td2.Tu.Equal(td1.Tu.Add(d1.UnrepaidSlash)) && td2.FiatCost.Equal(td1.FiatCost.Add(d1.UnrepaidFiat)), td2)
	whole("after the repayment")
	c.Check("the bar is lifted", bar(a.ID) == nil, bar(a.ID))
	_, err = a.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: a.VsID, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ISSUER})
	c.Check("repaying again refused", lib.ErrIs(err, tdtypes.ErrNoDebt), err)
	_, err = slash(g, aIssuer, "0.5", false)
	c.Check("a grantor whose entry was revoked is no ancestor any more", lib.ErrIs(err, actypes.ErrNotAuthorized), err)

	// The controller slashes everything and excludes: the exclusion outlives the repayment until lifted.
	evs, err = e.Propose(client, ctx, &actypes.MsgSlashParticipationTrustDeposit{Corporation: e.Policy, Signer: e.Policy, VsId: a.VsID, SchemaId: e.SchemaID,
		Role: tdtypes.AccreditationRole_ISSUER, Percent: math.LegacyOneDec(), Exclude: true})
	ev = evs.First(actypes.EventTypeSlashParticipationTrustDeposit)
	d3 := deposit(aIssuer)
	c.Check("the controller's group slashes all trust units and excludes", err == nil && ev["exclude"] == "true" && lib.ExDec(ev["tu_amount"]).Equal(d2.Tu) &&
		ev["msg"] != "" && d3 != nil && d3.Tu.IsZero() && d3.FiatCost.IsZero() && d3.UnrepaidSlash.Equal(d2.Tu) && d3.SlashCount == 2 && d3.Excluded, err, ev, d3)
	evs, err = a.Send(client, ctx, &tdtypes.MsgRepaySlash{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: a.VsID, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ISSUER})
	d4 := deposit(aIssuer)
	c.Check("repaying an excluded participation clears the debt and keeps the bar", err == nil && evs.First(tdtypes.EventTypeRepaySlash)[tdtypes.AttributeKeyBarChange] == "" &&
		d4 != nil && d4.UnrepaidSlash.IsZero() && d4.Tu.Equal(d2.Tu) && d4.Excluded && lib.ExBarLists(bar(a.ID), aIssuer), err, d4)
	if err := exclude(aIssuer, false); err != nil {
		return err
	}
	d5 := deposit(aIssuer)
	c.Check("lifting the exclusion lifts the bar and keeps the slashed deposit", bar(a.ID) == nil && d5 != nil && d5.SlashCount == 2 && !d5.Excluded && d5.Tu.Equal(d2.Tu), d5)
	whole("at the end")
	return c.Err()
}
