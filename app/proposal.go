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
// would include with no fee deducted. It keeps the default limits. On any error or panic it proposes an
// empty block, since unchecked candidates could be unpaid.
func (app *App) newPrepareProposalHandler() sdk.PrepareProposalHandler {
	return func(ctx sdk.Context, req *abci.RequestPrepareProposal) (*abci.ResponsePrepareProposal, error) {
		txs, err := app.selectPayingTxs(ctx, req)
		if err != nil {
			// an error here would make BaseApp propose req.Txs
			ctx.Logger().Error("prepare proposal: empty block", "height", req.Height, "err", err)
			return &abci.ResponsePrepareProposal{}, nil
		}
		return &abci.ResponsePrepareProposal{Txs: txs}, nil
	}
}

// newProcessProposalHandler runs the transactions of a proposal in order on a branch of the block
// state, as FinalizeBlock would, and rejects the proposal when one does not pay its fee, does not
// decode, or when the gas limits of the block add up past the block gas. An empty proposal is always
// accepted, and at an upgrade height no other.
func (app *App) newProcessProposalHandler() sdk.ProcessProposalHandler {
	accept := &abci.ResponseProcessProposal{Status: abci.ResponseProcessProposal_ACCEPT}
	reject := &abci.ResponseProcessProposal{Status: abci.ResponseProcessProposal_REJECT}
	return func(ctx sdk.Context, req *abci.RequestProcessProposal) (res *abci.ResponseProcessProposal, _ error) {
		defer func() {
			if r := recover(); r != nil {
				ctx.Logger().Error("process proposal: panic", "height", req.Height, "err", r)
				res = reject
			}
		}()
		if len(req.Txs) == 0 {
			return accept, nil
		}
		if app.upgradeDue(ctx, req.Height) {
			ctx.Logger().Info("process proposal: rejected", "height", req.Height, "err", "transactions at an upgrade height")
			return reject, nil
		}

		maxGas := blockMaxGas(ctx)
		blockCtx, err := app.proposalBlockCtx(ctx)
		if err != nil {
			ctx.Logger().Error("process proposal: rejected", "height", req.Height, "err", err)
			return reject, nil
		}
		var totalGas uint64
		for i, bz := range req.Txs {
			tx, err := app.TxDecode(bz)
			if err != nil {
				ctx.Logger().Info("process proposal: rejected", "height", req.Height, "tx", i, "err", err)
				return reject, nil
			}
			if gas := txGas(tx); maxGas > 0 {
				if gas > maxGas-totalGas {
					ctx.Logger().Info("process proposal: rejected", "height", req.Height, "tx", i, "err", "block gas")
					return reject, nil
				}
				totalGas += gas
			}
			if !app.runProposalTx(blockCtx, tx, bz, i) {
				ctx.Logger().Info("process proposal: rejected", "height", req.Height, "tx", i, "err", "fee not paid")
				return reject, nil
			}
		}
		return accept, nil
	}
}

// upgradeDue reports whether an upgrade runs in the block at height; a replay would run before its migrations.
func (app *App) upgradeDue(ctx sdk.Context, height int64) bool {
	plan, err := app.UpgradeKeeper.GetUpgradePlan(ctx)
	return err == nil && plan.ShouldExecute(height)
}

// blockMaxGas is the gas limit of a block, zero when it has none.
func blockMaxGas(ctx sdk.Context) uint64 {
	if b := ctx.ConsensusParams().Block; b != nil && b.MaxGas > 0 {
		return uint64(b.MaxGas)
	}
	return 0
}

// proposalBlockCtx is the branch of the block state that the transactions of a proposal run on, after
// BeginBlock. PreBlock is left out: it moves no balance, and an upgrade block holds no transaction.
func (app *App) proposalBlockCtx(ctx sdk.Context) (sdk.Context, error) {
	blockCtx, _ := ctx.CacheContext()
	blockCtx = blockCtx.WithExecMode(sdk.ExecModeFinalize).WithLogger(log.NewNopLogger())
	if _, err := app.BeginBlocker(blockCtx); err != nil {
		return sdk.Context{}, fmt.Errorf("begin block: %w", err)
	}
	return blockCtx, nil
}

func txGas(tx sdk.Tx) uint64 {
	if gasTx, ok := tx.(baseapp.GasTx); ok {
		return gasTx.GetGas()
	}
	return 0
}

// selectPayingTxs walks the candidates as the default handler does and keeps each one that fits
// the block and pays its fee after the transactions kept before it.
func (app *App) selectPayingTxs(ctx sdk.Context, req *abci.RequestPrepareProposal) (_ [][]byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	if app.upgradeDue(ctx, req.Height) {
		return nil, nil
	}

	start := proposalClock()
	maxBytes := uint64(req.MaxTxBytes)
	maxGas := blockMaxGas(ctx)
	blockCtx, err := app.proposalBlockCtx(ctx)
	if err != nil {
		return nil, err
	}

	var (
		selected             [][]byte
		totalBytes, totalGas uint64
	)
	visit := func(tx sdk.Tx, bz []byte) bool {
		if proposalClock().Sub(start) > proposalReplayBudget {
			return false
		}
		size := uint64(cmttypes.ComputeProtoSizeForTxs([]cmttypes.Tx{bz}))
		gas := txGas(tx)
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
