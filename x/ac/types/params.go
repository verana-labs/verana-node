package types

import (
	errorsmod "cosmossdk.io/errors"

	"github.com/verana-labs/verana-node/util/paramkeys"
)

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

var updatable = map[string]paramkeys.Setter[Params]{
	"accreditation_max_entries_per_participation": func(d *Params, s Params) {
		d.AccreditationMaxEntriesPerParticipation = s.AccreditationMaxEntriesPerParticipation
	},
}

// Update returns p with the parameters of u named in keys [MOD-AC-MSG-11-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
