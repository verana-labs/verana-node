package types

import (
	"time"

	errorsmod "cosmossdk.io/errors"

	"github.com/verana-labs/verana-node/util/paramkeys"
)

const DefaultVsAccountFeePeriod = 24 * time.Hour

func NewParams(vsAccountFeePeriod time.Duration) Params {
	return Params{VsAccountFeePeriod: vsAccountFeePeriod}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(DefaultVsAccountFeePeriod)
}

// Validate checks [MOD-DE-MSG-12-2-1].
func (p Params) Validate() error {
	if p.VsAccountFeePeriod <= 0 || p.VsAccountFeePeriod%time.Second != 0 {
		return errorsmod.Wrap(ErrInvalidParams, "vs_account_fee_period must be a positive whole number of seconds")
	}
	return nil
}

var updatable = map[string]paramkeys.Setter[Params]{
	"vs_account_fee_period": func(d *Params, s Params) { d.VsAccountFeePeriod = s.VsAccountFeePeriod },
}

// Update returns p with the parameters of u named in keys [MOD-DE-MSG-12-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
