package types

import "cosmossdk.io/errors"

// x/ac module sentinel errors.
var (
	ErrInvalidSigner         = errors.Register(ModuleName, 1100, "expected council account as only signer for proposal message")
	ErrInvalidParams         = errors.Register(ModuleName, 1101, "invalid parameters")
	ErrAccreditationNotFound = errors.Register(ModuleName, 1102, "accreditation not found")
	ErrInvalidAccreditation  = errors.Register(ModuleName, 1103, "invalid accreditation")

	ErrNotEcosystemController = errors.Register(ModuleName, 1141, "corporation does not control the ecosystem of the schema")
	ErrInvalidSlash           = errors.Register(ModuleName, 1170, "invalid participation slash")
	ErrNotAuthorized          = errors.Register(ModuleName, 1171, "not authorized")
	ErrAccreditationNotActive = errors.Register(ModuleName, 1172, "accreditation not active")
)
