package journeys

import (
	"context"
	"time"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/authz"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	gftypes "github.com/verana-labs/verana-node/x/gf/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// RunCorpSponsorshipJourney covers Create Corporation with a VS account configuration, Grant and
// Revoke Sponsorship, Set Sponsor and the sponsored payment of a registration fee.
func RunCorpSponsorshipJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	coQ := cotypes.NewQueryClient(client.Context())
	deQ := detypes.NewQueryClient(client.Context())
	corporation := func(id uint64) cotypes.CorporationWithGF {
		r, err := coQ.GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: id})
		if err != nil {
			c.Check("query corporation", false, err)
			return cotypes.CorporationWithGF{}
		}
		return r.Corporation
	}
	sponsorship := func(sponsor, sponsored uint64) (*detypes.Sponsorship, error) {
		r, err := deQ.GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsorCorporationId: sponsor, SponsoredCorporationId: sponsored})
		if err != nil {
			return nil, err
		}
		return &r.Sponsorship, nil
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	limit := deposit.MulRaw(4)

	// Create Corporation registers the corporation's service entry, here with a VS account.
	creator, creatorAddr, err := lib.Account(client, ctx, "sp_creator")
	if err != nil {
		return err
	}
	_, vsAccount, err := lib.Account(client, ctx, lib.Unique("sp_vs_account"))
	if err != nil {
		return err
	}
	gfParams, err := gftypes.NewQueryClient(client.Context()).Params(ctx, &gftypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	policy, err := codectypes.NewAnyWithValue(&group.ThresholdDecisionPolicy{Threshold: "1", Windows: &group.DecisionPolicyWindows{VotingPeriod: time.Minute}})
	if err != nil {
		return err
	}
	vid := lib.GenerateUniqueDID(client, ctx)
	evs, err := lib.Send(client, ctx, creator, &cotypes.MsgCreateCorporation{
		Signer: creatorAddr, Members: []cotypes.Member{{Address: creatorAddr, Weight: "1"}}, DecisionPolicy: policy,
		Vid: vid, Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, NgfVersion: gfParams.NgfVersion,
		VsAccount: vsAccount, VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER},
		VsAccountSpendLimit: lib.Uvna(deposit), VsAccountFeeSpendLimit: lib.Uvna(deposit),
	})
	c.Check("create corporation with a VS account configuration", err == nil, err)
	created := evs.First(cotypes.EventTypeCreateCorporation)
	co := corporation(created.Uint("corporation_id"))
	vs, err := vstypes.NewQueryClient(client.Context()).GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: vid})
	c.Check("corporation entry carries the VS account and its budget", err == nil && co.VsId == vs.VerifiableService.Id &&
		vs.VerifiableService.CorporationId == co.Id && vs.VerifiableService.VsAccount == vsAccount && vs.Budget != nil, err, vs)
	c.Check("creator accepted the network governance framework in force", co.AcceptedNgfVersion == gfParams.NgfVersion && co.SponsorCorporationId == 0, co.AcceptedNgfVersion)
	_, err = feegrant.NewQueryClient(client.Context()).Allowance(ctx, &feegrant.QueryAllowanceRequest{Granter: co.PolicyAddress, Grantee: vsAccount})
	c.Check("fee allowance from the corporation to its VS account", err == nil, err)
	_, err = lib.Send(client, ctx, creator, &cotypes.MsgCreateCorporation{
		Signer: creatorAddr, Members: []cotypes.Member{{Address: creatorAddr, Weight: "1"}}, DecisionPolicy: policy,
		Vid: vid, Language: "en", DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI, NgfVersion: gfParams.NgfVersion,
	})
	c.Check("a VID already registered is refused", lib.ErrHas(err, "held by an entry as its vid or reserved_vid"), err)

	a, err := lib.NewCorporation(client, ctx, "sp_a", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_STORE_DIGEST)
	if err != nil {
		return err
	}
	b, err := lib.NewCorporation(client, ctx, "sp_b", detypes.MsgType_MSG_TYPE_REVOKE_SPONSORSHIP)
	if err != nil {
		return err
	}

	// Set Sponsor elects only a corporation that granted a sponsorship.
	_, err = a.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: a.Policy, SponsorCorporationId: b.ID})
	c.Check("set sponsor refused without a sponsorship", lib.ErrHas(err, "no active sponsorship"), err)
	_, err = b.Send(client, ctx, &detypes.MsgGrantSponsorship{Signer: b.DelegateAddr, SponsoredCorporationId: a.ID})
	c.Check("grant sponsorship refused to a delegate", lib.ErrIs(err, sdkerrors.ErrUnauthorized, "must be executed through a proposal of"), err)
	_, err = b.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: b.Policy, SponsoredCorporationId: b.ID})
	c.Check("self-sponsorship refused", lib.ErrHas(err, "cannot sponsor itself"), err)
	_, err = b.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: b.Policy, SponsoredCorporationId: a.ID,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}, SpendLimit: lib.Uvna(limit)})
	c.Check("corporation B sponsors A", err == nil, err)
	s, err := sponsorship(b.ID, a.ID)
	c.Check("sponsorship recorded with its remaining spend", err == nil && s.RemainingSpend.Equal(lib.Uvna(limit)) && !s.CoversFees, err, s)
	listed, err := deQ.ListSponsorships(ctx, &detypes.QueryListSponsorshipsRequest{SponsorCorporationId: b.ID})
	c.Check("sponsorships of B list A", err == nil && len(listed.Sponsorships) == 1, err, listed)
	_, err = b.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: b.Policy, SponsoredCorporationId: a.ID,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}, SpendLimit: lib.Uvna(limit.QuoRaw(2))})
	c.Check("lowering the sponsorship refused", lib.ErrHas(err, "revoke the sponsorship first"), err)

	_, err = a.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: a.Policy, SponsorCorporationId: a.ID})
	c.Check("electing itself refused", lib.ErrHas(err, "cannot sponsor itself"), err)
	_, err = lib.Send(client, ctx, creator, &cotypes.MsgSetSponsor{Signer: creatorAddr, SponsorCorporationId: b.ID})
	c.Check("set sponsor refused outside a proposal", lib.ErrIs(err, sdkerrors.ErrUnauthorized, "must be executed through a proposal of"), err)

	// A corporation grants no x/authz authorization, and no x/authz exec carries a VPR message.
	setSponsor, err := codectypes.NewAnyWithValue(authz.NewGenericAuthorization(sdk.MsgTypeURL(&cotypes.MsgSetSponsor{})))
	if err != nil {
		return err
	}
	elect, err := codectypes.NewAnyWithValue(&cotypes.MsgSetSponsor{Signer: a.Policy, SponsorCorporationId: b.ID})
	if err != nil {
		return err
	}
	expiry := lib.ChainNow(client, ctx).Add(time.Hour)
	_, err = a.Propose(client, ctx,
		&authz.MsgGrant{Granter: a.Policy, Grantee: a.DelegateAddr, Grant: authz.Grant{Authorization: setSponsor, Expiration: &expiry}})
	c.Check("A cannot grant Set Sponsor through x/authz", lib.ErrIs(err, poatypes.ErrCorporationIntegrity, "grants no authorization"), err)
	_, err = a.Send(client, ctx, &authz.MsgExec{Grantee: a.DelegateAddr, Msgs: []*codectypes.Any{elect}})
	c.Check("set sponsor refused through x/authz", lib.ErrIs(err, poatypes.ErrVPRMsgThroughAuthz), err)
	_, err = b.Propose(client, ctx, &authz.MsgExec{Grantee: b.Policy, Msgs: []*codectypes.Any{elect}})
	c.Check("set sponsor of A refused in a proposal of B through x/authz", lib.ErrIs(err, poatypes.ErrVPRMsgThroughAuthz), err)
	c.Check("A has elected no sponsor", corporation(a.ID).SponsorCorporationId == 0, corporation(a.ID).SponsorCorporationId)
	_, err = a.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: a.Policy, SponsorCorporationId: b.ID})
	c.Check("A elects B", err == nil && corporation(a.ID).SponsorCorporationId == b.ID, err)

	// The sponsor pays the registration fee of the sponsored corporation.
	aBefore, bBefore := c.Balance(client, ctx, a.Policy), c.Balance(client, ctx, b.Policy)
	evs, err = a.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: a.Policy, Signer: a.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("sponsored registration charges vs_creation_fee at the block rate", err == nil &&
		evs.First("register_verifiable_service")["creation_fee"] == deposit.String(), err, evs.First("register_verifiable_service"))
	c.Check("sponsor paid the deposit", bBefore.Sub(c.Balance(client, ctx, b.Policy)).Equal(deposit), bBefore, " -> ", c.Balance(client, ctx, b.Policy))
	c.Check("sponsored corporation paid nothing", c.Balance(client, ctx, a.Policy).Equal(aBefore), aBefore, " -> ", c.Balance(client, ctx, a.Policy))
	s, err = sponsorship(b.ID, a.ID)
	c.Check("sponsorship spend consumed by the deposit", err == nil && s.RemainingSpend.AmountOf("uvna").Equal(limit.Sub(deposit)), s)

	_, err = b.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: b.Policy, SponsoredCorporationId: a.ID,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}, SpendLimit: lib.Uvna(limit.MulRaw(2))})
	s, serr := sponsorship(b.ID, a.ID)
	c.Check("raising the sponsorship adds to the remaining spend and keeps the election", err == nil && serr == nil &&
		s.RemainingSpend.AmountOf("uvna").Equal(limit.MulRaw(2).Sub(deposit)) && corporation(a.ID).SponsorCorporationId == b.ID, err, serr, s)

	// Store Digest is sponsorable too: B lists it and pays the creation fee of a digest of A.
	fees, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	_, err = b.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: b.Policy, SponsoredCorporationId: a.ID,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_STORE_DIGEST}, SpendLimit: lib.Uvna(limit.MulRaw(2))})
	c.Check("B adds Store Digest to the sponsorship", err == nil, err)
	aBefore, bBefore = c.Balance(client, ctx, a.Policy), c.Balance(client, ctx, b.Policy)
	evs, err = a.Send(client, ctx, &ditypes.MsgStoreDigest{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: a.VsID, Digest: lib.Digest(lib.Unique("sp-digest"))})
	stored := evs.First(ditypes.EventTypeStoreDigest)
	c.Check("sponsored digest charges digest_creation_fee, paid by the sponsor", err == nil && stored[ditypes.AttributeKeyCreationFee] == fees.Digest.String() &&
		(fees.Digest.IsZero() || stored[ditypes.AttributeKeyFundingAccount] == b.Policy) && bBefore.Sub(c.Balance(client, ctx, b.Policy)).Equal(fees.Digest) &&
		c.Balance(client, ctx, a.Policy).Equal(aBefore), err, stored)

	_, err = a.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: a.Policy})
	c.Check("A clears its sponsor", err == nil && corporation(a.ID).SponsorCorporationId == 0, err)
	aBefore = c.Balance(client, ctx, a.Policy)
	_, err = a.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: a.Policy, Signer: a.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("unsponsored corporation pays its own deposit", err == nil && aBefore.Sub(c.Balance(client, ctx, a.Policy)).Equal(deposit), err)

	// Revoke Sponsorship is delegable and clears the election.
	_, err = a.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: a.Policy, SponsorCorporationId: b.ID})
	c.Check("A elects B again", err == nil, err)
	_, err = b.Send(client, ctx, &detypes.MsgRevokeSponsorship{Corporation: b.Policy, Signer: b.DelegateAddr, SponsoredCorporationId: a.ID})
	c.Check("B's delegate revokes the sponsorship", err == nil, err)
	_, err = sponsorship(b.ID, a.ID)
	c.Check("sponsorship deleted and A unsponsored", c.Absent(err) && corporation(a.ID).SponsorCorporationId == 0, err)
	_, err = b.Send(client, ctx, &detypes.MsgRevokeSponsorship{Corporation: b.Policy, Signer: b.DelegateAddr, SponsoredCorporationId: a.ID})
	c.Check("revoking a missing sponsorship refused", lib.ErrHas(err, "sponsorship not found"), err)

	// A fee grant of the sponsor that ended by expiry holds no slot: the sponsorship's allowance replaces it.
	end := lib.BlockTimeIn(client, ctx, 40*time.Second)
	_, err = b.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: b.Policy, Signer: b.Policy, Grantee: a.Policy,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, FeegrantSpendLimit: lib.Uvna(deposit), Expiration: &end})
	c.Check("B grants a fee allowance to A's policy address", err == nil, err)
	grant := &detypes.MsgGrantSponsorship{Signer: b.Policy, SponsoredCorporationId: a.ID, CoversFees: true, FeeSpendLimit: lib.Uvna(limit)}
	_, err = b.Propose(client, ctx, grant)
	c.Check("a sponsorship over a live fee grant refused", lib.ErrIs(err, detypes.ErrSponsorshipSlotTaken), err)
	if err := lib.WaitForBlockTime(client, ctx, end.Add(2*time.Second)); err != nil {
		return err
	}
	_, err = b.Propose(client, ctx, grant)
	s, serr = sponsorship(b.ID, a.ID)
	c.Check("the sponsorship over the ended fee grant succeeds", err == nil && serr == nil && s.CoversFees, err, serr, s)
	_, err = feegrant.NewQueryClient(client.Context()).Allowance(ctx, &feegrant.QueryAllowanceRequest{Granter: b.Policy, Grantee: a.Policy})
	c.Check("its allowance holds the slot", err == nil, err)
	return c.Err()
}
