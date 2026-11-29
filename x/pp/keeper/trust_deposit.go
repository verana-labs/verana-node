package keeper

import (
	"fmt"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/pp/types"
)

// spendTrustDeposit routes a deposit-bound amount paid by account to the
// distribution pool: trust deposits hold no native denom and are never refunded.
func (ms msgServer) spendTrustDeposit(ctx sdk.Context, account string, amount uint64) error {
	addr, err := sdk.AccAddressFromBech32(account)
	if err != nil {
		return fmt.Errorf("invalid account address: %w", err)
	}
	return ms.spendTrustDepositFrom(ctx, addr, amount)
}

func (ms msgServer) spendTrustDepositFrom(ctx sdk.Context, payer sdk.AccAddress, amount uint64) error {
	if amount == 0 {
		return nil
	}
	coins := sdk.NewCoins(sdk.NewCoin(types.BondDenom, math.NewIntFromUint64(amount)))
	if err := ms.bankKeeper.SendCoinsFromAccountToModule(ctx, payer, dstypes.ModuleName, coins); err != nil {
		return fmt.Errorf("failed to spend trust deposit: %w", err)
	}
	return nil
}
