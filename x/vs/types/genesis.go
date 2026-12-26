package types

import (
	"crypto/sha256"
	"fmt"
	"math"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"

	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// DefaultGenesis returns the default genesis state
func DefaultGenesis() *GenesisState {
	return &GenesisState{
		Params:                  DefaultParams(),
		NextVerifiableServiceId: 1,
	}
}

// Validate performs basic genesis state validation returning an error upon any
// failure.
func (gs GenesisState) Validate() error {
	if err := gs.Params.Validate(); err != nil {
		return err
	}
	ids := make(map[uint64]*VerifiableService, len(gs.VerifiableServices))
	vids := make(map[[sha256.Size]byte]bool, len(gs.VerifiableServices))
	owners := make(map[string]uint64)
	for i := range gs.VerifiableServices {
		vs := &gs.VerifiableServices[i]
		if err := vs.validate(); err != nil {
			return fmt.Errorf("verifiable service %d: %w", vs.Id, err)
		}
		if ids[vs.Id] != nil {
			return fmt.Errorf("duplicate verifiable service id %d", vs.Id)
		}
		ids[vs.Id] = vs
		if vs.Id >= gs.NextVerifiableServiceId {
			return fmt.Errorf("verifiable service id %d is not below next_verifiable_service_id %d", vs.Id, gs.NextVerifiableServiceId)
		}
		for _, vid := range []string{vs.Vid, vs.ReservedVid} {
			if vid == "" {
				continue
			}
			h := sha256.Sum256([]byte(vid))
			if vids[h] {
				return fmt.Errorf("%q is held by more than one entry", vid)
			}
			vids[h] = true
		}
		if vs.VsAccount != "" {
			key := string(sdk.MustAccAddressFromBech32(vs.VsAccount))
			if owner, ok := owners[key]; ok && owner != vs.CorporationId {
				return fmt.Errorf("vs_account %s serves corporations %d and %d", vs.VsAccount, owner, vs.CorporationId)
			}
			owners[key] = vs.CorporationId
		}
	}
	return validateBudgets(gs.VsAccountBudgets, ids)
}

// validateBudgets checks that each VsAccountBudget belongs to a configured
// entry, holds a spend limit it does not exceed, and has an expiration if and
// only if the entry has a period; an entry with a period has a budget.
func validateBudgets(budgets []VsAccountBudget, entries map[uint64]*VerifiableService) error {
	seen := make(map[uint64]bool, len(budgets))
	for i := range budgets {
		b := &budgets[i]
		vs := entries[b.VsId]
		switch {
		case vs == nil || len(vs.MsgTypes) == 0:
			return fmt.Errorf("vs account budget %d: no configured verifiable service", b.VsId)
		case seen[b.VsId]:
			return fmt.Errorf("duplicate vs account budget %d", b.VsId)
		case b.SpendLimit.Empty() || !b.SpendLimit.IsValid() || !b.RemainingSpend.IsValid() || !b.RemainingSpend.IsAllLTE(b.SpendLimit):
			return fmt.Errorf("vs account budget %d: remaining_spend must stay within a valid spend_limit", b.VsId)
		case (b.Expiration == nil) != (vs.Period == nil):
			return fmt.Errorf("vs account budget %d: expiration is set if and only if the entry has a period", b.VsId)
		case b.Expiration != nil && b.Expiration.Unix() <= 0:
			return fmt.Errorf("vs account budget %d: expiration must be after the Unix epoch", b.VsId)
		}
		seen[b.VsId] = true
	}
	for id, vs := range entries {
		if vs.Period != nil && !seen[id] {
			return fmt.Errorf("verifiable service %d has a period but no vs account budget", id)
		}
	}
	return nil
}

func (vs *VerifiableService) validate() error {
	if vs.Id == 0 || vs.CorporationId == 0 {
		return fmt.Errorf("%w: id and corporation_id are required", ErrInvalidVerifiableService)
	}
	if err := ValidateVid(vs.Vid); err != nil {
		return err
	}
	if vs.ReservedVid != "" {
		if err := ValidateVid(vs.ReservedVid); err != nil {
			return err
		}
		if vs.ReservedVid == vs.Vid {
			return fmt.Errorf("%w: reserved_vid must differ from vid", ErrInvalidVerifiableService)
		}
	}
	if vs.Created.IsZero() || vs.Created.Nanosecond() != 0 {
		return fmt.Errorf("%w: created is required, in whole seconds", ErrInvalidVerifiableService)
	}
	if vs.VsAccount == "" {
		if len(vs.MsgTypes) > 0 || vs.Period != nil || len(vs.FeeSpendLimit) > 0 {
			return fmt.Errorf("%w: a VS account configuration needs a vs_account", ErrInvalidVerifiableService)
		}
		return nil
	}
	if _, err := sdk.AccAddressFromBech32(vs.VsAccount); err != nil {
		return fmt.Errorf("%w: vs_account: %s", ErrInvalidVerifiableService, err)
	}
	if len(vs.MsgTypes) == 0 {
		if vs.Period != nil || len(vs.FeeSpendLimit) > 0 {
			return fmt.Errorf("%w: period and fee_spend_limit need msg_types", ErrInvalidVerifiableService)
		}
		return nil
	}
	if err := detypes.ValidateMsgTypes(vs.MsgTypes, detypes.VerifiableServiceMsgTypes); err != nil {
		return err
	}
	if vs.Period != nil && (*vs.Period <= 0 || *vs.Period%time.Second != 0 || *vs.Period/time.Second > math.MaxUint32) {
		return fmt.Errorf("%w: period must be a positive whole number of seconds that fits uint32", ErrInvalidVerifiableService)
	}
	if !vs.FeeSpendLimit.IsValid() {
		return fmt.Errorf("%w: fee_spend_limit amounts must be positive", ErrInvalidVerifiableService)
	}
	return nil
}
