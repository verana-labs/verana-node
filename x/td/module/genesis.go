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
	if err := genState.Validate(); err != nil {
		panic(fmt.Sprintf("invalid td genesis state: %s", err))
	}
	if err := k.SetParams(ctx, genState.Params); err != nil {
		panic(fmt.Sprintf("failed to set params: %s", err))
	}

	if genState.PendingTuDecayRate != nil {
		if err := k.PendingTuDecayRate.Set(ctx, *genState.PendingTuDecayRate); err != nil {
			panic(fmt.Sprintf("failed to set pending tu_decay_rate: %s", err))
		}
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
		if err := k.NetworkGasPriceNative.Set(ctx, *genState.NetworkGasPriceNative); err != nil {
			panic(fmt.Sprintf("failed to set network_gas_price_native: %s", err))
		}
	}

	for _, td := range genState.TrustDeposits {
		if err := k.TrustDeposit.Set(ctx, td.CorporationId, td); err != nil {
			panic(fmt.Sprintf("failed to set trust deposit for corporation_id %d: %s", td.CorporationId, err))
		}
	}
	for _, d := range genState.ParticipationTrustDeposits {
		p := d.Participation()
		if err := k.ParticipationTrustDeposit.Set(ctx, p.Key(), d); err != nil {
			panic(fmt.Sprintf("failed to set participation trust deposit %s: %s", p.String(), err))
		}
	}
	for _, bar := range genState.EcosystemBars {
		if err := k.EcosystemBar.Set(ctx, collections.Join(bar.EcosystemId, bar.CorporationId), bar); err != nil {
			panic(fmt.Sprintf("failed to set ecosystem bar (%d, %d): %s", bar.EcosystemId, bar.CorporationId, err))
		}
	}
}

// ExportGenesis returns the module's exported genesis.
func ExportGenesis(ctx sdk.Context, k keeper.Keeper) *types.GenesisState {
	genesis := types.DefaultGenesis()
	genesis.Params = k.GetParams(ctx)

	if err := k.TrustDeposit.Walk(ctx, nil, func(id uint64, td types.TrustDeposit) (bool, error) {
		td.CorporationId = id
		genesis.TrustDeposits = append(genesis.TrustDeposits, td)
		return false, nil
	}); err != nil {
		panic(fmt.Errorf("failed to export trust deposits: %w", err))
	}
	if err := k.ParticipationTrustDeposit.Walk(ctx, nil, func(key []byte, d types.ParticipationTrustDeposit) (bool, error) {
		p, err := types.ParseParticipationKey(key)
		if err != nil {
			return true, err
		}
		d.VsId, d.SchemaId, d.Role = p.VsId, p.SchemaId, p.Role
		genesis.ParticipationTrustDeposits = append(genesis.ParticipationTrustDeposits, d)
		return false, nil
	}); err != nil {
		panic(fmt.Errorf("failed to export participation trust deposits: %w", err))
	}
	if err := k.EcosystemBar.Walk(ctx, nil, func(key collections.Pair[uint64, uint64], bar types.EcosystemBar) (bool, error) {
		bar.EcosystemId, bar.CorporationId = key.K1(), key.K2()
		genesis.EcosystemBars = append(genesis.EcosystemBars, bar)
		return false, nil
	}); err != nil {
		panic(fmt.Errorf("failed to export ecosystem bars: %w", err))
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
	if t := ctx.BlockTime(); !t.IsZero() {
		genesis.LastBlockTime = &t
	}

	return genesis
}
