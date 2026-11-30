package types

import "cosmossdk.io/errors"

// x/ac module sentinel errors.
var (
	ErrInvalidSigner         = errors.Register(ModuleName, 1100, "expected council account as only signer for proposal message")
	ErrInvalidParams         = errors.Register(ModuleName, 1101, "invalid parameters")
	ErrAccreditationNotFound = errors.Register(ModuleName, 1102, "accreditation not found")
	ErrInvalidAccreditation  = errors.Register(ModuleName, 1103, "invalid accreditation")

	ErrInvalidOnboarding     = errors.Register(ModuleName, 1110, "invalid onboarding request")
	ErrRoleMode              = errors.Register(ModuleName, 1111, "role not allowed by the schema's onboarding mode under this validator")
	ErrOnboardingOverlap     = errors.Register(ModuleName, 1112, "onboarding process overlaps another entry of the participation")
	ErrBarred                = errors.Register(ModuleName, 1113, "corporation or participation is barred")
	ErrNotOwner              = errors.Register(ModuleName, 1114, "not owned by the corporation")
	ErrOnboardingState       = errors.Register(ModuleName, 1115, "wrong onboarding state")
	ErrInvalidEffectiveUntil = errors.Register(ModuleName, 1116, "invalid effective_until")

	ErrInvalidSlash           = errors.Register(ModuleName, 1170, "invalid participation slash")
	ErrNotAuthorized          = errors.Register(ModuleName, 1171, "not authorized")
	ErrAccreditationNotActive = errors.Register(ModuleName, 1173, "accreditation not active")
)
