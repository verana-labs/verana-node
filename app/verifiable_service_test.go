package app

import (
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// Register Verifiable Service through the wired keepers: AUTHZ-CHECK-5 in x/co,
// AUTHZ-CHECK-1 and FUND-CHECK-1 in x/de, the genesis rate in x/xr and the
// deposit paid into the distribution pool.
func TestRegisterVerifiableService_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 77, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	params, err := a.VsKeeper.Params.Get(ctx)
	require.NoError(t, err)
	params.VsRegistrationDeposit = 10
	require.NoError(t, a.VsKeeper.Params.Set(ctx, params))
	ms := vskeeper.NewMsgServerImpl(a.VsKeeper)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	balance := func(addr sdk.AccAddress) int64 { return a.BankKeeper.GetBalance(ctx, addr, "uvna").Amount.Int64() }
	corpBefore, poolBefore := balance(e.corp), balance(pool)

	// Group-proposal path.
	resp, err := ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: e.corp.String(), Signer: e.corp.String(), Vid: "did:web:corp.example", VsAccount: e.opAddr().String(),
	})
	require.NoError(t, err)
	vs, err := a.VsKeeper.GetVerifiableService(ctx, resp.Id)
	require.NoError(t, err)
	require.Equal(t, uint64(4), vs.CorporationId)
	require.Equal(t, corpBefore-30, balance(e.corp))
	require.Equal(t, poolBefore+30, balance(pool))

	// Delegate path: refused without an authorization, then debited from the corporation.
	delegate := e.execAddr()
	msg := &vstypes.MsgRegisterVerifiableService{Corporation: e.corp.String(), Signer: delegate.String(), Vid: "did:web:second.example"}
	_, err = ms.RegisterVerifiableService(ctx, msg)
	require.ErrorIs(t, err, detypes.ErrAuthzNotFound)
	require.NoError(t, a.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(4), delegate), detypes.DelegateAuthorization{
		MsgTypes:       []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE},
		SpendLimit:     sdk.NewCoins(sdk.NewInt64Coin("uvna", 40)),
		RemainingSpend: sdk.NewCoins(sdk.NewInt64Coin("uvna", 40)),
	}))
	_, err = ms.RegisterVerifiableService(ctx, msg)
	require.NoError(t, err)
	require.Equal(t, corpBefore-60, balance(e.corp))
	require.Equal(t, poolBefore+60, balance(pool))
	da, err := a.DeKeeper.DelegateAuthorizations.Get(ctx, collections.Join(uint64(4), delegate))
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), da.RemainingSpend)

	// The delegate's remaining spend no longer covers a third deposit.
	_, err = ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: e.corp.String(), Signer: delegate.String(), Vid: "did:web:third.example",
	})
	require.ErrorIs(t, err, detypes.ErrAuthzSpendLimitExceeded)

	// A delegate cannot become a VS account of the corporation.
	_, err = ms.UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{
		Corporation: e.corp.String(), Signer: e.corp.String(), VsId: resp.Id, VsAccount: delegate.String(),
	})
	require.ErrorIs(t, err, vstypes.ErrInvalidVsAccount)
}
