package keeper_test

import (
	"math"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestRegisterForCorporation(t *testing.T) {
	f := initFixture(t)
	policy := addr(1, true).String()
	co := types.CorporationView{Id: 3, PolicyAddress: policy}
	payer := addr(8, false)
	account := addr(3, false).String()

	id, deposit, err := f.keeper.RegisterForCorporation(f.ctx, co, payer, vid1, account)
	require.NoError(t, err)
	require.Equal(t, uint64(1), id)
	require.Equal(t, int64(100), deposit.Int64())
	require.Equal(t, []send{{payer, dstypes.ModuleName, sdk.NewCoins(sdk.NewInt64Coin("uvna", 100))}}, f.bank.sends)
	require.Empty(t, f.de.debits)
	_, emitted := f.event(types.EventTypeRegisterVerifiableService)
	require.False(t, emitted)

	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(3), vs.CorporationId)
	require.Equal(t, account, vs.VsAccount)

	_, _, err = f.keeper.RegisterForCorporation(f.ctx, co, payer, vid1, "")
	require.ErrorIs(t, err, types.ErrVidTaken)
	_, _, err = f.keeper.RegisterForCorporation(f.ctx, co, payer, "did:web:b.example", policy)
	require.ErrorIs(t, err, types.ErrInvalidVsAccount)
	_, _, err = f.keeper.RegisterForCorporation(f.ctx, co, payer, "no-scheme", "")
	require.ErrorIs(t, err, types.ErrInvalidVid)
	other := types.CorporationView{Id: 4, PolicyAddress: addr(2, true).String()}
	_, _, err = f.keeper.RegisterForCorporation(f.ctx, other, payer, "did:web:c.example", account)
	require.ErrorIs(t, err, types.ErrInvalidVsAccount)
}

func TestGetVerifiableService_NotFound(t *testing.T) {
	f := initFixture(t)
	_, err := f.keeper.GetVerifiableService(f.ctx, 42)
	require.ErrorIs(t, err, types.ErrVerifiableServiceNotFound)
}

func TestGetVerifiableServiceCorporationID(t *testing.T) {
	f := initFixture(t)
	id := f.register(t, 7, vid1, "")

	owner, err := f.keeper.GetVerifiableServiceCorporationID(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(7), owner)
	_, err = f.keeper.GetVerifiableServiceCorporationID(f.ctx, id+1)
	require.ErrorIs(t, err, types.ErrVerifiableServiceNotFound)
}

func TestRegister_RefusedOnceTheIDCounterIsExhausted(t *testing.T) {
	f := initFixture(t)
	gs := types.DefaultGenesis()
	gs.NextVerifiableServiceId = math.MaxUint64 - 1
	require.NoError(t, f.keeper.InitGenesis(f.ctx, *gs))
	require.Equal(t, uint64(math.MaxUint64-1), f.register(t, 7, vid1, ""))

	co := types.CorporationView{Id: 7, PolicyAddress: addr(107, true).String()}
	sends := len(f.bank.sends)
	_, _, err := f.keeper.RegisterForCorporation(f.ctx, co, addr(99, false), "did:web:b.example", "")
	require.ErrorIs(t, err, types.ErrInvalidRequest)
	require.Len(t, f.bank.sends, sends)
	_, err = f.keeper.GetVerifiableService(f.ctx, 0)
	require.ErrorIs(t, err, types.ErrVerifiableServiceNotFound)

	exported, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, uint64(math.MaxUint64), exported.NextVerifiableServiceId)
	require.NoError(t, exported.Validate())
}
