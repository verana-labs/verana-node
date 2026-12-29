package app

import (
	"encoding/json"
	"errors"
	"time"

	errorsmod "cosmossdk.io/errors"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/staking"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
)

// ExportAppStateAndValidators exports the state of the application for a genesis
// file. A zero-height export is refused: it would carry network_gas_price_native at initial height 0, which InitChain
// refuses.
func (app *App) ExportAppStateAndValidators(forZeroHeight bool, _, modulesToExport []string) (servertypes.ExportedApp, error) {
	if forZeroHeight {
		return servertypes.ExportedApp{}, errorsmod.Wrap(sdkerrors.ErrNotSupported, "a zero-height export cannot be imported: export at the last height")
	}
	// The context carries the time of the last block, which x/td exports as last_block_time.
	blockTime, err := app.lastBlockTime()
	if err != nil {
		return servertypes.ExportedApp{}, err
	}
	ctx := app.NewContextLegacy(true, cmtproto.Header{Height: app.LastBlockHeight(), Time: blockTime})

	// We export at last height + 1, because that's the height at which
	// CometBFT will start InitChain.
	height := app.LastBlockHeight() + 1

	genState, err := app.ModuleManager.ExportGenesisForModules(ctx, app.appCodec, modulesToExport)
	if err != nil {
		return servertypes.ExportedApp{}, err
	}

	appState, err := json.MarshalIndent(genState, "", "  ")
	if err != nil {
		return servertypes.ExportedApp{}, err
	}

	validators, err := staking.WriteValidators(ctx, app.StakingKeeper)
	return servertypes.ExportedApp{
		AppState:        appState,
		Validators:      validators,
		Height:          height,
		ConsensusParams: app.BaseApp.GetConsensusParams(ctx),
	}, err
}

// lastBlockTime returns the time of the last committed block, zero before the first one.
// A rollback or a snapshot restore leaves the commit info without it: the staking historical info may still have it.
func (app *App) lastBlockTime() (time.Time, error) {
	height := app.LastBlockHeight()
	if height == 0 {
		return time.Time{}, nil
	}
	cms, ok := app.CommitMultiStore().(interface {
		GetCommitInfo(int64) (*storetypes.CommitInfo, error)
	})
	if !ok {
		return time.Time{}, errorsmod.Wrap(sdkerrors.ErrNotSupported, "the store keeps no commit info to export the last block time from")
	}
	info, err := cms.GetCommitInfo(height)
	if err != nil {
		return time.Time{}, err
	}
	if !info.Timestamp.IsZero() {
		return info.Timestamp, nil
	}
	ctx := app.NewContextLegacy(true, cmtproto.Header{Height: height})
	historical, err := app.StakingKeeper.GetHistoricalInfo(ctx, height)
	if errors.Is(err, stakingtypes.ErrNoHistoricalInfo) {
		return time.Time{}, errorsmod.Wrapf(sdkerrors.ErrNotFound, "no time is kept for block %d: run one block first, then export", height)
	}
	return historical.Header.Time, err
}
