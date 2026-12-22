package types

import "github.com/verana-labs/verana-node/util/paramkeys"

// DefaultEcosystemCreationFee is a placeholder; the governance framework defines the fee.
const DefaultEcosystemCreationFee = uint64(0)

func NewParams(ecosystemCreationFee uint64) Params {
	return Params{EcosystemCreationFee: ecosystemCreationFee}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(DefaultEcosystemCreationFee)
}

// Validate checks [MOD-ES-MSG-4-2-2]; the fee is unsigned, so never below 0.
func (p Params) Validate() error { return nil }

var updatable = map[string]paramkeys.Setter[Params]{
	"ecosystem_creation_fee": func(d *Params, s Params) { d.EcosystemCreationFee = s.EcosystemCreationFee },
}

// Update returns p with the parameters of u named in keys [MOD-ES-MSG-4-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
