package types

import "regexp"

var (
	vprIDForm       = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	chainIDEndingRe = regexp.MustCompile(`-[1-9][0-9]*$`)
)

// ValidateVprID checks the form of a vpr_id: lower-case letters, digits and hyphens, starting with a letter, at most
// 32 characters.
func ValidateVprID(id string) error {
	if !vprIDForm.MatchString(id) {
		return ErrInvalidVprID.Wrapf("%q", id)
	}
	return nil
}

// VprIDFromChainID returns the chain id with its trailing -<n> removed, <n> a positive integer without leading zero.
func VprIDFromChainID(chainID string) (string, error) {
	id := chainIDEndingRe.ReplaceAllString(chainID, "")
	if err := ValidateVprID(id); err != nil {
		return "", ErrInvalidVprID.Wrapf("chain id %q does not give a vpr_id", chainID)
	}
	return id, nil
}
