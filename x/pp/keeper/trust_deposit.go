package keeper

import (
	"fmt"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/pp/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// Trust deposits hold no native denom: a deposit-bound amount is spent to the
// distribution pool, an onboarding deposit after escrow until validation.

func nativeCoins(amount uint64) sdk.Coins {
	return sdk.NewCoins(sdk.NewCoin(types.BondDenom, math.NewIntFromUint64(amount)))
}

// escrowTrustDeposit holds an onboarding deposit in the module escrow, with its fees.
func (ms msgServer) escrowTrustDeposit(ctx sdk.Context, account string, amount uint64) error {
	if amount == 0 {
		return nil
	}
	addr, err := sdk.AccAddressFromBech32(account)
	if err != nil {
		return fmt.Errorf("invalid account address: %w", err)
	}
	if err := ms.bankKeeper.SendCoinsFromAccountToModule(ctx, addr, types.ModuleName, nativeCoins(amount)); err != nil {
		return fmt.Errorf("failed to escrow trust deposit: %w", err)
	}
	return nil
}

// refundTrustDeposit returns an escrowed onboarding deposit.
func (ms msgServer) refundTrustDeposit(ctx sdk.Context, account string, amount uint64) error {
	if amount == 0 {
		return nil
	}
	addr, err := sdk.AccAddressFromBech32(account)
	if err != nil {
		return fmt.Errorf("invalid account address: %w", err)
	}
	if err := ms.bankKeeper.SendCoinsFromModuleToAccount(ctx, types.ModuleName, addr, nativeCoins(amount)); err != nil {
		return fmt.Errorf("failed to refund trust deposit: %w", err)
	}
	return nil
}

// spendEscrowedTrustDeposit routes an escrowed onboarding deposit to the pool.
func (ms msgServer) spendEscrowedTrustDeposit(ctx sdk.Context, amount uint64) error {
	if amount == 0 {
		return nil
	}
	if err := ms.bankKeeper.SendCoinsFromModuleToModule(ctx, types.ModuleName, dstypes.ModuleName, nativeCoins(amount)); err != nil {
		return fmt.Errorf("failed to spend escrowed trust deposit: %w", err)
	}
	return nil
}

// spendTrustDeposit routes the deposit share of corporationID, paid by payer, to
// the pool; it is refused while that corporation is barred.
func (ms msgServer) spendTrustDeposit(ctx sdk.Context, payer sdk.AccAddress, corporationID, amount uint64) error {
	if amount == 0 {
		return nil
	}
	barred, err := ms.trustDeposit.CorporationBarred(ctx, corporationID)
	if err != nil {
		return err
	}
	if barred {
		return errorsmod.Wrapf(tdtypes.ErrBarred, "corporation %d: no trust deposit can be added", corporationID)
	}
	return ms.payPool(ctx, payer, amount)
}

// payPool routes a slash repayment to the pool: a barred corporation can always repay.
func (ms msgServer) payPool(ctx sdk.Context, payer sdk.AccAddress, amount uint64) error {
	if amount == 0 {
		return nil
	}
	if err := ms.bankKeeper.SendCoinsFromAccountToModule(ctx, payer, dstypes.ModuleName, nativeCoins(amount)); err != nil {
		return fmt.Errorf("failed to pay the distribution pool: %w", err)
	}
	return nil
}
