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
	Register(Journey{ID: 711, Area: "ac", Name: "Revoke Accreditation and Set Effective Until across an onboarded tree", Run: RunAcRevokeJourney})
}

// RunAcRevokeJourney covers Set Accreditation Effective Until and Revoke Accreditation on an onboarded
// ECOSYSTEM → ISSUER_GRANTOR → ISSUER → HOLDER tree: who may act, escrow refunds and a revoked validator.
func RunAcRevokeJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	days := map[tdtypes.AccreditationRole]uint32{acIssuerGrantor: 2, acIssuer: 2, acHolder: 1}
	e, err := lib.NewEcosystem(client, ctx, "acv_e", func(m *cstypes.MsgCreateCredentialSchema) {
		m.IssuerOnboardingMode = uint32(cstypes.IssuerOnboardingMode_ISSUER_ONBOARDING_MODE_GRANTOR_ONBOARDING_PROCESS)
		m.HolderOnboardingMode = uint32(cstypes.HolderOnboardingMode_HOLDER_ONBOARDING_MODE_ISSUER_ONBOARDING_PROCESS)
		acDays(m, days)
	}, &actypes.MsgCreateRootAccreditation{}, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION,
		detypes.MsgType_MSG_TYPE_SET_PARTICIPATION_EXCLUSION)
	if err != nil {
		return err
	}
	party := []detypes.MsgType{detypes.MsgType_MSG_TYPE_START_ONBOARDING, detypes.MsgType_MSG_TYPE_VALIDATE_ONBOARDING,
		detypes.MsgType_MSG_TYPE_RENEW_ONBOARDING, detypes.MsgType_MSG_TYPE_WITHDRAW_ONBOARDING_REQUEST,
		detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION, detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL}
	g, err := lib.NewParticipant(client, ctx, "acv_g", e.ID, party...)
	if err != nil {
		return err
	}
	i, err := lib.NewParticipant(client, ctx, "acv_i", e.ID, party...)
	if err != nil {
		return err
	}
	h, err := lib.NewParticipant(client, ctx, "acv_h", e.ID, party...)
	if err != nil {
		return err
	}
	x, err := lib.NewParticipant(client, ctx, "acv_x", e.ID, party...)
	if err != nil {
		return err
	}
	get := func(id uint64) *actypes.Accreditation {
		r, err := lib.AcGet(client, ctx, id)
		if err != nil {
			c.Check("query accreditation", false, err)
		}
		return r
	}
	start := func(by *lib.Corporation, role tdtypes.AccreditationRole, validator, vsID uint64) uint64 {
		evs, err := by.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: by.Policy, Signer: by.DelegateAddr, Role: role, ValidatorAccreditationId: validator, VsId: vsID})
		if err != nil {
			c.Check("start onboarding", false, err)
		}
		return evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id")
	}
	validate := func(by *lib.Corporation, id uint64, fees uint64) error {
		_, err := by.Send(client, ctx, &actypes.MsgValidateOnboarding{Corporation: by.Policy, Signer: by.DelegateAddr, Id: id, ValidationFees: fees,
			IssuanceFeeDiscount: math.LegacyZeroDec(), VerificationFeeDiscount: math.LegacyZeroDec()})
		return err
	}
	revoke := func(by *lib.Corporation, id uint64) (lib.Events, error) {
		return by.Send(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: by.Policy, Signer: by.DelegateAddr, Id: id})
	}
	setUntil := func(by *lib.Corporation, id uint64, until time.Time) error {
		_, err := by.Send(client, ctx, &actypes.MsgSetAccreditationEffectiveUntil{Corporation: by.Policy, Signer: by.DelegateAddr, Id: id, EffectiveUntil: &until})
		return err
	}
	holderVs := func() uint64 {
		id, err := h.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
		if err != nil {
			c.Check("register a holder service", false, err)
		}
		return id
	}

	// The tree: the root validates the grantor, the grantor the issuer, the issuer its holders.
	ig := start(g, acIssuerGrantor, e.RootID, g.VsID)
	c.Check("root validates the ISSUER_GRANTOR", validate(e.Corporation, ig, 0) == nil)
	iss := start(i, acIssuer, ig, i.VsID)
	c.Check("the grantor validates the ISSUER, which charges 200 to onboard a holder", validate(g, iss, 200) == nil)
	holders := map[string]uint64{}
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		holders[name] = start(h, acHolder, iss, holderVs())
		c.Check("the issuer validates holder "+name, validate(i, holders[name], 0) == nil)
	}
	pendingVs := holderVs()
	pending := start(h, acHolder, iss, pendingVs)

	// Set Accreditation Effective Until on an onboarded entry: its validator only, within onboarding_exp.
	hol := get(holders["a"])
	if hol == nil || hol.EffectiveFrom == nil || hol.OnboardingExp == nil {
		return c.Err()
	}
	c.Check("a pending entry has no end to set", lib.ErrIs(setUntil(i, pending, hol.OnboardingExp.Add(-time.Hour)), actypes.ErrNotValidated))
	c.Check("the holder may not set the end of its onboarded entry", lib.ErrIs(setUntil(h, holders["a"], hol.OnboardingExp.Add(-time.Hour)), actypes.ErrNotAuthorized))
	c.Check("an ancestor above the validator may not either", lib.ErrIs(setUntil(g, holders["a"], hol.OnboardingExp.Add(-time.Hour)), actypes.ErrNotAuthorized))
	c.Check("nor an unrelated corporation", lib.ErrIs(setUntil(x, holders["a"], hol.OnboardingExp.Add(-time.Hour)), actypes.ErrNotAuthorized))
	c.Check("an end beyond onboarding_exp refused", lib.ErrIs(setUntil(i, holders["a"], hol.OnboardingExp.Add(time.Second)), actypes.ErrInvalidWindow, "onboarding_exp"))
	c.Check("an end not after effective_from refused", lib.ErrIs(setUntil(i, holders["a"], *hol.EffectiveFrom), actypes.ErrInvalidWindow))
	c.Check("the validator reduces the end", setUntil(i, holders["a"], hol.OnboardingExp.Add(-time.Hour)) == nil &&
		get(holders["a"]).EffectiveUntil.Equal(hol.OnboardingExp.Add(-time.Hour)))
	c.Check("and extends it back to onboarding_exp", setUntil(i, holders["a"], *hol.OnboardingExp) == nil && get(holders["a"]).EffectiveUntil.Equal(*hol.OnboardingExp))
	c.Check("an unknown entry has no end to set", lib.ErrIs(setUntil(i, 1<<40, *hol.OnboardingExp), actypes.ErrAccreditationNotFound))
	excludeHolder := func(excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: hol.VsId, SchemaId: e.SchemaID,
			Role: acHolder, Excluded: excluded})
		return err
	}
	c.Check("the controller excludes the holder's participation", excludeHolder(true) == nil)
	c.Check("the validator still adjusts the end of a barred entry", setUntil(i, holders["a"], hol.OnboardingExp.Add(-time.Minute)) == nil &&
		get(holders["a"]).EffectiveUntil.Equal(hol.OnboardingExp.Add(-time.Minute)))
	c.Check("the exclusion lifted", excludeHolder(false) == nil)

	// Who may revoke: refused to an unrelated corporation and to a never-validated entry.
	_, err = revoke(x, holders["a"])
	c.Check("an unrelated corporation may not revoke", lib.ErrIs(err, actypes.ErrNotAuthorized, "may not revoke"), err)
	_, err = revoke(h, pending)
	c.Check("a never-validated entry is withdrawn, not revoked", lib.ErrIs(err, actypes.ErrNotValidated, "withdraw"), err)
	_, err = revoke(h, 1<<40)
	c.Check("an unknown entry cannot be revoked", lib.ErrIs(err, actypes.ErrAccreditationNotFound), err)

	// The direct validator revokes an entry under renewal: its escrow returns to its funder.
	_, err = h.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: h.Policy, Signer: h.DelegateAddr, Id: holders["a"]})
	c.Check("the holder renews", err == nil, err)
	params, err := lib.GetTrustDepositParams(client, ctx)
	if err != nil {
		return err
	}
	bound := math.LegacyNewDec(200).Mul(params.TrustDepositRate).TruncateInt()
	escrowCoin := lib.Uvna(math.NewInt(200).Add(bound)).String()
	before := c.Balance(client, ctx, h.Policy)
	evs, err := revoke(i, holders["a"])
	ev := evs.First(actypes.EventTypeRevokeAccreditation)
	c.Check("the validator revokes it: event names the entry and the refunded escrow", err == nil && ev.Uint("accreditation_id") == holders["a"] &&
		ev.Uint("schema_id") == e.SchemaID && ev["role"] == acHolder.String() && ev.Uint("vs_id") == hol.VsId && ev["now"] != "" &&
		ev[actypes.AttributeKeyOnboardingFees] == lib.Uvna(math.NewInt(200)).String() && ev[actypes.AttributeKeyOnboardingDeposit] == lib.Uvna(bound).String(), err, ev)
	c.Check("the escrow returns to its funder", acSameTransfers(lib.AcTransfers(evs), lib.AcTransfer{From: lib.AcEscrowAddress(), To: h.Policy, Amount: escrowCoin}) &&
		c.Balance(client, ctx, h.Policy).Sub(before).Equal(math.NewInt(200).Add(bound)), lib.AcFormat(lib.AcTransfers(evs)))
	d, err := lib.AcDeposit(client, ctx, hol.VsId, e.SchemaID, acHolder)
	c.Check("the entry deleted, its participation keeps its trust units", get(holders["a"]) == nil && err == nil && d != nil && len(d.AccreditationIds) == 0 && d.Tu.IsPositive(), err, d)

	// An ancestor above the validator, the controller and the owner revoke; the walk up the tree passes
	// an inactive validator, and a barred ancestor acts no more.
	exclude := func(vsID uint64, role tdtypes.AccreditationRole, excluded bool) error {
		_, err := e.Send(client, ctx, &actypes.MsgSetParticipationExclusion{Corporation: e.Policy, Signer: e.DelegateAddr, VsId: vsID, SchemaId: e.SchemaID,
			Role: role, Excluded: excluded})
		return err
	}
	c.Check("the controller excludes the issuer's participation", exclude(i.VsID, acIssuer, true) == nil)
	_, err = revoke(g, holders["b"])
	c.Check("the grantor above the inactive issuer revokes a holder", err == nil && get(holders["b"]) == nil, err)
	c.Check("the exclusion lifted", exclude(i.VsID, acIssuer, false) == nil)
	c.Check("the controller excludes the grantor's participation", exclude(g.VsID, acIssuerGrantor, true) == nil)
	_, err = revoke(g, holders["c"])
	c.Check("a grantor barred in the ecosystem may not revoke", lib.ErrIs(err, tdtypes.ErrEcosystemBarred), err)
	c.Check("the exclusion lifted", exclude(g.VsID, acIssuerGrantor, false) == nil)
	_, err = revoke(e.Corporation, holders["c"])
	c.Check("the ecosystem controller revokes a holder", err == nil && get(holders["c"]) == nil, err)
	_, err = revoke(h, holders["d"])
	c.Check("the holder revokes its own entry", err == nil && get(holders["d"]) == nil, err)

	// A revoked validator: its entries stay but cannot renew, its pending applicant can only withdraw,
	// and the chain of ancestors above it is broken.
	_, err = revoke(g, iss)
	c.Check("the grantor revokes the issuer", err == nil && get(iss) == nil, err)
	c.Check("the issuer's validated holder stays", get(holders["e"]) != nil)
	_, err = h.Send(client, ctx, &actypes.MsgRenewOnboarding{Corporation: h.Policy, Signer: h.DelegateAddr, Id: holders["e"]})
	c.Check("but cannot renew without its validator", lib.ErrIs(err, actypes.ErrAccreditationNotFound), err)
	c.Check("the pending holder cannot be validated", lib.ErrIs(validate(i, pending, 0), actypes.ErrAccreditationNotFound))
	_, err = revoke(g, holders["e"])
	c.Check("the grantor no longer reaches the holder through the revoked issuer", lib.ErrIs(err, actypes.ErrNotAuthorized, "may not revoke"), err)
	_, err = revoke(i, holders["e"])
	c.Check("nor does the revoked issuer's corporation", lib.ErrIs(err, actypes.ErrNotAuthorized, "may not revoke"), err)
	before = c.Balance(client, ctx, h.Policy)
	evs, err = h.Send(client, ctx, &actypes.MsgWithdrawOnboardingRequest{Corporation: h.Policy, Signer: h.DelegateAddr, Id: pending})
	c.Check("the pending holder withdraws and recovers its escrow", err == nil && get(pending) == nil &&
		c.Balance(client, ctx, h.Policy).Sub(before).Equal(math.NewInt(200).Add(bound)), err, lib.AcFormat(lib.AcTransfers(evs)))
	_, err = revoke(e.Corporation, holders["e"])
	c.Check("the controller still revokes the holder", err == nil && get(holders["e"]) == nil, err)
	return c.Err()
}
