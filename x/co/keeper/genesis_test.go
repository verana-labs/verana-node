package keeper_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/co/types"
)

func TestGenesis_InitExport_RoundTrip(t *testing.T) {
	k, ctx := keepertest.CoKeeper(t, &mockDelegation{}, &mockGroup{}, &mockGF{})

	deadline := time.Unix(50, 0).UTC()
	gs := types.GenesisState{
		Params: types.DefaultParams(),
		Corporations: []types.Corporation{
			{Id: 1, PolicyAddress: tkPolicy, VsId: 3, Created: time.Unix(1, 0).UTC(), Language: "en", ActiveVersion: 1, AcceptedNgfVersion: 1},
			{Id: 2, PolicyAddress: tkPolicy2, VsId: 4, Created: time.Unix(2, 0).UTC(), Language: "fr", ActiveVersion: 2, AcceptedNgfVersion: 1,
				AcceptanceDeadline: &deadline, SponsorCorporationId: 1},
		},
		CorporationCounter: 5,
	}
	require.NoError(t, k.InitGenesis(ctx, gs))

	id, err := k.CorporationByPolicyAddr.Get(ctx, sdk.MustAccAddressFromBech32(tkPolicy2))
	require.NoError(t, err)
	require.Equal(t, uint64(2), id)

	require.Equal(t, &gs, k.ExportGenesis(ctx))
}
