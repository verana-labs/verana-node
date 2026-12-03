package types_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ec/types"
)

func validEco(id, vsID uint64) types.Ecosystem {
	return types.Ecosystem{Id: id, VsId: vsID, Created: time.Unix(100, 0).UTC(), Language: "en", ActiveVersion: 1}
}

func genesisOf(ecs ...types.Ecosystem) types.GenesisState {
	return types.GenesisState{Params: types.DefaultParams(), Ecosystems: ecs, Counters: []types.Counter{{EntityType: "ec", Value: 9}}}
}

func TestGenesis_Default(t *testing.T) {
	gs := types.DefaultGenesis()
	require.NoError(t, gs.Validate())
	require.Empty(t, gs.Ecosystems)
}

func TestGenesis_Validate_Happy(t *testing.T) {
	deadline := time.Unix(200, 0).UTC()
	withDeadline := validEco(3, 2)
	withDeadline.AcceptanceDeadline = &deadline
	// several ecosystems may share an identifier entry
	require.NoError(t, genesisOf(validEco(1, 1), validEco(2, 1), withDeadline).Validate())
}

func TestGenesis_Validate_Rejects(t *testing.T) {
	mut := func(f func(*types.Ecosystem)) types.Ecosystem {
		e := validEco(1, 1)
		f(&e)
		return e
	}
	fraction := time.Unix(200, 5).UTC()
	epoch := time.Unix(0, 0).UTC()
	cases := map[string]struct {
		gs   types.GenesisState
		want error
	}{
		"id zero":                               {genesisOf(validEco(0, 1)), types.ErrInvalidSubject},
		"dup id":                                {genesisOf(validEco(1, 1), validEco(1, 2)), types.ErrInvalidSubject},
		"zero vs_id":                            {genesisOf(validEco(1, 0)), types.ErrInvalidSubject},
		"bad lang":                              {genesisOf(mut(func(e *types.Ecosystem) { e.Language = "!!" })), types.ErrInvalidLanguage},
		"zero created":                          {genesisOf(mut(func(e *types.Ecosystem) { e.Created = time.Time{} })), types.ErrInvalidTimestamp},
		"created below a second":                {genesisOf(mut(func(e *types.Ecosystem) { e.Created = fraction })), types.ErrInvalidTimestamp},
		"acceptance_deadline below a second":    {genesisOf(mut(func(e *types.Ecosystem) { e.AcceptanceDeadline = &fraction })), types.ErrInvalidTimestamp},
		"acceptance_deadline at the Unix epoch": {genesisOf(mut(func(e *types.Ecosystem) { e.AcceptanceDeadline = &epoch })), types.ErrInvalidTimestamp},
		"zero active_version":                   {genesisOf(mut(func(e *types.Ecosystem) { e.ActiveVersion = 0 })), types.ErrInvalidSubject},
		"unknown counter type":                  {types.GenesisState{Params: types.DefaultParams(), Counters: []types.Counter{{EntityType: "tr", Value: 1}}}, types.ErrInvalidSubject},
		"ec counter below max id": {types.GenesisState{
			Params:     types.DefaultParams(),
			Ecosystems: []types.Ecosystem{validEco(5, 1)},
			Counters:   []types.Counter{{EntityType: "ec", Value: 3}},
		}, types.ErrInvalidSubject},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, tc.gs.Validate(), tc.want)
		})
	}
}
