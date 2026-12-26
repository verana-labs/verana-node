package keeper_test

import (
	"fmt"
	"testing"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/log/v2"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/runtime"
	"github.com/cosmos/cosmos-sdk/store/v2"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/x/ec/keeper"
	"github.com/verana-labs/verana-node/x/ec/types"
)

// Valid bech32 fixtures (deterministically generated from labels).
const (
	tkCorp  = "cosmos14wcc52lpsxwuxxhqjxrhvuumhm0xr6z247un93" // corp-test-1
	tkCorpB = "cosmos1lyfknrsmxhlr7rflvuz6x7jjjpnx4s5uywj78f" // corp-test-2
	tkOp    = "cosmos1fvz0kp4jfseea3zyduu78dd5yqcwrarwtxthjn" // delegate-test
)

var blockTime = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

type fixture struct {
	k    keeper.Keeper
	ms   types.MsgServer
	qs   types.QueryServer
	ctx  sdk.Context
	del  *mockDelegation
	co   *mockCorporation
	gf   *mockGF
	vs   *mockVS
	bank *mockBank
	xr   *keepertest.RateFake
}

// newFixture registers corporations 1 (tkCorp) and 2 (tkCorpB); each owns the service entry of its own id.
func newFixture(t testing.TB) *fixture {
	t.Helper()
	f := &fixture{del: &mockDelegation{}, co: newMockCorporation(), gf: &mockGF{}, vs: newMockVS(), bank: &mockBank{}, xr: keepertest.NewRateFake()}
	f.co.register(tkCorp, 1)
	f.co.register(tkCorpB, 2)
	f.vs.owners[1] = 1
	f.vs.owners[2] = 2

	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	db := dbm.NewMemDB()
	stateStore := store.NewCommitMultiStore(db, log.NewNopLogger())
	stateStore.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	require.NoError(t, stateStore.LoadLatestVersion())

	cdc := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
	authority := authtypes.NewModuleAddress(govtypes.ModuleName).String()
	f.k = keeper.NewKeeper(cdc, runtime.NewKVStoreService(storeKey), log.NewNopLogger(), authority,
		f.bank, f.del, f.co, f.gf, f.vs, f.xr)
	f.ctx = sdk.NewContext(stateStore, cmtproto.Header{}, false, log.NewNopLogger()).
		WithBlockTime(blockTime).WithEventManager(sdk.NewEventManager())
	require.NoError(t, f.k.SetParams(f.ctx, types.DefaultParams()))
	f.ms = keeper.NewMsgServerImpl(f.k)
	f.qs = keeper.NewQueryServerImpl(f.k)
	return f
}

func validCreateMsg() *types.MsgCreateEcosystem {
	return &types.MsgCreateEcosystem{
		Corporation:  tkCorp,
		Signer:       tkOp,
		VsId:         1,
		Language:     "en",
		DocUrl:       "https://example.com/ec.pdf",
		DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb",
	}
}

// eventAttrs returns the attributes of the last event of type typ, or nil.
func eventAttrs(ctx sdk.Context, typ string) map[string]string {
	var out map[string]string
	for _, e := range ctx.EventManager().Events() {
		if e.Type != typ {
			continue
		}
		out = map[string]string{}
		for _, a := range e.Attributes {
			out[a.Key] = a.Value
		}
	}
	return out
}

// requireRegisteredError asserts that err is want and keeps want's ABCI codespace and code.
func requireRegisteredError(t *testing.T, err, want error) {
	t.Helper()
	require.ErrorIs(t, err, want)
	wantSpace, wantCode, _ := errorsmod.ABCIInfo(want, false)
	space, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, wantSpace+"/"+fmt.Sprint(wantCode), space+"/"+fmt.Sprint(code))
}
