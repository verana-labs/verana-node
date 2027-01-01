package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 5, Area: "co", Name: "Create Corporation: entry, group, framework, identifier, creation fees and event", Run: RunCoCreateCorporationJourney, Needs: []string{lib.PlatformNeedFees}})
}

// coAny wraps m in an Any.
func coAny(m proto.Message) *codectypes.Any {
	a, err := codectypes.NewAnyWithValue(m)
	if err != nil {
		panic(err)
	}
	return a
}

// coDecisionPolicy wraps a group decision policy.
func coDecisionPolicy(p group.DecisionPolicy) *codectypes.Any { return coAny(p) }

// coThreshold is a threshold policy with a voting period.
func coThreshold(threshold string, voting time.Duration) *codectypes.Any {
	return coDecisionPolicy(&group.ThresholdDecisionPolicy{Threshold: threshold, Windows: &group.DecisionPolicyWindows{VotingPeriod: voting}})
}

// coNgfVersion is the network governance framework version in force.
func coNgfVersion(client cosmosclient.Client, ctx context.Context) (uint32, error) {
	p, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return 0, err
	}
	return p.NgfVersion, nil
}

// RunCoCreateCorporationJourney covers Create Corporation [MOD-CO-MSG-1]: the group and its policy, the
// corporation entry, its first framework version, its identifier entry, the creation fees paid by the signer and the event.
func RunCoCreateCorporationJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	fees, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	poolFee := fees.Corporation.Add(fees.GfDocument)
	total := poolFee.Add(fees.Service)
	ngf, err := coNgfVersion(client, ctx)
	if err != nil {
		return err
	}
	creator, creatorAddr, err := lib.Account(client, ctx, lib.Unique("co5_creator"))
	if err != nil {
		return err
	}
	gq := group.NewQueryClient(client.Context())
	vq := vstypes.NewQueryClient(client.Context())
	pool := lib.CoDistributionPool()

	// A threshold group whose members do not include the signer.
	m1, m2 := lib.CoRandomAddress(), lib.CoRandomAddress()
	vid := lib.GenerateUniqueDID(client, ctx)
	before := c.Balance(client, ctx, creatorAddr)
	resp, evs, err := lib.CoSend(client, ctx, creator, &cotypes.MsgCreateCorporation{
		Signer:              creatorAddr,
		Members:             []cotypes.Member{{Address: m1, Weight: "1", Metadata: "first"}, {Address: m2, Weight: "2", Metadata: "second"}},
		GroupMetadata:       "co5 group",
		GroupPolicyMetadata: "co5 policy",
		DecisionPolicy:      coThreshold("2", 90*time.Second),
		Vid:                 vid, Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, NgfVersion: ngf,
	})
	if !c.Check("create corporation", err == nil, err) {
		return c.Err()
	}
	after := c.Balance(client, ctx, creatorAddr)
	fee, payer := lib.CoFeePaid(evs)
	c.Check("signer pays the fee and the three creation fees at the block rate, nothing else",
		payer == creatorAddr && before.Sub(after).Equal(fee.AmountOf("uvna").Add(total)), before, " -> ", after, " fee ", fee, " creation fees ", total)
	c.Check("corporation and document fees transferred from the signer to the distribution pool", poolFee.IsZero() || lib.CoTransferred(evs, creatorAddr, pool, lib.Uvna(poolFee)), evs.Of("transfer"))
	c.Check("identifier fee transferred from the signer to the distribution pool", fees.Service.IsZero() || lib.CoTransferred(evs, creatorAddr, pool, lib.Uvna(fees.Service)), evs.Of("transfer"))
	bt, err := lib.CoBlockTime(client, ctx, resp.Height)
	if err != nil {
		return err
	}
	ev := evs.First(cotypes.EventTypeCreateCorporation)
	id, policy, vsID := ev.Uint("corporation_id"), ev["policy_address"], ev.Uint("vs_id")
	c.Check("event carries the corporation, its policy account, its NGF acceptance, its entry and VID", id > 0 && policy != "" && vsID > 0 &&
		ev["accepted_ngf_version"] == fmt.Sprint(ngf) && ev["vid"] == vid && ev[cotypes.AttributeKeyCreationFee] == total.String() && (total.IsZero() || ev[cotypes.AttributeKeyFundingAccount] == creatorAddr) && ev["module"] == "co" &&
		ev["now"] == bt.UTC().Format(time.RFC3339) && ev["vs_account"] == "" && ev["msg"] == "", ev)
	var out cotypes.MsgCreateCorporationResponse
	err = lib.CoMsgResponse(resp, &out)
	c.Check("response returns the corporation, its policy account and its entry", err == nil && out.CorporationId == id && out.PolicyAddress == policy && out.VsId == vsID, err, out)

	co, err := lib.CoCorporation(client, ctx, id)
	c.Check("corporation entry", err == nil && co.Id == id && co.PolicyAddress == policy && co.VsId == vsID && co.Language == "en" &&
		co.ActiveVersion == 1 && co.AcceptedNgfVersion == ngf && co.AcceptanceDeadline == nil && co.SponsorCorporationId == 0 &&
		co.Created.Equal(bt.Truncate(time.Second)), err, co)
	if c.Check("one framework version, active since creation", len(co.Versions) == 1, co.Versions) {
		v := co.Versions[0]
		c.Check("version 1 of the corporation", v.Version == 1 && v.CorporationId == id && v.EcosystemId == 0 && v.Id == ev.Uint("gfv_id") &&
			v.Created.Equal(bt.Truncate(time.Second)) && v.ActiveSince != nil && v.ActiveSince.Equal(bt.Truncate(time.Second)), v)
		c.Check("its document in the corporation's language", len(v.Documents) == 1 && v.Documents[0].Id == ev.Uint("gfd_id") && v.Documents[0].GfvId == v.Id &&
			v.Documents[0].Language == "en" && v.Documents[0].Url == lib.FixtureDocURL && v.Documents[0].DigestSri == lib.FixtureDocSRI && v.Documents[0].Created.Equal(bt.Truncate(time.Second)), v.Documents)
	}
	vs, err := vq.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: vsID})
	c.Check("identifier entry owned by the corporation, with no VS account", err == nil && vs.VerifiableService.Vid == vid && vs.VerifiableService.CorporationId == id &&
		vs.VerifiableService.VsAccount == "" && len(vs.VerifiableService.MsgTypes) == 0 && vs.Budget == nil && vs.VerifiableService.Created.Equal(bt.Truncate(time.Second)), err, vs)
	byVid, err := vq.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: vid})
	c.Check("entry found by its VID", err == nil && byVid.VerifiableService.Id == vsID, err)

	info, err := gq.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: policy})
	if c.Check("group policy exists", err == nil, err) {
		var th group.ThresholdDecisionPolicy
		perr := th.Unmarshal(info.Info.DecisionPolicy.Value)
		c.Check("policy administered by itself, with the requested decision policy and metadata", info.Info.Admin == policy && info.Info.Metadata == "co5 policy" &&
			info.Info.DecisionPolicy.TypeUrl == "/cosmos.group.v1.ThresholdDecisionPolicy" && perr == nil && th.Threshold == "2" && th.Windows.VotingPeriod == 90*time.Second, info.Info)
		g, err := gq.GroupInfo(ctx, &group.QueryGroupInfoRequest{GroupId: info.Info.GroupId})
		c.Check("group administered by the policy account", err == nil && g.Info.Admin == policy && g.Info.Metadata == "co5 group" && g.Info.TotalWeight == "3", err, g)
		ms, err := gq.GroupMembers(ctx, &group.QueryGroupMembersRequest{GroupId: info.Info.GroupId})
		weights := map[string]string{}
		if err == nil {
			for _, m := range ms.Members {
				weights[m.Member.Address] = m.Member.Weight + "/" + m.Member.Metadata
			}
		}
		c.Check("group members with their weights and metadata", err == nil && len(weights) == 2 && weights[m1] == "1/first" && weights[m2] == "2/second", err, weights)
		_, err = lib.Send(client, ctx, creator, &group.MsgUpdateGroupMetadata{Admin: creatorAddr, GroupId: info.Info.GroupId, Metadata: "taken over"})
		c.Check("signer keeps no admin right over the group", lib.ErrIs(err, sdkerrors.ErrUnauthorized), err)
		_, err = lib.Send(client, ctx, creator, &group.MsgUpdateGroupPolicyMetadata{Admin: creatorAddr, GroupPolicyAddress: policy, Metadata: "taken over"})
		c.Check("signer keeps no admin right over the policy", lib.ErrIs(err, sdkerrors.ErrUnauthorized), err)
	}

	// A percentage policy, a regional language and a VS account with no configuration.
	vsAccount := lib.CoRandomAddress()
	vid2 := lib.GenerateUniqueDID(client, ctx)
	_, evs, err = lib.CoSend(client, ctx, creator, &cotypes.MsgCreateCorporation{
		Signer: creatorAddr, Members: []cotypes.Member{{Address: creatorAddr, Weight: "1"}},
		DecisionPolicy: coDecisionPolicy(&group.PercentageDecisionPolicy{Percentage: "0.5", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Minute}}),
		Vid:            vid2, VsAccount: vsAccount, Language: "fr-CA", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, NgfVersion: ngf,
	})
	c.Check("create corporation with a percentage policy and a VS account", err == nil, err)
	ev = evs.First(cotypes.EventTypeCreateCorporation)
	co, err = lib.CoCorporation(client, ctx, ev.Uint("corporation_id"))
	c.Check("corporation and its document in fr-CA", err == nil && co.Language == "fr-CA" && len(co.Versions) == 1 && len(co.Versions[0].Documents) == 1 &&
		co.Versions[0].Documents[0].Language == "fr-CA", err, co)
	info, err = gq.GroupPolicyInfo(ctx, &group.QueryGroupPolicyInfoRequest{Address: ev["policy_address"]})
	c.Check("percentage decision policy recorded", err == nil && info.Info.DecisionPolicy.TypeUrl == "/cosmos.group.v1.PercentageDecisionPolicy" && info.Info.Admin == ev["policy_address"], err, info)
	vs, err = vq.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: ev.Uint("vs_id")})
	c.Check("entry records the VS account, with no configuration and no budget", err == nil && ev["vs_account"] == vsAccount && vs.VerifiableService.VsAccount == vsAccount &&
		len(vs.VerifiableService.MsgTypes) == 0 && vs.VerifiableService.Period == nil && vs.VerifiableService.FeeSpendLimit.Empty() && vs.Budget == nil, err, vs)
	none, err := lib.CoNoAllowance(client, ctx, ev["policy_address"], vsAccount)
	c.Check("no fee allowance without a fee_spend_limit", err == nil && none, err)

	// The full VS account configuration: types, budget with a period, and a fee contribution.
	deParams, err := detypes.NewQueryClient(client.Context()).Params(ctx, &detypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	operator := lib.CoRandomAddress()
	period := time.Hour
	budget := lib.Uvna(math.NewInt(7_000_000))
	feeLimit := lib.Uvna(math.NewInt(3_000_000))
	msgTypes := []detypes.MsgType{detypes.MsgType_MSG_TYPE_RECORD_CREDENTIAL_ISSUANCE, detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	resp, evs, err = lib.CoSend(client, ctx, creator, &cotypes.MsgCreateCorporation{
		Signer: creatorAddr, Members: []cotypes.Member{{Address: creatorAddr, Weight: "1"}}, DecisionPolicy: coThreshold("1", time.Minute),
		Vid: lib.GenerateUniqueDID(client, ctx), Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, NgfVersion: ngf,
		VsAccount: operator, VsAccountMsgTypes: msgTypes, VsAccountSpendLimit: budget, VsAccountPeriod: &period, VsAccountFeeSpendLimit: feeLimit,
	})
	if c.Check("create corporation with a full VS account configuration", err == nil, err) {
		bt, err = lib.CoBlockTime(client, ctx, resp.Height)
		if err != nil {
			return err
		}
		ev = evs.First(cotypes.EventTypeCreateCorporation)
		vs, err = vq.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: ev.Uint("vs_id")})
		c.Check("entry configuration as given", err == nil && vs.VerifiableService.VsAccount == operator && len(vs.VerifiableService.MsgTypes) == 2 &&
			vs.VerifiableService.Period != nil && *vs.VerifiableService.Period == period && vs.VerifiableService.FeeSpendLimit.Equal(feeLimit), err, vs)
		c.Check("operation budget at its limit, its cycle ending one period after creation", err == nil && vs.Budget != nil && vs.Budget.SpendLimit.Equal(budget) &&
			vs.Budget.RemainingSpend.Equal(budget) && vs.Budget.Expiration != nil && vs.Budget.Expiration.Equal(bt.Add(period).Truncate(time.Second)), vs.Budget)
		allowed, inner, err := lib.CoFeeAllowance(client, ctx, ev["policy_address"], operator)
		p, ok := inner.(*feegrant.PeriodicAllowance)
		c.Check("fee allowance of the corporation to its VS account per vs_account_fee_period", err == nil && ok && len(allowed) > 0 &&
			p.Period == deParams.Params.VsAccountFeePeriod && p.PeriodSpendLimit.Equal(feeLimit), err, inner)
	}

	// The 512-character bound of a VID is inclusive.
	long := "did:example:" + fmt.Sprintf("%0500d", time.Now().UnixNano())
	_, err = lib.Send(client, ctx, creator, &cotypes.MsgCreateCorporation{
		Signer: creatorAddr, Members: []cotypes.Member{{Address: creatorAddr, Weight: "1"}}, DecisionPolicy: coThreshold("1", time.Minute),
		Vid: long, Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, NgfVersion: ngf,
	})
	c.Check("a VID of exactly 512 characters is accepted", len(long) == vstypes.MaxVidLength && err == nil, len(long), err)
	return c.Err()
}
