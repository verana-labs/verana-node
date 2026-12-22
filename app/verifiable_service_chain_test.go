package app_test

import (
	"encoding/json"
	"testing"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/authz"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/app"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// withVerifiableServices adds entries after the genesis corporations' own, under the next ids.
func withVerifiableServices(t *testing.T, a *app.App, gs map[string]json.RawMessage, entries ...vstypes.VerifiableService) {
	t.Helper()
	mutate(t, a, gs, vstypes.ModuleName, func(s *vstypes.GenesisState) {
		for _, e := range entries {
			e.Id = s.NextVerifiableServiceId
			s.NextVerifiableServiceId++
			s.VerifiableServices = append(s.VerifiableServices, e)
		}
	})
}

func TestInitChain_VerifiableServices(t *testing.T) {
	genesis := time.Unix(0, 0).UTC()
	for name, tc := range map[string]struct {
		entry func(corps []corp) vstypes.VerifiableService
		err   string
	}{
		"entry of a corporation": {
			entry: func(corps []corp) vstypes.VerifiableService {
				return vstypes.VerifiableService{Id: 1, CorporationId: 1, Vid: "did:web:one.example", VsAccount: corps[1].member().String(), Created: genesis}
			},
		},
		"owner does not exist": {
			entry: func([]corp) vstypes.VerifiableService {
				return vstypes.VerifiableService{Id: 1, CorporationId: 99, Vid: "did:web:one.example", Created: genesis}
			},
			err: "corporation 99 does not exist",
		},
		"vs_account is the owner's policy address": {
			entry: func(corps []corp) vstypes.VerifiableService {
				return vstypes.VerifiableService{Id: 1, CorporationId: 1, Vid: "did:web:one.example", VsAccount: corps[0].policy.String(), Created: genesis}
			},
			err: "vs_account is the policy_address of corporation 1",
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newTestApp(t)
			gs, corps := councilGenesis(t, a, 3)
			withVerifiableServices(t, a, gs, tc.entry(corps))
			err := initChain(t, a, gs)
			if tc.err == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.err)
		})
	}
}

// vsChain starts a council chain whose genesis exchange rate prices the registration deposit.
func vsChain(t *testing.T) (*liveChain, []corp) {
	t.Helper()
	a := newTestApp(t)
	gs, corps := councilGenesis(t, a, 3)
	genesis := time.Unix(0, 0).UTC()
	mutate(t, a, gs, xrtypes.ModuleName, func(s *xrtypes.GenesisState) {
		s.ExchangeRates = []xrtypes.ExchangeRate{{
			Id: 1, BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
			QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
			Rate: 10_000, RateScale: 4, AnchorRate: 10_000, ValidityDuration: time.Hour, Expires: genesis.Add(time.Hour), State: true, Updated: genesis,
		}}
		s.NextExchangeRateId = 1
	})
	require.NoError(t, initChain(t, a, gs))
	c := &liveChain{app: a, now: genesis}
	c.block(t)
	return c, corps
}

// lastVsID is the id of the entry registered last; the genesis corporations hold the first ones.
func lastVsID(t *testing.T, c *liveChain) uint64 {
	t.Helper()
	id, err := c.app.VsKeeper.NextID.Peek(c.app.NewContext(true))
	require.NoError(t, err)
	return id
}

// Register, Update and Rotate run through a corporation's own group proposal.
func TestGroupPath_VerifiableServiceMessages(t *testing.T) {
	c, corps := vsChain(t)
	co := corps[1]
	policy := co.policy.String()
	account := corps[2].member().String()
	id := lastVsID(t, c) + 1
	for _, tc := range []struct {
		msg   sdk.Msg
		event string
	}{
		{&vstypes.MsgRegisterVerifiableService{Corporation: policy, Signer: policy, Vid: "did:web:group.example"}, vstypes.EventTypeRegisterVerifiableService},
		{&vstypes.MsgUpdateVerifiableService{Corporation: policy, Signer: policy, VsId: id, VsAccount: account, ReservedVid: "did:web:rotated.example"}, vstypes.EventTypeUpdateVerifiableService},
		{&vstypes.MsgRotateVerifiableIdentifier{Signer: policy, VsId: id, Vid: "did:web:rotated.example"}, vstypes.EventTypeRotateVerifiableIdentifier},
	} {
		res := c.block(t, c.asCorp(t, co, tc.msg)).TxResults[0]
		requireExecuted(t, res)
		requireMsgEvent(t, c, res, tc.event, tc.msg, true)
	}

	vs, err := c.app.VsKeeper.GetVerifiableService(c.app.NewContext(true), id)
	require.NoError(t, err)
	require.Equal(t, uint64(2), vs.CorporationId)
	require.Equal(t, "did:web:rotated.example", vs.Vid)
	require.Equal(t, "did:web:group.example", vs.ReservedVid)
	require.Equal(t, account, vs.VsAccount)
}

// Rotate is not delegable: a key holding the corporation's x/authz grant cannot run it.
func TestGroupPath_RotateOnlyThroughOwnProposal(t *testing.T) {
	c, corps := vsChain(t)
	co, key := corps[1], corps[0]
	policy := co.policy.String()
	requireExecuted(t, c.block(t, c.asCorp(t, co, &vstypes.MsgRegisterVerifiableService{Corporation: policy, Signer: policy, Vid: "did:web:own.example"})).TxResults[0])
	id := lastVsID(t, c)
	requireExecuted(t, c.block(t, c.asCorp(t, co, &vstypes.MsgUpdateVerifiableService{Corporation: policy, Signer: policy, VsId: id, ReservedVid: "did:web:by-key.example"})).TxResults[0])
	rotate := &vstypes.MsgRotateVerifiableIdentifier{Signer: policy, VsId: id, Vid: "did:web:by-key.example"}

	grant, err := authz.NewMsgGrant(co.policy, key.member(), authz.NewGenericAuthorization(sdk.MsgTypeURL(rotate)), nil)
	require.NoError(t, err)
	requireExecuted(t, c.block(t, c.asCorp(t, co, grant)).TxResults[0])
	exec := authz.NewMsgExec(key.member(), []sdk.Msg{rotate})
	res := c.block(t, c.signed(t, key.key, &exec)).TxResults[0]
	require.Equal(t, sdkerrors.ErrUnauthorized.Codespace(), res.Codespace, res.Log)
	require.Equal(t, sdkerrors.ErrUnauthorized.ABCICode(), res.Code, res.Log)
	require.Contains(t, res.Log, "must be executed through a proposal of "+policy)
	vs, err := c.app.VsKeeper.GetVerifiableService(c.app.NewContext(true), rotate.VsId)
	require.NoError(t, err)
	require.Equal(t, "did:web:own.example", vs.Vid)

	requireExecuted(t, c.block(t, c.asCorp(t, co, rotate)).TxResults[0])
}

// A VS account configuration set through a group proposal: limits in the order
// of repeated CLI flags, the budget and the fee allowance written, and the
// set_vs_account_authorization event next to the registration that carries msg.
func TestGroupPath_RegisterWithVSAccountConfiguration(t *testing.T) {
	c, corps := vsChain(t)
	co := corps[1]
	policy := co.policy.String()
	account := corps[2].member().String()
	period := time.Hour
	inFlagOrder := sdk.Coins{sdk.NewInt64Coin("uvna", 10), sdk.NewInt64Coin("uatom", 3)}
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5))
	msg := &vstypes.MsgRegisterVerifiableService{
		Corporation: policy, Signer: policy, Vid: "did:web:configured.example", VsAccount: account,
		VsAccountMsgTypes:   []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST},
		VsAccountSpendLimit: inFlagOrder, VsAccountPeriod: &period, VsAccountFeeSpendLimit: fee,
	}
	res := c.block(t, c.asCorp(t, co, msg)).TxResults[0]
	requireExecuted(t, res)
	requireMsgEvent(t, c, res, vstypes.EventTypeRegisterVerifiableService, msg, true)
	set := false
	for _, ev := range res.Events {
		if ev.Type == detypes.EventTypeSetVSAccountAuthorization {
			set = true
			require.Equal(t, account, attr(ev, detypes.AttributeKeyVsAccount))
			require.Equal(t, sdk.NewCoins(inFlagOrder...).String(), attr(ev, detypes.AttributeKeySpendLimit))
			require.Equal(t, fee.String(), attr(ev, detypes.AttributeKeyFeeAllowanceTotal))
		}
	}
	require.True(t, set, res.Log)

	ctx := c.app.NewContext(true)
	budget, found, err := c.app.VsKeeper.GetVsAccountBudget(ctx, lastVsID(t, c))
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, sdk.NewCoins(inFlagOrder...), budget.SpendLimit)
	total, err := c.app.DeKeeper.VSAccountFeeAllowance(ctx, 2, account)
	require.NoError(t, err)
	require.Equal(t, fee, total)
}
