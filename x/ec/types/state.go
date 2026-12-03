package types

import "time"

// Record is the stored form of e, without its id.
func (e *Ecosystem) Record() EcosystemRecord {
	r := EcosystemRecord{
		VsId:          e.VsId,
		Created:       e.Created.Unix(),
		Archived:      e.Archived,
		Language:      e.Language,
		ActiveVersion: e.ActiveVersion,
	}
	if e.AcceptanceDeadline != nil {
		r.AcceptanceDeadline = e.AcceptanceDeadline.Unix()
	}
	return r
}

// Ecosystem is the API form of the record stored under id.
func (r *EcosystemRecord) Ecosystem(id uint64) Ecosystem {
	e := Ecosystem{
		Id:            id,
		VsId:          r.VsId,
		Created:       time.Unix(r.Created, 0).UTC(),
		Archived:      r.Archived,
		Language:      r.Language,
		ActiveVersion: r.ActiveVersion,
	}
	if r.AcceptanceDeadline != 0 {
		d := time.Unix(r.AcceptanceDeadline, 0).UTC()
		e.AcceptanceDeadline = &d
	}
	return e
}
