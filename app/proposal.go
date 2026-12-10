package app

import (
	"fmt"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/log/v2"
	abci "github.com/cometbft/cometbft/abci/types"
	cmttypes "github.com/cometbft/cometbft/types"
	"github.com/cosmos/cosmos-sdk/baseapp"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/mempool"
)

// proposalReplayBudget bounds the time a proposer spends replaying candidates; the rest wait.
const proposalReplayBudget = time.Second

// proposalClock reads the time the budget is measured in.
var proposalClock = time.Now

// newPrepareProposalHandler executes the candidate transactions in order on a branch of the block
// state, as FinalizeBlock would, and leaves out those whose ante handler fails, which FinalizeBlock
// would include with no fee deducted. It keeps the default limits and falls back to the default
// handler on any error or panic, and at an upgrade height.
func (app *App) newPrepareProposalHandler() sdk.PrepareProposalHandler {
	fallback := baseapp.NewDefaultProposalHandler(app.Mempool(), app.BaseApp).PrepareProposalHandler()
	return func(ctx sdk.Context, req *abci.RequestPrepareProposal) (*abci.ResponsePrepareProposal, error) {
		txs, err := app.selectPayingTxs(ctx, req)
		if err != nil {
			ctx.Logger().Error("prepare proposal: default selection", "height", req.Height, "err", err)
			return fallback(ctx, req)
		}
		return &abci.ResponsePrepareProposal{Txs: txs}, nil
	}
}

// selectPayingTxs walks the candidates as the default handler does and keeps each one that fits
// the block and pays its fee after the transactions kept before it.
func (app *App) selectPayingTxs(ctx sdk.Context, req *abci.RequestPrepareProposal) (_ [][]byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	// the replay would run before the upgrade's migrations
	if plan, err := app.UpgradeKeeper.GetUpgradePlan(ctx); err == nil && plan.ShouldExecute(req.Height) {
		return nil, fmt.Errorf("upgrade %q due", plan.Name)
	}

	maxBytes := uint64(req.MaxTxBytes)
	var maxGas uint64
	if b := ctx.ConsensusParams().Block; b != nil && b.MaxGas > 0 {
		maxGas = uint64(b.MaxGas)
	}
	blockCtx, _ := ctx.CacheContext()
	blockCtx = blockCtx.WithExecMode(sdk.ExecModeFinalize).WithLogger(log.NewNopLogger())
	start := proposalClock()

	var (
		selected             [][]byte
		totalBytes, totalGas uint64
	)
	visit := func(tx sdk.Tx, bz []byte) bool {
		if proposalClock().Sub(start) > proposalReplayBudget {
			return false
		}
		size := uint64(cmttypes.ComputeProtoSizeForTxs([]cmttypes.Tx{bz}))
		var gas uint64
		if gasTx, ok := tx.(baseapp.GasTx); ok {
			gas = gasTx.GetGas()
		}
		if totalBytes+size <= maxBytes && (maxGas == 0 || totalGas+gas <= maxGas) &&
			app.runProposalTx(blockCtx, tx, bz, len(selected)) {
			selected = append(selected, bz)
			totalBytes += size
			totalGas += gas
		}
		return totalBytes < maxBytes && (maxGas == 0 || totalGas < maxGas)
	}

	mp := app.Mempool()
	if _, noop := mp.(mempool.NoOpMempool); mp == nil || noop {
		for _, bz := range req.Txs {
			tx, err := app.TxDecode(bz)
			if err != nil {
				continue
			}
			if !visit(tx, bz) {
				break
			}
		}
		return selected, nil
	}

	var encodeErr error
	mempool.SelectBy(ctx, mp, req.Txs, func(tx sdk.Tx) bool {
		bz, err := app.TxEncode(tx)
		if err != nil {
			encodeErr = err
			return false
		}
		return visit(tx, bz)
	})
	if encodeErr != nil {
		return nil, fmt.Errorf("encode mempool tx: %w", encodeErr)
	}
	return selected, nil
}

// runProposalTx runs tx on blockCtx as BaseApp.RunTx does in FinalizeBlock and reports whether its
// ante handler, which deducts the fee, succeeds. The ante writes then stay on blockCtx, and the
// message writes too when every message succeeds.
func (app *App) runProposalTx(blockCtx sdk.Context, tx sdk.Tx, bz []byte, index int) (paid bool) {
	defer func() {
		// a panic in the messages leaves the fee paid, as in FinalizeBlock
		_ = recover()
	}()

	msgs := tx.GetMsgs()
	if err := validateBasicTxMsgs(msgs); err != nil {
		return false
	}
	router := app.MsgServiceRouter()
	for _, msg := range msgs {
		if router.Handler(msg) == nil {
			return false
		}
	}

	ctx := blockCtx.WithTxBytes(bz).WithTxIndex(index).WithGasMeter(storetypes.NewInfiniteGasMeter()).
		WithConsensusParams(app.GetConsensusParams(blockCtx)).WithEventManager(sdk.NewEventManager())
	anteCtx, writeAnte := ctx.CacheContext()
	newCtx, err := app.AnteHandler()(anteCtx, tx, false)
	if err != nil {
		return false
	}
	writeAnte()
	paid = true

	if _, err := tx.GetMsgsV2(); err != nil {
		return paid
	}
	if !newCtx.IsZero() {
		ctx = newCtx.WithMultiStore(ctx.MultiStore())
	}
	msgCtx, writeMsgs := ctx.CacheContext()
	for i, msg := range msgs {
		if _, err := router.Handler(msg)(msgCtx.WithMsgIndex(i), msg); err != nil {
			return paid
		}
	}
	writeMsgs()
	return paid
}

// validateBasicTxMsgs is the stateless message check BaseApp.RunTx runs before the ante handler.
func validateBasicTxMsgs(msgs []sdk.Msg) error {
	if len(msgs) == 0 {
		return errorsmod.Wrap(sdkerrors.ErrInvalidRequest, "must contain at least one message")
	}
	for _, msg := range msgs {
		if m, ok := msg.(sdk.HasValidateBasic); ok {
			if err := m.ValidateBasic(); err != nil {
				return err
			}
		}
	}
	return nil
}
