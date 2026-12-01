package trustdeposit

import (
	"errors"
	"fmt"
	"time"

	"cosmossdk.io/collections"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/verana-labs/verana-node/x/td/keeper"
	"github.com/verana-labs/verana-node/x/td/types"
)

// InitGenesis initializes the module's state from a provided genesis state.
func InitGenesis(ctx sdk.Context, k keeper.Keeper, genState types.GenesisState) {
	// Set module parameters
	if err := genState.Params.Validate(); err != nil {
		panic(fmt.Sprintf("invalid params: %s", err))
	}
	if err := k.SetParams(ctx, genState.Params); err != nil {
		panic(fmt.Sprintf("failed to set params: %s", err))
	}

	if genState.PendingTuDecayRate != nil {
		if err := types.ValidateTuDecayRate(*genState.PendingTuDecayRate); err != nil {
			panic(fmt.Sprintf("invalid pending tu_decay_rate: %s", err))
		}
		if err := k.PendingTuDecayRate.Set(ctx, *genState.PendingTuDecayRate); err != nil {
			panic(fmt.Sprintf("failed to set pending tu_decay_rate: %s", err))
		}
	}

	if err := genState.ValidateTuIndex(); err != nil {
		panic(fmt.Sprintf("invalid trust unit index: %s", err))
	}
	if err := k.TuPegValue.Set(ctx, genState.TuPegValue); err != nil {
		panic(fmt.Sprintf("failed to set tu_peg_value: %s", err))
	}
	// [TUG] the first genesis starts epoch 0 at the genesis time, truncated to whole seconds
	origin := ctx.BlockTime()
	if genState.EpochOrigin != nil {
		if genState.EpochOrigin.After(origin) {
			panic(fmt.Sprintf("epoch_origin %s is after the genesis time %s", genState.EpochOrigin, origin))
		}
		origin = *genState.EpochOrigin
	}
	if err := k.EpochOrigin.Set(ctx, origin.Unix()); err != nil {
		panic(fmt.Sprintf("failed to set epoch_origin: %s", err))
	}
	if genState.LastClosedEpoch != nil {
		if err := k.LastClosedEpoch.Set(ctx, *genState.LastClosedEpoch); err != nil {
			panic(fmt.Sprintf("failed to set last_closed_epoch: %s", err))
		}
	}

	// [TUG] an exported genesis carries the gas price; the app prices the first one once x/xr is loaded
	if genState.NetworkGasPriceNative != nil {
		if err := genState.ValidateNetworkGasPriceNative(); err != nil {
			panic(err.Error())
		}
		if err := k.NetworkGasPriceNative.Set(ctx, *genState.NetworkGasPriceNative); err != nil {
			panic(fmt.Sprintf("failed to set network_gas_price_native: %s", err))
		}
	}

	// Initialize dust
	if genState.Dust != "" {
		if err := k.Dust.Set(ctx, genState.Dust); err != nil {
			panic(fmt.Sprintf("failed to set dust: %s", err))
		}
	}

	// Initialize trust deposits (keyed by corporation_id)
	for _, td := range genState.TrustDeposits {
		// Create trust deposit entry
		trustDeposit := types.TrustDeposit{
			CorporationId:  td.CorporationId,
			Share:          td.Share,
			Deposit:        td.Deposit,
			Refunded:       td.Refunded,
			SlashedDeposit: td.SlashedDeposit,
			RepaidDeposit:  td.RepaidDeposit,
			LastSlashed:    td.LastSlashed,
			LastRepaid:     td.LastRepaid,
			SlashCount:     td.SlashCount,
		}

		// Store the trust deposit
		if err := k.TrustDeposit.Set(ctx, td.CorporationId, trustDeposit); err != nil {
			panic(fmt.Sprintf("failed to set trust deposit for corporation_id %d: %s", td.CorporationId, err))
		}
	}
}

// ExportGenesis returns the module's exported genesis.
func ExportGenesis(ctx sdk.Context, k keeper.Keeper) *types.GenesisState {
	genesis := types.DefaultGenesis()
	genesis.Params = k.GetParams(ctx)

	// Export trust deposits
	var trustDeposits []types.TrustDepositRecord

	// Use a callback to gather all trust deposits in deterministic order
	// The Walk function should iterate over keys in lexicographical order
	if err := k.TrustDeposit.Walk(ctx, nil, func(key uint64, value types.TrustDeposit) (bool, error) {
		trustDeposits = append(trustDeposits, types.TrustDepositRecord{
			CorporationId:  value.CorporationId,
			Share:          value.Share,
			Deposit:        value.Deposit,
			Refunded:       value.Refunded,
			SlashedDeposit: value.SlashedDeposit,
			RepaidDeposit:  value.RepaidDeposit,
			LastSlashed:    value.LastSlashed,
			LastRepaid:     value.LastRepaid,
			SlashCount:     value.SlashCount,
		})
		return false, nil // Continue iteration
	}); err != nil {
		panic(fmt.Errorf("failed to export trust deposits: %w", err))
	}

	genesis.TrustDeposits = trustDeposits

	// Export dust
	if dust, err := k.Dust.Get(ctx); err == nil {
		genesis.Dust = dust
	}

	pending, found, err := k.GetPendingTuDecayRate(ctx)
	if err != nil {
		panic(fmt.Errorf("failed to export pending tu_decay_rate: %w", err))
	}
	if found {
		genesis.PendingTuDecayRate = &pending
	}

	if genesis.TuPegValue, err = k.TuPegValue.Get(ctx); err != nil {
		panic(fmt.Errorf("failed to export tu_peg_value: %w", err))
	}
	origin, err := k.EpochOrigin.Get(ctx)
	if err != nil {
		panic(fmt.Errorf("failed to export epoch_origin: %w", err))
	}
	originTime := time.Unix(origin, 0).UTC()
	genesis.EpochOrigin = &originTime
	last, err := k.LastClosedEpoch.Get(ctx)
	switch {
	case err == nil:
		genesis.LastClosedEpoch = &last
	case !errors.Is(err, collections.ErrNotFound):
		panic(fmt.Errorf("failed to export last_closed_epoch: %w", err))
	}

	price, err := k.NetworkGasPriceNative.Get(ctx)
	if err != nil {
		panic(fmt.Errorf("failed to export network_gas_price_native: %w", err))
	}
	genesis.NetworkGasPriceNative = &price

	return genesis
}
