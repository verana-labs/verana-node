package types

import (
	errorsmod "cosmossdk.io/errors"

	"github.com/verana-labs/verana-node/util/validation"
)

// ValidateVid checks that vid is an RFC 3986 URI of at most MaxVidLength characters.
func ValidateVid(vid string) error {
	if vid == "" {
		return errorsmod.Wrap(ErrInvalidVid, "vid is required")
	}
	if len(vid) > MaxVidLength {
		return errorsmod.Wrapf(ErrInvalidVid, "vid exceeds %d characters", MaxVidLength)
	}
	if !validation.IsURI(vid) {
		return errorsmod.Wrapf(ErrInvalidVid, "%q is not an RFC 3986 URI", vid)
	}
	return nil
}
