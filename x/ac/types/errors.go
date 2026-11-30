package types

import "cosmossdk.io/errors"

// x/ac module sentinel errors.
var (
	ErrInvalidSigner         = errors.Register(ModuleName, 1100, "expected council account as only signer for proposal message")
	ErrInvalidParams         = errors.Register(ModuleName, 1101, "invalid parameters")
	ErrAccreditationNotFound = errors.Register(ModuleName, 1102, "accreditation not found")

	ErrNotEcosystemController = errors.Register(ModuleName, 1141, "corporation does not control the ecosystem of the schema")
	ErrInvalidWindow          = errors.Register(ModuleName, 1142, "invalid effective window")
	ErrOverlap                = errors.Register(ModuleName, 1143, "effective window overlaps another entry")
	ErrTooManyEntries         = errors.Register(ModuleName, 1144, "too many current entries")
	ErrNotValidated           = errors.Register(ModuleName, 1145, "accreditation entry is not validated")
	ErrBarred                 = errors.Register(ModuleName, 1146, "barred")
	ErrServiceNotOwned        = errors.Register(ModuleName, 1147, "verifiable service entry is not owned by the corporation")
	ErrInvalidValidator       = errors.Register(ModuleName, 1148, "invalid validator accreditation")
	ErrSelfCreationNotAllowed = errors.Register(ModuleName, 1149, "the schema does not allow self-creation for this role")
	ErrNoGoverningRoot        = errors.Register(ModuleName, 1150, "no root accreditation governs the entry")
	ErrInvalidSlash           = errors.Register(ModuleName, 1170, "invalid participation slash")
	ErrNotAuthorized          = errors.Register(ModuleName, 1171, "not authorized")
	ErrOpenNetworkDebt        = errors.Register(ModuleName, 1172, "corporation has an open network debt")
	ErrAccreditationNotActive = errors.Register(ModuleName, 1173, "accreditation not active")
)
