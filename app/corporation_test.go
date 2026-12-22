package app

import (
	"strings"
	"testing"
	"time"

	"cosmossdk.io/math"
	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/query"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/require"
	"github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/util/events"
	cokeeper "github.com/verana-labs/verana-node/x/co/keeper"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	cstypes "github.com/verana-labs/verana-node/x/cs/types"
	dekeeper "github.com/verana-labs/verana-node/x/de/keeper"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	dstypes "github.com/verana-labs/verana-node/x/ds/types"
	gfkeeper "github.com/verana-labs/verana-node/x/gf/keeper"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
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
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, xrtypes.ExchangeRateRecord{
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
		Vid: "did:web:new.example", Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", NgfVersion: ngf + 1,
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
	corpAddr := sdk.MustAccAddressFromBech32(resp.PolicyAddress)
	_, err = cms.SetSponsor(events.WithProposalPolicy(ctx, corpAddr), &cotypes.MsgSetSponsor{Signer: resp.PolicyAddress, SponsorCorporationId: 4})
	require.ErrorIs(t, err, cotypes.ErrInvalidSponsor)
	_, err = dekeeper.NewMsgServerImpl(a.DeKeeper).GrantSponsorship(events.WithProposalPolicy(ctx, e.corp), &detypes.MsgGrantSponsorship{Signer: e.corp.String(), SponsoredCorporationId: resp.CorporationId})
	require.NoError(t, err)
	_, err = cms.SetSponsor(events.WithProposalPolicy(ctx, corpAddr), &cotypes.MsgSetSponsor{Signer: resp.PolicyAddress, SponsorCorporationId: 4})
	require.NoError(t, err)

	// Its next deposit is paid by its sponsor.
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

	// Run through a proposal of a corporation's policy, the event carries the message.
	require.NoError(t, a.BankKeeper.SendCoins(ctx, e.other, corpAddr, sdk.NewCoins(sdk.NewInt64Coin("uvna", 30))))
	ctx = ctx.WithEventManager(sdk.NewEventManager())
	create.Signer = resp.PolicyAddress
	_, err = cms.CreateCorporation(events.WithProposalPolicy(ctx, corpAddr), create)
	require.NoError(t, err)
	require.Contains(t, coEventAttrs(ctx, cotypes.EventTypeCreateCorporation)["msg"], `"signer":"`+resp.PolicyAddress+`"`)
}

// completeCorporation gives corporation 4, which the environment writes
// directly, the fields and the id counter the genesis checks require.
func (e *feeGranterEnv) completeCorporation(t *testing.T, ctx sdk.Context) {
	t.Helper()
	co, err := e.app.CoKeeper.GetCorporation(ctx, 4)
	require.NoError(t, err)
	vsID, err := e.app.VsKeeper.RegisterForCorporation(ctx, vstypes.CorporationView{Id: 4, PolicyAddress: co.PolicyAddress}, e.corp, "did:web:corp4.example", "", math.ZeroInt())
	require.NoError(t, err)
	co.VsId, co.Created, co.Language, co.ActiveVersion = vsID, e.now, "en", 1
	require.NoError(t, e.app.CoKeeper.SetCorporation(ctx, co))
	require.NoError(t, e.app.CoKeeper.Counter.Set(ctx, "co", 4))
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
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, xrtypes.ExchangeRateRecord{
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
		Vid: "did:web:configured.example", Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", NgfVersion: ngf,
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

// The new group policy is refused as the entry's VS account, in any spelling,
// through the wired x/group and x/vs keepers.
func TestCreateCorporation_VsAccountIsNewPolicy_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx()
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	require.NoError(t, a.CoKeeper.Counter.Set(ctx, "co", 4))
	ngf, err := a.GfKeeper.NetworkGFVersionInForce(ctx)
	require.NoError(t, err)
	policy, err := cdctypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
	require.NoError(t, err)
	create := &cotypes.MsgCreateCorporation{
		Signer: e.other.String(), Members: []cotypes.Member{{Address: e.opAddr().String(), Weight: "1"}}, DecisionPolicy: policy,
		Vid: "did:web:new.example", Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", NgfVersion: ngf,
	}
	cms := cokeeper.NewMsgServerImpl(a.CoKeeper)
	// the council's policy is the first, then one per genesis corporation
	next := poatypes.GroupPolicyAddress(poatypes.MinCouncilCorporations + 2).String()
	for _, spelling := range []string{next, strings.ToUpper(next)} {
		cctx, _ := ctx.CacheContext()
		create.VsAccount = spelling
		_, err := cms.CreateCorporation(cctx, create)
		require.ErrorIs(t, err, vstypes.ErrInvalidVsAccount)
	}
	create.VsAccount = ""
	resp, err := cms.CreateCorporation(ctx, create)
	require.NoError(t, err)
	require.Equal(t, next, resp.PolicyAddress)
}

// Set Sponsor through a passed proposal of the corporation's group, after the
// sponsor granted the Sponsorship through its own.
func TestSetSponsor_ThroughGroupProposal_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	p1, p2 := poatypes.GroupPolicyAddress(2).String(), poatypes.GroupPolicyAddress(3).String()
	c1, err := a.CoKeeper.GetCorporationByPolicyAddress(a.NewContext(true), p1)
	require.NoError(t, err)
	c2, err := a.CoKeeper.GetCorporationByPolicyAddress(a.NewContext(true), p2)
	require.NoError(t, err)
	// propose executes msg through policy's group and returns the attributes of its events.
	propose := func(policy string, msg sdk.Msg) map[string]map[string]string {
		p := &group.MsgSubmitProposal{GroupPolicyAddress: policy, Proposers: []string{e.opAddr().String()}, Title: "t", Summary: "s", Exec: group.Exec_EXEC_TRY}
		require.NoError(t, p.SetMsgs([]sdk.Msg{msg}))
		res := e.finalize(t, e.signedTx(t, e.op, nil, p))
		require.Len(t, res, 1)
		require.Zero(t, res[0].Code, res[0].Log)
		evs := map[string]map[string]string{}
		for _, ev := range res[0].Events {
			evs[ev.Type] = map[string]string{}
			for _, at := range ev.Attributes {
				evs[ev.Type][at.Key] = at.Value
			}
		}
		require.Equal(t, `"`+group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String()+`"`, evs["cosmos.group.v1.EventExec"]["result"], evs["cosmos.group.v1.EventExec"]["logs"])
		return evs
	}

	propose(p1, &detypes.MsgGrantSponsorship{Signer: p1, SponsoredCorporationId: c2.Id})
	evs := propose(p2, &cotypes.MsgSetSponsor{Signer: p2, SponsorCorporationId: c1.Id})
	got, err := a.CoKeeper.GetCorporation(a.NewContext(true), c2.Id)
	require.NoError(t, err)
	require.Equal(t, c1.Id, got.SponsorCorporationId)
	require.Contains(t, evs[cotypes.EventTypeSetSponsor]["msg"], `"signer":"`+p2+`"`)

	propose(p2, &cotypes.MsgSetSponsor{Signer: p2})
	got, err = a.CoKeeper.GetCorporation(a.NewContext(true), c2.Id)
	require.NoError(t, err)
	require.Zero(t, got.SponsorCorporationId)
}

// A state the messages evolve at a sub-second block time exports, and the
// export passes the genesis checks and imports again.
func TestCorporationGenesis_EvolvedExportImports_App(t *testing.T) {
	e := newFeeGranterEnv(t)
	a := e.app
	ctx := e.nextBlockCtx().WithBlockTime(e.now.Add(1500 * time.Millisecond))
	require.NoError(t, a.XrKeeper.ExchangeRates.Set(ctx, 1, xrtypes.ExchangeRateRecord{
		BaseAssetType: cstypes.PricingAssetType_FIAT, BaseAsset: "USD",
		QuoteAssetType: cstypes.PricingAssetType_COIN, QuoteAsset: "uvna",
		Rate: 3, ValidityDuration: 3600, Updated: e.now.Unix(), Expires: e.now.Add(time.Hour).Unix(), State: true,
	}))
	e.completeCorporation(t, ctx)

	ngf, err := a.GfKeeper.NetworkGFVersionInForce(ctx)
	require.NoError(t, err)
	policy, err := cdctypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Hour}})
	require.NoError(t, err)
	cms := cokeeper.NewMsgServerImpl(a.CoKeeper)
	create := func(vid string) *cotypes.MsgCreateCorporationResponse {
		resp, err := cms.CreateCorporation(ctx, &cotypes.MsgCreateCorporation{
			Signer: e.other.String(), Members: []cotypes.Member{{Address: e.opAddr().String(), Weight: "1"}}, DecisionPolicy: policy,
			Vid: vid, Language: "en", DocUrl: "https://example.com/cgf.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", NgfVersion: ngf,
		})
		require.NoError(t, err)
		return resp
	}
	n, m := create("did:web:n.example"), create("did:web:m.example")

	// N elects corporation 4 and clears it, M keeps it.
	des := dekeeper.NewMsgServerImpl(a.DeKeeper)
	for _, id := range []uint64{n.CorporationId, m.CorporationId} {
		_, err = des.GrantSponsorship(events.WithProposalPolicy(ctx, e.corp), &detypes.MsgGrantSponsorship{Signer: e.corp.String(), SponsoredCorporationId: id})
		require.NoError(t, err)
	}
	for _, msg := range []*cotypes.MsgSetSponsor{
		{Signer: n.PolicyAddress, SponsorCorporationId: 4}, {Signer: n.PolicyAddress}, {Signer: m.PolicyAddress, SponsorCorporationId: 4},
	} {
		_, err = cms.SetSponsor(events.WithProposalPolicy(ctx, sdk.MustAccAddressFromBech32(msg.Signer)), msg)
		require.NoError(t, err)
	}

	// N moves to a new entry.
	reg, err := vskeeper.NewMsgServerImpl(a.VsKeeper).RegisterVerifiableService(ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: n.PolicyAddress, Signer: n.PolicyAddress, Vid: "did:web:n2.example",
	})
	require.NoError(t, err)
	_, err = cms.UpdateCorporation(ctx, &cotypes.MsgUpdateCorporation{Corporation: n.PolicyAddress, Signer: n.PolicyAddress, VsId: reg.Id})
	require.NoError(t, err)

	// M accepts the next NGF version; N activates its CGF version 2.
	gms := gfkeeper.NewMsgServerImpl(a.GfKeeper)
	council := a.GfKeeper.GetAuthority()
	_, err = gms.AddGovernanceFrameworkDocument(ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Signer: council, Network: true, DocLanguage: "en", DocUrl: "https://example.com/ngf2.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", Version: ngf + 1})
	require.NoError(t, err)
	_, err = gms.IncreaseActiveGovernanceFrameworkVersion(ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Signer: council, Network: true, AcceptanceGrace: gftypes.DefaultGfAcceptanceGraceMin})
	require.NoError(t, err)
	_, err = gms.AcceptGovernanceFrameworkVersion(ctx, &gftypes.MsgAcceptGovernanceFrameworkVersion{Corporation: m.PolicyAddress, Signer: m.PolicyAddress, Network: true, Version: ngf + 1})
	require.NoError(t, err)
	_, err = gms.AddGovernanceFrameworkDocument(ctx, &gftypes.MsgAddGovernanceFrameworkDocument{Corporation: n.PolicyAddress, Signer: n.PolicyAddress, DocLanguage: "en", DocUrl: "https://example.com/cgf2.pdf", DocDigestSri: "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", Version: 2})
	require.NoError(t, err)
	_, err = gms.IncreaseActiveGovernanceFrameworkVersion(ctx, &gftypes.MsgIncreaseActiveGovernanceFrameworkVersion{Corporation: n.PolicyAddress, Signer: n.PolicyAddress, AcceptanceGrace: gftypes.DefaultGfAcceptanceGraceMin})
	require.NoError(t, err)

	gs := a.CoKeeper.ExportGenesis(ctx)
	byID := map[uint64]cotypes.Corporation{}
	for _, co := range gs.Corporations {
		byID[co.Id] = co
	}
	nx, mx := byID[n.CorporationId], byID[m.CorporationId]
	require.Equal(t, reg.Id, nx.VsId)
	require.Zero(t, nx.SponsorCorporationId)
	require.EqualValues(t, 2, nx.ActiveVersion)
	require.NotNil(t, nx.AcceptanceDeadline)
	require.EqualValues(t, 4, mx.SponsorCorporationId)
	require.Equal(t, ngf+1, mx.AcceptedNgfVersion)

	bz := a.AppCodec().MustMarshalJSON(gs)
	var back cotypes.GenesisState
	require.NoError(t, a.AppCodec().UnmarshalJSON(bz, &back))
	require.NoError(t, back.Validate())
	cctx, _ := ctx.CacheContext()
	require.NoError(t, a.CoKeeper.InitGenesis(cctx, back))
	require.Equal(t, gs, a.CoKeeper.ExportGenesis(cctx))
}
