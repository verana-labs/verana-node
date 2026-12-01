package types_test

import (
	"testing"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ds/types"
)

func TestGenesisState_Validate(t *testing.T) {
	require.NoError(t, types.DefaultGenesis().Validate())

	gs := types.DefaultGenesis()
	gs.Params.UnbondingPeriod = 0
	require.Error(t, gs.Validate())

	gs = types.DefaultGenesis()
	gs.Params.FoundationBudget = math.LegacyNewDec(200000)
	require.ErrorIs(t, gs.Validate(), types.ErrInvalidParams)
}
