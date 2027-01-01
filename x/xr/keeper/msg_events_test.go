package keeper_test

import (
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/verana-labs/verana-node/testutil/keeper"
	"github.com/verana-labs/verana-node/util/events"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	"github.com/verana-labs/verana-node/x/xr/keeper"
	"github.com/verana-labs/verana-node/x/xr/types"
)

// Executed through a proposal, every xr method carries its message; signed
// directly, it does not.
func TestExchangeRateEvents_CarryMsgThroughAProposal(t *testing.T) {
	f := initFixture(t)
	ms := keeper.NewMsgServerImpl(f.keeper)
	proposal := events.WithProposal(sdk.UnwrapSDKContext(f.ctx))
	council, err := f.addressCodec.BytesToString(f.keeper.GetAuthority())
	require.NoError(t, err)
	feeder := testAccount("feeder")

	create := &types.MsgCreateExchangeRate{Signer: council, BaseAssetType: cstypes.PricingAssetType_COIN, BaseAsset: "uverana",
		QuoteAssetType: cstypes.PricingAssetType_FIAT, QuoteAsset: "EUR", Rate: 10_000, RateScale: 4, ValidityDuration: time.Hour}
	res, err := ms.CreateExchangeRate(proposal, create)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, proposal, types.EventTypeCreateExchangeRate, create)

	state := &types.MsgSetExchangeRateState{Signer: council, Id: res.Id, State: true}
	_, err = ms.SetExchangeRateState(proposal, state)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, proposal, types.EventTypeSetExchangeRateState, state)

	exp := sdk.UnwrapSDKContext(f.ctx).BlockTime().Add(time.Hour)
	grant := &types.MsgGrantExchangeRateAuthorization{Signer: council, XrId: res.Id, Feeder: feeder, Expiration: &exp}
	_, err = ms.GrantExchangeRateAuthorization(proposal, grant)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, proposal, types.EventTypeGrantExchangeRateAuthorization, grant)

	_, err = ms.UpdateExchangeRate(f.ctx, updateMsg(feeder, res.Id, 10_100))
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, f.ctx, types.EventTypeUpdateExchangeRate, nil)
	update := updateMsg(feeder, res.Id, 10_200)
	_, err = ms.UpdateExchangeRate(proposal, update)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, proposal, types.EventTypeUpdateExchangeRate, update)

	rescale := &types.MsgRescaleExchangeRate{Signer: council, Id: res.Id, RateScale: 6, RateScaleSet: true}
	_, err = ms.RescaleExchangeRate(proposal, rescale)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, proposal, types.EventTypeRescaleExchangeRate, rescale)

	revoke := &types.MsgRevokeExchangeRateAuthorization{Signer: council, XrId: res.Id, Feeder: feeder}
	_, err = ms.RevokeExchangeRateAuthorization(proposal, revoke)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, proposal, types.EventTypeRevokeExchangeRateAuthorization, revoke)

	params := &types.MsgUpdateParams{Signer: council, Params: types.DefaultParams(), Keys: []string{"twap_window"}}
	_, err = ms.UpdateParams(proposal, params)
	require.NoError(t, err)
	keepertest.RequireEventMsg(t, proposal, types.EventTypeUpdateModuleParameters, params)
}
