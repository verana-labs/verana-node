package types

// DONTCOVER

import (
	sdkerrors "cosmossdk.io/errors"
)

// x/cs module sentinel errors
var (
	ErrInvalidSigner            = sdkerrors.Register(ModuleName, 1100, "expected council account as only signer for proposal message")
	ErrCredentialSchemaNotFound = sdkerrors.Register(ModuleName, 1102, "credential schema not found")
	ErrInvalidJSONSchema        = sdkerrors.Register(ModuleName, 1103, "invalid JSON schema")
	ErrInvalidParams            = sdkerrors.Register(ModuleName, 1104, "invalid parameters")
	ErrInvalidValidityPeriod    = sdkerrors.Register(ModuleName, 1105, "invalid validity period")
	ErrInvalidVerifierSchemas   = sdkerrors.Register(ModuleName, 1106, "invalid verifier credential schemas")
	ErrEcosystemNotControlled   = sdkerrors.Register(ModuleName, 1107, "corporation does not control the ecosystem")
	ErrArchiveState             = sdkerrors.Register(ModuleName, 1108, "credential schema already in the target archive state")
	ErrRootAccreditations       = sdkerrors.Register(ModuleName, 1109, "root accreditation list out of step")
	ErrIDCounterExhausted       = sdkerrors.Register(ModuleName, 1110, "id counter is exhausted")
)
