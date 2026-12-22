package keeper

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// entry is an accreditation entry with its id.
type entry struct {
	id uint64
	r  types.AccreditationRecord
}

// vuaIssuer is the vua_issuer_accreditation of [MOD-AC-MSG-17-2].
type vuaIssuer struct {
	entry
	rate   math.LegacyDec
	barred bool
}

// payer is the party that records an exchange and pays its fees.
type payer struct {
	co    types.CorporationView
	cs    cstypes.CredentialSchema
	entry *entry
	vs    vstypes.VerifiableService
}

// exchange holds the parameters of [MOD-AC-MSG-17-1]. issuer and verifier are
// nil for a party referenced by its service entry, or absent.
type exchange struct {
	corporationID uint64
	cs            *cstypes.CredentialSchema
	verification  bool
	issuer        *entry
	verifier      *entry
	payer         tdtypes.Participation
	vua           *vuaIssuer
	msgType       detypes.MsgType
	depositRate   math.LegacyDec
	maxTrustFees  *math.Int
}

// share is what one beneficiary receives ([MOD-AC-MSG-17-4] step 1).
type share struct {
	e         *entry
	toAccount sdk.Coins
	deposit   math.Int
}

// fee is the issuance fee of the entry, or its verification fee.
func (e entry) fee(verification bool) uint64 {
	if verification {
		return e.r.VerificationFees
	}
	return e.r.IssuanceFees
}

// referencedEntry loads entry id, which must be a role entry of schemaID.
func (k Keeper) referencedEntry(ctx context.Context, id, schemaID uint64, role tdtypes.AccreditationRole, now time.Time) (*entry, error) {
	r, err := k.GetCurrentAccreditation(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Role != role || r.SchemaId != schemaID {
		return nil, errorsmod.Wrapf(types.ErrInvalidAccreditation, "accreditation %d is not a %s entry of schema %d", id, role, schemaID)
	}
	return &entry{id, r}, nil
}

// effective reports a validated entry whose window has opened.
func effective(r *types.AccreditationRecord, now time.Time) bool {
	return r.EffectiveFrom != 0 && r.EffectiveFrom <= now.Unix()
}

// checkNoActiveEntry refuses a service-entry reference to a participation that
// holds an active accreditation, which the caller must reference instead.
func (k Keeper) checkNoActiveEntry(ctx sdk.Context, p tdtypes.Participation, now time.Time) error {
	ids, err := k.participationEntries(ctx, p)
	if err != nil {
		return err
	}
	for _, id := range ids {
		r, err := k.GetStoredAccreditation(ctx, id)
		if err != nil {
			return err
		}
		active, err := k.IsActive(ctx, &r, now)
		if err != nil {
			return err
		}
		if active {
			return errorsmod.Wrapf(types.ErrInvalidExchange, "participation %s holds active accreditation %d", p.String(), id)
		}
	}
	return nil
}

// checkServiceReference checks a service-entry reference: entry vsID exists and
// its participation in schemaID under role holds no active entry.
func (k Keeper) checkServiceReference(ctx sdk.Context, vsID, schemaID uint64, role tdtypes.AccreditationRole, now time.Time) error {
	if _, err := k.vs.GetVerifiableService(ctx, vsID); err != nil {
		return err
	}
	return k.checkNoActiveEntry(ctx, tdtypes.Participation{VsId: vsID, SchemaId: schemaID, Role: role}, now)
}

// exchangePayer runs the payer checks of [MOD-AC-MSG-10-2] and
// [MOD-AC-MSG-16-2]: its active entry, or its service entry under a mode that
// needs none, then AUTHZ-CHECK-3 and AUTHZ-CHECK-4 for its VS account,
// GF-CHECK-3 and BAR-CHECK-1.
func (k Keeper) exchangePayer(ctx sdk.Context, corporation, signer string, schemaID uint64, role tdtypes.AccreditationRole, accreditationID, vsID uint64, msgType detypes.MsgType) (*payer, error) {
	now := ctx.BlockTime()
	co, group, err := k.co.ResolveSigner(ctx, corporation, signer)
	if err != nil {
		return nil, err
	}
	if group {
		return nil, errorsmod.Wrap(detypes.ErrVSAccountNotAuthorized, "the corporation account records no exchange")
	}
	cs, controller, err := k.schemaContext(ctx, schemaID)
	if err != nil {
		return nil, err
	}
	p := &payer{co: co, cs: cs}
	var perm *detypes.AccreditationView
	if accreditationID != 0 {
		if p.entry, err = k.referencedEntry(ctx, accreditationID, schemaID, role, now); err != nil {
			return nil, err
		}
		active, err := k.IsActive(ctx, &p.entry.r, now)
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, errorsmod.Wrapf(types.ErrAccreditationNotActive, "accreditation %d", accreditationID)
		}
		perm, vsID = &detypes.AccreditationView{Id: accreditationID, Active: true}, p.entry.r.VsId
	}
	if p.vs, err = k.vs.GetVerifiableService(ctx, vsID); err != nil {
		return nil, err
	}
	if p.entry == nil {
		if !selfCreatable(&cs, role) {
			mode := cs.IssuerOnboardingMode.String()
			if role == tdtypes.AccreditationRole_VERIFIER {
				mode = cs.VerifierOnboardingMode.String()
			}
			return nil, errorsmod.Wrapf(types.ErrInvalidExchange, "schema %d is under %s: the %s references its accreditation, not its service entry",
				schemaID, mode, strings.ToLower(role.String()))
		}
		part := tdtypes.Participation{VsId: vsID, SchemaId: schemaID, Role: role}
		if err := k.checkNoActiveEntry(ctx, part, now); err != nil {
			return nil, err
		}
		if err := k.checkNotBarred(ctx, co.Id, part); err != nil {
			return nil, err
		}
	}
	if err := k.vsAccountAuthorized(ctx, co.Id, corporation, signer, perm, vsView(&p.vs), msgType); err != nil {
		return nil, err
	}
	if err := k.ecosystemChecks(ctx, &cs, controller, co.Id); err != nil {
		return nil, err
	}
	return p, nil
}

// vuaIssuer runs the basic checks of [MOD-AC-MSG-17-2]; nil when id is 0.
// rate is the global vua_reward_rate.
func (k Keeper) vuaIssuer(ctx context.Context, id uint64, now time.Time, rate math.LegacyDec) (*vuaIssuer, error) {
	if id == 0 {
		return nil, nil
	}
	r, err := k.GetCurrentAccreditation(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Role != tdtypes.AccreditationRole_ISSUER {
		return nil, errorsmod.Wrapf(types.ErrInvalidAccreditation, "vua issuer accreditation %d is not an ISSUER entry", id)
	}
	if !effective(&r, now) {
		return nil, errorsmod.Wrapf(types.ErrNotEffective, "vua issuer accreditation %d", id)
	}
	if r.VuaRewardRate != nil {
		rate = math.LegacyMinDec(rate, types.RateDec(r.VuaRewardRate.Value))
	}
	notBarred, err := k.notBarred(ctx, &r)
	return &vuaIssuer{entry: entry{id, r}, rate: rate, barred: !notBarred}, err
}

// activeRoot is the active root entry of cs, nil when none is.
func (k Keeper) activeRoot(ctx context.Context, cs *cstypes.CredentialSchema, now time.Time) (*entry, error) {
	for _, id := range cs.RootAccreditationIds {
		r, err := k.GetStoredAccreditation(ctx, id)
		if err != nil {
			return nil, err
		}
		active, err := k.IsActive(ctx, &r, now)
		if err != nil {
			return nil, err
		}
		if active {
			return &entry{id, r}, nil
		}
	}
	return nil, nil
}

// findBeneficiaries is the execution of [MOD-AC-QRY-4], ordered by id.
func (k Keeper) findBeneficiaries(ctx context.Context, cs *cstypes.CredentialSchema, verification bool, issuer, verifier *entry, now time.Time) ([]entry, error) {
	var found []entry
	add := func(e entry) error {
		if slices.ContainsFunc(found, func(f entry) bool { return f.id == e.id }) {
			return nil
		}
		ok, err := k.notBarred(ctx, &e.r)
		if ok {
			found = append(found, e)
		}
		return err
	}
	seen := map[uint64]bool{}
	walk := func(from *entry) error {
		for id := from.r.ValidatorAccreditationId; id != 0 && !seen[id]; {
			seen[id] = true
			r, err := k.GetCurrentAccreditation(ctx, id)
			if errors.Is(err, types.ErrAccreditationNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := add(entry{id, r}); err != nil {
				return err
			}
			id = r.ValidatorAccreditationId
		}
		return nil
	}
	if issuer != nil {
		if err := walk(issuer); err != nil {
			return nil, err
		}
		if verification {
			if err := add(*issuer); err != nil {
				return nil, err
			}
		}
	}
	if verification && verifier != nil {
		if err := walk(verifier); err != nil {
			return nil, err
		}
	}
	root, err := k.activeRoot(ctx, cs, now)
	if err != nil {
		return nil, err
	}
	if root != nil {
		if err := add(*root); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(found, func(a, b entry) int { return cmp.Compare(a.id, b.id) })
	return found, nil
}

// settleExchange is [MOD-AC-MSG-17-3] and [MOD-AC-MSG-17-4], rounded per
// share, the payer's deposit once on their sum. The amounts debited from the
// payer's funding account are deducted from the budget of its VS account
// ([AUTHZ-CHECK-3] step 6).
func (k Keeper) settleExchange(ctx sdk.Context, x *exchange) error {
	set, err := k.findBeneficiaries(ctx, x.cs, x.verification, x.issuer, x.verifier, ctx.BlockTime())
	if err != nil {
		return err
	}
	discount := math.LegacyZeroDec()
	switch {
	case x.verification && x.verifier != nil:
		discount = types.RateDec(x.verifier.r.VerificationFeeDiscount)
	case !x.verification && x.issuer != nil:
		discount = types.RateDec(x.issuer.r.IssuanceFeeDiscount)
	}
	rate := x.depositRate
	floor := func(v math.Int, r math.LegacyDec) math.Int { return math.LegacyNewDecFromInt(v).Mul(r).TruncateInt() }
	if x.maxTrustFees != nil {
		sum := math.ZeroInt()
		for i := range set {
			sum = sum.Add(floor(math.NewIntFromUint64(set[i].fee(x.verification)), math.LegacyOneDec().Sub(discount)))
		}
		if sum.GT(*x.maxTrustFees) {
			return errorsmod.Wrapf(types.ErrMaxTrustFees, "the trust fees are %s, more than the accepted %s", sum, x.maxTrustFees)
		}
	}

	shares := make([]share, 0, len(set))
	payerDeposit, vuaReward := math.ZeroInt(), math.ZeroInt()
	var totals sdk.Coins
	for i := range set {
		fee := set[i].fee(x.verification)
		if fee == 0 {
			continue
		}
		amount := floor(math.NewIntFromUint64(fee), math.LegacyOneDec().Sub(discount))
		native := amount
		if !nativePricing(x.cs) {
			if native, err = k.xr.GetPrice(ctx, x.cs.PricingAssetType, x.cs.PricingAsset, cstypes.PricingAssetType_COIN, tdtypes.BondDenom, amount); err != nil {
				return err
			}
		}
		s := share{e: &set[i], deposit: floor(native, rate)}
		switch {
		case nativePricing(x.cs):
			s.toAccount = nativeCoins(native.Sub(s.deposit))
		case x.cs.PricingAssetType == cstypes.PricingAssetType_COIN:
			s.toAccount = sdk.NewCoins(sdk.NewCoin(x.cs.PricingAsset, amount.Sub(floor(amount, rate))))
		}
		if x.vua != nil {
			vuaReward = vuaReward.Add(floor(native, x.vua.rate))
		}
		payerDeposit = payerDeposit.Add(s.deposit)
		totals = totals.Add(s.toAccount...).Add(nativeCoins(s.deposit.MulRaw(2))...)
		shares = append(shares, s)
	}
	payVua := x.vua != nil && !x.vua.barred && vuaReward.IsPositive()
	if payVua {
		totals = totals.Add(nativeCoins(vuaReward)...)
	}
	if totals.IsZero() {
		return nil
	}

	funder, err := k.de.ResolveDebitAccount(ctx, x.corporationID, x.msgType, totals)
	if err != nil {
		return err
	}
	for _, s := range shares {
		if err := k.credit(ctx, funder, &s.e.r, s.toAccount); err != nil {
			return err
		}
		if err := k.mintFrom(ctx, s.e.r.Participation(), funder, s.deposit); err != nil {
			return err
		}
	}
	if payVua {
		vuaDeposit := floor(vuaReward, rate)
		if err := k.credit(ctx, funder, &x.vua.r, nativeCoins(vuaReward.Sub(vuaDeposit))); err != nil {
			return err
		}
		if err := k.mintFrom(ctx, x.vua.r.Participation(), funder, vuaDeposit); err != nil {
			return err
		}
	}
	if err := k.mintFrom(ctx, x.payer, funder, payerDeposit); err != nil {
		return err
	}
	return k.de.ConsumeVSAccountSpend(ctx, x.payer.VsId, totals)
}

// credit transfers amount from funder to the funding account of the
// corporation of r ([FUND-CHECK-2]).
func (k Keeper) credit(ctx context.Context, funder sdk.AccAddress, r *types.AccreditationRecord, amount sdk.Coins) error {
	if amount.IsZero() {
		return nil
	}
	corporationID, err := k.Corporation(ctx, r)
	if err != nil {
		return err
	}
	to, err := k.de.ResolveCreditAccount(ctx, corporationID)
	if err != nil {
		return err
	}
	return k.bank.SendCoins(ctx, funder, to, amount)
}

// mintFrom mints the trust units of a positive deposit-bound amount paid by funder.
func (k Keeper) mintFrom(ctx sdk.Context, p tdtypes.Participation, funder sdk.AccAddress, amount math.Int) error {
	if !amount.IsPositive() {
		return nil
	}
	_, _, err := k.td.MintTrustUnits(ctx, p, funder, amount)
	return err
}
