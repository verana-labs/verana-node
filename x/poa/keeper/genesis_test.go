package keeper_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/poa/types"
)

func TestGenesis_ExportsAndImportsHolds(t *testing.T) {
	f := newFixture(t)
	t0 := time.Unix(1000, 0).UTC()
	valAddr := holdAt(t, f, t0)
	gs, err := f.k.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, []types.GenesisValidatorHold{{ValidatorAddress: valAddr.String(), LastHeight: 11, LastTime: &t0}}, gs.Holds)

	g := newFixture(t)
	g.staking.validators = f.staking.validators
	require.NoError(t, g.k.InitGenesis(g.ctx, *gs))
	h, err := g.k.Holds.Get(g.ctx, valAddr)
	require.NoError(t, err)
	require.Equal(t, types.ValidatorHold{LastHeight: 11, LastTime: &t0}, h)
	again, err := g.k.ExportGenesis(g.ctx)
	require.NoError(t, err)
	require.Equal(t, gs, again)
}

func TestGenesis_RejectsHoldOfRecordNotOnHold(t *testing.T) {
	f := newFixture(t)
	valAddr := f.removedRecord(t)
	err := f.k.InitGenesis(f.ctx, types.GenesisState{Holds: []types.GenesisValidatorHold{{ValidatorAddress: valAddr.String(), LastHeight: 11}}})
	require.ErrorContains(t, err, "one hold")
}

func TestGenesis_RejectsRecordOnHoldWithoutHold(t *testing.T) {
	f := newFixture(t)
	valAddr := f.removedRecord(t)
	v := f.record(t, valAddr)
	v.UnbondingOnHoldRefCount = 1
	f.staking.validators[valAddr.String()] = v
	require.ErrorContains(t, f.k.InitGenesis(f.ctx, *types.DefaultGenesis()), "without a poa hold")
}

func TestGenesis_RejectsHoldOfMissingRecord(t *testing.T) {
	f := newFixture(t)
	gs := types.GenesisState{Holds: []types.GenesisValidatorHold{{ValidatorAddress: sdk.ValAddress(f.member).String(), LastHeight: 11}}}
	require.Error(t, f.k.InitGenesis(f.ctx, gs))
}

func TestGenesisState_Validate(t *testing.T) {
	addr := sdk.ValAddress(types.GroupPolicyAddress(2)).String()
	require.NoError(t, types.DefaultGenesis().Validate())
	require.NoError(t, types.GenesisState{Holds: []types.GenesisValidatorHold{{ValidatorAddress: addr, LastHeight: 1}}}.Validate())
	require.Error(t, types.GenesisState{Holds: []types.GenesisValidatorHold{{ValidatorAddress: "verana1xyz", LastHeight: 1}}}.Validate())
	require.Error(t, types.GenesisState{Holds: []types.GenesisValidatorHold{{ValidatorAddress: addr}}}.Validate())
	require.Error(t, types.GenesisState{Holds: []types.GenesisValidatorHold{{ValidatorAddress: addr, LastHeight: 1}, {ValidatorAddress: addr, LastHeight: 2}}}.Validate())
}
