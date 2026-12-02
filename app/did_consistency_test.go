package app

import (
	"testing"

	"cosmossdk.io/log/v2"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/server"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	"github.com/stretchr/testify/require"

	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	pptypes "github.com/verana-labs/verana-node/x/pp/types"
)

func TestAssertGenesisDIDConsistency(t *testing.T) {
	appOptions := make(simtestutil.AppOptionsMap, 0)
	appOptions[flags.FlagHome] = DefaultNodeHome
	appOptions[server.FlagInvCheckPeriod] = uint(0)

	a, err := New(log.NewNopLogger(), dbm.NewMemDB(), true, appOptions)
	require.NoError(t, err)
	ctx := a.NewContextLegacy(true, cmtproto.Header{})

	// Clean state passes.
	require.NoError(t, a.assertGenesisDIDConsistency(ctx))

	// A participant of corporation 1 and an ecosystem of corporation 2 both
	// claim the same did: this cross-type conflict must be rejected.
	require.NoError(t, a.ParticipantKeeper.Participant.Set(ctx, 7, pptypes.Participant{Id: 7, Did: "did:dup", CorporationId: 1}))
	require.NoError(t, a.EcosystemKeeper.Ecosystem.Set(ctx, 5, ectypes.Ecosystem{Id: 5, Did: "did:dup", CorporationId: 2}))

	err = a.assertGenesisDIDConsistency(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "did:dup")
}
