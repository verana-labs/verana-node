package keeper

import (
	"fmt"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"

	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// [MOD-PP-MSG-1-2-5] / [MOD-PP-MSG-2-2-4] / [MOD-PP-MSG-14-2-5] unrepaid slash
// checks: a corporation with an unrepaid ecosystem slash in ecosystemId, or a
// barred trust deposit (network debt or exclusion), cannot obtain a new Participant.
// The amount comparison (not repaid == nil) stays correct after a repay and a
// second slash.
func (ms msgServer) checkUnrepaidSlash(ctx sdk.Context, corporationId uint64, ecosystemId uint64) error {
	var blockedID uint64
	var found bool
	rng := collections.NewPrefixedTripleRange[uint64, uint64, uint64](corporationId)
	err := ms.UnrepaidSlashByCorp.Walk(ctx, rng, func(key collections.Triple[uint64, uint64, uint64]) (bool, error) {
		cs, err := ms.credentialSchemaKeeper.GetCredentialSchemaById(ctx, key.K2())
		if err != nil {
			return true, fmt.Errorf("credential schema not found for participant %d: %w", key.K3(), err)
		}
		if cs.EcosystemId != ecosystemId {
			return false, nil
		}
		found = true
		blockedID = key.K3()
		return true, nil
	})
	if err != nil {
		return err
	}
	if found {
		return fmt.Errorf("corporation has an unrepaid slash on participant %d in this ecosystem: repay it via RepayParticipantSlashedTrustDeposit first", blockedID)
	}
	barred, err := ms.trustDeposit.CorporationBarred(ctx, corporationId)
	if err != nil {
		return err
	}
	if barred {
		return errorsmod.Wrap(tdtypes.ErrBarred, "corporation has an unrepaid network slash or a network exclusion")
	}
	return nil
}
