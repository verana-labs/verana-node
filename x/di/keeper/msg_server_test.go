package keeper_test

import (
	"strings"
	"testing"

	errorsmod "cosmossdk.io/errors"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	"github.com/cosmos/cosmos-sdk/runtime"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	moduletestutil "github.com/cosmos/cosmos-sdk/types/module/testutil"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/di/keeper"
	module "github.com/verana-labs/verana-node/x/di/module"
	"github.com/verana-labs/verana-node/x/di/types"
)

// initFixtureWithMock creates a test fixture with a MockDelegationKeeper wired in.
func initFixtureWithMock(t *testing.T, mock *keepertest.MockDelegationKeeper) *fixture {
	t.Helper()

	encCfg := moduletestutil.MakeTestEncodingConfig(module.AppModule{})
	addrCodec := addresscodec.NewBech32Codec(sdk.GetConfig().GetBech32AccountAddrPrefix())
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)

	storeService := runtime.NewKVStoreService(storeKey)
	ctx := testutil.DefaultContextWithDB(t, storeKey, storetypes.NewTransientStoreKey("transient_test")).Ctx

	authority := authtypes.NewModuleAddress("council")

	corpKeeper := newMockCorpKeeper()
	k := keeper.NewKeeper(
		storeService,
		encCfg.Codec,
		addrCodec,
		authority,
		mock,
		corpKeeper,
	)

	return &fixture{
		ctx:          ctx,
		keeper:       k,
		addressCodec: addrCodec,
		corpKeeper:   corpKeeper,
	}
}

func TestStoreDigest_HappyPath(t *testing.T) {
	mock := &keepertest.MockDelegationKeeper{}
	f := initFixtureWithMock(t, mock)
	ms := keeper.NewMsgServerImpl(f.keeper)

	authority := sdk.AccAddress([]byte("authority_address_")).String()
	delegate := sdk.AccAddress([]byte("delegate_address__")).String()
	digest := "sha256-abc123def456"

	resp, err := ms.StoreDigest(f.ctx, &types.MsgStoreDigest{
		Corporation: authority,
		Signer:      delegate,
		Digest:      digest,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	// Verify digest was stored
	stored, err := f.keeper.Digests.Get(f.ctx, digest)
	require.NoError(t, err)
	require.Equal(t, digest, stored.Digest)
}

func TestStoreDigest_EmptyDigest(t *testing.T) {
	// ValidateBasic is called before the handler in a real chain, so test it directly.
	authority := sdk.AccAddress([]byte("authority_address_")).String()
	delegate := sdk.AccAddress([]byte("delegate_address__")).String()

	msg := &types.MsgStoreDigest{
		Corporation: authority,
		Signer:      delegate,
		Digest:      "",
	}
	err := msg.ValidateBasic()
	require.Error(t, err)
	require.ErrorIs(t, err, types.ErrDigestEmpty)
}

func TestStoreDigest_InvalidCorporation(t *testing.T) {
	msg := &types.MsgStoreDigest{
		Corporation: "bad-address",
		Signer:      sdk.AccAddress([]byte("delegate_address__")).String(),
		Digest:      "sha256-abc123",
	}
	err := msg.ValidateBasic()
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid corporation address")
}

func TestStoreDigest_InvalidSigner(t *testing.T) {
	msg := &types.MsgStoreDigest{
		Corporation: sdk.AccAddress([]byte("authority_address_")).String(),
		Signer:      "bad-delegate",
		Digest:      "sha256-abc123",
	}
	err := msg.ValidateBasic()
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid signer address")
}

func TestStoreDigest_AuthzFailure(t *testing.T) {
	mock := &keepertest.MockDelegationKeeper{
		ErrToReturn: detypes.ErrAuthzNotFound,
	}
	f := initFixtureWithMock(t, mock)
	ms := keeper.NewMsgServerImpl(f.keeper)

	authority := sdk.AccAddress([]byte("authority_address_")).String()
	delegate := sdk.AccAddress([]byte("delegate_address__")).String()

	resp, err := ms.StoreDigest(f.ctx, &types.MsgStoreDigest{
		Corporation: authority,
		Signer:      delegate,
		Digest:      "sha256-abc123",
	})
	require.Error(t, err)
	require.Nil(t, resp)
	require.Contains(t, err.Error(), "authorization check failed")
	codespace, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, detypes.ModuleName, codespace)
	require.Equal(t, detypes.ErrAuthzNotFound.ABCICode(), code)
}

func TestStoreDigest_AuthzSuccess(t *testing.T) {
	// MockDelegationKeeper with nil ErrToReturn → authorization passes.
	mock := &keepertest.MockDelegationKeeper{}
	f := initFixtureWithMock(t, mock)
	ms := keeper.NewMsgServerImpl(f.keeper)

	authority := sdk.AccAddress([]byte("authority_address_")).String()
	delegate := sdk.AccAddress([]byte("delegate_address__")).String()
	digest := "sha256-authzsuccess"

	resp, err := ms.StoreDigest(f.ctx, &types.MsgStoreDigest{
		Corporation: authority,
		Signer:      delegate,
		Digest:      digest,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	// Verify state
	stored, err := f.keeper.Digests.Get(f.ctx, digest)
	require.NoError(t, err)
	require.Equal(t, digest, stored.Digest)
}

func TestStoreDigest_DuplicateDigest(t *testing.T) {
	mock := &keepertest.MockDelegationKeeper{}
	f := initFixtureWithMock(t, mock)
	ms := keeper.NewMsgServerImpl(f.keeper)

	authority := sdk.AccAddress([]byte("authority_address_")).String()
	delegate := sdk.AccAddress([]byte("delegate_address__")).String()
	digest := "sha256-duplicate"

	msg := &types.MsgStoreDigest{
		Corporation: authority,
		Signer:      delegate,
		Digest:      digest,
	}

	// Store first time
	resp, err := ms.StoreDigest(f.ctx, msg)
	require.NoError(t, err)
	require.NotNil(t, resp)

	// Store second time — idempotent no-op success (spec MOD-DI-MSG-1-3).
	resp2, err := ms.StoreDigest(f.ctx, msg)
	require.NoError(t, err)
	require.NotNil(t, resp2)

	// Verify digest still present
	stored, err := f.keeper.Digests.Get(f.ctx, digest)
	require.NoError(t, err)
	require.Equal(t, digest, stored.Digest)
}

func TestStoreDigestModuleCall(t *testing.T) {
	// StoreDigestModuleCall bypasses AUTHZ, so nil delegation keeper is fine.
	f := initFixture(t)

	authority := sdk.AccAddress([]byte("authority_address_")).String()

	testCases := []struct {
		name      string
		authority string
		digest    string
		wantErr   bool
		errMsg    string
	}{
		{
			name:      "valid digest stored",
			authority: authority,
			digest:    "sha256-modulecall",
			wantErr:   false,
		},
		{
			name:      "empty digest rejected",
			authority: authority,
			digest:    "",
			wantErr:   true,
			errMsg:    "digest must not be empty",
		},
		{
			// digest is opaque per [MOD-DI-MSG-1-1]: no format is imposed.
			name:      "non-SRI digest accepted",
			authority: authority,
			digest:    "not-a-valid-sri",
			wantErr:   false,
		},
		{
			name:      "over-length digest rejected",
			authority: authority,
			digest:    strings.Repeat("a", 257),
			wantErr:   true,
			errMsg:    "exceeds maximum length",
		},
		{
			name:      "duplicate digest is idempotent no-op",
			authority: authority,
			digest:    "sha256-modulecall",
			wantErr:   false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := f.keeper.StoreDigestModuleCall(f.ctx, tc.authority, tc.digest)
			if tc.wantErr {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.errMsg)
			} else {
				require.NoError(t, err)

				// Verify state
				stored, err := f.keeper.Digests.Get(f.ctx, tc.digest)
				require.NoError(t, err)
				require.Equal(t, tc.digest, stored.Digest)
			}
		})
	}
}
