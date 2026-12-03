package keeper

import (
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/cs/types"
)

// checkEcosystemOwnership enforces that the corporation resolved by
// AUTHZ-CHECK-5 controls the ecosystem, through its service entry.
func (k Keeper) checkEcosystemOwnership(ctx sdk.Context, ecosystemID, corporationID uint64) error {
	owner, err := k.ecosystemKeeper.EcosystemCorporationID(ctx, ecosystemID)
	if err != nil {
		return errorsmod.Wrapf(err, "ecosystem %d", ecosystemID)
	}
	if owner != corporationID {
		return errorsmod.Wrapf(types.ErrEcosystemNotControlled, "ecosystem %d is controlled by corporation %d, not %d", ecosystemID, owner, corporationID)
	}
	return nil
}
