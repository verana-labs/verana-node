package types

import "cosmossdk.io/errors"

// x/ac module sentinel errors.
var (
	ErrInvalidSigner         = errors.Register(ModuleName, 1100, "expected council account as only signer for proposal message")
	ErrInvalidParams         = errors.Register(ModuleName, 1101, "invalid parameters")
	ErrAccreditationNotFound = errors.Register(ModuleName, 1102, "accreditation not found")

	ErrInvalidOnboarding     = errors.Register(ModuleName, 1110, "invalid onboarding request")
	ErrValidatorNotActive    = errors.Register(ModuleName, 1111, "validator accreditation is not active")
	ErrRoleMode              = errors.Register(ModuleName, 1112, "role not allowed by the schema's onboarding mode under this validator")
	ErrOnboardingOverlap     = errors.Register(ModuleName, 1113, "onboarding process overlaps another entry of the participation")
	ErrBarred                = errors.Register(ModuleName, 1114, "corporation or participation is barred")
	ErrNotOwner              = errors.Register(ModuleName, 1115, "not owned by the corporation")
	ErrOnboardingState       = errors.Register(ModuleName, 1116, "wrong onboarding state")
	ErrInvalidEffectiveUntil = errors.Register(ModuleName, 1117, "invalid effective_until")

	ErrInvalidSlash           = errors.Register(ModuleName, 1170, "invalid participation slash")
	ErrNotAuthorized          = errors.Register(ModuleName, 1171, "not authorized")
	ErrOpenNetworkDebt        = errors.Register(ModuleName, 1172, "corporation has an open network debt")
	ErrAccreditationNotActive = errors.Register(ModuleName, 1173, "accreditation not active")
)
