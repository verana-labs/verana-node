package types

// DONTCOVER

import (
	"cosmossdk.io/errors"
)

// x/vs module sentinel errors
var (
	ErrInvalidSigner             = errors.Register(ModuleName, 1100, "expected council account as only signer for proposal message")
	ErrInvalidParams             = errors.Register(ModuleName, 1101, "invalid parameters")
	ErrInvalidVid                = errors.Register(ModuleName, 1102, "invalid vid")
	ErrVidTaken                  = errors.Register(ModuleName, 1103, "vid is the current vid of another entry")
	ErrVerifiableServiceNotFound = errors.Register(ModuleName, 1104, "verifiable service not found")
	ErrNotOwner                  = errors.Register(ModuleName, 1105, "verifiable service is owned by another corporation")
	ErrInvalidVsAccount          = errors.Register(ModuleName, 1106, "invalid vs_account")
	ErrInvalidTransition         = errors.Register(ModuleName, 1107, "invalid transition")
	ErrInvalidRequest            = errors.Register(ModuleName, 1108, "invalid request")
	ErrExchangeRateNotUsable     = errors.Register(ModuleName, 1109, "genesis exchange rate is disabled or expired")
	ErrInvalidVerifiableService  = errors.Register(ModuleName, 1110, "invalid verifiable service")
)
