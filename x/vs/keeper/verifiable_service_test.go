package keeper_test

import (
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

	deposit, err := f.keeper.CheckCorporationRegistration(f.ctx, payer, vid1, account)
	require.NoError(t, err)
	require.Equal(t, int64(100), deposit.Int64())
	require.Empty(t, f.bank.sends)

	f.register(t, 4, vid1, account)
	_, err = f.keeper.CheckCorporationRegistration(f.ctx, payer, vid1, "")
	require.ErrorIs(t, err, types.ErrVidTaken)
	_, err = f.keeper.CheckCorporationRegistration(f.ctx, payer, "no-scheme", "")
	require.ErrorIs(t, err, types.ErrInvalidVid)
	_, err = f.keeper.CheckCorporationRegistration(f.ctx, payer, "did:web:c.example", account)
	require.ErrorIs(t, err, types.ErrInvalidVsAccount)

	short := math.NewInt(99)
	f.bank.spendable = &short
	_, err = f.keeper.CheckCorporationRegistration(f.ctx, payer, "did:web:d.example", "")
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
