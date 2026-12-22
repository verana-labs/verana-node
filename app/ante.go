package app

import (
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/auth/ante"

	deante "github.com/verana-labs/verana-node/x/de/ante"
)

// newAnteHandler is the SDK default chain with the VPR fee checker and the
// sponsored-fees decorator in place of the SDK fee decorator.
func (app *App) newAnteHandler() sdk.AnteHandler {
	return sdk.ChainAnteDecorators(
		ante.NewSetUpContextDecorator(),
		ante.NewExtensionOptionsDecorator(nil),
		ante.NewValidateBasicDecorator(),
		txTimeoutDecorator{lastHeight: app.LastBlockHeight},
		ante.NewValidateMemoDecorator(app.AccountKeeper),
		ante.NewConsumeGasForTxSizeDecorator(app.AccountKeeper),
		deante.NewDeductFeeDecorator(app.AccountKeeper, app.BankKeeper, app.FeeGrantKeeper, app.DeKeeper, app.GroupKeeper, app.TrustdepositKeeper.CheckTxFee),
		ante.NewSetPubKeyDecorator(app.AccountKeeper),
		ante.NewValidateSigCountDecorator(app.AccountKeeper),
		ante.NewSigGasConsumeDecorator(app.AccountKeeper, ante.DefaultSigVerificationGasConsumer),
		ante.NewSigVerificationDecorator(app.AccountKeeper, app.txConfig.SignModeHandler()),
		ante.NewIncrementSequenceDecorator(app.AccountKeeper),
	)
}

// txTimeoutDecorator is the SDK TxTimeoutHeightDecorator as fixed in v0.53.9 and v0.55.2: CheckTx
// also refuses a timeout equal to the check state's height or time, which the next block has passed,
// unless no block has been committed yet.
type txTimeoutDecorator struct {
	lastHeight func() int64
}

func (d txTimeoutDecorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (sdk.Context, error) {
	timeoutTx, ok := tx.(ante.TxWithTimeoutHeight)
	if !ok {
		return ctx, errorsmod.Wrap(sdkerrors.ErrTxDecode, "expected tx to implement TxWithTimeoutHeight")
	}

	refuseEqual := ctx.IsCheckTx() && d.lastHeight() >= ctx.BlockHeight()
	timeoutHeight := timeoutTx.GetTimeoutHeight()
	blockHeight := uint64(ctx.BlockHeight())
	if timeoutHeight > 0 && (blockHeight > timeoutHeight || (refuseEqual && blockHeight == timeoutHeight)) {
		return ctx, errorsmod.Wrapf(
			sdkerrors.ErrTxTimeoutHeight, "block height: %d, timeout height: %d", ctx.BlockHeight(), timeoutHeight,
		)
	}

	timeoutTimestamp := timeoutTx.GetTimeoutTimeStamp()
	blockTime := ctx.BlockHeader().Time
	if !timeoutTimestamp.IsZero() && timeoutTimestamp.Unix() != 0 &&
		(timeoutTimestamp.Before(blockTime) || (refuseEqual && timeoutTimestamp.Equal(blockTime))) {
		return ctx, errorsmod.Wrapf(
			sdkerrors.ErrTxTimeout, "block time: %s, timeout timestamp: %s", blockTime, timeoutTimestamp.String(),
		)
	}

	return next(ctx, tx, simulate)
}
