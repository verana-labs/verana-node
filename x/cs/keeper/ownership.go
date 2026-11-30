package keeper

import (
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// checkEcosystemOwnership enforces that the corporation resolved by
// AUTHZ-CHECK-5 controls the ecosystem, through its service entry.
func (k Keeper) checkEcosystemOwnership(ctx sdk.Context, ecosystemID, corporationID uint64) error {
	owner, err := k.ecosystemKeeper.EcosystemCorporationID(ctx, ecosystemID)
	if err != nil {
		return fmt.Errorf("ecosystem %d not found: %w", ecosystemID, err)
	}
	if owner != corporationID {
		return fmt.Errorf("corporation %d does not control ecosystem %d", corporationID, ecosystemID)
	}
	return nil
}
