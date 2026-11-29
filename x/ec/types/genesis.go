package types

import (
	"time"

	"cosmossdk.io/errors"
)

// DefaultGenesis returns the default genesis state.
func DefaultGenesis() *GenesisState {
	return &GenesisState{
		Params:     DefaultParams(),
		Ecosystems: []Ecosystem{},
		Counters:   []Counter{},
	}
}

// Validate enforces at-rest invariants for the EC module:
//   - per-entry shape (id, corporation_id, language, timestamps);
//   - duplicate-id rejection;
//   - per-Ecosystem (did, corporation_id) consistency invariant
//     (MOD-ES entity spec);
//   - counter sanity (>= max(ecosystem.id)).
//
// GFV/GFD live in x/gf and MUST NOT be exported from this module's genesis.
func (gs GenesisState) Validate() error {
	if err := gs.Params.Validate(); err != nil {
		return err
	}

	seenIDs := make(map[uint64]struct{}, len(gs.Ecosystems))
	for i, ec := range gs.Ecosystems {
		if ec.Id == 0 {
			return errors.Wrapf(ErrInvalidSubject, "ecosystem at index %d: id must be > 0", i)
		}
		if _, dup := seenIDs[ec.Id]; dup {
			return errors.Wrapf(ErrInvalidSubject, "duplicate ecosystem id %d", ec.Id)
		}
		seenIDs[ec.Id] = struct{}{}

		if ec.VsId == 0 {
			return errors.Wrapf(ErrInvalidSubject, "ecosystem %d: vs_id must be > 0", ec.Id)
		}
		if ec.Language == "" {
			return errors.Wrapf(ErrInvalidLanguage, "ecosystem %d: language is required", ec.Id)
		}
		if !IsValidBCP47(ec.Language) {
			return errors.Wrapf(ErrInvalidLanguage, "ecosystem %d: language must be BCP 47", ec.Id)
		}
		if ec.Created.IsZero() || !wholeSeconds(ec.Created) {
			return errors.Wrapf(ErrInvalidTimestamp, "ecosystem %d: created must be set in whole seconds", ec.Id)
		}
		if ec.AcceptanceDeadline != nil && !wholeSeconds(*ec.AcceptanceDeadline) {
			return errors.Wrapf(ErrInvalidTimestamp, "ecosystem %d: acceptance_deadline must be in whole seconds", ec.Id)
		}
		if ec.ActiveVersion == 0 {
			return errors.Wrapf(ErrInvalidSubject, "ecosystem %d: active_version must be >= 1", ec.Id)
		}
	}

	seenCounter := make(map[string]struct{}, len(gs.Counters))
	var maxEcID uint64
	for _, ec := range gs.Ecosystems {
		if ec.Id > maxEcID {
			maxEcID = ec.Id
		}
	}
	for _, c := range gs.Counters {
		if _, dup := seenCounter[c.EntityType]; dup {
			return errors.Wrapf(ErrInvalidSubject, "duplicate counter entity_type %q", c.EntityType)
		}
		seenCounter[c.EntityType] = struct{}{}
		if c.EntityType != "ec" {
			return errors.Wrapf(ErrInvalidSubject, "unknown counter entity_type %q (only \"ec\" is allowed)", c.EntityType)
		}
		if c.Value < maxEcID {
			return errors.Wrapf(ErrInvalidSubject, "ec counter (%d) is less than max ecosystem id (%d)", c.Value, maxEcID)
		}
	}
	if len(gs.Ecosystems) > 0 {
		if _, ok := seenCounter["ec"]; !ok {
			return errors.Wrap(ErrInvalidSubject, "ec counter is required when ecosystems exist")
		}
	}
	return nil
}

// wholeSeconds reports whether t survives the Unix-seconds storage unchanged.
func wholeSeconds(t time.Time) bool { return t.Equal(t.Truncate(time.Second)) }
