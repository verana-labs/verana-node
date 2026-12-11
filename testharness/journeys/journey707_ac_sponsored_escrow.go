package journeys

import (
	"context"

	"cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 707, Area: "ac", Name: "Onboarding funded and credited through sponsors", Run: RunAcSponsoredEscrowJourney})
}

// RunAcSponsoredEscrowJourney covers the funding accounts of an onboarding: the sponsors of the applicant and
// of the validator, the recorded funder of a refund, and a sponsor that cannot pay.
func RunAcSponsoredEscrowJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	const fees = 4000
	bound := math.LegacyNewDec(fees).Mul(params.TrustDepositRate).TruncateInt()
	escrow := math.NewInt(fees).Add(bound)
	escrowCoin, paidCoin := lib.Uvna(escrow).String(), lib.Uvna(math.NewInt(fees).Sub(bound)).String()
	e, err := lib.NewEcosystem(client, ctx, "acs_e", acIssuerEcosystem, &actypes.MsgCreateRootAccreditation{ValidationFees: fees},
		detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING)
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "acs_a", e.ID, detypes.MsgType_MSG_TYPE_START_ONBOARDING,
		detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST)
	if err != nil {
		return err
	}
	s, err := lib.NewCorporation(client, ctx, "acs_s")
	if err != nil {
		return err
	}
	onboarding := []detypes.MsgType{detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING}
	if err := s.Sponsor(client, ctx, a, &detypes.MsgGrantSponsorship{MsgTypes: onboarding, SpendLimit: lib.Uvna(escrow.MulRaw(5).QuoRaw(2))}); err != nil {
		return err
	}
	if err := s.Sponsor(client, ctx, e.Corporation, &detypes.MsgGrantSponsorship{}); err != nil {
		return err
	}
	esc := lib.AcEscrowAddress()
	bal := func(addr string) math.Int { return c.Balance(client, ctx, addr) }
	remaining := func() math.Int {
		r, err := detypes.NewQueryClient(client.Context()).GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsorCorporationId: s.ID, SponsoredCorporationId: a.ID})
		if err != nil {
			return math.NewInt(-1)
		}
		return r.Sponsorship.RemainingSpend.AmountOf("uvna")
	}
	funder := func(id uint64) string {
		r, err := lib.AcGet(client, ctx, id)
		if err != nil || r == nil {
			return "?"
		}
		return r.OnboardingFundingAccount
	}
	renew := func(id uint64) (lib.Events, error) {
		return a.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id})
	}
	withdraw := func(id uint64) (lib.Events, error) {
		return a.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: a.Policy, Signer: a.DelegateAddr, Id: id})
	}

	// The sponsor funds the escrow within its spend limit.
	aBefore, sBefore := bal(a.Policy), bal(s.Policy)
	evs, err := a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer,
		ValidatorAccreditationId: e.RootID, VsId: a.VsID})
	id := evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id")
	c.Check("start: the sponsor funds the escrow", err == nil && id > 0 && acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: s.Policy, To: esc, Amount: escrowCoin}) &&
		evs.First(actypes.EventTypeStartOnboarding)[actypes.AttributeKeyOnboardingFundingAccount] == s.Policy && funder(id) == s.Policy, err, lib.AcFormat(lib.AcTransfers(evs)))
	c.Check("sponsor debited, applicant untouched, spend limit consumed", sBefore.Sub(bal(s.Policy)).Equal(escrow) && bal(a.Policy).Equal(aBefore) &&
		remaining().Equal(escrow.MulRaw(3).QuoRaw(2)), sBefore.Sub(bal(s.Policy)), " ", remaining())

	// The validator's fees go to its sponsor; the trust units go to the validator and the applicant.
	eBefore, sBefore := bal(e.Policy), bal(s.Policy)
	evs, err = e.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: e.Policy, Signer: e.DelegateAddr, Id: id,
		IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
	ev := evs.First(actypes.EventTypeValidateOnboarding)
	c.Check("validate: the validator's sponsor receives the net fees", err == nil && ev[actypes.AttributeKeyValidatorFundingAccount] == s.Policy &&
		ev[actypes.AttributeKeyValidatorFees] == paidCoin && len(lib.AcTransfers(evs)) == 3 && lib.AcTransfers(evs)[0] == lib.AcTransfer{From: esc, To: s.Policy, Amount: paidCoin},
		err, ev, lib.AcFormat(lib.AcTransfers(evs)))
	c.Check("validator's own account untouched, sponsor credited", bal(e.Policy).Equal(eBefore) && bal(s.Policy).Sub(sBefore).Equal(math.NewInt(fees).Sub(bound)))
	c.Check("trust units minted to the validator's and the applicant's participations", len(lib.AcMints(evs, e.VsID, e.SchemaID, acEcosystem)) == 1 &&
		len(lib.AcMints(evs, a.VsID, e.SchemaID, acIssuer)) == 1 && len(evs.Of(tdtypes.EventTypeMintTrustUnits)) == 2)
	toSponsor := false
	for _, m := range evs.Of(tdtypes.EventTypeMintTrustUnits) {
		toSponsor = toSponsor || m.Uint("corporation_id") == s.ID
	}
	c.Check("no trust unit credited to the sponsor", !toSponsor, evs.Of(tdtypes.EventTypeMintTrustUnits))

	// A refund returns to the recorded funder, even once the sponsorship is revoked.
	_, err = renew(id)
	c.Check("renew: the sponsor funds it, spend limit consumed", err == nil && funder(id) == s.Policy && remaining().Equal(escrow.QuoRaw(2)), err, remaining())
	_, err = s.Propose(client, ctx, &detypes.MsgRevokeSponsorship{Corporation: s.Policy, Signer: s.Policy, SponsoredCorporationId: a.ID})
	c.Check("the sponsor revokes the sponsorship", err == nil, err)
	aBefore, sBefore = bal(a.Policy), bal(s.Policy)
	evs, err = withdraw(id)
	c.Check("withdraw: refund to the recorded funder, not to the applicant", err == nil && acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: esc, To: s.Policy, Amount: escrowCoin}) &&
		bal(s.Policy).Sub(sBefore).Equal(escrow) && bal(a.Policy).Equal(aBefore), err, lib.AcFormat(lib.AcTransfers(evs)))
	aBefore = bal(a.Policy)
	evs, err = renew(id)
	c.Check("renew without a sponsor: the applicant funds it", err == nil && acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: a.Policy, To: esc, Amount: escrowCoin}) &&
		funder(id) == a.Policy && aBefore.Sub(bal(a.Policy)).Equal(escrow), err, lib.AcFormat(lib.AcTransfers(evs)))
	evs, err = withdraw(id)
	c.Check("withdraw: refund to the applicant", err == nil && acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: esc, To: a.Policy, Amount: escrowCoin}), err)

	// A sponsor whose spend limit cannot cover the escrow leaves the applicant to pay, with an event.
	if err := s.Sponsor(client, ctx, a, &detypes.MsgGrantSponsorship{MsgTypes: onboarding, SpendLimit: lib.Uvna(escrow.QuoRaw(2))}); err != nil {
		return err
	}
	sBefore = bal(s.Policy)
	evs, err = renew(id)
	np := evs.First(detypes.EventTypeSponsorCouldNotPay)
	c.Check("renew beyond the sponsor's limit: the applicant pays", err == nil && funder(id) == a.Policy &&
		acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: a.Policy, To: esc, Amount: escrowCoin}) && bal(s.Policy).Equal(sBefore), err, lib.AcFormat(lib.AcTransfers(evs)))
	c.Check("sponsor_could_not_pay names the sponsorship and the escrow", np.Uint("sponsor_corporation_id") == s.ID && np.Uint("sponsored_corporation_id") == a.ID &&
		np["totals"] == escrowCoin, np)
	_, err = withdraw(id)
	c.Check("withdraw the last renewal", err == nil, err)
	return c.Err()
}
