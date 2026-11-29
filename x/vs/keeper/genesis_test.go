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
	cycleEnd := created.Add(period)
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
		VsAccountBudgets: []types.VsAccountBudget{
			{VsId: 2, SpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), RemainingSpend: sdk.NewCoins(sdk.NewInt64Coin("uvna", 4)), Expiration: &cycleEnd},
		},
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
	require.Nil(t, resp.Budget)
	resp, err = qs.GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Id: 2})
	require.NoError(t, err)
	require.Equal(t, &gs.VsAccountBudgets[0], resp.Budget)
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
