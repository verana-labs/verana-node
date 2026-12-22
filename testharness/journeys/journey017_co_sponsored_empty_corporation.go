package journeys

import (
	"context"
	"fmt"
	"math"
	"time"

	sdkmath "cosmossdk.io/math"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 17, Area: "co", Name: "Sponsored corporation holding nothing: fee and deposit paid by its sponsor", Run: RunCoSponsoredEmptyCorporationJourney, Needs: []string{"registration-deposit"}})
}

// RunCoSponsoredEmptyCorporationJourney covers Sponsored Corporations (L2055): while the sponsorship is active
// the sponsored corporation's policy_address never needs to hold native denom; its delegate's fee-granted
// registration is paid by the sponsor, network fee and deposit alike, and stops when the sponsor revokes.
func RunCoSponsoredEmptyCorporationJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureRegistrationDeposit(client, ctx); err != nil {
		return err
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	register := detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE
	s, err := lib.NewCorporation(client, ctx, "co17_s", detypes.MsgType_MSG_TYPE_REVOKE_SPONSORSHIP)
	if err != nil {
		return err
	}
	a, err := lib.NewCorporation(client, ctx, "co17_a")
	if err != nil {
		return err
	}
	expiration := lib.ChainNow(client, ctx).Add(24 * time.Hour)
	if err := lib.GrantDelegateAuthorizationWithFeegrantViaGroup(client, ctx, a.Admin, a.Member, a.Policy, a.DelegateAddr,
		[]detypes.MsgType{register}, lib.Uvna(sdkmath.NewInt(math.MaxInt32)), &expiration); err != nil {
		return err
	}
	if err := s.Sponsor(client, ctx, a, &detypes.MsgGrantSponsorship{MsgTypes: []detypes.MsgType{register}, CoversFees: true}); err != nil {
		return err
	}
	if err := lib.CoDrain(client, ctx, a, sdkmath.ZeroInt()); err != nil {
		return err
	}
	c.Check("A's policy account holds nothing", c.Balance(client, ctx, a.Policy).IsZero(), c.Balance(client, ctx, a.Policy))

	msg := func() *vstypes.MsgRegisterVerifiableService {
		return &vstypes.MsgRegisterVerifiableService{Corporation: a.Policy, Signer: a.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)}
	}
	limit := lib.GasCap(gp, msg())
	fee := lib.RequiredFee(gp.NetworkGasPriceNative, limit)
	s0, d0 := c.Balance(client, ctx, s.Policy), c.Balance(client, ctx, a.DelegateAddr)
	resp, err := lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: limit, Fee: lib.Uvna(fee), Granter: a.Policy}, msg())
	evs := lib.TxEvents(resp)
	_, payer := lib.CoFeePaid(evs)
	c.Check("delegate's fee-granted registration executes", err == nil && resp.Code == 0, err, resp)
	c.Check("S pays the network fee and the deposit", payer == s.Policy && evs.First("register_verifiable_service")["funding_account"] == s.Policy &&
		s0.Sub(c.Balance(client, ctx, s.Policy)).Equal(fee.Add(deposit)), payer, evs.First("register_verifiable_service"), s0)
	c.Check("A still holds nothing, the delegate paid nothing", c.Balance(client, ctx, a.Policy).IsZero() && c.Balance(client, ctx, a.DelegateAddr).Equal(d0),
		c.Balance(client, ctx, a.Policy), c.Balance(client, ctx, a.DelegateAddr))

	// Revoked, the sponsor pays nothing more and A, holding nothing, is blocked.
	if _, err := s.Send(client, ctx, &detypes.MsgRevokeSponsorship{Corporation: s.Policy, Signer: s.DelegateAddr, SponsoredCorporationId: a.ID}); err != nil {
		return err
	}
	s0 = c.Balance(client, ctx, s.Policy)
	resp, err = lib.BroadcastWithFee(client, ctx, a.Delegate, lib.TxFee{Gas: limit, Fee: lib.Uvna(fee), Granter: a.Policy}, msg())
	c.Check("after the revocation A cannot pay the fee: refused", err == nil && resp.Code != 0 && lib.ErrHas(fmt.Errorf("%s", resp.RawLog), "insufficient funds"), err, resp)
	c.Check("S charged nothing", c.Balance(client, ctx, s.Policy).Equal(s0), s0, c.Balance(client, ctx, s.Policy))
	return c.Err()
}
