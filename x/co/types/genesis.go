package types

import (
	"math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
)

func DefaultGenesis() *GenesisState {
	return &GenesisState{
		Params:       DefaultParams(),
		Corporations: nil,
	}
}

// Validate performs basic genesis state validation. Enforces invariants the
// runtime keeper relies on: unique id, unique policy_address, a service entry,
// whole-second timestamps, and a valid language tag.
func (gs GenesisState) Validate() error {
	if err := gs.Params.Validate(); err != nil {
		return err
	}

	ids := map[uint64]struct{}{}
	addrs := map[string]struct{}{}
	var maxID uint64
	for _, co := range gs.Corporations {
		if co.Id == 0 {
			return ErrInvalidCorporationID.Wrap("corporation id must be > 0")
		}
		if _, dup := ids[co.Id]; dup {
			return ErrInvalidCorporationID.Wrapf("duplicate corporation id %d", co.Id)
		}
		ids[co.Id] = struct{}{}

		addr, err := sdk.AccAddressFromBech32(co.PolicyAddress)
		if err != nil {
			return sdkerrors.ErrInvalidAddress.Wrapf("corporation %d: policy_address: %s", co.Id, err)
		}
		if _, dup := addrs[string(addr)]; dup {
			return ErrPolicyAddressAlreadyBound.Wrap(co.PolicyAddress)
		}
		addrs[string(addr)] = struct{}{}

		if co.VsId == 0 {
			return ErrInvalidVsID.Wrapf("corporation %d: vs_id is required", co.Id)
		}
		if !IsValidBCP47(co.Language) {
			return ErrInvalidLanguage.Wrap(co.Language)
		}
		if co.Created.IsZero() || co.Created.Nanosecond() != 0 {
			return ErrInvalidTimestamp.Wrapf("corporation %d: created must be set in whole seconds", co.Id)
		}
		if d := co.AcceptanceDeadline; d != nil && (d.Unix() <= 0 || d.Nanosecond() != 0) {
			return ErrInvalidTimestamp.Wrapf("corporation %d: acceptance_deadline must be in whole seconds after the epoch", co.Id)
		}
		if co.ActiveVersion == 0 {
			return ErrInvalidActiveVersion.Wrapf("corporation %d: active_version must be >= 1", co.Id)
		}
		if co.AcceptedNgfVersion == 0 {
			return ErrInvalidAcceptedNgfVersion.Wrapf("corporation %d: accepted_ngf_version must be >= 1", co.Id)
		}
		if co.Id > maxID {
			maxID = co.Id
		}
	}
	for _, co := range gs.Corporations {
		if co.SponsorCorporationId == 0 {
			continue
		}
		if _, ok := ids[co.SponsorCorporationId]; !ok || co.SponsorCorporationId == co.Id {
			return ErrInvalidSponsor.Wrapf("corporation %d: sponsor_corporation_id %d must be another corporation", co.Id, co.SponsorCorporationId)
		}
	}

	if gs.CorporationCounter == math.MaxUint64 {
		return ErrIDCounterExhausted.Wrap("corporation_counter must be below the maximum uint64")
	}
	if gs.CorporationCounter < maxID {
		return ErrInvalidCounter.Wrapf("corporation_counter %d is less than the highest corporation id %d", gs.CorporationCounter, maxID)
	}
	return nil
}
