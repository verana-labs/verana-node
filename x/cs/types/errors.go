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
)
