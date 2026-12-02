package app

import (
	"bytes"
	"errors"
	"fmt"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"

	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// assertGenesisVerifiableServices checks what x/vs cannot see at its genesis:
// every entry's owner exists, and no vs_account is its owner's policy_address.
func (app *App) assertGenesisVerifiableServices(ctx sdk.Context) error {
	return app.VsKeeper.VerifiableServices.Walk(ctx, nil, func(id uint64, r vstypes.VerifiableServiceRecord) (bool, error) {
		co, err := app.CoKeeper.Corporation.Get(ctx, r.CorporationId)
		if errors.Is(err, collections.ErrNotFound) {
			return true, fmt.Errorf("verifiable service %d: corporation %d does not exist", id, r.CorporationId)
		}
		if err != nil {
			return true, err
		}
		if len(r.VsAccount) == 0 {
			return false, nil
		}
		policy, err := app.AccountKeeper.AddressCodec().StringToBytes(co.PolicyAddress)
		if err != nil {
			return true, err
		}
		if bytes.Equal(policy, r.VsAccount) {
			return true, fmt.Errorf("verifiable service %d: vs_account is the policy_address of corporation %d", id, r.CorporationId)
		}
		return false, nil
	})
}
