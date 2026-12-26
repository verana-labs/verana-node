package journeys

import (
	"context"
	"fmt"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
)

func init() {
	Register(Journey{ID: 16, Area: "co", Name: "Sponsored network fees: both allowances consumed, fallbacks, stricter cap wins", Run: RunCoSponsoredFeesJourney, Needs: []string{lib.PlatformNeedFees}})
}

// RunCoSponsoredFeesJourney covers the sponsored-fees rule of the Delegation Module with covers_fees
// [MOD-DE-MSG-10-4]: the corporation's own allowance accepts the draw, then the sponsor pays the required fee
// through its allowance; when the sponsor's allowance or balance falls short the corporation pays; when the
// corporation's own allowance is exhausted the transaction is refused, whoever could pay.
func RunCoSponsoredFeesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	digestFee := nf.Digest
	s, err := lib.NewCorporation(client, ctx, "co16_s")
	if err != nil {
		return err
	}
	a, err := lib.NewCorporation(client, ctx, "co16_a")
	if err != nil {
		return err
	}
	n := 0
	digest := func() sdk.Msg {
		n++
		return &ditypes.MsgStoreDigest{Corporation: a.Policy, Signer: a.DelegateAddr, Digest: lib.Digest(fmt.Sprintf("co16-%d-%d", time.Now().UnixNano(), n)), VsId: a.VsID}
	}
	limit := lib.GasCap(gp, digest())
	capFee := lib.RequiredFee(gp.NetworkGasPriceNative, limit)
	expiration := lib.ChainNow(client, ctx).Add(24 * time.Hour)
	if err := lib.GrantDelegateAuthorizationWithFeegrantViaGroup(client, ctx, a.Admin, a.Member, a.Policy, a.DelegateAddr,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, lib.Uvna(capFee.MulRaw(5)), &expiration); err != nil {
		return err
	}
	// The sponsorship covers the network fees and no operation of Store Digest: A pays its digest creation fee.
	types := []detypes.MsgType{detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE}
	if err := s.Sponsor(client, ctx, a, &detypes.MsgGrantSponsorship{MsgTypes: types, CoversFees: true, FeeSpendLimit: lib.Uvna(capFee.MulRaw(2))}); err != nil {
		return err
	}
	// left returns the spend limit left on the allowance of granter to grantee, nil when there is none.
	left := func(granter, grantee string) sdk.Coins {
		_, inner, err := lib.CoFeeAllowance(client, ctx, granter, grantee)
		if err != nil {
			return nil
		}
		if b, ok := inner.(*feegrant.BasicAllowance); ok {
			return b.SpendLimit
		}
		return nil
	}
	type state struct{ s, a, d math.Int }
	balances := func() state {
		return state{c.Balance(client, ctx, s.Policy), c.Balance(client, ctx, a.Policy), c.Balance(client, ctx, a.DelegateAddr)}
	}
	send := func() (*sdk.TxResponse, error) {
		return lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: limit, Fee: lib.Uvna(capFee), Granter: a.Policy}, digest())
	}
	fee := lib.Uvna(capFee)

	// Sponsored: S pays, both allowances are drawn.
	b0 := balances()
	resp, err := send()
	b1 := balances()
	_, payer := lib.CoFeePaid(lib.TxEvents(resp))
	c.Check("sponsored transaction executes", err == nil && resp.Code == 0, err, resp)
	c.Check("S pays exactly the required fee; A pays the digest creation fee only and the delegate nothing", payer == s.Policy && b0.s.Sub(b1.s).Equal(capFee) &&
		b0.a.Sub(b1.a).Equal(digestFee) && b0.d.Equal(b1.d),
		payer, b0, b1)
	c.Check("A's allowance to its delegate drawn", left(a.Policy, a.DelegateAddr).Equal(fee.MulInt(math.NewInt(4))), left(a.Policy, a.DelegateAddr))
	c.Check("S's allowance to A drawn", left(s.Policy, a.Policy).Equal(fee), left(s.Policy, a.Policy))
	_, err = send()
	none, aerr := lib.CoNoAllowance(client, ctx, s.Policy, a.Policy)
	c.Check("second sponsored fee exhausts S's fee_spend_limit", err == nil && aerr == nil && none, err, aerr)

	// S's allowance exhausted: A pays.
	b0 = balances()
	resp, err = send()
	b1 = balances()
	_, payer = lib.CoFeePaid(lib.TxEvents(resp))
	c.Check("fee_spend_limit spent: A pays the fee, S nothing", err == nil && resp.Code == 0 && payer == a.Policy && b0.a.Sub(b1.a).Equal(capFee.Add(digestFee)) && b0.s.Equal(b1.s), err, payer, b0, b1)

	// S raises its fee limit but cannot pay: A pays, S's allowance is not charged.
	if _, err := s.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: a.ID, MsgTypes: types, CoversFees: true, FeeSpendLimit: fee.MulInt(math.NewInt(3))}); err != nil {
		return err
	}
	c.Check("raise grants a fresh allowance of the new limit", left(s.Policy, a.Policy).Equal(fee.MulInt(math.NewInt(3))), left(s.Policy, a.Policy))
	if err := lib.CoDrain(client, ctx, s, capFee.SubRaw(1)); err != nil {
		return err
	}
	b0 = balances()
	resp, err = send()
	b1 = balances()
	_, payer = lib.CoFeePaid(lib.TxEvents(resp))
	c.Check("S short of the fee by 1: A pays, S keeps its balance", err == nil && resp.Code == 0 && payer == a.Policy && b0.a.Sub(b1.a).Equal(capFee.Add(digestFee)) &&
		b1.s.Equal(capFee.SubRaw(1)), err, payer, b0, b1)
	c.Check("a sponsor that cannot pay is not charged against its fee_spend_limit", left(s.Policy, a.Policy).Equal(fee.MulInt(math.NewInt(3))), left(s.Policy, a.Policy))

	// The stricter cap wins: A's allowance to its delegate is the limit, whoever could pay.
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, s.Policy, lib.Uvna(capFee.MulRaw(10))); err != nil {
		return err
	}
	resp, err = send()
	_, payer = lib.CoFeePaid(lib.TxEvents(resp))
	none, aerr = lib.CoNoAllowance(client, ctx, a.Policy, a.DelegateAddr)
	c.Check("S refunded pays again; the fifth fee exhausts A's allowance to its delegate", err == nil && payer == s.Policy && aerr == nil && none &&
		left(s.Policy, a.Policy).Equal(fee.MulInt(math.NewInt(2))), err, payer, aerr, left(s.Policy, a.Policy))
	b0 = balances()
	resp, err = send()
	b1 = balances()
	c.Check("delegate without A's allowance refused though S could pay", err == nil && resp.Code != 0 && lib.ErrHas(fmt.Errorf("%s", resp.RawLog), "does not allow to pay fees for"),
		err, resp)
	c.Check("refused transaction draws from nobody", b0.s.Equal(b1.s) && b0.a.Equal(b1.a) && b0.d.Equal(b1.d), b0, b1)

	// A plain allowance of A's policy account to a member: the member's group transactions are sponsored too.
	adminAddr, err := a.Admin.Address(lib.GetAddressPrefix())
	if err != nil {
		return err
	}
	if _, err := s.Propose(client, ctx, &detypes.MsgGrantSponsorship{Signer: s.Policy, SponsoredCorporationId: a.ID, MsgTypes: types, CoversFees: true}); err != nil {
		return err
	}
	if _, err := a.Propose(client, ctx, &feegrant.MsgGrantAllowance{Granter: a.Policy, Grantee: adminAddr, Allowance: coAny(&feegrant.BasicAllowance{})}); err != nil {
		return err
	}
	gas := uint64(500_000)
	memberFee := lib.RequiredFee(gp.NetworkGasPriceNative, gas)
	s0, a0, m0 := c.Balance(client, ctx, s.Policy), c.Balance(client, ctx, a.Policy), c.Balance(client, ctx, adminAddr)
	resp, err = lib.BroadcastWithFee(client, ctx, a.Admin, lib.TxFee{Gas: gas, Fee: lib.Uvna(memberFee), Granter: a.Policy},
		&group.MsgSubmitProposal{GroupPolicyAddress: a.Policy, Proposers: []string{adminAddr}, Title: "sponsored", Summary: "sponsored"})
	_, payer = lib.CoFeePaid(lib.TxEvents(resp))
	c.Check("member's group transaction under A's plain allowance paid by S", err == nil && resp.Code == 0 && payer == s.Policy &&
		s0.Sub(c.Balance(client, ctx, s.Policy)).Equal(memberFee) && c.Balance(client, ctx, a.Policy).Equal(a0) && c.Balance(client, ctx, adminAddr).Equal(m0), err, resp, payer)
	return c.Err()
}
