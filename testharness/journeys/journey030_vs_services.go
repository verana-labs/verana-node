package journeys

import (
	"context"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// RunVerifiableServicesJourney covers Register, Update and Rotate Verifiable Service and the VS
// account authorization: configuration, fee allowance, budget, move and clearing.
func RunVerifiableServicesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	if err := lib.EnsureRegistrationDeposit(client, ctx); err != nil {
		return err
	}
	vsQ := vstypes.NewQueryClient(client.Context())
	fgQ := feegrant.NewQueryClient(client.Context())
	allowance := func(granter, grantee string) error {
		_, err := fgQ.Allowance(ctx, &feegrant.QueryAllowanceRequest{Granter: granter, Grantee: grantee})
		return err
	}
	service := func(id uint64) *vstypes.QueryGetVerifiableServiceResponse {
		r, err := vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: id})
		if err != nil {
			return &vstypes.QueryGetVerifiableServiceResponse{}
		}
		return r
	}
	co, err := lib.NewCorporation(client, ctx, "vs_c", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	svc1, svc1Addr, err := lib.Account(client, ctx, lib.Unique("vs_account1"))
	if err != nil {
		return err
	}
	_, svc2Addr, err := lib.Account(client, ctx, lib.Unique("vs_account2"))
	if err != nil {
		return err
	}
	msgTypes := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST, detypes.MsgType_MSG_TYPE_TRIGGER_RESOLVER}
	limit := sdk.NewCoins(sdk.NewInt64Coin("uvna", 50_000_000))
	fee := sdk.NewCoins(sdk.NewInt64Coin("uvna", 5_000_000))
	period := time.Hour

	// Register Verifiable Service with a VS account configuration.
	expected, err := lib.NativeRegistrationDeposit(client, ctx)
	if err != nil {
		return err
	}
	vid := lib.GenerateUniqueDID(client, ctx)
	before := c.Balance(client, ctx, co.Policy)
	evs, err := co.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{
		Corporation: co.Policy, Signer: co.DelegateAddr, Vid: vid, VsAccount: svc1Addr,
		VsAccountMsgTypes: msgTypes, VsAccountSpendLimit: limit, VsAccountPeriod: &period, VsAccountFeeSpendLimit: fee,
	})
	reg := evs.First(vstypes.EventTypeRegisterVerifiableService)
	vsID := reg.Uint(vstypes.AttributeKeyVsID)
	deposit, _ := math.NewIntFromString(reg[vstypes.AttributeKeyDeposit])
	c.Check("register a service with a VS account configuration", err == nil && vsID > 0 && reg[vstypes.AttributeKeyVid] == vid && reg[vstypes.AttributeKeyVsAccount] == svc1Addr, err, reg)
	c.Check("registration deposit is vs_registration_deposit at the block rate", deposit.Equal(expected), deposit, " != ", expected)
	c.Check("corporation paid the registration deposit", before.Sub(c.Balance(client, ctx, co.Policy)).Equal(expected), before.Sub(c.Balance(client, ctx, co.Policy)))
	c.Check("deposit transferred to the distribution pool", lib.VsTransferred(evs, co.Policy, lib.VsPoolAddress()).Equal(lib.Uvna(expected)),
		lib.VsTransferred(evs, co.Policy, lib.VsPoolAddress()))
	set := evs.First("set_vs_account_authorization")
	c.Check("VS account authorization event", set.Uint("vs_id") == vsID && set["fee_allowance_total"] == fee.String(), set)
	got := service(vsID)
	c.Check("entry holds the configuration and its budget", got.VerifiableService.VsAccount == svc1Addr && len(got.VerifiableService.MsgTypes) == 2 &&
		got.Budget != nil && got.Budget.RemainingSpend.Equal(limit) && got.Budget.Expiration != nil, got)
	c.Check("fee allowance from the corporation to the VS account", allowance(co.Policy, svc1Addr) == nil)
	listed, err := vsQ.ListVerifiableServices(ctx, &vstypes.QueryListVerifiableServicesRequest{VsAccount: svc1Addr})
	c.Check("services listed by VS account", err == nil && len(listed.VerifiableServices) == 1 && listed.VerifiableServices[0].Id == vsID, err, listed)
	byVid, err := vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: vid})
	c.Check("service found by VID", err == nil && byVid.VerifiableService.Id == vsID, err)

	// The VS account acts for its own service only, and for its configured message types only.
	digest := lib.Digest(vid)
	_, err = lib.Send(client, ctx, svc1, &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: svc1Addr, Digest: digest, VsId: vsID})
	c.Check("VS account stores a digest of its service", err == nil, err)
	_, err = lib.Send(client, ctx, svc1, &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: svc1Addr, Digest: lib.Digest(vid + "-other"), VsId: co.VsID})
	c.Check("VS account refused on another service of the corporation", lib.ErrHas(err, "delegate authorization not found"), err)
	_, err = lib.Send(client, ctx, svc1, &ditypes.MsgRevokeDigest{Corporation: co.Policy, Signer: svc1Addr, Digest: digest})
	c.Check("VS account refused a message type it is not allowed", lib.ErrHas(err, "MSG_TYPE_REVOKE_DIGEST"), err)

	// Refused configurations.
	_, err = co.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, Vid: vid})
	c.Check("a VID already registered is refused", lib.ErrHas(err, "current vid of another entry"), err)
	_, err = co.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx),
		VsAccount: co.Policy, VsAccountMsgTypes: msgTypes})
	c.Check("the corporation's own policy address refused as VS account", lib.ErrIs(err, vstypes.ErrInvalidVsAccount, "vs_account must not be the corporation's policy_address"), err)
	_, err = co.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx),
		VsAccount: co.DelegateAddr, VsAccountMsgTypes: msgTypes})
	c.Check("a delegate refused as VS account", lib.ErrHas(err, "holds a delegate authorization"), err)
	_, err = co.Propose(client, ctx, &detypes.MsgGrantDelegateAuthorization{Corporation: co.Policy, Signer: co.Policy, Grantee: svc1Addr,
		MsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM}})
	c.Check("a VS account refused as delegate", lib.ErrHas(err, "grantee is a VS account of the corporation"), err)

	// Update moves the configuration to another account, keeping the budget, then clears it.
	kept := service(vsID).Budget
	evs, err = co.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: vsID, VsAccount: svc2Addr,
		VsAccountMsgTypes: msgTypes, VsAccountSpendLimit: limit, VsAccountPeriod: &period, VsAccountFeeSpendLimit: fee})
	set = evs.First("set_vs_account_authorization")
	c.Check("move the configuration to another account", err == nil && set["former_vs_account"] == svc1Addr, err, set)
	c.Check("former account allowance revoked, new one granted", allowance(co.Policy, svc1Addr) != nil && allowance(co.Policy, svc2Addr) == nil)
	got = service(vsID)
	c.Check("budget kept across the move", got.VerifiableService.VsAccount == svc2Addr && got.Budget != nil && kept != nil &&
		got.Budget.RemainingSpend.Equal(kept.RemainingSpend) && got.Budget.Expiration.Equal(*kept.Expiration), got)
	evs, err = co.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: vsID, VsAccount: svc2Addr})
	c.Check("clear the configuration", err == nil && evs.First("revoke_vs_account_authorization")["budget_deleted"] == "true", err, evs.First("revoke_vs_account_authorization"))
	got = service(vsID)
	c.Check("allowance, message types and budget cleared", allowance(co.Policy, svc2Addr) != nil && got.Budget == nil && len(got.VerifiableService.MsgTypes) == 0, got)

	// Rotate Verifiable Identifier is executed by the corporation alone.
	params, err := vsQ.Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	rotated := lib.GenerateUniqueDID(client, ctx)
	_, err = co.Send(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.DelegateAddr, VsId: vsID, Vid: rotated})
	c.Check("rotation refused outside a proposal", lib.ErrIs(err, sdkerrors.ErrUnauthorized, "must be executed through a proposal of"), err)
	tooLong := params.Params.VidRotationMaxTransition + time.Second
	_, err = co.Propose(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.Policy, VsId: vsID, Vid: rotated, Transition: &tooLong})
	c.Check("transition above the maximum refused", lib.ErrHas(err, "vid_rotation_max_transition"), err)
	transition := time.Minute
	evs, err = co.Propose(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.Policy, VsId: vsID, Vid: rotated, Transition: &transition})
	rot := evs.First(vstypes.EventTypeRotateVerifiableIdentifier)
	c.Check("rotate the VID", err == nil && rot[vstypes.AttributeKeyFormer] == vid && rot[vstypes.AttributeKeyVid] == rotated && rot[vstypes.AttributeKeyTransitionUntil] != "", err, rot)
	_, errOld := vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: vid})
	byVid, errNew := vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: rotated})
	c.Check("the service resolves by its new VID only", errOld != nil && errNew == nil && byVid.VerifiableService.Id == vsID, errOld, errNew)
	return c.Err()
}
