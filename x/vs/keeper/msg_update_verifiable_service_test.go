package keeper_test

import (
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	"github.com/verana-labs/verana-node/x/vs/keeper"
	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestUpdateVerifiableService(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	first, second := addr(3, false), addr(4, false)
	id := f.register(t, 7, vid1, first.String())

	_, err := ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: id, VsAccount: second.String(),
	})
	require.NoError(t, err)
	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, second.String(), vs.VsAccount)
	f.requireIndexed(t, first, id, false)
	f.requireIndexed(t, second, id, true)
	attrs, ok := f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok)
	require.Equal(t, "1", attrs["vs_id"])
	require.Equal(t, second.String(), attrs["vs_account"])
	require.Contains(t, attrs, "msg")

	// A message that names nothing: accepted, nothing changes.
	f.resetEvents()
	f.update(t, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id})
	vs, err = f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, second.String(), vs.VsAccount)
	f.requireIndexed(t, second, id, true)
	_, ok = f.event(types.EventTypeUpdateVerifiableService)
	require.False(t, ok)

	f.resetEvents()
	f.update(t, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id, ClearVsAccount: true})
	vs, err = f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Empty(t, vs.VsAccount)
	f.requireIndexed(t, second, id, false)
	attrs, ok = f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok)
	require.NotContains(t, attrs, "vs_account")

	// Nothing to change: no write, no event.
	f.resetEvents()
	f.update(t, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id, ClearVsAccount: true})
	_, ok = f.event(types.EventTypeUpdateVerifiableService)
	require.False(t, ok)
}

func TestUpdateVerifiableService_ClearsConfiguration(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	account := addr(3, false)
	gs := f.configured(t, account)
	period := time.Hour

	_, err := ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: 1, VsAccount: account.String(),
	})
	require.NoError(t, err)
	vs, err := f.keeper.GetVerifiableService(f.ctx, 1)
	require.NoError(t, err)
	require.Equal(t, account.String(), vs.VsAccount)
	require.Empty(t, vs.MsgTypes)
	require.Nil(t, vs.Period)
	require.Empty(t, vs.FeeSpendLimit)
	require.Len(t, f.de.revokes, 1)
	require.Equal(t, detypes.VerifiableServiceView{
		Id: 1, CorporationId: 7, VsAccount: account.String(),
		MsgTypes: gs.VerifiableServices[0].MsgTypes, Period: &period, FeeSpendLimit: gs.VerifiableServices[0].FeeSpendLimit,
	}, f.de.revokes[0])
	require.Empty(t, f.de.sets)
}

func TestUpdateVerifiableService_LeavesVsAccount(t *testing.T) {
	f := initFixture(t)
	corp := f.corporation(7, 1)
	account := addr(3, false)
	f.configured(t, account)
	entry, err := f.keeper.GetVerifiableService(f.ctx, 1)
	require.NoError(t, err)
	budget, _, err := f.keeper.GetVsAccountBudget(f.ctx, 1)
	require.NoError(t, err)

	for _, tc := range []struct {
		name string
		msg  *types.MsgUpdateVerifiableService
	}{
		{"reserve", &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: 1, ReservedVid: "did:web:next.example"}},
		{"release", &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: 1, ReleaseReservedVid: true}},
	} {
		f.resetEvents()
		f.update(t, tc.msg)
		got, err := f.keeper.GetVerifiableService(f.ctx, 1)
		require.NoError(t, err)
		got.ReservedVid = ""
		require.Equal(t, entry, got, tc.name)
		after, _, err := f.keeper.GetVsAccountBudget(f.ctx, 1)
		require.NoError(t, err)
		require.Equal(t, budget, after, tc.name)
		require.Empty(t, f.de.revokes, tc.name)
		require.Empty(t, f.de.sets, tc.name)
		require.Equal(t, entry.FeeSpendLimit, f.de.allowances[delegateKey{7, account.String()}], tc.name)
		f.requireIndexed(t, account, 1, true)
		attrs, ok := f.event(types.EventTypeUpdateVerifiableService)
		require.True(t, ok)
		require.Equal(t, account.String(), attrs["vs_account"], tc.name)
	}
}

func TestUpdateVerifiableService_ClearVsAccount(t *testing.T) {
	f := initFixture(t)
	corp := f.corporation(7, 1)
	account := addr(3, false)
	gs := f.configured(t, account)

	f.update(t, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: 1, ClearVsAccount: true})
	vs, err := f.keeper.GetVerifiableService(f.ctx, 1)
	require.NoError(t, err)
	require.Empty(t, vs.VsAccount)
	require.Empty(t, vs.MsgTypes)
	require.Nil(t, vs.Period)
	require.Empty(t, vs.FeeSpendLimit)
	require.Len(t, f.de.revokes, 1)
	require.Equal(t, gs.VerifiableServices[0].MsgTypes, f.de.revokes[0].MsgTypes)
	require.Empty(t, f.de.sets)
	f.requireIndexed(t, account, 1, false)
	attrs, ok := f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok)
	require.NotContains(t, attrs, "vs_account")
}

func TestUpdateVerifiableService_Configuration(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	first, second := addr(3, false), addr(4, false)
	id := f.register(t, 7, vid1, first.String())
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5))
	period := time.Hour
	update := func(account string, mut func(*types.MsgUpdateVerifiableService)) error {
		msg := &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id, VsAccount: account}
		if mut != nil {
			mut(msg)
		}
		_, err := ms.UpdateVerifiableService(f.ctx, msg)
		return err
	}
	configure := func(m *types.MsgUpdateVerifiableService) {
		m.VsAccountMsgTypes, m.VsAccountFeeSpendLimit = digest, fee
		m.VsAccountSpendLimit, m.VsAccountPeriod = sdk.NewCoins(sdk.NewInt64Coin("uvna", 9)), &period
	}

	// Set: MOD-DE-MSG-5 sees the entry as it was, the entry takes the configuration.
	require.NoError(t, update(first.String(), configure))
	require.Len(t, f.de.sets, 1)
	require.Equal(t, uint64(7), f.de.sets[0].corporationID)
	require.Equal(t, detypes.VerifiableServiceView{Id: id, CorporationId: 7, VsAccount: first.String()}, f.de.sets[0].vs)
	require.Equal(t, first.String(), f.de.sets[0].cfg.VsAccount)
	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, digest, vs.MsgTypes)
	require.Equal(t, &period, vs.Period)
	require.Equal(t, fee, vs.FeeSpendLimit)

	// A changed spend limit alone is a change.
	require.NoError(t, update(first.String(), func(m *types.MsgUpdateVerifiableService) {
		configure(m)
		m.VsAccountSpendLimit = sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
	}))
	require.Len(t, f.de.sets, 2)
	f.de.sets = f.de.sets[:1]

	// Changing the account goes through Set with the former configuration.
	require.NoError(t, update(second.String(), configure))
	require.Len(t, f.de.sets, 2)
	require.Equal(t, first.String(), f.de.sets[1].vs.VsAccount)
	require.Equal(t, fee, f.de.sets[1].vs.FeeSpendLimit)
	f.requireIndexed(t, first, id, false)
	f.requireIndexed(t, second, id, true)

	// Without the group, the configuration is revoked and the account kept.
	require.NoError(t, update(second.String(), nil))
	require.Len(t, f.de.revokes, 1)
	require.Equal(t, digest, f.de.revokes[0].MsgTypes)
	vs, err = f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, second.String(), vs.VsAccount)
	require.Empty(t, vs.MsgTypes)

	// A refused Set leaves the entry as it was.
	f.de.setErr = errors.New("refused")
	require.ErrorIs(t, update(second.String(), configure), f.de.setErr)
	vs, err = f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Empty(t, vs.MsgTypes)
}

func TestUpdateVerifiableService_Refused(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	f.corporation(8, 2)
	own := f.register(t, 7, vid1, "")
	theirs := f.register(t, 8, "did:web:other.example", addr(5, false).String())
	delegate := addr(6, false).String()

	_, err := ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: 99})
	require.ErrorIs(t, err, types.ErrVerifiableServiceNotFound)
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: theirs})
	require.ErrorIs(t, err, types.ErrNotOwner)
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: own, VsAccount: addr(5, false).String(),
	})
	require.ErrorIs(t, err, types.ErrInvalidVsAccount)
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: own, VsAccount: corp,
	})
	require.ErrorIs(t, err, types.ErrInvalidVsAccount)
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: delegate, VsId: own})
	require.ErrorIs(t, err, errNotAuthorized)

	f.de.authz[delegateKey{7, delegate}] = true
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: delegate, VsId: own, VsAccount: addr(3, false).String(),
	})
	require.NoError(t, err)
	attrs, _ := f.event(types.EventTypeUpdateVerifiableService)
	require.NotContains(t, attrs, "msg")
}

func TestUpdateVerifiableService_EventCarriesCanonicalVsAccount(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	id := f.register(t, 7, vid1, "")
	account := addr(3, false).String()

	_, err := ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: id, VsAccount: strings.ToUpper(account),
	})
	require.NoError(t, err)
	attrs, ok := f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok)
	require.Equal(t, account, attrs["vs_account"])
}

func (f *fixture) requireIndexed(t *testing.T, account sdk.AccAddress, id uint64, want bool) {
	t.Helper()
	has, err := f.keeper.ByVsAccount.Has(f.ctx, collections.Join(account, id))
	require.NoError(t, err)
	require.Equal(t, want, has)
}

func (f *fixture) update(t *testing.T, msg *types.MsgUpdateVerifiableService) {
	t.Helper()
	_, err := keeper.NewMsgServerImpl(f.keeper).UpdateVerifiableService(f.ctx, msg)
	require.NoError(t, err)
}

// configured imports entry 1 of corporation 7 with a VS account configuration, its budget and fee allowance.
func (f *fixture) configured(t *testing.T, account sdk.AccAddress) types.GenesisState {
	t.Helper()
	period := time.Hour
	gs := types.DefaultGenesis()
	gs.VerifiableServices = []types.VerifiableService{{
		Id: 1, CorporationId: 7, Vid: vid1, VsAccount: account.String(),
		MsgTypes:      []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
		Period:        &period,
		FeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 5)),
		Created:       f.ctx.BlockTime(),
	}}
	end := f.ctx.BlockTime().Add(period)
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
	gs.VsAccountBudgets = []types.VsAccountBudget{{VsId: 1, SpendLimit: limit, RemainingSpend: limit, Expiration: &end}}
	gs.NextVerifiableServiceId = 2
	f.de.allowances[delegateKey{7, account.String()}] = gs.VerifiableServices[0].FeeSpendLimit
	require.NoError(t, f.keeper.InitGenesis(f.ctx, *gs))
	return *gs
}

// reserve sets the reserved identifier of entry id through the group path of corp.
func (f *fixture) reserve(t *testing.T, corp string, id uint64, vid string) {
	t.Helper()
	f.update(t, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id, ReservedVid: vid})
}

func (f *fixture) release(t *testing.T, corp string, id uint64) {
	t.Helper()
	f.update(t, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id, ReleaseReservedVid: true})
}

// registerErr registers vid for another corporation through the message.
func (f *fixture) registerErr(corporationID uint64, vid string) error {
	corp := f.corporation(corporationID, byte(corporationID))
	_, err := keeper.NewMsgServerImpl(f.keeper).RegisterVerifiableService(f.ctx,
		&types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: vid})
	return err
}

func vidHash(vid string) []byte {
	h := sha256.Sum256([]byte(vid))
	return h[:]
}

// requireHeldBy checks that the lookup of the string vid leads to entry id.
func (f *fixture) requireHeldBy(t *testing.T, vid string, id uint64) {
	t.Helper()
	got, err := f.keeper.ByVid.Get(f.ctx, vidHash(vid))
	require.NoError(t, err, vid)
	require.Equal(t, id, got, vid)
}

func (f *fixture) requireNotHeld(t *testing.T, vid string) {
	t.Helper()
	has, err := f.keeper.ByVid.Has(f.ctx, vidHash(vid))
	require.NoError(t, err)
	require.False(t, has, vid)
}

func TestUpdateVerifiableService_ReservesVid(t *testing.T) {
	f := initFixture(t)
	corp := f.corporation(7, 1)
	f.de.sponsor = addr(9, true)
	id := f.register(t, 7, vid1, "")
	const reserved = "did:web:next.example"
	sends := len(f.bank.sends)
	f.resetEvents()

	f.reserve(t, corp, id, reserved)
	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, vid1, vs.Vid)
	require.Equal(t, reserved, vs.ReservedVid)
	f.requireHeldBy(t, reserved, id)
	f.requireHeldBy(t, vid1, id)

	// The fee is vs_creation_fee at the rate of the block, from the funding account to the pool.
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 100))
	require.Equal(t, []debit{{7, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE, fee}}, f.de.debits)
	require.Equal(t, send{addr(9, true), dstypes.ModuleName, fee}, f.bank.sends[sends])
	require.Empty(t, f.de.consumed, "a proposal executes as the corporation")
	attrs, ok := f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok)
	require.Equal(t, reserved, attrs["reserved_vid"])
	require.NotContains(t, attrs, "former_reserved_vid")
	require.Equal(t, "100", attrs["creation_fee"])
	require.Equal(t, addr(9, true).String(), attrs["funding_account"])

	// The same string again changes nothing and costs nothing.
	f.resetEvents()
	f.reserve(t, corp, id, reserved)
	require.Len(t, f.de.debits, 1)
	require.Len(t, f.bank.sends, sends+1)
	_, ok = f.event(types.EventTypeUpdateVerifiableService)
	require.False(t, ok)

	// An update that leaves reserved_vid out keeps it.
	f.update(t, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: id, VsAccount: addr(3, false).String()})
	vs, err = f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Equal(t, reserved, vs.ReservedVid)
	attrs, _ = f.event(types.EventTypeUpdateVerifiableService)
	require.NotContains(t, attrs, "reserved_vid")
	require.NotContains(t, attrs, "creation_fee")
	require.Len(t, f.de.debits, 1)

	// A reserved string is not a vid: nobody else can register it, and it matches no query.
	require.ErrorIs(t, f.registerErr(8, reserved), types.ErrVidTaken)
	_, err = keeper.NewQueryServerImpl(f.keeper).GetVerifiableService(f.ctx, &types.QueryGetVerifiableServiceRequest{Vid: reserved})
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestUpdateVerifiableService_ReplacesAndReleasesTheReservedVid(t *testing.T) {
	f := initFixture(t)
	corp := f.corporation(7, 1)
	id := f.register(t, 7, vid1, "")
	const first, second = "did:web:first.example", "did:web:second.example"

	f.reserve(t, corp, id, first)
	f.resetEvents()
	f.reserve(t, corp, id, second)
	require.Len(t, f.de.debits, 2, "a new string pays again")
	f.requireNotHeld(t, first)
	f.requireHeldBy(t, second, id)
	attrs, _ := f.event(types.EventTypeUpdateVerifiableService)
	require.Equal(t, first, attrs["former_reserved_vid"])
	require.Equal(t, second, attrs["reserved_vid"])
	require.NoError(t, f.registerErr(8, first), "a replaced string is free for any entry")

	debits := len(f.de.debits)
	f.resetEvents()
	f.release(t, corp, id)
	vs, err := f.keeper.GetVerifiableService(f.ctx, id)
	require.NoError(t, err)
	require.Empty(t, vs.ReservedVid)
	require.Len(t, f.de.debits, debits, "a release is free")
	f.requireNotHeld(t, second)
	f.requireHeldBy(t, vid1, id)
	attrs, ok := f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok)
	require.Equal(t, second, attrs["former_reserved_vid"])
	require.NotContains(t, attrs, "reserved_vid")
	require.NotContains(t, attrs, "creation_fee")
	require.NoError(t, f.registerErr(9, second))
}

func TestUpdateVerifiableService_ReleaseWithNothingReserved(t *testing.T) {
	f := initFixture(t)
	corp := f.corporation(7, 1)
	id := f.register(t, 7, vid1, "")
	f.resetEvents()

	f.release(t, corp, id)
	attrs, ok := f.event(types.EventTypeUpdateVerifiableService)
	require.True(t, ok, "the event is emitted all the same")
	require.Equal(t, "1", attrs["vs_id"])
	require.NotContains(t, attrs, "former_reserved_vid")
	require.NotContains(t, attrs, "reserved_vid")
	require.Empty(t, f.de.debits)
	f.requireHeldBy(t, vid1, id)
}

func TestUpdateVerifiableService_ReserveRefused(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	own := f.register(t, 7, vid1, "")
	other := f.register(t, 8, "did:web:other.example", "")
	otherCorp := f.corporation(8, 2)
	f.reserve(t, otherCorp, other, "did:web:theirs.example")
	f.reserve(t, corp, own, "did:web:mine.example")
	sibling := f.register(t, 7, "did:web:sibling.example", "")
	debits, sends := len(f.de.debits), len(f.bank.sends)

	testCases := []struct {
		name string
		msg  types.MsgUpdateVerifiableService
		err  error
	}{
		{"the vid of the entry", types.MsgUpdateVerifiableService{VsId: own, ReservedVid: vid1}, types.ErrInvalidVid},
		{"the vid of another entry of the corporation", types.MsgUpdateVerifiableService{VsId: own, ReservedVid: "did:web:sibling.example"}, types.ErrVidTaken},
		{"the vid of another corporation", types.MsgUpdateVerifiableService{VsId: own, ReservedVid: "did:web:other.example"}, types.ErrVidTaken},
		{"the reserved vid of another corporation", types.MsgUpdateVerifiableService{VsId: own, ReservedVid: "did:web:theirs.example"}, types.ErrVidTaken},
		{"the reserved vid of another entry of the corporation", types.MsgUpdateVerifiableService{VsId: sibling, ReservedVid: "did:web:mine.example"}, types.ErrVidTaken},
		{"not a DID", types.MsgUpdateVerifiableService{VsId: own, ReservedVid: "https://example.com/a"}, types.ErrInvalidVid},
		{"a DID URL", types.MsgUpdateVerifiableService{VsId: own, ReservedVid: "did:web:x#key-1"}, types.ErrInvalidVid},
		{"lower-case percent-encoding", types.MsgUpdateVerifiableService{VsId: own, ReservedVid: "did:web:a%2fb"}, types.ErrInvalidVid},
		{"reserve and release", types.MsgUpdateVerifiableService{VsId: own, ReservedVid: "did:web:new.example", ReleaseReservedVid: true}, types.ErrInvalidRequest},
		{"an entry of another corporation", types.MsgUpdateVerifiableService{VsId: other, ReservedVid: "did:web:new.example"}, types.ErrNotOwner},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			msg := tc.msg
			msg.Corporation, msg.Signer = corp, corp
			_, err := ms.UpdateVerifiableService(f.ctx, &msg)
			require.ErrorIs(t, err, tc.err)
			require.Len(t, f.de.debits, debits)
			require.Len(t, f.bank.sends, sends)
			vs, err := f.keeper.GetVerifiableService(f.ctx, own)
			require.NoError(t, err)
			require.Equal(t, "did:web:mine.example", vs.ReservedVid)
		})
	}
}

func TestUpdateVerifiableService_ReserveFee(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	delegate := addr(6, false).String()
	f.de.authz[delegateKey{7, delegate}] = true
	id := f.register(t, 7, vid1, "")
	msg := &types.MsgUpdateVerifiableService{Corporation: corp, Signer: delegate, VsId: id, ReservedVid: "did:web:next.example"}
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 100))

	// The funding account must cover the fee, and a delegate's spend limit too.
	f.de.debitErr = errors.New("cannot pay")
	_, err := ms.UpdateVerifiableService(f.ctx, msg)
	require.ErrorIs(t, err, f.de.debitErr)
	f.de.debitErr = nil
	f.de.consumeErr = errors.New("spend limit exceeded")
	_, err = ms.UpdateVerifiableService(f.ctx, msg)
	require.ErrorIs(t, err, f.de.consumeErr)
	f.de.consumeErr = nil
	f.xr.rateErr = errors.New("rate is expired")
	_, err = ms.UpdateVerifiableService(f.ctx, msg)
	require.ErrorIs(t, err, f.xr.rateErr)
	f.requireNotHeld(t, msg.ReservedVid)
	require.Empty(t, f.bank.sends[1:])

	// A delegate pays through its spend limit, as the registration does.
	f.xr.rateErr = nil
	f.de.consumed = nil
	_, err = ms.UpdateVerifiableService(f.ctx, msg)
	require.NoError(t, err)
	require.Equal(t, []consumed{{7, delegate, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE, fee}}, f.de.consumed)
	attrs, _ := f.event(types.EventTypeUpdateVerifiableService)
	require.NotContains(t, attrs, "msg")

	// A release is not a debit: the spend limit is not touched.
	f.de.consumed = nil
	_, err = ms.UpdateVerifiableService(f.ctx, &types.MsgUpdateVerifiableService{Corporation: corp, Signer: delegate, VsId: id, ReleaseReservedVid: true})
	require.NoError(t, err)
	require.Empty(t, f.de.consumed)

	// vs_creation_fee 0 needs no rate and moves nothing.
	gs := types.DefaultGenesis()
	gs.Params.VsCreationFee = 0
	require.NoError(t, f.keeper.Params.Set(f.ctx, gs.Params))
	f.xr.rateErr = errors.New("rate is expired")
	sends := len(f.bank.sends)
	f.resetEvents()
	_, err = ms.UpdateVerifiableService(f.ctx, msg)
	require.NoError(t, err)
	require.Len(t, f.bank.sends, sends)
	attrs, _ = f.event(types.EventTypeUpdateVerifiableService)
	require.Equal(t, "0", attrs["creation_fee"])
	require.NotContains(t, attrs, "funding_account")
}

// [MOD-VS-MSG-2-2-1]: unlike Register, Update has no bar test, so a barred
// corporation can still reserve the identifier it rotates away to.
func TestUpdateVerifiableService_BarredCorporationMayReserve(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	corp := f.corporation(7, 1)
	id := f.register(t, 7, vid1, "")
	f.td.barred[7] = true

	_, err := ms.RegisterVerifiableService(f.ctx, &types.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:new.example"})
	require.ErrorIs(t, err, types.ErrCorporationBarred)
	f.reserve(t, corp, id, "did:web:next.example")
	f.requireHeldBy(t, "did:web:next.example", id)
}
