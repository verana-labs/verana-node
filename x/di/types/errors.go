package types

// DONTCOVER

import (
	"cosmossdk.io/errors"
)

// x/di module sentinel errors
var (
	ErrInvalidDigest               = errors.Register(ModuleName, 1101, "digest must be 48 or 64 bytes")
	ErrDigestNotFound              = errors.Register(ModuleName, 1102, "digest not found")
	ErrDigestExpired               = errors.Register(ModuleName, 1103, "digest has expired")
	ErrInvalidExpires              = errors.Register(ModuleName, 1104, "invalid expires")
	ErrNotEntryOwner               = errors.Register(ModuleName, 1105, "verifiable service entry is not owned by the corporation")
	ErrRevokeNotAuthorized         = errors.Register(ModuleName, 1106, "corporation may not revoke the digest")
	ErrNotInAuthoritySet           = errors.Register(ModuleName, 1107, "accreditation is not in the digest's authority set")
	ErrAccreditationKeeperNotWired = errors.Register(ModuleName, 1108, "accreditation keeper not wired")
	ErrInvalidRequest              = errors.Register(ModuleName, 1109, "invalid request")
	ErrInvalidSigner               = errors.Register(ModuleName, 1110, "expected council account as only signer for proposal message")
	ErrInvalidParams               = errors.Register(ModuleName, 1111, "invalid parameters")
)
