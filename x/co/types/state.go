package types

import (
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// Record returns the stored form of co.
func (co *Corporation) Record() (CorporationRecord, error) {
	addr, err := sdk.AccAddressFromBech32(co.PolicyAddress)
	if err != nil {
		return CorporationRecord{}, err
	}
	r := CorporationRecord{
		PolicyAddress:        addr,
		VsId:                 co.VsId,
		Created:              co.Created.Unix(),
		Language:             co.Language,
		ActiveVersion:        co.ActiveVersion,
		AcceptedNgfVersion:   co.AcceptedNgfVersion,
		SponsorCorporationId: co.SponsorCorporationId,
	}
	if co.AcceptanceDeadline != nil {
		r.AcceptanceDeadline = co.AcceptanceDeadline.Unix()
	}
	return r, nil
}

// Corporation returns the entry stored under id.
func (r *CorporationRecord) Corporation(id uint64) Corporation {
	co := Corporation{
		Id:                   id,
		PolicyAddress:        sdk.AccAddress(r.PolicyAddress).String(),
		VsId:                 r.VsId,
		Created:              time.Unix(r.Created, 0).UTC(),
		Language:             r.Language,
		ActiveVersion:        r.ActiveVersion,
		AcceptedNgfVersion:   r.AcceptedNgfVersion,
		SponsorCorporationId: r.SponsorCorporationId,
	}
	if r.AcceptanceDeadline != 0 {
		t := time.Unix(r.AcceptanceDeadline, 0).UTC()
		co.AcceptanceDeadline = &t
	}
	return co
}
