package types_test

import (
	"testing"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ds/types"
)

func TestGenesisState_Validate(t *testing.T) {
	val := sdk.ValAddress([]byte("validator-1_________")).String()
	entry := func(signed, member uint64) types.GenesisValidatorBlocks {
		return types.GenesisValidatorBlocks{ValidatorAddress: val, SignedBlocks: signed, MemberBlocks: member}
	}
	tests := []struct {
		name string
		edit func(gs *types.GenesisState)
		err  error
	}{
		{"default", func(gs *types.GenesisState) {}, nil},
		{"counters", func(gs *types.GenesisState) {
			gs.ValidatorBlocks, gs.EpochBlocks = []types.GenesisValidatorBlocks{entry(9, 10)}, 12
		}, nil},
		{"unmeasured block only", func(gs *types.GenesisState) { gs.UnmeasuredBlock = true }, nil},
		{"invalid params", func(gs *types.GenesisState) { gs.Params.UnbondingPeriod = 0 }, types.ErrInvalidParams},
		{"foundation_budget with the placeholder account", func(gs *types.GenesisState) { gs.Params.FoundationBudget = math.LegacyNewDec(200000) }, types.ErrInvalidParams},
		{"invalid validator address", func(gs *types.GenesisState) {
			gs.ValidatorBlocks, gs.EpochBlocks = []types.GenesisValidatorBlocks{{ValidatorAddress: "nope", MemberBlocks: 1}}, 1
		}, types.ErrInvalidGenesis},
		{"duplicate validator", func(gs *types.GenesisState) {
			gs.ValidatorBlocks, gs.EpochBlocks = []types.GenesisValidatorBlocks{entry(1, 1), entry(1, 1)}, 1
		}, types.ErrInvalidGenesis},
		{"signed above member", func(gs *types.GenesisState) {
			gs.ValidatorBlocks, gs.EpochBlocks = []types.GenesisValidatorBlocks{entry(3, 2)}, 5
		}, types.ErrInvalidGenesis},
		{"member above epoch blocks", func(gs *types.GenesisState) {
			gs.ValidatorBlocks, gs.EpochBlocks = []types.GenesisValidatorBlocks{entry(1, 6)}, 5
		}, types.ErrInvalidGenesis},
		{"member zero", func(gs *types.GenesisState) {
			gs.ValidatorBlocks, gs.EpochBlocks = []types.GenesisValidatorBlocks{entry(0, 0)}, 5
		}, types.ErrInvalidGenesis},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gs := types.DefaultGenesis()
			tc.edit(gs)
			require.ErrorIs(t, gs.Validate(), tc.err)
		})
	}
}
