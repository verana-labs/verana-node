package types

import "github.com/verana-labs/verana-node/util/paramkeys"

// DefaultDigestCreationFee is a placeholder; the governance framework defines the fee.
const DefaultDigestCreationFee = uint64(0)

func NewParams(digestCreationFee uint64) Params {
	return Params{DigestCreationFee: digestCreationFee}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(DefaultDigestCreationFee)
}

// Validate checks [MOD-DI-MSG-3-2-2]; the fee is unsigned, so never below 0.
func (p Params) Validate() error { return nil }

var updatable = map[string]paramkeys.Setter[Params]{
	"digest_creation_fee": func(d *Params, s Params) { d.DigestCreationFee = s.DigestCreationFee },
}

// Update returns p with the parameters of u named in keys [MOD-DI-MSG-3-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
