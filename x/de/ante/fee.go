package ante

import (
	"context"
	"fmt"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/auth/ante"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
)

type AccountKeeper interface {
	GetAccount(ctx context.Context, addr sdk.AccAddress) sdk.AccountI
	GetModuleAddress(moduleName string) sdk.AccAddress
}

type BankKeeper interface {
	SpendableCoin(ctx context.Context, addr sdk.AccAddress, denom string) sdk.Coin
	SendCoinsFromAccountToModule(ctx context.Context, senderAddr sdk.AccAddress, recipientModule string, amt sdk.Coins) error
}

// FeeSponsorKeeper resolves the corporation whose policy_address is the fee granter and its fee-paying sponsor, or nil.
type FeeSponsorKeeper interface {
	FeeCorporation(ctx context.Context, granter sdk.AccAddress) (detypes.CorporationView, bool, error)
	FeeSponsor(ctx context.Context, co detypes.CorporationView) (sdk.AccAddress, error)
}

// TxFeeChecker returns the fee to deduct. In simulation it does the same reads and returns the same fee,
// but rejects nothing, so that simulated gas matches delivery.
type TxFeeChecker func(ctx sdk.Context, tx sdk.FeeTx, simulate bool) (sdk.Coins, error)

// DeductFeeDecorator is the SDK fee decorator with the sponsored-fees rule; it deducts the fee
// returned by its fee checker and routes it to the distribution pool. In simulation a payer that
// cannot pay the fee is not debited, so that simulation rejects no one for lack of funds.
type DeductFeeDecorator struct {
	ak       AccountKeeper
	bk       BankKeeper
	fk       ante.FeegrantKeeper
	sponsors FeeSponsorKeeper
	groups   GroupKeeper
	checkFee TxFeeChecker
}

func NewDeductFeeDecorator(ak AccountKeeper, bk BankKeeper, fk ante.FeegrantKeeper, sponsors FeeSponsorKeeper, groups GroupKeeper, tfc TxFeeChecker) DeductFeeDecorator {
	if tfc == nil {
		panic("the deduct fee decorator needs a fee checker")
	}
	return DeductFeeDecorator{ak: ak, bk: bk, fk: fk, sponsors: sponsors, groups: groups, checkFee: tfc}
}

func (d DeductFeeDecorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (sdk.Context, error) {
	feeTx, ok := tx.(sdk.FeeTx)
	if !ok {
		return ctx, errorsmod.Wrap(sdkerrors.ErrTxDecode, "Tx must be a FeeTx")
	}
	if !simulate && ctx.BlockHeight() > 0 && feeTx.GetGas() == 0 {
		return ctx, errorsmod.Wrap(sdkerrors.ErrInvalidGasLimit, "must provide positive gas")
	}

	fee, err := d.checkFee(ctx, feeTx, simulate)
	if err != nil {
		return ctx, err
	}
	payer, err := d.deductFee(ctx, feeTx, fee, simulate)
	if err != nil {
		return ctx, err
	}
	ctx.EventManager().EmitEvent(sdk.NewEvent(sdk.EventTypeTx,
		sdk.NewAttribute(sdk.AttributeKeyFee, fee.String()),
		sdk.NewAttribute(sdk.AttributeKeyFeePayer, payer.String()),
	))
	return next(ctx, tx, simulate)
}

// deductFee debits fee and returns the account that paid it.
func (d DeductFeeDecorator) deductFee(ctx sdk.Context, feeTx sdk.FeeTx, fee sdk.Coins, simulate bool) (sdk.AccAddress, error) {
	if d.ak.GetModuleAddress(dstypes.ModuleName) == nil {
		return nil, fmt.Errorf("distribution pool module account (%s) has not been set", dstypes.ModuleName)
	}
	payer := sdk.AccAddress(feeTx.FeePayer())
	granter := sdk.AccAddress(feeTx.FeeGranter())
	if granter.Empty() {
		return payer, d.debit(ctx, payer, fee, simulate)
	}
	co, isCorporation, err := d.sponsors.FeeCorporation(ctx, granter)
	if err != nil {
		return nil, err
	}
	// Before any allowance is used.
	if isCorporation {
		if err := d.checkOwnMessages(ctx, granter, co, feeTx.GetMsgs()); err != nil {
			return nil, err
		}
	}
	if !granter.Equals(payer) {
		if err := d.fk.UseGrantedFees(ctx, granter, payer, fee, feeTx.GetMsgs()); err != nil {
			return nil, errorsmod.Wrapf(err, "%s does not allow to pay fees for %s", granter, payer)
		}
	}
	if !isCorporation {
		return granter, d.debit(ctx, granter, fee, simulate)
	}
	sponsor, err := d.sponsors.FeeSponsor(ctx, co)
	if err != nil {
		return nil, err
	}
	if sponsor != nil && d.sponsorPays(ctx, sponsor, granter, fee, feeTx.GetMsgs()) {
		return sponsor, nil
	}
	return granter, d.debit(ctx, granter, fee, simulate)
}

// sponsorPays checks the balance first; a failed step leaves no state change.
func (d DeductFeeDecorator) sponsorPays(ctx sdk.Context, sponsor, corporation sdk.AccAddress, fee sdk.Coins, msgs []sdk.Msg) bool {
	if !detypes.CanSpend(ctx, d.bk, sponsor, fee) {
		return false
	}
	cacheCtx, write := ctx.CacheContext()
	if d.fk.UseGrantedFees(cacheCtx, sponsor, corporation, fee, msgs) != nil || d.debit(cacheCtx, sponsor, fee, false) != nil {
		return false
	}
	write()
	return true
}

func (d DeductFeeDecorator) debit(ctx sdk.Context, addr sdk.AccAddress, fee sdk.Coins, simulate bool) error {
	if d.ak.GetAccount(ctx, addr) == nil {
		return sdkerrors.ErrUnknownAddress.Wrapf("fee payer address: %s does not exist", addr)
	}
	if fee.IsZero() {
		return nil
	}
	if !fee.IsValid() {
		return errorsmod.Wrapf(sdkerrors.ErrInsufficientFee, "invalid fee amount: %s", fee)
	}
	if simulate {
		// a failed debit is charged the gas of its attempt only
		cacheCtx, write := ctx.CacheContext()
		if d.bk.SendCoinsFromAccountToModule(cacheCtx, addr, dstypes.ModuleName, fee) == nil {
			write()
		}
		return nil
	}
	if err := d.bk.SendCoinsFromAccountToModule(ctx, addr, dstypes.ModuleName, fee); err != nil {
		return errorsmod.Wrap(sdkerrors.ErrInsufficientFunds, err.Error())
	}
	return nil
}
