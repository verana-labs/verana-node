package keeper_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/vs/keeper"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestGenesis(t *testing.T) {
	f := initFixture(t)
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	period := 2 * time.Hour
	account := addr(3, false).String()
	gs := types.GenesisState{
		Params: types.NewParams(1, 2, time.Hour, time.Minute),
		VerifiableServices: []types.VerifiableService{
			{Id: 2, CorporationId: 7, Vid: vid1, VsAccount: account, Created: created,
				MsgTypes:      []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
				Period:        &period,
				FeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 3))},
			{Id: 5, CorporationId: 8, Vid: "did:web:b.example", Created: created},
		},
		NextVerifiableServiceId: 6,
	}
	require.NoError(t, gs.Validate())
	require.NoError(t, f.keeper.InitGenesis(f.ctx, gs))

	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, &gs, got)

	// Indexes are rebuilt and the next registration continues the ids.
	qs := keeper.NewQueryServerImpl(f.keeper)
	resp, err := qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Vid: "did:web:b.example"})
	require.NoError(t, err)
	require.Equal(t, uint64(5), resp.VerifiableService.Id)
	list, err := qs.ListVerifiableServices(f.ctx, &types.QueryListVerifiableServicesRequest{VsAccount: account})
	require.NoError(t, err)
	require.Len(t, list.VerifiableServices, 1)
	require.Equal(t, uint64(6), f.register(t, 7, "did:web:new.example", ""))
}

func TestGenesis_Default(t *testing.T) {
	f := initFixture(t)
	got, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Empty(t, got.VerifiableServices)
	require.Equal(t, uint64(1), got.NextVerifiableServiceId)
}

func TestInitGenesis_RefusesWhatValidateRefuses(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	entry := func(id, corp uint64, vid string) types.VerifiableService {
		return types.VerifiableService{Id: id, CorporationId: corp, Vid: vid, Created: created}
	}
	for name, gs := range map[string]types.GenesisState{
		"id not below next":  {Params: types.DefaultParams(), VerifiableServices: []types.VerifiableService{entry(1, 8, vid1)}},
		"duplicate vid":      {Params: types.DefaultParams(), VerifiableServices: []types.VerifiableService{entry(1, 8, vid1), entry(2, 9, vid1)}, NextVerifiableServiceId: 3},
		"invalid vid":        {Params: types.DefaultParams(), VerifiableServices: []types.VerifiableService{entry(1, 8, "not a uri")}, NextVerifiableServiceId: 2},
		"invalid parameters": {Params: types.Params{}, NextVerifiableServiceId: 1},
	} {
		t.Run(name, func(t *testing.T) {
			f := initFixture(t)
			want := gs.Validate()
			require.Error(t, want)
			require.EqualError(t, f.keeper.InitGenesis(f.ctx, gs), want.Error())
		})
	}
}

func TestInitGenesis_RefusesInvalidParams(t *testing.T) {
	f := initFixture(t)
	gs := *types.DefaultGenesis()
	gs.Params.VsAccountFeePeriod = 0
	require.ErrorIs(t, f.keeper.InitGenesis(f.ctx, gs), types.ErrInvalidParams)
}
