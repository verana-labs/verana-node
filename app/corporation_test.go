package app

import (
	"testing"
	"time"

	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/query"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	vskeeper "github.com/verana-labs/verana-node/x/vs/keeper"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
	xrtypes "github.com/verana-labs/verana-node/x/xr/types"
)

// Create Corporation, Set Sponsor, a sponsored deposit and Update Corporation
// through the wired keepers.
func TestCorporationLifecycle_App(t *testing.T) {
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
	// the environment writes corporation 4 directly
	require.NoError(t, a.CoKeeper.Counter.Set(ctx, "co", 4))
	ngf, err := a.GfKeeper.NetworkGFVersionInForce(ctx)
	require.NoError(t, err)
	pool := authtypes.NewModuleAddress(dstypes.ModuleName)
	balance := func(addr sdk.AccAddress) int64 { return a.BankKeeper.GetBalance(ctx, addr, "uvna").Amount.Int64() }
	policy, err := cdctypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
	require.NoError(t, err)
	create := &cotypes.MsgCreateCorporation{
		Signer: e.other.String(), Members: []cotypes.Member{{Address: e.opAddr().String(), Weight: "1"}}, DecisionPolicy: policy,
		Vid: "did:web:new.example", Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha256-aGVsbG8=", NgfVersion: ngf + 1,
	}
	cms := cokeeper.NewMsgServerImpl(a.CoKeeper)

	_, err = cms.CreateCorporation(ctx, create)
	require.ErrorIs(t, err, cotypes.ErrNgfVersionNotInForce)

	// The signer pays the registration deposit of the corporation's own entry.
	create.NgfVersion = ngf
	signerBefore, poolBefore := balance(e.other), balance(pool)
	resp, err := cms.CreateCorporation(ctx, create)
	require.NoError(t, err)
	require.Equal(t, signerBefore-30, balance(e.other))
	require.Equal(t, poolBefore+30, balance(pool))
	vs, err := a.VsKeeper.GetVerifiableService(ctx, resp.VsId)
	require.NoError(t, err)
	require.Equal(t, resp.CorporationId, vs.CorporationId)
	require.Equal(t, create.Vid, vs.Vid)
	co, err := a.CoKeeper.GetCorporationByPolicyAddress(ctx, resp.PolicyAddress)
	require.NoError(t, err)
	require.Equal(t, resp.VsId, co.VsId)
	require.Equal(t, ngf, co.AcceptedNgfVersion)
	require.NotContains(t, coEventAttrs(ctx, cotypes.EventTypeCreateCorporation), "msg")

	// Corporation 4 sponsors the new corporation, which elects it through its group.
	_, err = cms.SetSponsor(ctx, &cotypes.MsgSetSponsor{Signer: resp.PolicyAddress, SponsorCorporationId: 4})
	require.ErrorIs(t, err, cotypes.ErrInvalidSponsor)
	_, err = dekeeper.NewMsgServerImpl(a.DeKeeper).GrantSponsorship(ctx, &detypes.MsgGrantSponsorship{Signer: e.corp.String(), SponsoredCorporationId: resp.CorporationId})
	require.NoError(t, err)
	_, err = cms.SetSponsor(ctx, &cotypes.MsgSetSponsor{Signer: resp.PolicyAddress, SponsorCorporationId: 4})
	require.NoError(t, err)

	// Its next deposit is paid by its sponsor.
	corpAddr := sdk.MustAccAddressFromBech32(resp.PolicyAddress)
	sponsorBefore, ownBefore := balance(e.corp), balance(corpAddr)
	reg, err := vskeeper.NewMsgServerImpl(a.VsKeeper).RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: resp.PolicyAddress, Signer: resp.PolicyAddress, Vid: "did:web:second.new.example",
	})
	require.NoError(t, err)
	require.Equal(t, sponsorBefore-30, balance(e.corp))
	require.Equal(t, ownBefore, balance(corpAddr))

	// Update Corporation points it at its new entry, never at another corporation's.
	_, err = cms.UpdateCorporation(ctx, &cotypes.MsgUpdateCorporation{Corporation: resp.PolicyAddress, Signer: resp.PolicyAddress, VsId: 1})
	require.ErrorIs(t, err, cotypes.ErrVerifiableServiceNotOwned)
	_, err = cms.UpdateCorporation(ctx, &cotypes.MsgUpdateCorporation{Corporation: resp.PolicyAddress, Signer: resp.PolicyAddress, VsId: reg.Id})
	require.NoError(t, err)
	co, err = a.CoKeeper.GetCorporation(ctx, resp.CorporationId)
	require.NoError(t, err)
	require.Equal(t, reg.Id, co.VsId)
	require.Equal(t, uint64(4), co.SponsorCorporationId)

	// A signer that cannot pay the deposit is refused before any group exists.
	groups := func() uint64 {
		res, err := a.GroupKeeper.Groups(ctx, &group.QueryGroupsRequest{Pagination: &query.PageRequest{CountTotal: true}})
		require.NoError(t, err)
		return res.Pagination.Total
	}
	before := groups()
	require.NotZero(t, before)
	create.Signer, create.Vid = sdk.AccAddress(make([]byte, 20)).String(), "did:web:third.new.example"
	_, err = cms.CreateCorporation(ctx, create)
	require.ErrorIs(t, err, sdkerrors.ErrInsufficientFunds)
	require.Equal(t, before, groups())

	// Signed by a corporation's policy, the creation ran through a proposal and the event carries the message.
	newPolicy := sdk.MustAccAddressFromBech32(resp.PolicyAddress)
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.other, newPolicy, sdk.NewCoins(sdk.NewInt64Coin("uvna", 30))))
	ctx = ctx.WithEventManager(sdk.NewEventManager())
	create.Signer = resp.PolicyAddress
	_, err = cms.CreateCorporation(ctx, create)
	require.NoError(t, err)
	require.Contains(t, coEventAttrs(ctx, cotypes.EventTypeCreateCorporation)["msg"], `"signer":"`+resp.PolicyAddress+`"`)
}

func coEventAttrs(ctx sdk.Context, typ string) map[string]string {
	out := map[string]string{}
	for _, e := range ctx.EventManager().Events() {
		if e.Type == typ {
			for _, a := range e.Attributes {
				out[a.Key] = a.Value
			}
		}
	}
	return out
}

// Create Corporation with a VS account configuration sets it on the new entry
// through MOD-DE-MSG-5: the budget and the fee allowance from the new policy.
func TestCreateCorporation_VsAccountConfig_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 77, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	require.NoError(t, a.CoKeeper.Counter.Set(ctx, "co", 4))
	ngf, err := a.GfKeeper.NetworkGFVersionInForce(ctx)
	require.NoError(t, err)
	policy, err := cdctypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
	require.NoError(t, err)
	account := sdk.AccAddress([]byte("vs_account_new______"))
	resp, err := cokeeper.NewMsgServerImpl(a.CoKeeper).CreateCorporation(ctx, &cotypes.MsgCreateCorporation{
		Signer: e.other.String(), Members: []cotypes.Member{{Address: e.opAddr().String(), Weight: "1"}}, DecisionPolicy: policy,
		Vid: "did:web:configured.example", Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha256-aGVsbG8=", NgfVersion: ngf,
		VsAccount: account.String(), VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER},
		VsAccountSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 70)), VsAccountFeeSpendLimit: sdk.NewCoins(sdk.NewInt64Coin("uvna", 40)),
	})
	require.NoError(t, err)

	vs, err := a.VsKeeper.GetVerifiableService(ctx, resp.VsId)
	require.NoError(t, err)
	require.Equal(t, account.String(), vs.VsAccount)
	require.Equal(t, []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}, vs.MsgTypes)
	budget, found, err := a.VsKeeper.GetVsAccountBudget(ctx, resp.VsId)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, sdk.NewCoins(sdk.NewInt64Coin("uvna", 70)), budget.SpendLimit)
	allowance, err := a.FeeGrantKeeper.GetAllowance(ctx, sdk.MustAccAddressFromBech32(resp.PolicyAddress), account)
	require.NoError(t, err)
	require.NotNil(t, allowance)
}
