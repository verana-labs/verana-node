package keeper

import (
	"errors"
	"time"

	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/verana-labs/verana-node/util/events"
	"github.com/verana-labs/verana-node/x/poa/types"
)

func (k Keeper) addValidator(ctx sdk.Context, msg *types.MsgAddValidator) error {
	accAddr, err := k.addressCodec.StringToBytes(msg.ValidatorAddress)
	if err != nil {
		return err
	}
	valAddr := sdk.ValAddress(accAddr)

	member, err := k.IsCouncilMember(ctx, msg.ValidatorAddress)
	if err != nil {
		return err
	}
	if !member {
		return errorsmod.Wrap(types.ErrNotCouncilMember, msg.ValidatorAddress)
	}

	params, err := k.staking.GetParams(ctx)
	if err != nil {
		return err
	}
	seated, err := k.seatedValidators(ctx)
	if err != nil {
		return err
	}
	if uint32(seated) >= params.MaxValidators {
		return types.ErrMaxValidatorsReached
	}

	validator, err := k.staking.GetValidator(ctx, valAddr)
	switch {
	case err == nil && !validator.Tokens.IsZero():
		return types.ErrAddressHasBondedTokens
	case err != nil && !errors.Is(err, stakingtypes.ErrNoValidatorFound):
		return err
	}
	kept := err == nil

	delegations, err := k.staking.GetAllDelegatorDelegations(ctx, accAddr)
	if err != nil {
		return err
	}
	for _, d := range delegations {
		if d.Shares.IsPositive() {
			return types.ErrAddressHasDelegations
		}
	}
	bond := types.ValidatorBond(params.BondDenom)
	if msg.Pubkey == nil {
		return errorsmod.Wrap(sdkerrors.ErrInvalidType, "pubkey is required")
	}
	pubKey, ok := msg.Pubkey.GetCachedValue().(cryptotypes.PubKey)
	if !ok {
		return errorsmod.Wrap(sdkerrors.ErrInvalidType, "pubkey must be a cryptotypes.PubKey")
	}
	// x/evidence ignores a tombstoned key, so its next double sign would go unpunished
	if k.slashing.IsTombstoned(ctx, sdk.ConsAddress(pubKey.Address())) {
		advice := "the consensus key is tombstoned, use a new key"
		if kept {
			advice += ", accepted once the record is deleted"
		}
		return errorsmod.Wrap(sdkerrors.ErrInvalidPubKey, advice)
	}
	valStr, err := k.staking.ValidatorAddressCodec().BytesToString(valAddr)
	if err != nil {
		return err
	}
	description := stakingtypes.NewDescription(msg.Description.Moniker, msg.Description.Identity, msg.Description.Website, msg.Description.SecurityContact, msg.Description.Details)
	if kept {
		if err := k.rebond(ctx, validator, pubKey, description, accAddr, bond); err != nil {
			return err
		}
		return k.emitAddValidator(ctx, msg, bond)
	}
	createMsg, err := stakingtypes.NewMsgCreateValidator(
		valStr, pubKey, bond, description,
		stakingtypes.NewCommissionRates(sdkmath.LegacyZeroDec(), sdkmath.LegacyZeroDec(), sdkmath.LegacyZeroDec()),
		sdkmath.OneInt(),
	)
	if err != nil {
		return err
	}
	if err := createMsg.Validate(k.staking.ValidatorAddressCodec()); err != nil {
		return err
	}
	handler := k.router.Handler(createMsg)
	if handler == nil {
		return errorsmod.Wrap(sdkerrors.ErrUnknownRequest, "no handler for MsgCreateValidator")
	}

	// the operator's own balance funds the bond
	res, err := handler(ctx, createMsg)
	if err != nil {
		return err
	}
	ctx.EventManager().EmitEvents(res.GetEvents())

	return k.emitAddValidator(ctx, msg, bond)
}

func (k Keeper) emitAddValidator(ctx sdk.Context, msg *types.MsgAddValidator, bond sdk.Coin) error {
	return events.EmitWithMsg(ctx, sdk.NewEvent(types.EventTypeAddValidator,
		sdk.NewAttribute(types.AttributeKeyValidator, msg.ValidatorAddress),
		sdk.NewAttribute(types.AttributeKeyTokens, bond.Amount.String()),
	), false, k.cdc, msg)
}

// rebond bonds a removed validator's kept record again; only its own consensus key can come back.
func (k Keeper) rebond(ctx sdk.Context, kept stakingtypes.Validator, pubKey cryptotypes.PubKey, description stakingtypes.Description, accAddr sdk.AccAddress, bond sdk.Coin) error {
	keptKey, err := kept.ConsPubKey()
	if err != nil {
		return err
	}
	if !keptKey.Equals(pubKey) {
		unbonding := "its unbonding completes"
		if kept.IsUnbonding() {
			unbonding += " at " + kept.UnbondingTime.UTC().Format(time.RFC3339)
		}
		advice := "with its own consensus key, or with a new key"
		if k.slashing.IsTombstoned(ctx, sdk.ConsAddress(keptKey.Address())) {
			advice = "with a new key"
		}
		return errorsmod.Wrapf(types.ErrValidatorRecordKept, "%s: re-seat it %s once its record is deleted, after both %s and its evidence hold is released", kept.OperatorAddress, advice, unbonding)
	}
	accStr, err := k.addressCodec.BytesToString(accAddr)
	if err != nil {
		return err
	}
	msgs := []sdk.Msg{
		stakingtypes.NewMsgEditValidator(kept.OperatorAddress, description, nil, nil),
		stakingtypes.NewMsgDelegate(accStr, kept.OperatorAddress, bond),
	}
	if kept.Jailed {
		msgs = append(msgs, &slashingtypes.MsgUnjail{ValidatorAddr: kept.OperatorAddress})
	}
	for _, m := range msgs {
		handler := k.router.Handler(m)
		if handler == nil {
			return errorsmod.Wrapf(sdkerrors.ErrUnknownRequest, "no handler for %s", sdk.MsgTypeURL(m))
		}
		res, err := handler(ctx, m)
		if errors.Is(err, slashingtypes.ErrValidatorJailed) {
			return errorsmod.Wrapf(err, "%s: wait for the jail to end", kept.OperatorAddress)
		}
		if err != nil {
			return err
		}
		ctx.EventManager().EmitEvents(res.GetEvents())
	}
	// the record holds shares again, so staking no longer deletes it
	return k.release(ctx, sdk.ValAddress(accAddr))
}
