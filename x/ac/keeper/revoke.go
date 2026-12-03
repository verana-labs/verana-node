package keeper

import (
	"time"

	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// revokeAccreditation deletes entry id as [MOD-AC-MSG-9-3] does, with its
// references, and sends the escrow of a pending renewal back to its funding
// account. It returns the revocation event for the caller to complete and emit.
func (k Keeper) revokeAccreditation(ctx sdk.Context, id uint64, now time.Time) (*events.Event, error) {
	r, err := k.DeleteAccreditation(ctx, id)
	if err != nil {
		return nil, err
	}
	ev := events.New(types.ModuleName, types.EventTypeRevokeAccreditation).
		Uint(events.AttrAccreditationID, id).
		Uint(events.AttrSchemaID, r.SchemaId).
		Enum(events.AttrRole, r.Role).
		Uint(events.AttrVsID, r.VsId).
		Time(events.AttrNow, now)
	if r.OnboardingState == types.OnboardingState_PENDING {
		fees, deposit, err := k.refundOnboardingEscrow(ctx, &r)
		if err != nil {
			return nil, err
		}
		ev.Str(types.AttributeKeyOnboardingFees, fees.String()).Str(types.AttributeKeyOnboardingDeposit, deposit.String())
	}
	return ev, nil
}

// refundOnboardingEscrow sends the escrowed fees, in the schema's fee denom,
// and the escrowed deposit, in native denom, back to the funding account.
func (k Keeper) refundOnboardingEscrow(ctx sdk.Context, r *types.AccreditationRecord) (fees, deposit sdk.Coin, err error) {
	cs, err := k.cs.GetCredentialSchemaById(ctx, r.SchemaId)
	if err != nil {
		return fees, deposit, err
	}
	fees = sdk.NewCoin(feeDenom(&cs), sdkmath.NewIntFromUint64(r.OnboardingFees))
	deposit = sdk.NewCoin(tdtypes.BondDenom, sdkmath.NewIntFromUint64(r.OnboardingDeposit))
	if refund := sdk.NewCoins(fees).Add(deposit); !refund.IsZero() {
		if len(r.OnboardingFundingAccount) == 0 {
			return fees, deposit, errorsmod.Wrapf(types.ErrInvalidAccreditation, "an escrow of %s has no funding account to return to", refund)
		}
		if err := k.bank.SendCoinsFromModuleToAccount(ctx, types.ModuleName, r.OnboardingFundingAccount, refund); err != nil {
			return fees, deposit, err
		}
	}
	return fees, deposit, nil
}
