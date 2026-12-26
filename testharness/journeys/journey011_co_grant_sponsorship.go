package journeys

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/authz"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	poatypes "github.com/verana-labs/verana-node/x/poa/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 11, Area: "co", Name: "Grant Sponsorship: checks, allowance slot, raise-only terms, remaining spend, fee allowance", Run: RunCoGrantSponsorshipJourney, Needs: []string{lib.PlatformNeedFees}})
}

// coSameSet reports whether a and b hold the same strings.
func coSameSet(a, b []string) bool {
	a, b = append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(a)
	sort.Strings(b)
	return strings.Join(a, ",") == strings.Join(b, ",")
}

// coMaxGasURLs lists the message types of max_gas_per_msg_type, the filter of a sponsorship's fee allowance.
func coMaxGasURLs(client cosmosclient.Client, ctx context.Context) ([]string, error) {
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, e := range gp.MaxGasPerMsgType {
		urls = append(urls, e.MsgTypeUrl)
	}
	return urls, nil
}

// RunCoGrantSponsorshipJourney covers Grant Sponsorship [MOD-DE-MSG-10]: its basic checks, the allowance slot
// it must find free, the raise-only update of an existing sponsorship with its remaining spend, and the
// fee allowance that realizes covers_fees.
func RunCoGrantSponsorshipJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	urls, err := coMaxGasURLs(client, ctx)
	if err != nil {
		return err
	}
	s, err := lib.NewCorporation(client, ctx, "co11_s")
	if err != nil {
		return err
	}
	a, err := lib.NewCorporation(client, ctx, "co11_a", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	plain, err := lib.CoPlainGroup(client, ctx, "co11_plain")
	if err != nil {
		return err
	}
	grant := func(m *detypes.MsgGrantSponsorship) (*sdk.TxResponse, lib.Events, error) {
		m.Signer = s.Policy
		if m.SponsoredCorporationId == 0 {
			m.SponsoredCorporationId = a.ID
		}
		return lib.CoPropose(client, ctx, s, m)
	}
	refused := func(name string, m *detypes.MsgGrantSponsorship, want interface{ Error() string }, parts ...string) {
		_, _, err := grant(m)
		c.Check(name, lib.ErrHas(err, append([]string{want.Error()}, parts...)...), err)
	}
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	hour := time.Hour
	later := now.Add(time.Hour)
	zero := sdk.Coins{sdk.Coin{Denom: "uvna", Amount: math.ZeroInt()}}

	// Basic checks.
	_, err = s.Send(client, ctx, &detypes.MsgGrantSponsorship{Signer: s.DelegateAddr, SponsoredCorporationId: a.ID})
	c.Check("grant signed outside a proposal refused", lib.ErrIs(err, sdkerrors.ErrUnauthorized, "must be executed through a proposal of"), err)
	grantURL := sdk.MsgTypeURL(&detypes.MsgGrantSponsorship{})
	expiry := now.Add(time.Hour)
	_, err = s.Propose(client, ctx, &authz.MsgGrant{Granter: s.Policy, Grantee: s.DelegateAddr,
		Grant: authz.Grant{Authorization: coAny(authz.NewGenericAuthorization(grantURL)), Expiration: &expiry}})
	c.Check("S cannot grant Grant Sponsorship to its delegate through x/authz", lib.ErrIs(err, poatypes.ErrCorporationIntegrity, "grants no authorization"), err)
	_, err = s.Send(client, ctx, &authz.MsgExec{Grantee: s.DelegateAddr, Msgs: []*codectypes.Any{coAny(&detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: a.ID})}})
	c.Check("grant carried by an x/authz exec refused", lib.ErrIs(err, poatypes.ErrVPRMsgThroughAuthz), err)
	_, err = plain.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: plain.Policy, SponsoredCorporationId: a.ID})
	c.Check("grant by a group that is no corporation refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	refused("sponsoring no corporation refused", &detypes.MsgGrantSponsorship{SponsoredCorporationId: 1 << 40}, detypes.ErrInvalidSponsorship, fmt.Sprintf("sponsored corporation %d not found", uint64(1<<40)))
	refused("self-sponsorship refused", &detypes.MsgGrantSponsorship{SponsoredCorporationId: s.ID}, detypes.ErrInvalidSponsorship, "cannot sponsor itself")
	refused("message type outside the sponsorship list refused", &detypes.MsgGrantSponsorship{MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION}},
		detypes.ErrInvalidMsgType, "not permitted")
	refused("period without a spend limit refused", &detypes.MsgGrantSponsorship{Period: &hour, Expiration: &later}, detypes.ErrInvalidSponsorship, "period requires spend_limit and expiration")
	refused("period without an expiration refused", &detypes.MsgGrantSponsorship{Period: &hour, SpendLimit: lib.Uvna(deposit)}, detypes.ErrInvalidSponsorship, "period requires spend_limit and expiration")
	none := time.Duration(0)
	refused("zero period refused", &detypes.MsgGrantSponsorship{Period: &none, SpendLimit: lib.Uvna(deposit), Expiration: &later}, detypes.ErrInvalidSponsorship, "period must be a positive whole number of seconds")
	past := now.Add(-time.Minute)
	refused("expiration in the past refused", &detypes.MsgGrantSponsorship{Expiration: &past}, detypes.ErrExpirationInPast)
	refused("zero spend limit refused", &detypes.MsgGrantSponsorship{SpendLimit: zero}, detypes.ErrInvalidSpendLimit, "spend_limit")
	refused("zero fee spend limit refused", &detypes.MsgGrantSponsorship{CoversFees: true, FeeSpendLimit: zero}, detypes.ErrInvalidSpendLimit, "fee_spend_limit")

	// The allowance slot of (sponsor, sponsored policy account) must be free.
	a2, err := lib.NewCorporation(client, ctx, "co11_a2")
	if err != nil {
		return err
	}
	if err := lib.GrantDelegateAuthorizationWithFeegrantViaGroup(client, ctx, s.Admin, s.Member, s.Policy, a2.Policy,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, lib.Uvna(math.NewInt(1_000_000)), &later); err != nil {
		return err
	}
	refused("sponsored policy account holding a fee grant of the sponsor refused", &detypes.MsgGrantSponsorship{SponsoredCorporationId: a2.ID},
		detypes.ErrSponsorshipSlotTaken, "is the grantee of a fee grant of the sponsor")
	_, err = s.Propose(client, ctx, &detypes.MsgRevokeDelegateAuthorization{Corporation: s.Policy, Signer: s.Policy, Grantee: a2.Policy})
	c.Check("sponsor revokes that delegate authorization", err == nil, err)
	_, _, err = grant(&detypes.MsgGrantSponsorship{SponsoredCorporationId: a2.ID})
	c.Check("slot free again: sponsorship granted", err == nil, err)

	a3, err := lib.NewCorporation(client, ctx, "co11_a3")
	if err != nil {
		return err
	}
	_, err = s.Propose(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: s.Policy, Signer: s.Policy, Vid: lib.GenerateUniqueDID(client, ctx), VsAccount: a3.Policy})
	c.Check("sponsor registers an entry run by A3's policy account", err == nil, err)
	refused("sponsored policy account that is a VS account of the sponsor refused", &detypes.MsgGrantSponsorship{SponsoredCorporationId: a3.ID},
		detypes.ErrSponsorshipSlotTaken, "is a VS account of the sponsor")

	a4, err := lib.NewCorporation(client, ctx, "co11_a4")
	if err != nil {
		return err
	}
	_, err = s.Propose(client, ctx, &feegrant.MsgGrantAllowance{Granter: s.Policy, Grantee: a4.Policy, Allowance: coAny(&feegrant.BasicAllowance{})})
	c.Check("sponsor grants A4's policy account a plain fee allowance", err == nil, err)
	refused("sponsored policy account holding another allowance of the sponsor refused", &detypes.MsgGrantSponsorship{SponsoredCorporationId: a4.ID},
		detypes.ErrSponsorshipSlotTaken, "holds an allowance of the sponsor")
	refused("same with covers_fees refused", &detypes.MsgGrantSponsorship{SponsoredCorporationId: a4.ID, CoversFees: true},
		detypes.ErrSponsorshipSlotTaken, "holds an allowance of the sponsor")

	// Creation.
	types := []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_START_ONBOARDING}
	limit := sdk.NewCoins(sdk.NewCoin("uvna", deposit.MulRaw(2)), sdk.NewInt64Coin("ufoo", 5))
	resp, evs, err := grant(&detypes.MsgGrantSponsorship{MsgTypes: types, SpendLimit: limit, Expiration: &later})
	if !c.Check("S sponsors A", err == nil, err) {
		return c.Err()
	}
	created, err := lib.CoBlockTime(client, ctx, resp.Height)
	if err != nil {
		return err
	}
	ev := evs.First(detypes.EventTypeGrantSponsorship)
	c.Check("event carries both corporations, the creation time and the message", ev.Uint("sponsor_corporation_id") == s.ID && ev.Uint("sponsored_corporation_id") == a.ID &&
		ev["now"] == created.UTC().Format(time.RFC3339) && ev["module"] == "de" && lib.ErrHas(fmt.Errorf("%s", ev["msg"]), fmt.Sprintf(`"sponsored_corporation_id":"%d"`, a.ID)), ev)
	sp, err := lib.CoSponsorship(client, ctx, s.ID, a.ID)
	c.Check("sponsorship recorded with its terms and remaining_spend at the limit", err == nil && len(sp.MsgTypes) == 2 && sp.SpendLimit.Equal(limit) &&
		sp.RemainingSpend.Equal(limit) && sp.Expiration != nil && sp.Expiration.Equal(later) && sp.Period == nil && !sp.CoversFees && sp.FeeSpendLimit.Empty() &&
		sp.Created.Equal(created), err, sp)
	noAllowance, err := lib.CoNoAllowance(client, ctx, s.Policy, a.Policy)
	c.Check("no fee allowance without covers_fees", err == nil && noAllowance, err)
	co, _ := lib.CoCorporation(client, ctx, a.ID)
	c.Check("granting elects nothing", co.SponsorCorporationId == 0, co.SponsorCorporationId)

	// Raise-only: every reduction is refused.
	evenLater := now.Add(2 * time.Hour)
	earlier := now.Add(30 * time.Minute)
	refused("period added refused", &detypes.MsgGrantSponsorship{MsgTypes: types, SpendLimit: limit, Period: &hour, Expiration: &evenLater},
		detypes.ErrSponsorshipNotRaised, "period must be unchanged")
	refused("fewer message types refused", &detypes.MsgGrantSponsorship{MsgTypes: types[:1], SpendLimit: limit, Expiration: &evenLater},
		detypes.ErrSponsorshipNotRaised, "msg_types must be absent or a superset")
	refused("lower spend limit refused", &detypes.MsgGrantSponsorship{SpendLimit: limit.Sub(sdk.NewInt64Coin("uvna", 1)), Expiration: &evenLater},
		detypes.ErrSponsorshipNotRaised, "spend_limit must be absent or at least the current one")
	refused("spend limit dropping a denom refused", &detypes.MsgGrantSponsorship{SpendLimit: lib.Uvna(deposit.MulRaw(3)), Expiration: &evenLater},
		detypes.ErrSponsorshipNotRaised, "spend_limit must be absent or at least the current one")
	refused("earlier expiration refused", &detypes.MsgGrantSponsorship{SpendLimit: limit, Expiration: &earlier}, detypes.ErrSponsorshipNotRaised, "expiration must be absent or later than")
	refused("same expiration refused", &detypes.MsgGrantSponsorship{SpendLimit: limit, Expiration: &later}, detypes.ErrSponsorshipNotRaised, "expiration must be absent or later than")

	// A elects S, S pays one deposit, then S raises every term.
	_, err = a.Propose(client, ctx, &cotypes.MsgSetSponsor{Signer: a.Policy, SponsorCorporationId: s.ID})
	c.Check("A elects S", err == nil, err)
	_, err = a.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	sp, _ = lib.CoSponsorship(client, ctx, s.ID, a.ID)
	c.Check("S pays A's deposit out of the remaining spend", err == nil && sp.RemainingSpend.AmountOf("uvna").Equal(deposit), err, sp)
	raised := sdk.NewCoins(sdk.NewCoin("uvna", deposit.MulRaw(3)), sdk.NewInt64Coin("ufoo", 5), sdk.NewInt64Coin("ubar", 3))
	feeLimit := lib.Uvna(math.NewInt(2_000_000))
	_, evs, err = grant(&detypes.MsgGrantSponsorship{SpendLimit: raised, Expiration: &evenLater, CoversFees: true, FeeSpendLimit: feeLimit})
	c.Check("S raises: all message types, higher limit, new denom, later expiration, fees covered", err == nil, err)
	c.Check("update event carries no creation time", evs.First(detypes.EventTypeGrantSponsorship)["now"] == "", evs.First(detypes.EventTypeGrantSponsorship))
	sp, err = lib.CoSponsorship(client, ctx, s.ID, a.ID)
	want := sdk.NewCoins(sdk.NewCoin("uvna", deposit.MulRaw(2)), sdk.NewInt64Coin("ufoo", 5), sdk.NewInt64Coin("ubar", 3))
	c.Check("remaining spend raised by the increase of each denom, a new denom at its limit", err == nil && sp.RemainingSpend.Equal(want), err, sp.RemainingSpend, " != ", want)
	c.Check("terms raised, creation time kept", err == nil && len(sp.MsgTypes) == 0 && sp.SpendLimit.Equal(raised) && sp.Expiration.Equal(evenLater) &&
		sp.CoversFees && sp.FeeSpendLimit.Equal(feeLimit) && sp.Created.Equal(created), sp)
	co, _ = lib.CoCorporation(client, ctx, a.ID)
	c.Check("election kept by the raise", co.SponsorCorporationId == s.ID, co.SponsorCorporationId)
	allowed, inner, err := lib.CoFeeAllowance(client, ctx, s.Policy, a.Policy)
	basic, ok := inner.(*feegrant.BasicAllowance)
	c.Check("fee allowance of S to A's policy account: max_gas_per_msg_type filter, fee limit, expiration", err == nil && ok && coSameSet(allowed, urls) &&
		basic.SpendLimit.Equal(feeLimit) && basic.Expiration != nil && basic.Expiration.Equal(evenLater), err, allowed, inner)

	refused("withdrawing covers_fees refused", &detypes.MsgGrantSponsorship{SpendLimit: raised}, detypes.ErrSponsorshipNotRaised, "covers_fees cannot be withdrawn")
	refused("lower fee spend limit refused", &detypes.MsgGrantSponsorship{SpendLimit: raised, CoversFees: true, FeeSpendLimit: lib.Uvna(math.NewInt(1_000_000))},
		detypes.ErrSponsorshipNotRaised, "fee_spend_limit must be absent or at least the current one")

	// Absent terms are unlimited; once unlimited, no limit can be set again.
	_, _, err = grant(&detypes.MsgGrantSponsorship{CoversFees: true})
	sp, serr := lib.CoSponsorship(client, ctx, s.ID, a.ID)
	c.Check("S lifts every limit and the expiration", err == nil && serr == nil && sp.SpendLimit.Empty() && sp.RemainingSpend.Empty() &&
		sp.Expiration == nil && sp.FeeSpendLimit.Empty() && sp.CoversFees, err, serr, sp)
	_, inner, err = lib.CoFeeAllowance(client, ctx, s.Policy, a.Policy)
	basic, ok = inner.(*feegrant.BasicAllowance)
	c.Check("fee allowance replaced: unlimited, no expiration", err == nil && ok && basic.SpendLimit.Empty() && basic.Expiration == nil, err, inner)
	refused("expiration on a sponsorship without one refused", &detypes.MsgGrantSponsorship{CoversFees: true, Expiration: &evenLater},
		detypes.ErrSponsorshipNotRaised, "expiration cannot be set")
	refused("spend limit on an unlimited sponsorship refused", &detypes.MsgGrantSponsorship{CoversFees: true, SpendLimit: raised},
		detypes.ErrSponsorshipNotRaised, "spend_limit must be absent or at least the current one")
	refused("fee spend limit on unlimited fees refused", &detypes.MsgGrantSponsorship{CoversFees: true, FeeSpendLimit: feeLimit},
		detypes.ErrSponsorshipNotRaised, "fee_spend_limit must be absent or at least the current one")
	co, _ = lib.CoCorporation(client, ctx, a.ID)
	c.Check("election still kept", co.SponsorCorporationId == s.ID, co.SponsorCorporationId)

	// A periodic sponsorship covering fees is realized by a periodic allowance reset at the cycle end.
	a5, err := lib.NewCorporation(client, ctx, "co11_a5")
	if err != nil {
		return err
	}
	cycle := lib.Uvna(math.NewInt(1_000_000))
	_, _, err = grant(&detypes.MsgGrantSponsorship{SponsoredCorporationId: a5.ID, SpendLimit: cycle, Period: &hour, Expiration: &later, CoversFees: true, FeeSpendLimit: cycle})
	c.Check("S sponsors A5 by period, fees covered", err == nil, err)
	allowed, inner, err = lib.CoFeeAllowance(client, ctx, s.Policy, a5.Policy)
	periodic, ok := inner.(*feegrant.PeriodicAllowance)
	c.Check("periodic fee allowance: period, limit per period, first reset at the expiration, no absolute expiration", err == nil && ok && coSameSet(allowed, urls) &&
		periodic.Period == hour && periodic.PeriodSpendLimit.Equal(cycle) && periodic.PeriodCanSpend.Equal(cycle) && periodic.PeriodReset.Equal(later) &&
		periodic.Basic.Expiration == nil && periodic.Basic.SpendLimit.Empty(), err, inner)
	_, _, err = grant(&detypes.MsgGrantSponsorship{SponsoredCorporationId: a5.ID, SpendLimit: cycle.MulInt(math.NewInt(2)), Period: &hour, Expiration: &evenLater,
		CoversFees: true, FeeSpendLimit: cycle.MulInt(math.NewInt(2))})
	_, inner, aerr := lib.CoFeeAllowance(client, ctx, s.Policy, a5.Policy)
	periodic, ok = inner.(*feegrant.PeriodicAllowance)
	c.Check("raising a periodic sponsorship replaces its allowance", err == nil && aerr == nil && ok && periodic.PeriodSpendLimit.Equal(cycle.MulInt(math.NewInt(2))) &&
		periodic.PeriodReset.Equal(evenLater), err, aerr, inner)
	return c.Err()
}
