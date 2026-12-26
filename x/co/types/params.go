package types

import "github.com/verana-labs/verana-node/util/paramkeys"

// DefaultCorporationCreationFee is a placeholder; the governance framework defines the fee.
const DefaultCorporationCreationFee = uint64(0)

func NewParams(corporationCreationFee uint64) Params {
	return Params{CorporationCreationFee: corporationCreationFee}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(DefaultCorporationCreationFee)
}

// Validate checks [MOD-CO-MSG-3-2-2]; the fee is unsigned, so never below 0.
func (p Params) Validate() error { return nil }

var updatable = map[string]paramkeys.Setter[Params]{
	"corporation_creation_fee": func(d *Params, s Params) { d.CorporationCreationFee = s.CorporationCreationFee },
}

// Update returns p with the parameters of u named in keys [MOD-CO-MSG-3-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
