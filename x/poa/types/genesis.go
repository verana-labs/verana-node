package types

import (
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

func DefaultGenesis() *GenesisState {
	return &GenesisState{}
}

// Validate checks the holds without the staking state.
func (gs GenesisState) Validate() error {
	seen := make(map[string]bool, len(gs.Holds))
	for _, h := range gs.Holds {
		addr, err := sdk.ValAddressFromBech32(h.ValidatorAddress)
		if err != nil {
			return fmt.Errorf("invalid held validator address %q: %w", h.ValidatorAddress, err)
		}
		if seen[string(addr)] {
			return fmt.Errorf("duplicate hold for %s", h.ValidatorAddress)
		}
		seen[string(addr)] = true
		if h.LastHeight <= 0 {
			return fmt.Errorf("hold for %s needs a positive last_height", h.ValidatorAddress)
		}
	}
	return nil
}
