package app

import (
	"testing"
	"time"

	"cosmossdk.io/collections"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"

	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	eckeeper "github.com/verana-labs/verana-node/x/ec/keeper"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// Create and Update Ecosystem through the wired keepers: the service entry in
// x/vs, AUTHZ-CHECK-1 and FUND-CHECK-1 in x/de, the genesis rate in x/xr and
// the creation fee paid into the distribution pool.
func TestCreateEcosystem_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	rate := xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, rate))
	params := a.EcosystemKeeper.GetParams(ctx)
	params.EcosystemCreationFee = 10
	require.NoError(t, a.EcosystemKeeper.SetParams(ctx, params))
	corp := e.corp.String()
	vsMs := vskeeper.NewMsgServerImpl(a.VsKeeper)
	first, err := vsMs.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:eco.example"})
	require.NoError(t, err)
	second, err := vsMs.RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{Corporation: corp, Signer: corp, Vid: "did:web:eco-next.example"})
	require.NoError(t, err)
	ms := eckeeper.NewMsgServerImpl(a.EcosystemKeeper)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	balance := func(addr sdk.AccAddress) int64 { return a.BankKeeper.GetBalance(ctx, addr, "uvna").Amount.Int64() }
	corpBefore, poolBefore := balance(e.corp), balance(pool)

	// The corporation as signer, as its group proposal executes it.
	create := &ectypes.MsgCreateEcosystem{
		Corporation: corp, Signer: corp, VsId: first.Id, Language: "en",
		DocUrl: "https://eco.example/gf.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb",
	}
	resp, err := ms.CreateEcosystem(ctx, create)
	require.NoError(t, err)
	owner, err := a.EcosystemKeeper.EcosystemCorporationID(ctx, resp.EcosystemId)
	require.NoError(t, err)
	require.Equal(t, uint64(4), owner)
	require.Equal(t, corpBefore-30, balance(e.corp))
	require.Equal(t, poolBefore+30, balance(pool))
	var funding string
	for _, ev := range ctx.EventManager().Events() {
		for _, attr := range ev.Attributes {
			if ev.Type == ectypes.EventTypeCreateEcosystem && attr.Key == ectypes.AttributeKeyFundingAccount {
				funding = attr.Value
			}
		}
	}
	require.Equal(t, corp, funding)

	// Delegate path: the deposit is the delegate's consumed amount.
	delegate := e.execAddr()
	require.NoError(t, a.DeKeeper.DelegateAuthorizations.Set(ctx, collections.Join(uint64(4), delegate), detypes.DelegateAuthorization{
		MsgTypes:       []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, detypes.MsgType_MSG_TYPE_UPDATE_ECOSYSTEM},
		SpendLimit:     sdk.NewCoins(sdk.NewInt64Coin("uvna", 40)),
		RemainingSpend: sdk.NewCoins(sdk.NewInt64Coin("uvna", 40)),
	}))
	create.Signer = delegate.String()
	_, err = ms.CreateEcosystem(ctx, create)
	require.NoError(t, err)
	require.Equal(t, corpBefore-60, balance(e.corp))
	require.Equal(t, poolBefore+60, balance(pool))
	da, err := a.DeKeeper.DelegateAuthorizations.Get(ctx, collections.Join(uint64(4), delegate))
	require.NoError(t, err)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 10)), da.RemainingSpend)

	// The delegate's remaining spend no longer covers a third deposit.
	_, err = ms.CreateEcosystem(ctx, create)
	require.ErrorIs(t, err, detypes.ErrAuthzSpendLimitExceeded)
	codespace, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, detypes.ModuleName, codespace)
	require.Equal(t, detypes.ErrAuthzSpendLimitExceeded.ABCICode(), code)

	// Update moves the ecosystem to another entry of its corporation and debits nothing.
	_, err = ms.UpdateEcosystem(ctx, &ectypes.MsgUpdateEcosystem{Corporation: corp, Signer: delegate.String(), Id: resp.EcosystemId, VsId: second.Id})
	require.NoError(t, err)
	ec, err := a.EcosystemKeeper.GetEcosystem(ctx, resp.EcosystemId)
	require.NoError(t, err)
	require.Equal(t, second.Id, ec.VsId)
	require.Equal(t, corpBefore-60, balance(e.corp))

	// An expired genesis rate refuses a fee greater than 0.
	rate.Expires = ctx.BlockTime().Unix()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, rate))
	create.Signer = corp
	_, err = ms.CreateEcosystem(ctx, create)
	require.ErrorIs(t, err, xrtypes.ErrExchangeRateExpired)
	require.Equal(t, poolBefore+60, balance(pool))

	// A fee of 0, the default, needs no usable rate and debits nothing.
	params.EcosystemCreationFee = 0
	require.NoError(t, a.EcosystemKeeper.SetParams(ctx, params))
	_, err = ms.CreateEcosystem(ctx, create)
	require.NoError(t, err)
	require.Equal(t, poolBefore+60, balance(pool))
}
