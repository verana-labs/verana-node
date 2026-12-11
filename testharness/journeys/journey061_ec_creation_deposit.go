package journeys

import (
	"context"
	"fmt"

	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 61, Area: "ec", Name: "Create Ecosystem: creation deposit, delegate spend, funding account and sponsor", Run: RunEcCreationDepositJourney,
		Needs: []string{"council"}})
}

// ecSetCreationDeposit has the council set ecosystem_creation_deposit, keeping the other vs parameters.
func ecSetCreationDeposit(ctx context.Context, client cosmosclient.Client, v uint64) error {
	p, err := vstypes.NewQueryClient(client.Context()).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	p.Params.EcosystemCreationDeposit = v
	return lib.CouncilAct(client, ctx, "set ecosystem_creation_deposit", &vstypes.MsgUpdateParams{Signer: lib.CouncilAuthority(), Params: p.Params, Keys: []string{"ecosystem_creation_deposit"}})
}

// RunEcCreationDepositJourney covers MOD-ES-MSG-1-2-2 and the deposit of MOD-ES-MSG-1-3: the native value of
// ecosystem_creation_deposit at the block rate moves to the distribution pool from the account FUND-CHECK-1
// resolves, and counts as the consumed amount of the delegate (AUTHZ-CHECK-1 step 3).
func RunEcCreationDepositJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	p, err := vstypes.NewQueryClient(client.Context()).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	if p.Params.EcosystemCreationDeposit == 0 {
		if err := ecSetCreationDeposit(ctx, client, 3); err != nil {
			return err
		}
		defer func() {
			var cancel context.CancelFunc
			ctx, cancel = lib.CleanupContext(ctx)
			defer cancel()
			if rerr := ecSetCreationDeposit(ctx, client, 0); rerr != nil && err == nil {
				err = rerr
			}
		}()
	}
	deposit, err := lib.EcCreationDeposit(client, ctx)
	if err != nil {
		return err
	}
	c.Check("creation deposit priced in uvna at the block rate", deposit.IsPositive(), deposit)
	pool := lib.EcModuleAddress("ds")

	types := []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}
	own, err := lib.NewCorporation(client, ctx, "ec61_own")
	if err != nil {
		return err
	}
	create := func(signer string) *ectypes.MsgCreateEcosystem {
		return &ectypes.MsgCreateEcosystem{Corporation: own.Policy, Signer: signer, VsId: own.VsID, Language: "en",
			DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI}
	}
	grant := func(spend ...int64) error {
		if len(spend) == 0 {
			return lib.GrantDelegateAuthorizationViaGroup(client, ctx, own.Admin, own.Member, own.Policy, own.DelegateAddr, own.DelegateAddr, types)
		}
		return lib.GrantDelegateAuthorizationWithSpendViaGroup(client, ctx, own.Admin, own.Member, own.Policy, own.DelegateAddr, own.DelegateAddr, types,
			lib.Uvna(deposit.MulRaw(spend[0]).QuoRaw(2)), nil)
	}
	remaining := func() string {
		r, err := detypes.NewQueryClient(client.Context()).GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: own.ID, Delegate: own.DelegateAddr})
		if err != nil {
			return err.Error()
		}
		return r.DelegateAuthorization.RemainingSpend.String()
	}
	paid := func(name string, payer string, run func() (lib.Events, error)) lib.Events {
		before := c.Balance(client, ctx, payer)
		evs, err := run()
		after := c.Balance(client, ctx, payer)
		ev := evs.First(ectypes.EventTypeCreateEcosystem)
		c.Check(name, err == nil && ev["deposit"] == deposit.String() && ev["funding_account"] == payer && before.Sub(after).Equal(deposit) &&
			lib.EcTransferred(evs, payer, pool, lib.Uvna(deposit)), err, ev, " paid ", before.Sub(after))
		return evs
	}

	// A delegate spend limit below the deposit refuses the message.
	if err := grant(1); err != nil {
		return err
	}
	before := c.Balance(client, ctx, own.Policy)
	_, err = own.Send(client, ctx, create(own.DelegateAddr))
	c.Check("spend limit of half the deposit refused", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded) && c.Balance(client, ctx, own.Policy).Equal(before), err)

	// With twice the deposit, two creations consume it and a third is refused.
	if err := grant(4); err != nil {
		return err
	}
	c.Check("remaining spend reset to the new limit", remaining() == lib.Uvna(deposit.MulRaw(2)).String(), remaining())
	paid("delegate creates; the policy address pays the deposit to the distribution pool", own.Policy, func() (lib.Events, error) {
		return own.Send(client, ctx, create(own.DelegateAddr))
	})
	c.Check("the deposit is deducted from the delegate's remaining spend", remaining() == lib.Uvna(deposit).String(), remaining())
	paid("second creation consumes the rest", own.Policy, func() (lib.Events, error) { return own.Send(client, ctx, create(own.DelegateAddr)) })
	c.Check("remaining spend exhausted", remaining() == "", remaining())
	_, err = own.Send(client, ctx, create(own.DelegateAddr))
	c.Check("third creation refused", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded), err)

	// The group-proposal path has no delegate limit; the policy address pays.
	paid("the corporation creates through a proposal and pays the deposit", own.Policy, func() (lib.Events, error) {
		return own.Propose(client, ctx, create(own.Policy))
	})

	// A corporation that cannot pay is refused (FUND-CHECK-1).
	if err := grant(); err != nil {
		return err
	}
	balance := c.Balance(client, ctx, own.Policy)
	keep := deposit.SubRaw(1)
	if _, err := own.Propose(client, ctx, &banktypes.MsgSend{FromAddress: own.Policy, ToAddress: lib.PlatformFaucetAddress(client), Amount: lib.Uvna(balance.Sub(keep))}); err != nil {
		return fmt.Errorf("drain policy: %w", err)
	}
	_, err = own.Send(client, ctx, create(own.DelegateAddr))
	c.Check("policy address one uvna short of the deposit refused", lib.ErrIs(err, detypes.ErrNoFundingAccount) && c.Balance(client, ctx, own.Policy).Equal(keep), err)

	// An active sponsor covering the message pays instead, and its remaining spend drops by the deposit.
	sponsor, err := lib.NewCorporation(client, ctx, "ec61_sponsor")
	if err != nil {
		return err
	}
	if err := sponsor.Sponsor(client, ctx, own, &detypes.MsgGrantSponsorship{MsgTypes: types, SpendLimit: lib.Uvna(deposit.MulRaw(3).QuoRaw(2))}); err != nil {
		return err
	}
	if err := grant(2); err != nil {
		return err
	}
	ownBefore := c.Balance(client, ctx, own.Policy)
	paid("the sponsor pays the deposit of the sponsored corporation", sponsor.Policy, func() (lib.Events, error) {
		return own.Send(client, ctx, create(own.DelegateAddr))
	})
	c.Check("the sponsored corporation pays nothing", c.Balance(client, ctx, own.Policy).Equal(ownBefore))
	s, err := detypes.NewQueryClient(client.Context()).GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsorCorporationId: sponsor.ID, SponsoredCorporationId: own.ID})
	c.Check("sponsorship remaining spend drops by the deposit", err == nil && s.Sponsorship.RemainingSpend.Equal(lib.Uvna(deposit.QuoRaw(2))), err, s)
	c.Check("a deposit paid by the sponsor counts as the delegate's consumed amount", remaining() == "", remaining())

	// When the sponsor cannot cover the deposit, the corporation pays it.
	if err := grant(); err != nil {
		return err
	}
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, own.Policy, lib.Uvna(deposit.MulRaw(2))); err != nil {
		return err
	}
	evs := paid("sponsor short of the deposit: the corporation pays", own.Policy, func() (lib.Events, error) {
		return own.Send(client, ctx, create(own.DelegateAddr))
	})
	c.Check("sponsor_could_not_pay emitted", evs.First(detypes.EventTypeSponsorCouldNotPay)["sponsor_corporation_id"] == fmt.Sprint(sponsor.ID), evs.First(detypes.EventTypeSponsorCouldNotPay))
	return c.Err()
}
