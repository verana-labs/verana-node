package types

import (
	errorsmod "cosmossdk.io/errors"

	"github.com/verana-labs/verana-node/util/validation"
)

// ValidateVid checks that vid is a DID of at most MaxVidLength characters, in
// the spelling the spec asks for, and not a DID URL.
func ValidateVid(vid string) error {
	if vid == "" {
		return errorsmod.Wrap(ErrInvalidVid, "vid is required")
	}
	if len(vid) > MaxVidLength {
		return errorsmod.Wrapf(ErrInvalidVid, "vid exceeds %d characters", MaxVidLength)
	}
	if !validation.IsValidDID(vid) {
		return errorsmod.Wrapf(ErrInvalidVid, "%q is not a DID", vid)
	}
	return nil
}
