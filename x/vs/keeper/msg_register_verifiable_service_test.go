package keeper_test

import (
	"cosmossdk.io/math"
	"errors"
	"strings"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/vs/keeper"
	"github.com/verana-labs/verana-node/x/vs/types"
)

const vid1 = "did:web:example.com"

func TestRegisterVerifiableService_GroupPath(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	f.de.sponsor = addr(9, true)
	account := addr(3, false).String()

	resp, err := ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: vid1, VsAccount: account,
	})
	require.NoError(t, err)
	require.Equal(t, uint64(1), resp.Id)

	vs, err := f.keeper.GetVerifiableService(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, types.VerifiableService{
		Id: 1, CorporationId: 7, Vid: vid1, VsAccount: account, Created: f.ctx.BlockTime(),
	}, vs)

	deposit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 100))
	require.Equal(t, []debit{{7, detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, deposit}}, f.de.debits)
	require.Equal(t, []send{{addr(9, true), dstypes.ModuleName, deposit}}, f.bank.sends)
	require.Empty(t, f.de.consumed)

	attrs, ok := f.event(types.EventTypeRegisterVerifiableService)
	require.True(t, ok)
	require.Equal(t, "1", attrs["vs_id"])
	require.Equal(t, vid1, attrs["vid"])
	require.Equal(t, "7", attrs["corporation_id"])
	require.Equal(t, account, attrs["vs_account"])
	require.Equal(t, "100", attrs["deposit"])
	require.Equal(t, addr(9, true).String(), attrs["funding_account"])
	require.Equal(t, "2026-11-29T10:00:00Z", attrs["now"])
	require.Contains(t, attrs["msg"], vid1)

	resp, err = ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: "did:web:other.example.com",
	})
	require.NoError(t, err)
	require.Equal(t, uint64(2), resp.Id)
}

func TestRegisterVerifiableService_DelegatePath(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	delegate := addr(4, false).String()
	msg := &types.MsgRegisterVerifiableService{Corporation: corp, Signer: delegate, Vid: vid1}

	_, err := ms.RegisterVerifiableService(f.ctx, msg)
	require.ErrorIs(t, err, errNotAuthorized)
	require.Empty(t, f.bank.sends)

	f.de.authz[delegateKey{7, delegate}] = true
	f.de.consumeErr = errors.New("spend limit exceeded")
	_, err = ms.RegisterVerifiableService(f.ctx, msg)
	require.ErrorContains(t, err, "spend limit exceeded")

	f.de.consumeErr = nil
	f.de.debits = nil
	f.resetEvents()
	_, err = ms.RegisterVerifiableService(f.ctx, msg)
	require.NoError(t, err)
	deposit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 100))
	require.Equal(t, []consumed{{7, delegate, detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, deposit}}, f.de.consumed)
	attrs, ok := f.event(types.EventTypeRegisterVerifiableService)
	require.True(t, ok)
	require.NotContains(t, attrs, "msg")
	require.NotContains(t, attrs, "vs_account")
}

func TestRegisterVerifiableService_ZeroDeposit(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	params, err := f.keeper.Params.Get(f.ctx)
	require.NoError(t, err)
	params.VsRegistrationDeposit = 0
	require.NoError(t, f.keeper.Params.Set(f.ctx, params))

	_, err = ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1})
	require.NoError(t, err)
	require.Empty(t, f.de.debits)
	require.Empty(t, f.bank.sends)
	attrs, _ := f.event(types.EventTypeRegisterVerifiableService)
	require.Equal(t, "0", attrs["deposit"])
	require.NotContains(t, attrs, "funding_account")

	// A zero deposit still needs a usable genesis exchange rate.
	f.xr.rateErr = errors.New("exchange rate expired")
	_, err = ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:b.example"})
	require.ErrorContains(t, err, "exchange rate expired")
}

func TestRegisterVerifiableService_Refused(t *testing.T) {
	other := addr(2, true).String()
	vsOfOther := addr(5, false).String()
	delegate := addr(6, false).String()

	testCases := []struct {
		name  string
		setup func(f *fixture)
		msg   func(corp string) *types.MsgRegisterVerifiableService
		err   error
		text  string
	}{
		{
			name: "unregistered corporation",
			msg: func(string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: other, Signer: other, Vid: vid1}
			},
			text: "corporation not registered",
		},
		{
			name: "vid not a uri",
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "not a uri"}
			},
			err: types.ErrInvalidVid,
		},
		{
			name: "vid too long",
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:x:" + strings.Repeat("a", 507)}
			},
			err: types.ErrInvalidVid,
		},
		{
			name:  "vid taken",
			setup: func(f *fixture) { f.register(t, 7, vid1, "") },
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1}
			},
			err: types.ErrVidTaken,
		},
		{
			name: "vs_account is the policy address",
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1, VsAccount: corp}
			},
			err: types.ErrInvalidVsAccount,
		},
		{
			name:  "vs_account holds a delegate authorization",
			setup: func(f *fixture) { f.de.authz[delegateKey{7, delegate}] = true },
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1, VsAccount: delegate}
			},
			err: types.ErrInvalidVsAccount,
		},
		{
			name:  "vs_account is a VS operator of the corporation",
			setup: func(f *fixture) { f.de.operators[delegateKey{7, delegate}] = true },
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1, VsAccount: delegate}
			},
			err: types.ErrInvalidVsAccount,
		},
		{
			name: "vs_account serves another corporation",
			setup: func(f *fixture) {
				f.corporation(8, 2)
				f.register(t, 8, "did:web:other.example", vsOfOther)
			},
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1, VsAccount: vsOfOther}
			},
			err: types.ErrInvalidVsAccount,
		},
		{
			name:  "barred corporation",
			setup: func(f *fixture) { f.td.barred[7] = true },
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1}
			},
			err: types.ErrCorporationBarred,
		},
		{
			name: "barred corporation and taken vid",
			setup: func(f *fixture) {
				f.register(t, 8, vid1, "")
				f.td.barred[7] = true
			},
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1}
			},
			err: types.ErrVidTaken,
		},
		{
			name:  "no funding account",
			setup: func(f *fixture) { f.de.debitErr = errors.New("no funding account") },
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1}
			},
			text: "no funding account",
		},
		{
			name:  "genesis exchange rate unusable",
			setup: func(f *fixture) { f.xr.rateErr = errors.New("exchange rate expired") },
			msg: func(corp string) *types.MsgRegisterVerifiableService {
				return &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid1}
			},
			text: "exchange rate expired",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := initFixture(t)
			ms := keeper.NewMsgServerImpl(f.keeper)
			corp := f.corporation(7, 1)
			if tc.setup != nil {
				tc.setup(f)
			}
			before, err := f.keeper.NextID.Peek(f.ctx)
			require.NoError(t, err)
			sends := len(f.bank.sends)

			_, err = ms.RegisterVerifiableService(f.ctx, tc.msg(corp))
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			} else {
				require.ErrorContains(t, err, tc.text)
			}
			after, err := f.keeper.NextID.Peek(f.ctx)
			require.NoError(t, err)
			require.Equal(t, before, after)
			require.Len(t, f.bank.sends, sends)
		})
	}
}

func TestRegisterVerifiableService_SameCorporationSharesVsAccount(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	account := addr(3, false).String()
	f.register(t, 7, vid1, account)

	_, err := ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: "did:web:second.example", VsAccount: account,
	})
	require.NoError(t, err)
}

// register creates an entry through the corporation path, skipping the message checks.
func (f *fixture) register(t *testing.T, corporationID uint64, vid, vsAccount string) uint64 {
	t.Helper()
	co := types.CorporationView{Id: corporationID, PolicyAddress: addr(byte(100+corporationID), true).String()}
	id, err := f.keeper.RegisterForCorporation(f.ctx, co, addr(99, false), vid, vsAccount, math.NewInt(100))
	require.NoError(t, err)
	return id
}

func TestRegisterVerifiableService_EventCarriesCanonicalVsAccount(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	account := addr(3, false).String()

	_, err := ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: vid1, VsAccount: strings.ToUpper(account),
	})
	require.NoError(t, err)
	attrs, ok := f.event(types.EventTypeRegisterVerifiableService)
	require.True(t, ok)
	require.Equal(t, account, attrs["vs_account"])
	vs, err := f.keeper.GetVerifiableService(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, account, vs.VsAccount)
}

func TestRegisterVerifiableService_Configuration(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	account := addr(3, false)
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5))

	resp, err := ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: vid1, VsAccount: strings.ToUpper(account.String()),
		VsAccountMsgTypes: digest, VsAccountFeeSpendLimit: fee,
	})
	require.NoError(t, err)
	require.Len(t, f.de.sets, 1)
	require.Equal(t, detypes.VerifiableServiceView{Id: resp.Id, CorporationId: 7, VsAccount: account.String()}, f.de.sets[0].vs)
	require.Equal(t, detypes.VSAccountConfig{VsAccount: account.String(), MsgTypes: digest, FeeSpendLimit: fee}, f.de.sets[0].cfg)
	vs, err := f.keeper.GetVerifiableService(f.ctx, resp.Id)
	require.NoError(t, err)
	require.Equal(t, digest, vs.MsgTypes)
	require.Equal(t, fee, vs.FeeSpendLimit)

	// Without the group no configuration is applied.
	_, err = ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: "did:web:b.example", VsAccount: account.String(),
	})
	require.NoError(t, err)
	require.Len(t, f.de.sets, 1)

	// A refused Set aborts the registration.
	f.de.setErr = errors.New("refused")
	_, err = ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: "did:web:c.example", VsAccount: account.String(), VsAccountMsgTypes: digest,
	})
	require.ErrorIs(t, err, f.de.setErr)
}
