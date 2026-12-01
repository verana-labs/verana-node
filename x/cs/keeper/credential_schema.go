package keeper

import (
	"strconv"
	"strings"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/cs/types"
)

// checkVerifierCredentialSchemas checks that each id names an existing,
// non-archived SERVICE schema whose presentation_mode is PUBLIC.
func (k Keeper) checkVerifierCredentialSchemas(ctx sdk.Context, ids []uint64) error {
	for _, id := range ids {
		r, err := k.CredentialSchema.Get(ctx, id)
		if err != nil {
			return errorsmod.Wrapf(types.ErrInvalidVerifierSchemas, "credential schema %d not found", id)
		}
		if r.Archived {
			return errorsmod.Wrapf(types.ErrInvalidVerifierSchemas, "credential schema %d is archived", id)
		}
		if r.SubjectKind != types.SubjectKind_SUBJECT_KIND_SERVICE || r.PresentationMode != types.PresentationMode_PRESENTATION_MODE_PUBLIC {
			return errorsmod.Wrapf(types.ErrInvalidVerifierSchemas, "credential schema %d is not a SERVICE and PUBLIC schema", id)
		}
	}
	return nil
}

func joinIDs(ids []uint64) string {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = strconv.FormatUint(id, 10)
	}
	return strings.Join(s, ",")
}
