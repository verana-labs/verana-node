package types

import (
	"fmt"
	"math"
	"time"
)

// DefaultIndex is the default global index
const DefaultIndex uint64 = 1

// DefaultGenesis returns the default genesis state
func DefaultGenesis() *GenesisState {
	return &GenesisState{
		Params:        DefaultParams(),
		TrustDeposits: []TrustDepositRecord{},
		Dust:          "",
		TuPegValue:    DefaultTuPegValueGenesis,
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

	// Check for duplicate corporation_ids in trust deposits
	corporationSet := make(map[uint64]struct{}, len(gs.TrustDeposits))

	for i, td := range gs.TrustDeposits {
		if td.CorporationId == 0 {
			return fmt.Errorf("invalid corporation_id (zero) at index %d", i)
		}

		if _, exists := corporationSet[td.CorporationId]; exists {
			return fmt.Errorf("duplicate trust deposit for corporation_id: %d", td.CorporationId)
		}
		corporationSet[td.CorporationId] = struct{}{}

		if td.Deposit < td.Refunded {
			return fmt.Errorf("refunded amount exceeds deposit for corporation_id %d: %d > %d",
				td.CorporationId, td.Refunded, td.Deposit)
		}

		if td.RepaidDeposit > td.SlashedDeposit {
			return fmt.Errorf("repaid_deposit exceeds slashed_deposit for corporation_id %d: %d > %d",
				td.CorporationId, td.RepaidDeposit, td.SlashedDeposit)
		}

		if td.Share.IsNil() || td.Share.IsNegative() {
			return fmt.Errorf("invalid share for corporation_id %d: %s", td.CorporationId, td.Share.String())
		}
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
	case gs.LastClosedEpoch != nil && *gs.LastClosedEpoch >= uint64(math.MaxInt64/int64(gs.Params.EpochLength)):
		return fmt.Errorf("last_closed_epoch out of range for epoch_length %s: %d", gs.Params.EpochLength, *gs.LastClosedEpoch)
	}
	return nil
}
