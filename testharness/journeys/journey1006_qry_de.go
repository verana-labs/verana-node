package journeys

import (
	"context"
	"fmt"
	"slices"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
)

func init() {
	Register(Journey{ID: 1006, Area: "qry", Name: "Queries: delegate authorizations and sponsorships", Run: RunQryDelegationJourney})
}

// RunQryDelegationJourney covers List Delegate Authorizations [MOD-DE-QRY-1] with its response_max_size bounds (66
// authorizations of one corporation), Get Delegate Authorization [MOD-DE-QRY-3], Get Sponsorship [MOD-DE-QRY-5] and
// List Sponsorships [MOD-DE-QRY-6] with its derived active flag.
func RunQryDelegationJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	deQ := detypes.NewQueryClient(client.Context())
	sponsor, err := lib.NewCorporation(client, ctx, lib.Unique("qde_s"), detypes.MsgType_MSG_TYPE_GRANT_DELEGATE_AUTHORIZATION)
	if err != nil {
		return err
	}
	// 65 more authorizations, granted by the delegate in one transaction.
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	hour := time.Hour
	until := now.Add(2 * time.Hour).UTC().Truncate(time.Second)
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5_000_000))
	grantees := make([]string, 65)
	msgs := make([]sdk.Msg, 65)
	for i := range grantees {
		grantees[i] = lib.QryRandomAddress()
		m := &detypes.MsgGrantDelegateAuthorization{Corporation: sponsor.Policy, Signer: sponsor.DelegateAddr, Grantee: grantees[i],
			MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}}
		switch i {
		case 0:
			m.MsgTypes = append(m.MsgTypes, detypes.MsgType_MSG_TYPE_REVOKE_DIGEST)
			m.AuthzSpendLimit, m.AuthzSpendLimitPeriod, m.Expiration = limit, &hour, &until
		case 1:
			m.Expiration = &until
		}
		msgs[i] = m
	}
	if _, err := sponsor.Send(client, ctx, msgs...); err != nil {
		return fmt.Errorf("grant 65 delegate authorizations: %w", err)
	}
	corp := fmt.Sprint(sponsor.ID)
	daList := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/de/v1/authz/list", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	daGet := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/de/v1/authz/get", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	delegates := func(r *lib.QryResponse) []string {
		var out []string
		for _, d := range r.List("delegate_authorizations") {
			s, _ := lib.QryAt(d, "delegate").(string)
			out = append(out, s)
		}
		return out
	}
	all := append([]string{sponsor.DelegateAddr}, grantees...)
	slices.Sort(all)

	// List Delegate Authorizations [MOD-DE-QRY-1]: default 64, between 1 and 1,024.
	r := daList("corporation_id", corp)
	c.Check("List: default page of 64", r.OK() && r.Len("delegate_authorizations") == 64, r.Len("delegate_authorizations"))
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return deQ.ListDelegateAuthorizations(ctx, &detypes.QueryListDelegateAuthorizationsRequest{CorporationId: sponsor.ID})
	})
	c.Check("List: REST equals gRPC", err == nil, err)
	c.Check("List: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	r = daList("corporation_id", corp, "response_max_size", "1024")
	got := delegates(r)
	slices.Sort(got)
	c.Check("List: response_max_size 1024 returns all 66 authorizations of the corporation", r.OK() && slices.Equal(got, all), len(got))
	same := true
	for _, d := range r.List("delegate_authorizations") {
		same = same && lib.QryU64(lib.QryAt(d, "corporation_id")) == sponsor.ID
	}
	c.Check("List: entries of the corporation only", same)
	r = daList("corporation_id", corp, "response_max_size", "1")
	c.Check("List: response_max_size 1", r.OK() && r.Len("delegate_authorizations") == 1, r)
	r = daList("corporation_id", corp, "response_max_size", "1025")
	c.Check("List: response_max_size 1025: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	_, err = deQ.ListDelegateAuthorizations(ctx, &detypes.QueryListDelegateAuthorizationsRequest{CorporationId: sponsor.ID, ResponseMaxSize: 1025})
	c.Check("List: response_max_size 1025: gRPC InvalidArgument", qryCode(err) == codes.InvalidArgument, err)
	r = daList()
	c.Check("List without corporation_id: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = daList("corporation_id", lib.QryMaxU64)
	c.Check("List of a corporation without authorizations: empty list", r.OK() && r.Len("delegate_authorizations") == 0, r)

	// Get Delegate Authorization [MOD-DE-QRY-3].
	r = daGet("corporation_id", corp, "delegate", grantees[0])
	c.Check("Get: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return deQ.GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: sponsor.ID, Delegate: grantees[0]})
	})
	c.Check("Get: REST equals gRPC", err == nil, err)
	kinds := map[string]string{"delegate_authorization.corporation_id": "u64", "delegate_authorization.delegate": "addr",
		"delegate_authorization.msg_types.0": "enum", "delegate_authorization.spend_limit": "coins", "delegate_authorization.remaining_spend": "coins",
		"delegate_authorization.expiration": "time?", "delegate_authorization.period": "dur?", "delegate_authorization.accepted_cgf_version": "u32"}
	c.Check("Get: field encodings", len(lib.QryKinds(r.JSON, kinds)) == 0, lib.QryKinds(r.JSON, kinds))
	c.Check("Get: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	c.Check("Get: the key and the message types granted", r.U64("delegate_authorization.corporation_id") == sponsor.ID &&
		r.Str("delegate_authorization.delegate") == grantees[0] && slices.Equal(qryStrings(r.At("delegate_authorization.msg_types")),
		[]string{"MSG_TYPE_STORE_DIGEST", "MSG_TYPE_REVOKE_DIGEST"}), r)
	c.Check("Get: spend_limit, remaining_spend initialized to it, period and expiration", qryCoins(r.At("delegate_authorization.spend_limit")) == limit.String() &&
		qryCoins(r.At("delegate_authorization.remaining_spend")) == limit.String() && r.Str("delegate_authorization.period") == "3600s" &&
		lib.QryTime(r.At("delegate_authorization.expiration")).Equal(until), r)
	c.Check("Get: not accepted yet, accepted_cgf_version 0 (null)", r.U64("delegate_authorization.accepted_cgf_version") == 0, r)
	r = daGet("corporation_id", corp, "delegate", grantees[1])
	c.Check("Get without spend limit: remaining_spend absent too, no period, its expiration", r.OK() && r.Len("delegate_authorization.spend_limit") == 0 &&
		r.Len("delegate_authorization.remaining_spend") == 0 && r.At("delegate_authorization.period") == nil &&
		lib.QryTime(r.At("delegate_authorization.expiration")).Equal(until), r)
	r = daGet("corporation_id", corp, "delegate", grantees[2])
	c.Check("Get without limit or expiration: null expiration and period", r.OK() && r.At("delegate_authorization.expiration") == nil &&
		r.At("delegate_authorization.period") == nil, r)
	r = daGet("corporation_id", corp, "delegate", sponsor.DelegateAddr)
	c.Check("Get the delegate that accepted the corporation's framework: accepted_cgf_version 1", r.OK() && r.U64("delegate_authorization.accepted_cgf_version") == 1, r)
	listed := daList("corporation_id", corp, "response_max_size", "1024")
	var entry any
	for _, d := range listed.List("delegate_authorizations") {
		if lib.QryAt(d, "delegate") == grantees[0] {
			entry = d
		}
	}
	g := daGet("corporation_id", corp, "delegate", grantees[0])
	c.Check("Get: the entry List returns", entry != nil && lib.QryDiff(entry, g.At("delegate_authorization"), "") == "", lib.QryDiff(entry, g.At("delegate_authorization"), ""))
	r = daGet("corporation_id", corp, "delegate", lib.QryRandomAddress())
	c.Check("Get a delegate without authorization: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = deQ.GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: sponsor.ID, Delegate: lib.QryRandomAddress()})
	c.Check("Get not found: gRPC NotFound", qryCode(err) == codes.NotFound, err)
	for _, bad := range []struct {
		name string
		kv   []string
	}{
		{"without corporation_id", []string{"delegate", grantees[0]}},
		{"without delegate", []string{"corporation_id", corp}},
		{"a delegate that is not an address", []string{"corporation_id", corp, "delegate", "verana1notanaddress"}},
		{"corporation_id not a number", []string{"corporation_id", "c", "delegate", grantees[0]}},
	} {
		r := daGet(bad.kv...)
		c.Check("Get "+bad.name+": 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	}

	// Sponsorships.
	sponsored, err := lib.NewCorporation(client, ctx, lib.Unique("qde_b"))
	if err != nil {
		return err
	}
	other, err := lib.NewCorporation(client, ctx, lib.Unique("qde_c"))
	if err != nil {
		return err
	}
	now, err = lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	cycle := now.Add(time.Hour).UTC().Truncate(time.Second)
	spend := sdk.NewCoins(sdk.NewInt64Coin("uvna", 10_000_000))
	feeLimit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 1_000_000))
	err = sponsor.Sponsor(client, ctx, sponsored, &detypes.MsgGrantSponsorship{MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_START_ONBOARDING},
		SpendLimit: spend, Period: &hour, Expiration: &cycle, CoversFees: true, FeeSpendLimit: feeLimit})
	if err != nil {
		return err
	}
	ends := now.Add(75 * time.Second).UTC().Truncate(time.Second)
	if _, err := sponsor.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: sponsor.Policy, SponsoredCorporationId: other.ID, Expiration: &ends}); err != nil {
		return fmt.Errorf("grant sponsorship: %w", err)
	}
	spGet := func(a, b string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/de/v1/sponsorship/get", lib.QryParams("sponsor_corporation_id", a, "sponsored_corporation_id", b))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	spList := func(kv ...string) *lib.QryResponse {
		r, err := lib.QryGet(ctx, "/de/v1/sponsorship/list", lib.QryParams(kv...))
		if err != nil {
			c.Check("REST query answered", false, err)
		}
		return r
	}
	activeOf := func(r *lib.QryResponse) string {
		var out []string
		for _, s := range r.List("sponsorships") {
			out = append(out, fmt.Sprintf("%d:%v", lib.QryU64(lib.QryAt(s, "sponsorship.sponsored_corporation_id")), lib.QryAt(s, "active")))
		}
		return fmt.Sprint(out)
	}

	// Get Sponsorship [MOD-DE-QRY-5].
	r = spGet(corp, fmt.Sprint(sponsored.ID))
	c.Check("Get Sponsorship: 200 JSON", r.OK(), r)
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return deQ.GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsorCorporationId: sponsor.ID, SponsoredCorporationId: sponsored.ID})
	})
	c.Check("Get Sponsorship: REST equals gRPC", err == nil, err)
	skinds := map[string]string{"sponsorship.sponsor_corporation_id": "u64", "sponsorship.sponsored_corporation_id": "u64", "sponsorship.msg_types.0": "enum",
		"sponsorship.spend_limit": "coins", "sponsorship.remaining_spend": "coins", "sponsorship.expiration": "time?", "sponsorship.period": "dur?",
		"sponsorship.covers_fees": "bool", "sponsorship.fee_spend_limit": "coins", "sponsorship.created": "time"}
	c.Check("Get Sponsorship: field encodings", len(lib.QryKinds(r.JSON, skinds)) == 0, lib.QryKinds(r.JSON, skinds))
	c.Check("Get Sponsorship: snake_case keys", len(lib.QryNonSnake(r.JSON)) == 0, lib.QryNonSnake(r.JSON))
	c.Check("Get Sponsorship: the key and the terms granted", r.U64("sponsorship.sponsor_corporation_id") == sponsor.ID &&
		r.U64("sponsorship.sponsored_corporation_id") == sponsored.ID && slices.Equal(qryStrings(r.At("sponsorship.msg_types")), []string{"MSG_TYPE_START_ONBOARDING"}) &&
		qryCoins(r.At("sponsorship.spend_limit")) == spend.String() && qryCoins(r.At("sponsorship.remaining_spend")) == spend.String() &&
		r.Str("sponsorship.period") == "3600s" && lib.QryTime(r.At("sponsorship.expiration")).Equal(cycle) && r.At("sponsorship.covers_fees") == true &&
		qryCoins(r.At("sponsorship.fee_spend_limit")) == feeLimit.String() && !lib.QryTime(r.At("sponsorship.created")).After(now.Add(time.Minute)), r)
	r = spGet(corp, fmt.Sprint(other.ID))
	c.Check("Get Sponsorship without terms: empty msg_types and limits, no period, covers_fees false", r.OK() && r.Len("sponsorship.msg_types") == 0 &&
		r.Len("sponsorship.spend_limit") == 0 && r.Len("sponsorship.remaining_spend") == 0 && r.At("sponsorship.period") == nil &&
		r.At("sponsorship.covers_fees") == false && lib.QryTime(r.At("sponsorship.expiration")).Equal(ends), r)
	co, err := cotypes.NewQueryClient(client.Context()).GetCorporation(ctx, &cotypes.QueryGetCorporationRequest{CorporationId: sponsored.ID})
	c.Check("the sponsored corporation's elected sponsor is read on its entry", err == nil && co.Corporation.SponsorCorporationId == sponsor.ID, err)
	r = spGet(corp, lib.QryMaxU64)
	c.Check("Get Sponsorship not found: 404 NotFound", r.Refused(404, int(codes.NotFound)), r)
	_, err = deQ.GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsorCorporationId: sponsored.ID, SponsoredCorporationId: sponsor.ID})
	c.Check("Get Sponsorship the other way round: gRPC NotFound", qryCode(err) == codes.NotFound, err)
	for _, bad := range []struct{ name, a, b string }{{"sponsor 0", "0", fmt.Sprint(sponsored.ID)}, {"sponsored 0", corp, "0"}, {"sponsor not a number", "s", "1"}} {
		r := spGet(bad.a, bad.b)
		c.Check("Get Sponsorship "+bad.name+": 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	}

	// List Sponsorships [MOD-DE-QRY-6]: active iff elected and not expired.
	r = spList("sponsor_corporation_id", corp)
	c.Check("List Sponsorships: elected one active, the other not elected", r.OK() && activeOf(r) == fmt.Sprintf("[%d:true %d:false]", sponsored.ID, other.ID), activeOf(r))
	err = lib.QrySameAsGRPC(client, ctx, r, func(ctx context.Context) (gogoproto.Message, error) {
		return deQ.ListSponsorships(ctx, &detypes.QueryListSponsorshipsRequest{SponsorCorporationId: sponsor.ID})
	})
	c.Check("List Sponsorships: REST equals gRPC", err == nil, err)
	lkinds := map[string]string{"sponsorships.0.active": "bool", "sponsorships.0.sponsorship.sponsor_corporation_id": "u64", "sponsorships.0.sponsorship.created": "time"}
	c.Check("List Sponsorships: field encodings", len(lib.QryKinds(r.JSON, lkinds)) == 0, lib.QryKinds(r.JSON, lkinds))
	c.Check("List Sponsorships: entries equal Get", lib.QryDiff(r.At("sponsorships.0.sponsorship"), spGet(corp, fmt.Sprint(sponsored.ID)).At("sponsorship"), "") == "")
	if _, err := other.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: other.Policy, SponsorCorporationId: sponsor.ID}); err != nil {
		return fmt.Errorf("set sponsor: %w", err)
	}
	r = spList("sponsor_corporation_id", corp)
	c.Check("List Sponsorships: active once elected", r.OK() && activeOf(r) == fmt.Sprintf("[%d:true %d:true]", sponsored.ID, other.ID), activeOf(r))
	r = spList("sponsor_corporation_id", corp, "response_max_size", "1")
	c.Check("List Sponsorships: response_max_size 1", r.OK() && activeOf(r) == fmt.Sprintf("[%d:true]", sponsored.ID), activeOf(r))
	r = spList("sponsor_corporation_id", corp, "response_max_size", "1025")
	c.Check("List Sponsorships: response_max_size 1025: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = spList()
	c.Check("List Sponsorships without sponsor: 400 InvalidArgument", r.Refused(400, int(codes.InvalidArgument)), r)
	r = spList("sponsor_corporation_id", fmt.Sprint(other.ID))
	c.Check("List Sponsorships of a corporation that sponsors none: empty list", r.OK() && r.Len("sponsorships") == 0, r)
	if err := lib.WaitForBlockTime(client, ctx, ends.Add(time.Second)); err != nil {
		return err
	}
	r = spList("sponsor_corporation_id", corp)
	c.Check("List Sponsorships: an expired sponsorship is not active, though still elected", r.OK() && activeOf(r) == fmt.Sprintf("[%d:true %d:false]", sponsored.ID, other.ID), activeOf(r))
	return c.Err()
}

// qryCoins renders a JSON coin list as sdk.Coins text.
func qryCoins(v any) string {
	var coins sdk.Coins
	for _, x := range qryList(v) {
		amount, ok := lib.QryAt(x, "amount").(string)
		denom, _ := lib.QryAt(x, "denom").(string)
		if n, okn := math.NewIntFromString(amount); ok && okn {
			coins = coins.Add(sdk.NewCoin(denom, n))
		}
	}
	return coins.String()
}
