package keeper

import (
	"context"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"github.com/verana-labs/verana-node/x/ds/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

var poolAddress = authtypes.NewModuleAddress(types.ModuleName)

// PoolSendRestriction refuses any other denom than the native denom sent to the
// distribution pool, which pays out and burns the native denom only. ErrUnauthorized
// makes x/protocolpool remove a continuous fund to the pool, for good and with no event,
// rather than fail the block.
func PoolSendRestriction(_ context.Context, _, to sdk.AccAddress, amt sdk.Coins) (sdk.AccAddress, error) {
	if !to.Equals(poolAddress) {
		return to, nil
	}
	for _, c := range amt {
		if c.Denom != tdtypes.BondDenom {
			return to, errorsmod.Wrapf(sdkerrors.ErrUnauthorized, "the distribution pool accepts %s only: %s", tdtypes.BondDenom, amt)
		}
	}
	return to, nil
}
