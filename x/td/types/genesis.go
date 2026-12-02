package types

import (
	"fmt"
	stdmath "math"
	"time"

	"cosmossdk.io/math"
)

// DefaultIndex is the default global index
const DefaultIndex uint64 = 1

// DefaultGenesis returns the default genesis state
func DefaultGenesis() *GenesisState {
	return &GenesisState{
		Params:                     DefaultParams(),
		TrustDeposits:              []TrustDeposit{},
		ParticipationTrustDeposits: []ParticipationTrustDeposit{},
		EcosystemBars:              []EcosystemBar{},
		TuPegValue:                 DefaultTuPegValueGenesis,
	}
}

// ValidateNetworkGasPriceNative refuses a carried gas price that is not positive: the clamp could never lift it.
func (gs GenesisState) ValidateNetworkGasPriceNative() error {
	if p := gs.NetworkGasPriceNative; p != nil && (p.IsNil() || !p.IsPositive()) {
		return fmt.Errorf("network_gas_price_native must be positive: %s", decString(*p))
	}
	return nil
}

// Validate performs basic genesis state validation returning an error upon any
// failure.
func (gs GenesisState) Validate() error {
	if err := gs.Params.Validate(); err != nil {
		return err
	}
	if gs.PendingTuDecayRate != nil {
		if err := ValidateTuDecayRate(*gs.PendingTuDecayRate); err != nil {
			return err
		}
	}
	if err := gs.ValidateTuIndex(); err != nil {
		return err
	}
	if err := gs.ValidateNetworkGasPriceNative(); err != nil {
		return err
	}

	corporations := make(map[uint64]struct{}, len(gs.TrustDeposits))
	for _, td := range gs.TrustDeposits {
		if td.CorporationId == 0 {
			return fmt.Errorf("trust deposit with corporation_id 0")
		}
		if _, dup := corporations[td.CorporationId]; dup {
			return fmt.Errorf("duplicate trust deposit for corporation_id %d", td.CorporationId)
		}
		corporations[td.CorporationId] = struct{}{}
		if err := validateLedger(td.Tu, td.FiatCost, td.UnrepaidSlash, td.UnrepaidFiat); err != nil {
			return fmt.Errorf("trust deposit of corporation %d: %w", td.CorporationId, err)
		}
	}

	barred := make(map[Participation]bool, len(gs.ParticipationTrustDeposits))
	for _, d := range gs.ParticipationTrustDeposits {
		p := d.Participation()
		if err := p.Validate(); err != nil {
			return fmt.Errorf("participation trust deposit: %w", err)
		}
		if _, dup := barred[p]; dup {
			return fmt.Errorf("duplicate participation trust deposit %s", p.String())
		}
		barred[p] = d.Barred()
		if err := validateLedger(d.Tu, d.FiatCost, d.UnrepaidSlash, d.UnrepaidFiat); err != nil {
			return fmt.Errorf("participation trust deposit %s: %w", p.String(), err)
		}
		if d.Empty() {
			return fmt.Errorf("participation trust deposit %s is empty", p.String())
		}
		ids := make(map[uint64]struct{}, len(d.AccreditationIds))
		for _, id := range d.AccreditationIds {
			if _, dup := ids[id]; dup || id == 0 {
				return fmt.Errorf("participation trust deposit %s: invalid or duplicate accreditation id %d", p.String(), id)
			}
			ids[id] = struct{}{}
		}
	}

	listings := make(map[Participation]int, len(barred))
	bars := make(map[[2]uint64]struct{}, len(gs.EcosystemBars))
	for _, bar := range gs.EcosystemBars {
		key := [2]uint64{bar.EcosystemId, bar.CorporationId}
		if bar.EcosystemId == 0 || bar.CorporationId == 0 {
			return fmt.Errorf("ecosystem bar with a zero id")
		}
		if _, dup := bars[key]; dup {
			return fmt.Errorf("duplicate ecosystem bar (%d, %d)", bar.EcosystemId, bar.CorporationId)
		}
		bars[key] = struct{}{}
		if len(bar.Participations) == 0 {
			return fmt.Errorf("ecosystem bar (%d, %d) lists no participation", bar.EcosystemId, bar.CorporationId)
		}
		listed := make(map[Participation]struct{}, len(bar.Participations))
		for _, p := range bar.Participations {
			if _, dup := listed[p]; dup {
				return fmt.Errorf("ecosystem bar (%d, %d) lists %s twice", bar.EcosystemId, bar.CorporationId, p.String())
			}
			listed[p] = struct{}{}
			if isBarred, ok := barred[p]; !ok || !isBarred {
				return fmt.Errorf("ecosystem bar (%d, %d) lists %s, which is not a barred participation trust deposit", bar.EcosystemId, bar.CorporationId, p.String())
			}
			if listings[p]++; listings[p] > 1 {
				return fmt.Errorf("%s is listed by more than one ecosystem bar", p.String())
			}
		}
	}
	for _, d := range gs.ParticipationTrustDeposits {
		if p := d.Participation(); d.Barred() && listings[p] == 0 {
			return fmt.Errorf("barred participation trust deposit %s is listed by no ecosystem bar", p.String())
		}
	}

	return nil
}

// validateLedger checks that the ledger values are set and not negative, and
// that a cost basis is open only with its debt.
func validateLedger(tu, fiatCost, unrepaidSlash, unrepaidFiat math.LegacyDec) error {
	for _, v := range []math.LegacyDec{tu, fiatCost, unrepaidSlash, unrepaidFiat} {
		if v.IsNil() || v.IsNegative() {
			return fmt.Errorf("ledger values must not be negative")
		}
	}
	if unrepaidSlash.IsZero() && !unrepaidFiat.IsZero() {
		return fmt.Errorf("unrepaid_fiat must be 0 when unrepaid_slash is 0")
	}
	return nil
}

// ValidateTuIndex checks [TUG]: the index only declines from tu_peg_value_genesis, and only once an epoch is closed.
// It needs valid params; every state the chain reaches passes it, so InitGenesis runs it.
func (gs GenesisState) ValidateTuIndex() error {
	peg, genesisPeg := gs.TuPegValue, gs.Params.TuPegValueGenesis
	switch {
	case peg.IsNil() || peg.IsNegative() || peg.GT(genesisPeg):
		return fmt.Errorf("tu_peg_value must be in [0, %s]: %s", genesisPeg, decString(peg))
	case gs.LastClosedEpoch == nil && !peg.Equal(genesisPeg):
		return fmt.Errorf("tu_peg_value must equal tu_peg_value_genesis %s while no epoch is closed: %s", genesisPeg, peg)
	case gs.LastClosedEpoch != nil && gs.EpochOrigin == nil:
		return fmt.Errorf("last_closed_epoch requires epoch_origin")
	case gs.EpochOrigin != nil && gs.EpochOrigin.Unix() < 0:
		return fmt.Errorf("epoch_origin must not be before 1970: %s", gs.EpochOrigin)
	case gs.EpochOrigin != nil && gs.EpochOrigin.Nanosecond() != 0:
		return fmt.Errorf("epoch_origin must be whole seconds: %s", gs.EpochOrigin.Format(time.RFC3339Nano))
	case gs.LastClosedEpoch != nil && *gs.LastClosedEpoch >= uint64(stdmath.MaxInt64/int64(gs.Params.EpochLength)):
		return fmt.Errorf("last_closed_epoch out of range for epoch_length %s: %d", gs.Params.EpochLength, *gs.LastClosedEpoch)
	}
	return nil
}
