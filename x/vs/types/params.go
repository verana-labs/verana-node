package types

import (
	"time"

	errorsmod "cosmossdk.io/errors"

	"github.com/verana-labs/verana-node/util/paramkeys"
)

const (
	// placeholder; the governance framework defines the fee
	DefaultVsCreationFee             = uint64(0)
	DefaultVidRotationMaxTransition  = 180 * 24 * time.Hour
	DefaultVsMaxPublishedCredentials = uint64(16)
	DefaultVsMaxDocumentSize         = uint64(1 << 20)
)

// NewParams creates a new Params instance.
func NewParams(vsCreationFee uint64, vidRotationMaxTransition time.Duration, vsMaxPublishedCredentials, vsMaxDocumentSize uint64) Params {
	return Params{
		VsCreationFee:             vsCreationFee,
		VidRotationMaxTransition:  vidRotationMaxTransition,
		VsMaxPublishedCredentials: vsMaxPublishedCredentials,
		VsMaxDocumentSize:         vsMaxDocumentSize,
	}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(DefaultVsCreationFee, DefaultVidRotationMaxTransition,
		DefaultVsMaxPublishedCredentials, DefaultVsMaxDocumentSize)
}

// Validate checks [MOD-VS-MSG-4-2-1]; the unsigned values are never below 0.
func (p Params) Validate() error {
	if p.VidRotationMaxTransition <= 0 || p.VidRotationMaxTransition%time.Second != 0 {
		return errorsmod.Wrap(ErrInvalidParams, "vid_rotation_max_transition must be a positive whole number of seconds")
	}
	if p.VsMaxDocumentSize == 0 {
		return errorsmod.Wrap(ErrInvalidParams, "vs_max_document_size must be greater than 0")
	}
	return nil
}

var updatable = map[string]paramkeys.Setter[Params]{
	"vs_creation_fee":              func(d *Params, s Params) { d.VsCreationFee = s.VsCreationFee },
	"vid_rotation_max_transition":  func(d *Params, s Params) { d.VidRotationMaxTransition = s.VidRotationMaxTransition },
	"vs_max_published_credentials": func(d *Params, s Params) { d.VsMaxPublishedCredentials = s.VsMaxPublishedCredentials },
	"vs_max_document_size":         func(d *Params, s Params) { d.VsMaxDocumentSize = s.VsMaxDocumentSize },
}

// Update returns p with the parameters of u named in keys [MOD-VS-MSG-4-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
