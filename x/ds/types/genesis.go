package types

import (
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// DefaultGenesis returns the default genesis state
func DefaultGenesis() *GenesisState {
	return &GenesisState{
		Params: DefaultParams(),
	}
}

// Validate performs basic genesis state validation returning an error upon any
// failure.
func (gs GenesisState) Validate() error {
	if err := gs.Params.Validate(); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(gs.ValidatorBlocks))
	for _, vb := range gs.ValidatorBlocks {
		addr, err := sdk.ValAddressFromBech32(vb.ValidatorAddress)
		if err != nil {
			return errorsmod.Wrapf(ErrInvalidGenesis, "invalid validator address %q: %s", vb.ValidatorAddress, err)
		}
		if _, dup := seen[string(addr)]; dup {
			return errorsmod.Wrapf(ErrInvalidGenesis, "duplicate validator blocks for %s", vb.ValidatorAddress)
		}
		seen[string(addr)] = struct{}{}
		if vb.MemberBlocks == 0 || vb.SeatDelayBlocks > vb.MemberBlocks || vb.SignedBlocks > vb.MemberBlocks-vb.SeatDelayBlocks || vb.MemberBlocks > gs.EpochBlocks {
			return errorsmod.Wrapf(ErrInvalidGenesis, "validator blocks of %s must satisfy signed_blocks + seat_delay_blocks <= member_blocks <= epoch_blocks with member_blocks > 0", vb.ValidatorAddress)
		}
	}
	seats := make(map[string]struct{}, len(gs.SeatHeights))
	for _, s := range gs.SeatHeights {
		addr, err := sdk.ValAddressFromBech32(s.ValidatorAddress)
		if err != nil {
			return errorsmod.Wrapf(ErrInvalidGenesis, "invalid validator address %q: %s", s.ValidatorAddress, err)
		}
		if _, dup := seats[string(addr)]; dup {
			return errorsmod.Wrapf(ErrInvalidGenesis, "duplicate seat height for %s", s.ValidatorAddress)
		}
		seats[string(addr)] = struct{}{}
		if s.Height == 0 {
			return errorsmod.Wrapf(ErrInvalidGenesis, "seat height of %s must be positive", s.ValidatorAddress)
		}
	}
	return nil
}
