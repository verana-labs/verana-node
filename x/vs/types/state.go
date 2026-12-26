package types

import (
	"time"

	"cosmossdk.io/core/address"

	detypes "github.com/verana-labs/verana-node/x/de/types"
)

// Record returns the stored form of vs.
func (vs *VerifiableService) Record(ac address.Codec) (VerifiableServiceRecord, error) {
	r := VerifiableServiceRecord{
		CorporationId: vs.CorporationId,
		Vid:           vs.Vid,
		ReservedVid:   vs.ReservedVid,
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
		ReservedVid:   r.ReservedVid,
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

// BudgetRecord returns the stored form of b.
func BudgetRecord(b detypes.VsAccountBudget) VsAccountBudgetRecord {
	r := VsAccountBudgetRecord{SpendLimit: b.SpendLimit, RemainingSpend: b.RemainingSpend}
	if b.Expiration != nil {
		r.Expiration = b.Expiration.Unix()
	}
	return r
}

// Budget returns the budget r stores.
func (r *VsAccountBudgetRecord) Budget() detypes.VsAccountBudget {
	b := detypes.VsAccountBudget{SpendLimit: r.SpendLimit, RemainingSpend: r.RemainingSpend}
	if r.Expiration != 0 {
		t := time.Unix(r.Expiration, 0).UTC()
		b.Expiration = &t
	}
	return b
}

// VsAccountBudget returns the API form of the budget of entry vsID.
func (r *VsAccountBudgetRecord) VsAccountBudget(vsID uint64) VsAccountBudget {
	b := r.Budget()
	return VsAccountBudget{VsId: vsID, SpendLimit: b.SpendLimit, RemainingSpend: b.RemainingSpend, Expiration: b.Expiration}
}

// Record returns the stored form of b.
func (b *VsAccountBudget) Record() VsAccountBudgetRecord {
	return BudgetRecord(detypes.VsAccountBudget{SpendLimit: b.SpendLimit, RemainingSpend: b.RemainingSpend, Expiration: b.Expiration})
}

// View returns what MOD-DE reads of entry id.
func (r *VerifiableServiceRecord) View(ac address.Codec, id uint64) (detypes.VerifiableServiceView, error) {
	vs, err := r.VerifiableService(ac, id)
	if err != nil {
		return detypes.VerifiableServiceView{}, err
	}
	return detypes.VerifiableServiceView{
		Id: id, CorporationId: vs.CorporationId, VsAccount: vs.VsAccount,
		MsgTypes: vs.MsgTypes, Period: vs.Period, FeeSpendLimit: vs.FeeSpendLimit,
	}, nil
}

// SetConfig writes the VS account configuration of cfg on r; vs_account is left to the caller.
func (r *VerifiableServiceRecord) SetConfig(cfg *detypes.VSAccountConfig) {
	r.MsgTypes, r.FeeSpendLimit, r.Period = cfg.MsgTypes, cfg.FeeSpendLimit, 0
	if cfg.Period != nil {
		r.Period = uint32(*cfg.Period / time.Second)
	}
}
