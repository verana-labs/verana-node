package types

import (
	"time"

	errorsmod "cosmossdk.io/errors"

	"github.com/verana-labs/verana-node/util/paramkeys"
)

// DefaultTwapWindow is a placeholder; the governance framework defines twap_window.
const DefaultTwapWindow = time.Hour

// NewParams creates a new Params instance.
func NewParams(twapWindow time.Duration) Params {
	return Params{TwapWindow: twapWindow}
}

// DefaultParams returns a default set of parameters.
func DefaultParams() Params {
	return NewParams(DefaultTwapWindow)
}

// Validate checks [MOD-XR-MSG-6-2-1].
func (p Params) Validate() error {
	if p.TwapWindow <= 0 || p.TwapWindow%time.Second != 0 {
		return errorsmod.Wrap(ErrInvalidParams, "twap_window must be a positive whole number of seconds")
	}
	return nil
}

var updatable = map[string]paramkeys.Setter[Params]{
	"twap_window": func(d *Params, s Params) { d.TwapWindow = s.TwapWindow },
}

// Update returns p with the parameters of u named in keys [MOD-XR-MSG-6-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
