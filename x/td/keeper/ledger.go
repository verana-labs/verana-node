package keeper

import (
	"context"
	"encoding/binary"
	"errors"
	"math/big"
	"slices"
	"strings"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/td/types"
)

// BarChange is the [BAR-CHECK-2] change a method made, for its event.
type BarChange struct {
	EcosystemID   uint64
	CorporationID uint64
	Added         bool
}

// Attributes adds the bar change to the event of the calling method, with the
// corporation unless the event already carries it.
func (c *BarChange) Attributes(e *events.Event) *events.Event {
	if c == nil {
		return e
	}
	if !slices.ContainsFunc(e.Event().Attributes, func(a abci.EventAttribute) bool { return a.Key == events.AttrCorporationID }) {
		e.Uint(events.AttrCorporationID, c.CorporationID)
	}
	change := types.BarChangeRemoved
	if c.Added {
		change = types.BarChangeAdded
	}
	return e.Uint(events.AttrEcosystemID, c.EcosystemID).Str(types.AttributeKeyBarChange, change)
}

func newTrustDeposit(corporationID uint64) types.TrustDeposit {
	return types.TrustDeposit{
		CorporationId: corporationID,
		Tu:            math.LegacyZeroDec(), FiatCost: math.LegacyZeroDec(),
		UnrepaidSlash: math.LegacyZeroDec(), UnrepaidFiat: math.LegacyZeroDec(),
	}
}

func newParticipationTrustDeposit(p types.Participation) types.ParticipationTrustDeposit {
	return types.ParticipationTrustDeposit{
		VsId: p.VsId, SchemaId: p.SchemaId, Role: p.Role,
		Tu: math.LegacyZeroDec(), FiatCost: math.LegacyZeroDec(),
		UnrepaidSlash: math.LegacyZeroDec(), UnrepaidFiat: math.LegacyZeroDec(),
	}
}

func (k Keeper) getTrustDeposit(ctx context.Context, corporationID uint64) (types.TrustDeposit, bool, error) {
	td, err := k.TrustDeposit.Get(ctx, corporationID)
	if errors.Is(err, collections.ErrNotFound) {
		return types.TrustDeposit{}, false, nil
	}
	if err != nil {
		return types.TrustDeposit{}, false, err
	}
	td.CorporationId = corporationID
	return td, true, nil
}

func (k Keeper) getParticipation(ctx context.Context, p types.Participation) (types.ParticipationTrustDeposit, bool, error) {
	d, err := k.ParticipationTrustDeposit.Get(ctx, p.Key())
	if errors.Is(err, collections.ErrNotFound) {
		return types.ParticipationTrustDeposit{}, false, nil
	}
	if err != nil {
		return types.ParticipationTrustDeposit{}, false, err
	}
	d.VsId, d.SchemaId, d.Role = p.VsId, p.SchemaId, p.Role
	return d, true, nil
}

func (k Keeper) getEcosystemBar(ctx context.Context, ecosystemID, corporationID uint64) (types.EcosystemBar, bool, error) {
	bar, err := k.EcosystemBar.Get(ctx, collections.Join(ecosystemID, corporationID))
	if errors.Is(err, collections.ErrNotFound) {
		return types.EcosystemBar{}, false, nil
	}
	if err != nil {
		return types.EcosystemBar{}, false, err
	}
	bar.EcosystemId, bar.CorporationId = ecosystemID, corporationID
	return bar, true, nil
}

// serviceCorporation returns the corporation that owns the service entry.
func (k Keeper) serviceCorporation(ctx context.Context, vsID uint64) (uint64, error) {
	return k.vs.K.GetVerifiableServiceCorporationID(ctx, vsID)
}

// GetParticipation returns deposit(p), for x/ac and x/di.
func (k Keeper) GetParticipation(ctx context.Context, p types.Participation) (types.ParticipationTrustDeposit, error) {
	if err := p.Validate(); err != nil {
		return types.ParticipationTrustDeposit{}, err
	}
	d, found, err := k.getParticipation(ctx, p)
	if err != nil {
		return types.ParticipationTrustDeposit{}, err
	}
	if !found {
		return types.ParticipationTrustDeposit{}, errorsmod.Wrap(types.ErrParticipationTrustDepositNotFound, p.String())
	}
	return d, nil
}

// CorporationBarred reports an open network debt or a network exclusion of the corporation.
func (k Keeper) CorporationBarred(ctx context.Context, corporationID uint64) (bool, error) {
	td, found, err := k.getTrustDeposit(ctx, corporationID)
	return found && td.Barred(), err
}

// ParticipationBarred reports an open ecosystem debt or an ecosystem exclusion of the participation.
func (k Keeper) ParticipationBarred(ctx context.Context, p types.Participation) (bool, error) {
	if err := p.Validate(); err != nil {
		return false, err
	}
	d, found, err := k.getParticipation(ctx, p)
	return found && d.Barred(), err
}

// CheckEcosystemBar is [BAR-CHECK-1] step 1: the corporation has no barred
// participation in the ecosystem.
func (k Keeper) CheckEcosystemBar(ctx context.Context, ecosystemID, corporationID uint64) error {
	bar, found, err := k.getEcosystemBar(ctx, ecosystemID, corporationID)
	if err != nil || !found {
		return err
	}
	keys := make([]string, len(bar.Participations))
	for i, p := range bar.Participations {
		keys[i] = p.String()
	}
	return errorsmod.Wrapf(types.ErrEcosystemBarred, "ecosystem %d, corporation %d: %s", ecosystemID, corporationID, strings.Join(keys, "; "))
}

// MintTrustUnits is [MOD-TD-MSG-1]: it credits the trust units of a final
// deposit-bound amount to the participation and its corporation, and routes the
// amount to the distribution pool.
func (k Keeper) MintTrustUnits(ctx sdk.Context, p types.Participation, source sdk.AccAddress, amount math.Int) (mintedTu, mintedFiat math.LegacyDec, err error) {
	if err := p.Validate(); err != nil {
		return mintedTu, mintedFiat, err
	}
	if amount.IsNil() || !amount.IsPositive() {
		return mintedTu, mintedFiat, errorsmod.Wrapf(types.ErrInvalidAmount, "amount must be strictly positive: %s", amount)
	}
	corporationID, err := k.serviceCorporation(ctx, p.VsId)
	if err != nil {
		return mintedTu, mintedFiat, err
	}
	td, found, err := k.getTrustDeposit(ctx, corporationID)
	if err != nil {
		return mintedTu, mintedFiat, err
	}
	if !found {
		td = newTrustDeposit(corporationID)
	}
	d, found, err := k.getParticipation(ctx, p)
	if err != nil {
		return mintedTu, mintedFiat, err
	}
	if !found {
		d = newParticipationTrustDeposit(p)
	}
	if td.Barred() || d.Barred() {
		return mintedTu, mintedFiat, errorsmod.Wrapf(types.ErrBarred, "no trust units are minted to corporation %d or participation %s", corporationID, p.String())
	}
	price, peg, err := k.tuPrices(ctx)
	if err != nil {
		return mintedTu, mintedFiat, err
	}

	mintedFiat = price.MulInt(amount)
	mintedTu = mintedFiat.QuoTruncate(peg)
	td.Tu, td.FiatCost = td.Tu.Add(mintedTu), td.FiatCost.Add(mintedFiat)
	d.Tu, d.FiatCost = d.Tu.Add(mintedTu), d.FiatCost.Add(mintedFiat)
	if err := k.TrustDeposit.Set(ctx, corporationID, td); err != nil {
		return mintedTu, mintedFiat, err
	}
	if err := k.ParticipationTrustDeposit.Set(ctx, p.Key(), d); err != nil {
		return mintedTu, mintedFiat, err
	}
	if err := k.bankKeeper.SendCoinsFromAccountToModule(ctx, source, dstypes.ModuleName, sdk.NewCoins(sdk.NewCoin(types.BondDenom, amount))); err != nil {
		return mintedTu, mintedFiat, err
	}

	events.New(types.ModuleName, types.EventTypeMintTrustUnits).
		Uint(events.AttrCorporationID, corporationID).
		Uint(events.AttrVsID, p.VsId).Uint(events.AttrSchemaID, p.SchemaId).Enum(events.AttrRole, p.Role).
		Int(types.AttributeKeyAmount, amount).
		Dec(types.AttributeKeyMintedTu, mintedTu).
		Dec(types.AttributeKeyMintedFiat, mintedFiat).
		Dec(types.AttributeKeyTuPegValue, peg).
		Emit(ctx)
	return mintedTu, mintedFiat, nil
}

// tuPrices returns P(now) and tu_peg_value(now); it fails while the genesis
// exchange rate entry is disabled or expired.
func (k Keeper) tuPrices(ctx context.Context) (price, peg math.LegacyDec, err error) {
	if price, err = k.NativeDenomPrice(ctx); err != nil {
		return
	}
	if peg, err = k.TuPegValue.Get(ctx); err != nil {
		return
	}
	if !price.IsPositive() || !peg.IsPositive() {
		err = errorsmod.Wrapf(types.ErrInvalidAmount, "native denom price %s and tu_peg_value %s must be positive", price, peg)
	}
	return
}

// RecordEcosystemSlash is [MOD-TD-MSG-7], called by the accreditation module
// only. It emits no event: the event of the calling method carries its values.
func (k Keeper) RecordEcosystemSlash(ctx sdk.Context, p types.Participation, tuAmount, fiatAmount math.LegacyDec, exclude bool) (*BarChange, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	corporationID, err := k.serviceCorporation(ctx, p.VsId)
	if err != nil {
		return nil, err
	}
	if tuAmount.IsNil() || !tuAmount.IsPositive() || fiatAmount.IsNil() || fiatAmount.IsNegative() {
		return nil, errorsmod.Wrapf(types.ErrInvalidAmount, "tu_amount %s must be > 0 and fiat_amount %s >= 0", tuAmount, fiatAmount)
	}
	td, found, err := k.getTrustDeposit(ctx, corporationID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsmod.Wrapf(types.ErrTrustDepositNotFound, "corporation %d", corporationID)
	}
	if td.Tu.LT(tuAmount) || td.FiatCost.LT(fiatAmount) {
		return nil, errorsmod.Wrapf(types.ErrInsufficientTrustDeposit, "corporation %d", corporationID)
	}
	if td.UnrepaidSlash.IsPositive() {
		return nil, errorsmod.Wrapf(types.ErrOpenNetworkDebt, "corporation %d", corporationID)
	}
	d, found, err := k.getParticipation(ctx, p)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errorsmod.Wrap(types.ErrParticipationTrustDepositNotFound, p.String())
	}
	if d.Tu.LT(tuAmount) || d.FiatCost.LT(fiatAmount) {
		return nil, errorsmod.Wrapf(types.ErrInsufficientTrustDeposit, "participation %s", p.String())
	}

	td.Tu, td.FiatCost = td.Tu.Sub(tuAmount), td.FiatCost.Sub(fiatAmount)
	d.Tu, d.FiatCost = d.Tu.Sub(tuAmount), d.FiatCost.Sub(fiatAmount)
	d.UnrepaidSlash, d.UnrepaidFiat = d.UnrepaidSlash.Add(tuAmount), d.UnrepaidFiat.Add(fiatAmount)
	d.SlashCount++
	d.Excluded = d.Excluded || exclude
	if err := k.TrustDeposit.Set(ctx, corporationID, td); err != nil {
		return nil, err
	}
	return k.setParticipationBarred(ctx, d, corporationID)
}

// setParticipationBarred stores d, deleting it when it is empty, and applies
// [BAR-CHECK-2] to it.
func (k Keeper) setParticipationBarred(ctx sdk.Context, d types.ParticipationTrustDeposit, corporationID uint64) (*BarChange, error) {
	if d.Empty() {
		if err := k.ParticipationTrustDeposit.Remove(ctx, d.Participation().Key()); err != nil {
			return nil, err
		}
	} else if err := k.ParticipationTrustDeposit.Set(ctx, d.Participation().Key(), d); err != nil {
		return nil, err
	}
	return k.maintainEcosystemBar(ctx, d, corporationID)
}

// maintainEcosystemBar is [BAR-CHECK-2] for d, whose service entry corporationID owns.
func (k Keeper) maintainEcosystemBar(ctx sdk.Context, d types.ParticipationTrustDeposit, corporationID uint64) (*BarChange, error) {
	schema, err := k.cs.K.GetCredentialSchemaById(ctx, d.SchemaId)
	if err != nil {
		return nil, err
	}
	p := d.Participation()
	bar, found, err := k.getEcosystemBar(ctx, schema.EcosystemId, corporationID)
	if err != nil {
		return nil, err
	}
	i := slices.Index(bar.Participations, p)
	key := collections.Join(schema.EcosystemId, corporationID)
	change := &BarChange{EcosystemID: schema.EcosystemId, CorporationID: corporationID, Added: d.Barred()}
	switch {
	case d.Barred() && i < 0:
		if !found {
			bar = types.EcosystemBar{EcosystemId: schema.EcosystemId, CorporationId: corporationID}
		}
		bar.Participations = append(bar.Participations, p)
		return change, k.EcosystemBar.Set(ctx, key, bar)
	case !d.Barred() && i >= 0:
		bar.Participations = slices.Delete(bar.Participations, i, i+1)
		if len(bar.Participations) == 0 {
			return change, k.EcosystemBar.Remove(ctx, key)
		}
		return change, k.EcosystemBar.Set(ctx, key, bar)
	}
	return nil, nil
}

// WalkServiceParticipations calls fn with every deposit of the service entry
// vsID, or only those of schemaID when it is not 0, a key-prefix scan in key
// order; for x/ac's List Accreditations.
func (k Keeper) WalkServiceParticipations(ctx context.Context, vsID, schemaID uint64, fn func(types.ParticipationTrustDeposit) (bool, error)) error {
	prefix := binary.BigEndian.AppendUint64(nil, vsID)
	if schemaID != 0 {
		prefix = binary.BigEndian.AppendUint64(prefix, schemaID)
	}
	rng := new(collections.Range[[]byte]).Prefix(prefix)
	return k.ParticipationTrustDeposit.Walk(ctx, rng, func(key []byte, d types.ParticipationTrustDeposit) (bool, error) {
		p, err := types.ParseParticipationKey(key)
		if err != nil {
			return true, err
		}
		d.VsId, d.SchemaId, d.Role = p.VsId, p.SchemaId, p.Role
		return fn(d)
	})
}

// AddParticipationAccreditation records a new Accreditation entry of the
// participation, creating its deposit; for x/ac.
func (k Keeper) AddParticipationAccreditation(ctx context.Context, p types.Participation, accreditationID uint64) error {
	if err := p.Validate(); err != nil {
		return err
	}
	d, found, err := k.getParticipation(ctx, p)
	if err != nil {
		return err
	}
	if !found {
		d = newParticipationTrustDeposit(p)
	}
	if accreditationID == 0 || slices.Contains(d.AccreditationIds, accreditationID) {
		return errorsmod.Wrapf(types.ErrInvalidAccreditationID, "accreditation %d cannot be added to %s", accreditationID, p.String())
	}
	d.AccreditationIds = append(d.AccreditationIds, accreditationID)
	return k.ParticipationTrustDeposit.Set(ctx, p.Key(), d)
}

// RemoveParticipationAccreditation forgets a deleted Accreditation entry of the
// participation, and deletes its deposit when that leaves it empty; for x/ac.
func (k Keeper) RemoveParticipationAccreditation(ctx context.Context, p types.Participation, accreditationID uint64) error {
	d, err := k.GetParticipation(ctx, p)
	if err != nil {
		return err
	}
	i := slices.Index(d.AccreditationIds, accreditationID)
	if i < 0 {
		return errorsmod.Wrapf(types.ErrInvalidAccreditationID, "accreditation %d is not listed by %s", accreditationID, p.String())
	}
	d.AccreditationIds = slices.Delete(d.AccreditationIds, i, i+1)
	if d.Empty() {
		return k.ParticipationTrustDeposit.Remove(ctx, p.Key())
	}
	return k.ParticipationTrustDeposit.Set(ctx, p.Key(), d)
}

// SetParticipationExclusion sets or lifts the exclusion of a participation
// ([MOD-AC-MSG-13]), creating its deposit when it excludes and deleting it when
// lifting leaves it empty, and applies [BAR-CHECK-2].
func (k Keeper) SetParticipationExclusion(ctx sdk.Context, p types.Participation, excluded bool) (*BarChange, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	corporationID, err := k.serviceCorporation(ctx, p.VsId)
	if err != nil {
		return nil, err
	}
	d, found, err := k.getParticipation(ctx, p)
	if err != nil {
		return nil, err
	}
	if !found {
		d = newParticipationTrustDeposit(p)
	}
	if d.Excluded == excluded {
		return nil, errorsmod.Wrapf(types.ErrNoChange, "participation %s already has excluded %t", p.String(), excluded)
	}
	d.Excluded = excluded
	return k.setParticipationBarred(ctx, d, corporationID)
}

// repayAmount is debt_fiat / P(now), rounded up to an integer number of base units.
func repayAmount(debtFiat, price math.LegacyDec) math.Int {
	q, r := new(big.Int).QuoRem(debtFiat.BigInt(), price.BigInt(), new(big.Int))
	if r.Sign() != 0 {
		q.Add(q, big.NewInt(1))
	}
	return math.NewIntFromBigInt(q)
}

// slashedFiat is fiat_cost × tu_amount / tu, rounded down to the ledger precision.
func slashedFiat(fiatCost, tuAmount, tu math.LegacyDec) math.LegacyDec {
	n := new(big.Int).Mul(fiatCost.BigInt(), tuAmount.BigInt())
	return math.LegacyNewDecFromBigIntWithPrec(n.Quo(n, tu.BigInt()), math.LegacyPrecision)
}
