package keeper_test

import (
	stdmath "math"
	"strings"
	"testing"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestCheckCorporationRegistration(t *testing.T) {
	f := initFixture(t)
	payer := addr(8, false)
	account := addr(3, false).String()

	require.NoError(t, f.keeper.CheckCorporationRegistration(f.ctx, vid1, account))
	deposit, err := f.keeper.CheckCorporationRegistrationDeposit(f.ctx, payer)
	require.NoError(t, err)
	require.Equal(t, int64(100), deposit.Int64())
	require.Empty(t, f.bank.sends)

	f.register(t, 4, vid1, account)
	require.ErrorIs(t, f.keeper.CheckCorporationRegistration(f.ctx, vid1, ""), types.ErrVidTaken)
	require.ErrorIs(t, f.keeper.CheckCorporationRegistration(f.ctx, "no-scheme", ""), types.ErrInvalidVid)
	require.ErrorIs(t, f.keeper.CheckCorporationRegistration(f.ctx, "did:web:c.example", account), types.ErrInvalidVsAccount)

	short := math.NewInt(99)
	f.bank.spendable = &short
	_, err = f.keeper.CheckCorporationRegistrationDeposit(f.ctx, payer)
	require.ErrorIs(t, err, sdkerrors.ErrInsufficientFunds)
}

func TestRegisterForCorporation(t *testing.T) {
	f := initFixture(t)
	policy := addr(1, true).String()
	co := types.CorporationView{Id: 3, PolicyAddress: policy}
	payer := addr(8, false)
	account := addr(3, false).String()

	for _, spelling := range []string{policy, strings.ToUpper(policy)} {
		_, err := f.keeper.RegisterForCorporation(f.ctx, co, payer, vid1, spelling, math.NewInt(100))
		require.ErrorIs(t, err, types.ErrInvalidVsAccount)
	}
	require.Empty(t, f.bank.sends)

	id, err := f.keeper.RegisterForCorporation(f.ctx, co, payer, vid1, account, math.NewInt(100))
	require.NoError(t, err)
	require.Equal(t, uint64(1), id)
	require.Equal(t, []send{{payer, dstypes.ModuleName, sdk.NewCoins(sdk.NewInt64Coin("uvna", 100))}}, f.bank.sends)
	require.Empty(t, f.de.debits)
	_, emitted := f.event(types.EventTypeRegisterVerifiableService)
	require.False(t, emitted)

	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, uint64(3), vs.CorporationId)
	require.Equal(t, account, vs.VsAccount)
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
	gs.NextVerifiableServiceId = stdmath.MaxUint64 - 1
	require.NoError(t, f.keeper.InitGenesis(f.ctx, *gs))
	require.Equal(t, uint64(stdmath.MaxUint64-1), f.register(t, 7, vid1, ""))

	co := types.CorporationView{Id: 7, PolicyAddress: addr(107, true).String()}
	sends := len(f.bank.sends)
	_, err := f.keeper.RegisterForCorporation(f.ctx, co, addr(99, false), "did:web:b.example", "", math.NewInt(100))
	require.ErrorIs(t, err, types.ErrInvalidRequest)
	require.Len(t, f.bank.sends, sends)
	_, err = f.keeper.GetVerifiableService(f.ctx, 0)
	require.ErrorIs(t, err, types.ErrVerifiableServiceNotFound)

	exported, err := f.keeper.ExportGenesis(f.ctx)
	require.NoError(t, err)
	require.Equal(t, uint64(stdmath.MaxUint64), exported.NextVerifiableServiceId)
	require.NoError(t, exported.Validate())
}
