package keeper

import (
	"time"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/ac/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

// revokeAccreditation deletes entry id as [MOD-AC-MSG-9-3] does: the escrow of a
// pending renewal goes back to its funding account, then the entry is deleted
// with its references, and the revocation event is emitted.
func (k Keeper) revokeAccreditation(ctx sdk.Context, id uint64, now time.Time) error {
	ev, err := k.revokeAccreditationEvent(ctx, id, now)
	if err != nil {
		return err
	}
	ev.Emit(ctx)
	return nil
}

// revokeAccreditationEvent is revokeAccreditation leaving the event to the caller.
func (k Keeper) revokeAccreditationEvent(ctx sdk.Context, id uint64, now time.Time) (*events.Event, error) {
	r, err := k.GetAccreditation(ctx, id)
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
		ev.Coins(types.AttributeKeyOnboardingFees, fees).Coins(types.AttributeKeyOnboardingDeposit, deposit)
	}
	if err := k.DeleteAccreditation(ctx, id); err != nil {
		return nil, err
	}
	return ev, nil
}

// refundOnboardingEscrow sends the escrowed fees, in the schema's pricing denom,
// and the escrowed deposit, in native denom, back to the funding account.
func (k Keeper) refundOnboardingEscrow(ctx sdk.Context, r *types.AccreditationRecord) (fees, deposit sdk.Coins, err error) {
	denom := tdtypes.BondDenom
	if r.OnboardingFees > 0 {
		cs, err := k.cs.GetCredentialSchemaById(ctx, r.SchemaId)
		if err != nil {
			return nil, nil, err
		}
		if cs.PricingAssetType == cstypes.PricingAssetType_COIN {
			denom = cs.PricingAsset
		}
	}
	fees = sdk.NewCoins(sdk.NewCoin(denom, sdkmath.NewIntFromUint64(r.OnboardingFees)))
	deposit = sdk.NewCoins(sdk.NewCoin(tdtypes.BondDenom, sdkmath.NewIntFromUint64(r.OnboardingDeposit)))
	if refund := fees.Add(deposit...); !refund.IsZero() {
		if err := k.bank.SendCoinsFromModuleToAccount(ctx, types.ModuleName, r.OnboardingFundingAccount, refund); err != nil {
			return nil, nil, err
		}
	}
	return fees, deposit, nil
}
