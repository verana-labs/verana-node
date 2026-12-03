package types

import errorsmod "cosmossdk.io/errors"

const (
	DefaultAccreditationMaxEntriesPerParticipation = uint32(8)

	minAccreditationMaxEntriesPerParticipation = 2
	maxAccreditationMaxEntriesPerParticipation = 64
)

func NewParams(accreditationMaxEntriesPerParticipation uint32) Params {
	return Params{AccreditationMaxEntriesPerParticipation: accreditationMaxEntriesPerParticipation}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(DefaultAccreditationMaxEntriesPerParticipation)
}

// Validate applies the range of [MOD-AC-MSG-11-2-1].
func (p Params) Validate() error {
	n := p.AccreditationMaxEntriesPerParticipation
	if n < minAccreditationMaxEntriesPerParticipation || n > maxAccreditationMaxEntriesPerParticipation {
		return errorsmod.Wrapf(ErrInvalidParams, "accreditation_max_entries_per_participation must be from %d to %d, got %d",
			minAccreditationMaxEntriesPerParticipation, maxAccreditationMaxEntriesPerParticipation, n)
	}
	return nil
}
