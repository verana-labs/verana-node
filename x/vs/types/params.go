package types

import (
	"time"

	errorsmod "cosmossdk.io/errors"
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
	if p.VsAccountFeePeriod <= 0 {
		return errorsmod.Wrap(ErrInvalidParams, "vs_account_fee_period must be positive")
	}
	return nil
}
