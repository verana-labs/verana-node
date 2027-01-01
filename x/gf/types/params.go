package types

import (
	"time"

	errorsmod "cosmossdk.io/errors"

	"github.com/verana-labs/verana-node/util/paramkeys"
)

const (
	DefaultGfAcceptanceGraceMin = 30 * 24 * time.Hour
	// placeholder; the governance framework defines the fee
	DefaultGfDocumentCreationFee = uint64(0)
)

func NewParams(gfAcceptanceGraceMin time.Duration, gfDocumentCreationFee uint64) Params {
	return Params{GfAcceptanceGraceMin: gfAcceptanceGraceMin, GfDocumentCreationFee: gfDocumentCreationFee}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(DefaultGfAcceptanceGraceMin, DefaultGfDocumentCreationFee)
}

// Validate checks [MOD-GF-MSG-5-2-1]; the creation fee is unsigned, so never below 0.
func (p Params) Validate() error {
	if p.GfAcceptanceGraceMin <= 0 || p.GfAcceptanceGraceMin%time.Second != 0 {
		return errorsmod.Wrap(ErrInvalidParams, "gf_acceptance_grace_min must be a positive whole number of seconds")
	}
	return nil
}

var updatable = map[string]paramkeys.Setter[Params]{
	"gf_acceptance_grace_min":  func(d *Params, s Params) { d.GfAcceptanceGraceMin = s.GfAcceptanceGraceMin },
	"gf_document_creation_fee": func(d *Params, s Params) { d.GfDocumentCreationFee = s.GfDocumentCreationFee },
}

// Update returns p with the parameters of u named in keys [MOD-GF-MSG-5-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
