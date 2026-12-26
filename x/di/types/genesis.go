package types

import (
	"fmt"
	"time"
)

// DefaultGenesis returns the default genesis state
func DefaultGenesis() *GenesisState {
	return &GenesisState{Params: DefaultParams(), Digests: []Digest{}}
}

// Validate checks every entry and that no digest appears twice.
func (gs GenesisState) Validate() error {
	if err := gs.Params.Validate(); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(gs.Digests))
	for i := range gs.Digests {
		d := &gs.Digests[i]
		if err := ValidateDigest(d.Digest); err != nil {
			return fmt.Errorf("digest %d: %w", i, err)
		}
		if _, dup := seen[string(d.Digest)]; dup {
			return fmt.Errorf("digest %d: duplicate", i)
		}
		seen[string(d.Digest)] = struct{}{}
		if d.VsId == 0 {
			return fmt.Errorf("digest %d: vs_id is required", i)
		}
		if !wholeSecond(&d.Created) || d.Created.Unix() <= 0 {
			return fmt.Errorf("digest %d: created must be a whole second after the epoch", i)
		}
		if err := optSecond("revoked", d.Revoked); err != nil {
			return fmt.Errorf("digest %d: %w", i, err)
		}
		if err := optSecond("expires", d.Expires); err != nil {
			return fmt.Errorf("digest %d: %w", i, err)
		}
	}
	return nil
}

func wholeSecond(t *time.Time) bool {
	return t.Nanosecond() == 0
}

func optSecond(name string, t *time.Time) error {
	if t != nil && (!wholeSecond(t) || t.Unix() <= 0) {
		return fmt.Errorf("%s must be a whole second after the epoch", name)
	}
	return nil
}
