package types

// DONTCOVER

import (
	"cosmossdk.io/errors"
)

// x/td module sentinel errors
var (
	ErrInvalidSigner                     = errors.Register(ModuleName, 1100, "expected council account as only signer for proposal message")
	ErrInvalidAmount                     = errors.Register(ModuleName, 1103, "invalid amount")
	ErrTrustDepositNotFound              = errors.Register(ModuleName, 1104, "trust deposit not found")
	ErrInsufficientTrustDeposit          = errors.Register(ModuleName, 1105, "insufficient trust deposit")
	ErrInvalidParams                     = errors.Register(ModuleName, 1107, "invalid parameters")
	ErrImmutableParam                    = errors.Register(ModuleName, 1108, "immutable parameter cannot be changed")
	ErrBarred                            = errors.Register(ModuleName, 1109, "barred")
	ErrEcosystemBarred                   = errors.Register(ModuleName, 1110, "corporation has barred participations in the ecosystem")
	ErrNoDebt                            = errors.Register(ModuleName, 1111, "no unrepaid slash")
	ErrParticipationTrustDepositNotFound = errors.Register(ModuleName, 1112, "participation trust deposit not found")
	ErrVerifiableServiceNotFound         = errors.Register(ModuleName, 1113, "verifiable service not found")
	ErrCorporationNotFound               = errors.Register(ModuleName, 1114, "corporation not found")
	ErrNoChange                          = errors.Register(ModuleName, 1115, "nothing to change")
	ErrParticipationOfAnotherCorporation = errors.Register(ModuleName, 1116, "participation belongs to another corporation")
	ErrOpenNetworkDebt                   = errors.Register(ModuleName, 1117, "open network debt")
	ErrInvalidParticipation              = errors.Register(ModuleName, 1118, "invalid participation")
	ErrInvalidAccreditationID            = errors.Register(ModuleName, 1119, "invalid accreditation id")
)
