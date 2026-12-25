package types

import (
	"time"

	errorsmod "cosmossdk.io/errors"

	"github.com/verana-labs/verana-node/util/paramkeys"
)

const (
	// placeholders; the governance framework defines both deposits
	DefaultVsRegistrationDeposit    = uint64(0)
	DefaultEcosystemCreationDeposit = uint64(0)
	DefaultVidRotationMaxTransition = 180 * 24 * time.Hour
	DefaultVsAccountFeePeriod       = 24 * time.Hour
)

// NewParams creates a new Params instance.
func NewParams(vsRegistrationDeposit, ecosystemCreationDeposit uint64, vidRotationMaxTransition, vsAccountFeePeriod time.Duration) Params {
	return Params{
		VsRegistrationDeposit:    vsRegistrationDeposit,
		EcosystemCreationDeposit: ecosystemCreationDeposit,
		VidRotationMaxTransition: vidRotationMaxTransition,
		VsAccountFeePeriod:       vsAccountFeePeriod,
	}
}

// DefaultParams returns the GLO defaults.
func DefaultParams() Params {
	return NewParams(
		DefaultVsRegistrationDeposit,
		DefaultEcosystemCreationDeposit,
		DefaultVidRotationMaxTransition,
		DefaultVsAccountFeePeriod,
	)
}

// Validate checks [MOD-VS-MSG-4-2-1]; the deposits are unsigned, so never below 0.
func (p Params) Validate() error {
	if p.VidRotationMaxTransition <= 0 || p.VidRotationMaxTransition%time.Second != 0 {
		return errorsmod.Wrap(ErrInvalidParams, "vid_rotation_max_transition must be a positive whole number of seconds")
	}
	if p.VsAccountFeePeriod <= 0 || p.VsAccountFeePeriod%time.Second != 0 {
		return errorsmod.Wrap(ErrInvalidParams, "vs_account_fee_period must be a positive whole number of seconds")
	}
	return nil
}

var updatable = map[string]paramkeys.Setter[Params]{
	"vs_registration_deposit":     func(d *Params, s Params) { d.VsRegistrationDeposit = s.VsRegistrationDeposit },
	"ecosystem_creation_deposit":  func(d *Params, s Params) { d.EcosystemCreationDeposit = s.EcosystemCreationDeposit },
	"vid_rotation_max_transition": func(d *Params, s Params) { d.VidRotationMaxTransition = s.VidRotationMaxTransition },
	"vs_account_fee_period":       func(d *Params, s Params) { d.VsAccountFeePeriod = s.VsAccountFeePeriod },
}

// Update returns p with the parameters of u named in keys [MOD-VS-MSG-4-3].
func (p Params) Update(u Params, keys []string) (Params, error) {
	return paramkeys.Apply(p, u, keys, updatable, ErrInvalidParams)
}
