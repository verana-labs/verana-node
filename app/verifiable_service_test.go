package app

import (
	"testing"
	"time"

	"cosmossdk.io/collections"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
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

// The VS account configuration of an entry through the wired keepers: the fee
// allowance in x/de and x/feegrant, the budget in x/vs, AUTHZ-CHECK-3 on it,
// and the exclusivity with delegate authorizations.
func TestVSAccountAuthorization_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 77, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	ms := vskeeper.NewMsgServerImpl(a.VsKeeper)
	corp := e.corp.String()
	first, second := sdk.AccAddress([]byte("vs_account_first____")), sdk.AccAddress([]byte("vs_account_second___"))
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	fee, limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5)), sdk.NewCoins(sdk.NewInt64Coin("uvna", 10))
	period := time.Hour
	allowance := func(grantee sdk.AccAddress) sdk.Coins {
		fg, err := a.DeKeeper.FeeGrants.Get(ctx, collections.Join(uint64(4), grantee.String()))
		if err != nil {
			require.ErrorIs(t, err, collections.ErrNotFound)
			_, err := a.FeeGrantKeeper.GetAllowance(ctx, e.corp, grantee)
			require.Error(t, err)
			return nil
		}
		_, err = a.FeeGrantKeeper.GetAllowance(ctx, e.corp, grantee)
		require.NoError(t, err)
		return fg.SpendLimit
	}

	resp, err := ms.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: corp, Signer: corp, Vid: "did:web:svc.example", VsAccount: first.String(),
		VsAccountMsgTypes: digest, VsAccountSpendLimit: limit, VsAccountPeriod: &period, VsAccountFeeSpendLimit: fee,
	})
	require.NoError(t, err)
	require.Equal(t, fee, allowance(first))
	budget, found, err := a.VsKeeper.GetVsAccountBudget(ctx, resp.Id)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, limit, budget.RemainingSpend)
	require.Equal(t, ctx.BlockTime().Add(period).Unix(), budget.Expiration.Unix())

	// AUTHZ-CHECK-3 on the entry, then step 6 debits the budget kept in x/vs.
	vs, err := a.VsKeeper.GetVerifiableService(ctx, resp.Id)
	require.NoError(t, err)
	view := detypes.VerifiableServiceView{Id: vs.Id, CorporationId: vs.CorporationId, VsAccount: vs.VsAccount, MsgTypes: vs.MsgTypes, Period: vs.Period, FeeSpendLimit: vs.FeeSpendLimit}
	require.NoError(t, a.DeKeeper.CheckVSAccountAuthorization(ctx, 4, first.String(), nil, &view, detypes.MsgType_MSG_TYPE_STORE_DIGEST))
	require.NoError(t, a.DeKeeper.ConsumeVSAccountSpend(ctx, resp.Id, sdk.NewCoins(sdk.NewInt64Coin("uvna", 4))))
	got, err := vskeeper.NewQueryServerImpl(a.VsKeeper).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: resp.Id})
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 6)), got.Budget.RemainingSpend)

	// The VS account cannot also be a delegate of the corporation.
	_, err = dekeeper.NewMsgServerImpl(a.DeKeeper).GrantDelegateAuthorization(ctx, &detypes.MsgGrantDelegateAuthorization{
		Corporation: corp, Signer: corp, Grantee: first.String(), MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM},
	})
	require.ErrorIs(t, err, detypes.ErrVSOperatorAuthzExists)

	// Moving the entry to another account moves the contribution and keeps the budget.
	update := &vstypes.MsgUpdateVerifiableService{
		Corporation: corp, Signer: corp, VsId: resp.Id, VsAccount: second.String(),
		VsAccountMsgTypes: digest, VsAccountSpendLimit: limit, VsAccountPeriod: &period, VsAccountFeeSpendLimit: fee,
	}
	_, err = ms.UpdateVerifiableService(ctx, update)
	require.NoError(t, err)
	require.Nil(t, allowance(first))
	require.Equal(t, fee, allowance(second))
	budget, _, err = a.VsKeeper.GetVsAccountBudget(ctx, resp.Id)
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 6)), budget.RemainingSpend)

	// Clearing the configuration revokes the allowance and deletes the budget.
	_, err = ms.UpdateVerifiableService(ctx, &vstypes.MsgUpdateVerifiableService{Corporation: corp, Signer: corp, VsId: resp.Id, VsAccount: second.String()})
	require.NoError(t, err)
	require.Nil(t, allowance(second))
	_, found, err = a.VsKeeper.GetVsAccountBudget(ctx, resp.Id)
	require.NoError(t, err)
	require.False(t, found)
}
