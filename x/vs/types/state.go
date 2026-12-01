package types

import (
	"time"

	"cosmossdk.io/core/address"
)

// Record returns the stored form of vs.
func (vs *VerifiableService) Record(ac address.Codec) (VerifiableServiceRecord, error) {
	r := VerifiableServiceRecord{
		CorporationId: vs.CorporationId,
		Vid:           vs.Vid,
		MsgTypes:      vs.MsgTypes,
		FeeSpendLimit: vs.FeeSpendLimit,
		Created:       vs.Created.Unix(),
	}
	if vs.VsAccount != "" {
		bz, err := ac.StringToBytes(vs.VsAccount)
		if err != nil {
			return VerifiableServiceRecord{}, err
		}
		r.VsAccount = bz
	}
	if vs.Period != nil {
		r.Period = uint32(*vs.Period / time.Second)
	}
	return r, nil
}

// VerifiableService returns the entry stored under id.
func (r *VerifiableServiceRecord) VerifiableService(ac address.Codec, id uint64) (VerifiableService, error) {
	vs := VerifiableService{
		Id:            id,
		CorporationId: r.CorporationId,
		Vid:           r.Vid,
		MsgTypes:      r.MsgTypes,
		FeeSpendLimit: r.FeeSpendLimit,
		Created:       time.Unix(r.Created, 0).UTC(),
	}
	if len(r.VsAccount) > 0 {
		s, err := ac.BytesToString(r.VsAccount)
		if err != nil {
			return VerifiableService{}, err
		}
		vs.VsAccount = s
	}
	if r.Period > 0 {
		p := time.Duration(r.Period) * time.Second
		vs.Period = &p
	}
	return vs, nil
}
