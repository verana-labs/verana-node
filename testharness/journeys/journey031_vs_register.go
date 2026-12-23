package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 31, Area: "vs", Name: "Register Verifiable Service: paths, creation fee, funding and refusals", Run: RunVsRegisterJourney, Needs: []string{lib.PlatformNeedFees}})
}

// RunVsRegisterJourney covers Register Verifiable Service on the delegate and group-proposal paths: the
// deposit and who pays it, the spend limit of a delegate, and every refusal the message can trigger.
func RunVsRegisterJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
		return err
	}
	deposit, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	pool := lib.VsPoolAddress()
	registerType := detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	balance := func(addr string) math.Int { return c.Balance(client, ctx, addr) }
	co, err := lib.NewCorporation(client, ctx, "vr_c", registerType)
	if err != nil {
		return err
	}
	msg := func(corp *lib.Corporation, m *vstypes.MsgRegisterVerifiableService) *vstypes.MsgRegisterVerifiableService {
		if m.Corporation == "" {
			m.Corporation, m.Signer = corp.Policy, corp.DelegateAddr
		}
		if m.Vid == "" {
			m.Vid = lib.GenerateUniqueDID(client, ctx)
		}
		return m
	}

	// Delegate path: the deposit moves from the corporation to the distribution pool.
	vid := lib.GenerateUniqueDID(client, ctx)
	before := balance(co.Policy)
	evs, err := co.Send(client, ctx, msg(co, &vstypes.MsgRegisterVerifiableService{Vid: vid}))
	reg := evs.First(vstypes.EventTypeRegisterVerifiableService)
	id1, now := reg.Uint(vstypes.AttributeKeyVsID), lib.VsEventTime(reg, vstypes.AttributeKeyNow)
	c.Check("register a service through a delegate", err == nil && id1 > 0, err)
	c.Check("event carries the entry, VID, owner, deposit, funding account and time, not the signed message",
		reg[vstypes.AttributeKeyVid] == vid && reg.Uint(vstypes.AttributeKeyCorporationID) == co.ID && reg[vstypes.AttributeKeyCreationFee] == deposit.String() &&
			reg[vstypes.AttributeKeyFundingAccount] == co.Policy && !now.IsZero() && reg[vstypes.AttributeKeyVsAccount] == "" && reg["msg"] == "", reg)
	c.Check("deposit transferred to the distribution pool", lib.VsTransferred(evs, co.Policy, pool).Equal(lib.Uvna(deposit)), lib.VsTransferred(evs, co.Policy, pool), " != ", deposit)
	c.Check("corporation paid exactly the deposit", before.Sub(balance(co.Policy)).Equal(deposit), before.Sub(balance(co.Policy)))
	got := lib.VsService(client, ctx, id1)
	c.Check("entry stored with owner, VID and creation time, no VS account, configuration or budget", got != nil &&
		got.VerifiableService.CorporationId == co.ID && got.VerifiableService.Vid == vid && got.VerifiableService.Created.Equal(now) &&
		got.VerifiableService.VsAccount == "" && len(got.VerifiableService.MsgTypes) == 0 && got.VerifiableService.Period == nil &&
		got.VerifiableService.FeeSpendLimit.Empty() && got.Budget == nil, got)

	// Group-proposal path: the event carries the parameters of the message.
	vid2 := lib.GenerateUniqueDID(client, ctx)
	before = balance(co.Policy)
	evs, err = co.Propose(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.Policy, Vid: vid2})
	reg = evs.First(vstypes.EventTypeRegisterVerifiableService)
	c.Check("register through a group proposal, under a greater id", err == nil && reg.Uint(vstypes.AttributeKeyVsID) > id1, err, reg)
	c.Check("proposal event carries the message parameters", strings.Contains(reg["msg"], vid2) && reg[vstypes.AttributeKeyFundingAccount] == co.Policy, reg)
	c.Check("corporation paid the deposit on the proposal path", before.Sub(balance(co.Policy)).Equal(deposit), before.Sub(balance(co.Policy)))

	// A VID of 512 characters is accepted, one of 513 refused.
	suffix := fmt.Sprintf("%x", time.Now().UnixNano())
	long := "did:example:" + suffix + strings.Repeat("a", 512-len("did:example:")-len(suffix))
	_, err = co.Send(client, ctx, msg(co, &vstypes.MsgRegisterVerifiableService{Vid: long + "a"}))
	c.Check("VID longer than 512 characters refused", lib.ErrIs(err, vstypes.ErrInvalidVid, "exceeds 512"), err)
	_, err = co.Send(client, ctx, msg(co, &vstypes.MsgRegisterVerifiableService{Vid: long}))
	c.Check("VID of exactly 512 characters accepted", len(long) == 512 && err == nil, len(long), err)

	// Stateless refusals, decided by the node at admission.
	_, acctAddr, err := lib.Account(client, ctx, lib.Unique("vr_account"))
	if err != nil {
		return err
	}
	hour, zero := time.Hour, sdk.Coins{sdk.Coin{Denom: "uvna", Amount: math.ZeroInt()}}
	refusals := []struct {
		name  string
		msg   *vstypes.MsgRegisterVerifiableService
		want  *errorsmod.Error
		parts []string
	}{
		{"missing VID refused", &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr}, vstypes.ErrInvalidVid, []string{"vid is required"}},
		{"VID that is not a DID refused", msg(co, &vstypes.MsgRegisterVerifiableService{Vid: "not a uri"}), vstypes.ErrInvalidVid, []string{"is not a DID"}},
		{"VID that is a DID URL refused", msg(co, &vstypes.MsgRegisterVerifiableService{Vid: "did:web:example.com#key-1"}), vstypes.ErrInvalidVid, []string{"is not a DID"}},
		{"vs_account that is no account refused", msg(co, &vstypes.MsgRegisterVerifiableService{VsAccount: "verana1notanaddress"}), vstypes.ErrInvalidRequest, []string{"invalid vs_account"}},
		{"spend limit without message types refused", msg(co, &vstypes.MsgRegisterVerifiableService{VsAccount: acctAddr, VsAccountSpendLimit: lib.Uvna(deposit)}),
			vstypes.ErrInvalidRequest, []string{"require vs_account_msg_types"}},
		{"fee spend limit without message types refused", msg(co, &vstypes.MsgRegisterVerifiableService{VsAccount: acctAddr, VsAccountFeeSpendLimit: lib.Uvna(deposit)}),
			vstypes.ErrInvalidRequest, []string{"require vs_account_msg_types"}},
		{"period without message types refused", msg(co, &vstypes.MsgRegisterVerifiableService{VsAccount: acctAddr, VsAccountPeriod: &hour}),
			vstypes.ErrInvalidRequest, []string{"require vs_account_msg_types"}},
		{"message types without a VS account refused", msg(co, &vstypes.MsgRegisterVerifiableService{VsAccountMsgTypes: digest}),
			vstypes.ErrInvalidRequest, []string{"require vs_account"}},
		{"a message type outside the VS account list refused", msg(co, &vstypes.MsgRegisterVerifiableService{VsAccount: acctAddr,
			VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}}), detypes.ErrInvalidMsgType, []string{"not permitted"}},
		{"a zero fee spend limit refused", msg(co, &vstypes.MsgRegisterVerifiableService{VsAccount: acctAddr, VsAccountMsgTypes: digest, VsAccountFeeSpendLimit: zero}),
			detypes.ErrInvalidVSAccountConfig, []string{"fee_spend_limit"}},
		{"a zero spend limit refused", msg(co, &vstypes.MsgRegisterVerifiableService{VsAccount: acctAddr, VsAccountMsgTypes: digest, VsAccountSpendLimit: zero}),
			detypes.ErrInvalidSpendLimit, nil},
		{"a period without a spend limit refused", msg(co, &vstypes.MsgRegisterVerifiableService{VsAccount: acctAddr, VsAccountMsgTypes: digest, VsAccountPeriod: &hour}),
			detypes.ErrInvalidVSAccountConfig, []string{"requires a spend_limit"}},
	}
	for _, r := range refusals {
		resp, err := lib.VsBroadcast(client, ctx, co.Delegate, 800_000, r.msg)
		c.Check(r.name, lib.VsRefused(resp, err, r.want, r.parts...), lib.VsOutcome(resp, err))
	}

	// Authorization refusals.
	_, err = co.Send(client, ctx, msg(co, &vstypes.MsgRegisterVerifiableService{Corporation: acctAddr, Signer: co.DelegateAddr}))
	c.Check("an account that is no corporation refused (AUTHZ-CHECK-5)", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	stranger, strangerAddr, err := lib.Account(client, ctx, lib.Unique("vr_stranger"))
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, stranger, msg(co, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: strangerAddr}))
	c.Check("a signer without delegate authorization refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	other, otherAddr, err := lib.Account(client, ctx, lib.Unique("vr_other_delegate"))
	if err != nil {
		return err
	}
	if err := lib.GrantDelegateAuthorizationViaGroup(client, ctx, co.Admin, co.Member, co.Policy, otherAddr, otherAddr,
		[]detypes.MsgType{detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE}); err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, other, msg(co, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: otherAddr}))
	c.Check("a delegate not authorized for the message type refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)

	// The deposit is the consumed amount of a spend-limited delegate (AUTHZ-CHECK-1 step 3).
	limited, limitedAddr, err := lib.Account(client, ctx, lib.Unique("vr_limited"))
	if err != nil {
		return err
	}
	limit := lib.Uvna(deposit.MulRaw(2).SubRaw(1))
	if err := lib.GrantDelegateAuthorizationWithSpendViaGroup(client, ctx, co.Admin, co.Member, co.Policy, limitedAddr, limitedAddr,
		[]detypes.MsgType{registerType}, limit, nil); err != nil {
		return err
	}
	byLimited := func() error {
		_, err := lib.Send(client, ctx, limited, msg(co, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: limitedAddr}))
		return err
	}
	err = byLimited()
	c.Check("spend-limited delegate registers within its limit", err == nil, err)
	da, err := detypes.NewQueryClient(client.Context()).GetDelegateAuthorization(ctx, &detypes.QueryGetDelegateAuthorizationRequest{CorporationId: co.ID, Delegate: limitedAddr})
	c.Check("delegate remaining spend reduced by the deposit", err == nil && da.DelegateAuthorization.RemainingSpend.Equal(limit.Sub(lib.Uvna(deposit)...)), err, da)
	err = byLimited()
	c.Check("registration beyond the delegate's remaining spend refused", lib.ErrIs(err, detypes.ErrAuthzSpendLimitExceeded), err)

	// FUND-CHECK-1: one unit short of the deposit is refused, exactly the deposit is enough.
	f, err := lib.NewCorporation(client, ctx, "vr_f", registerType)
	if err != nil {
		return err
	}
	if _, err := f.Propose(client, ctx, &banktypes.MsgSend{FromAddress: f.Policy, ToAddress: lib.PlatformFaucetAddress(client),
		Amount: lib.Uvna(balance(f.Policy).Sub(deposit).AddRaw(1))}); err != nil {
		return err
	}
	c.Check("corporation left one unit short of the deposit", balance(f.Policy).Equal(deposit.SubRaw(1)), balance(f.Policy))
	_, err = f.Send(client, ctx, msg(f, &vstypes.MsgRegisterVerifiableService{}))
	c.Check("registration refused when no funding account can pay the deposit", lib.ErrIs(err, detypes.ErrNoFundingAccount), err)
	if err := lib.SendFunds(client, ctx, lib.COOLUSER_ADDRESS, f.Policy, lib.Uvna(math.OneInt())); err != nil {
		return err
	}
	_, err = f.Send(client, ctx, msg(f, &vstypes.MsgRegisterVerifiableService{}))
	c.Check("registration with exactly the deposit leaves nothing", err == nil && balance(f.Policy).IsZero(), err, balance(f.Policy))

	// A sponsor pays the deposit of the corporation it sponsors, within the sponsorship's spend limit.
	s, err := lib.NewCorporation(client, ctx, "vr_s", registerType)
	if err != nil {
		return err
	}
	if err := s.Sponsor(client, ctx, f, &detypes.MsgGrantSponsorship{SpendLimit: lib.Uvna(deposit)}); err != nil {
		return err
	}
	sponsorBefore := balance(s.Policy)
	evs, err = f.Send(client, ctx, msg(f, &vstypes.MsgRegisterVerifiableService{}))
	reg = evs.First(vstypes.EventTypeRegisterVerifiableService)
	c.Check("sponsor named as the funding account of the deposit", err == nil && reg[vstypes.AttributeKeyFundingAccount] == s.Policy &&
		lib.VsTransferred(evs, s.Policy, pool).Equal(lib.Uvna(deposit)), err, reg)
	c.Check("sponsor debited the deposit, the sponsored corporation nothing", sponsorBefore.Sub(balance(s.Policy)).Equal(deposit) && balance(f.Policy).IsZero(),
		sponsorBefore.Sub(balance(s.Policy)), " ", balance(f.Policy))
	sp, err := detypes.NewQueryClient(client.Context()).GetSponsorship(ctx, &detypes.QueryGetSponsorshipRequest{SponsorCorporationId: s.ID, SponsoredCorporationId: f.ID})
	c.Check("sponsorship remaining spend consumed by the deposit", err == nil && sp.Sponsorship.RemainingSpend.IsZero(), err, sp)
	_, err = f.Send(client, ctx, msg(f, &vstypes.MsgRegisterVerifiableService{}))
	c.Check("refused once neither the sponsorship nor the corporation covers the deposit", lib.ErrIs(err, detypes.ErrNoFundingAccount), err)

	// VS account exclusivity across corporations (MOD-DE-MSG-5-2).
	_, err = s.Send(client, ctx, msg(s, &vstypes.MsgRegisterVerifiableService{VsAccount: f.Policy, VsAccountMsgTypes: digest}))
	c.Check("the policy address of a sponsored corporation refused as VS account of its sponsor", lib.ErrIs(err, detypes.ErrSponsorshipSlotTaken), err)
	if _, err := co.Send(client, ctx, msg(co, &vstypes.MsgRegisterVerifiableService{VsAccount: acctAddr})); err != nil {
		return err
	}
	_, err = s.Send(client, ctx, msg(s, &vstypes.MsgRegisterVerifiableService{VsAccount: acctAddr}))
	c.Check("the VS account of another corporation refused", lib.ErrIs(err, vstypes.ErrInvalidVsAccount, "is the VS account of corporation"), err)
	return c.Err()
}
