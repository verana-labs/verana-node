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
	if err := lib.EnsureCreationFees(client, ctx); err != nil {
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
	deposit, _ := math.NewIntFromString(reg[vstypes.AttributeKeyCreationFee])
	c.Check("register a service with a VS account configuration", err == nil && vsID > 0 && reg[vstypes.AttributeKeyVid] == vid && reg[vstypes.AttributeKeyVsAccount] == svc1Addr, err, reg)
	c.Check("creation fee is vs_creation_fee at the block rate", deposit.Equal(expected), deposit, " != ", expected)
	c.Check("corporation paid the registration fee", before.Sub(c.Balance(client, ctx, co.Policy)).Equal(expected), before.Sub(c.Balance(client, ctx, co.Policy)))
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
	c.Check("a VID already registered is refused", lib.ErrHas(err, "held by an entry as its vid or reserved_vid"), err)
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

	// Reserve an identifier, rotate to it through a corporation proposal, rotate back, release it.
	params, err := vsQ.Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	co2, err := lib.NewCorporation(client, ctx, "vs_c2", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	update := func(mut func(*vstypes.MsgUpdateVerifiableService)) (lib.Events, error) {
		m := &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: vsID, VsAccount: svc2Addr}
		mut(m)
		return co.Send(client, ctx, m)
	}
	register := func(c2 *lib.Corporation, vid string) error {
		_, err := c2.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: c2.Policy, Signer: c2.DelegateAddr, Vid: vid})
		return err
	}
	rotated := lib.GenerateUniqueDID(client, ctx)
	before = c.Balance(client, ctx, co.Policy)
	evs, err = update(func(m *vstypes.MsgUpdateVerifiableService) { m.ReservedVid = rotated })
	upd := evs.First(vstypes.EventTypeUpdateVerifiableService)
	paid, _ := math.NewIntFromString(upd[vstypes.AttributeKeyCreationFee])
	c.Check("reserve an identifier", err == nil && upd[vstypes.AttributeKeyReservedVid] == rotated && upd[vstypes.AttributeKeyFormerReservedVid] == "", err, upd)
	c.Check("a new reserved identifier pays vs_creation_fee from the corporation", paid.Equal(expected) && upd[vstypes.AttributeKeyFundingAccount] == co.Policy &&
		before.Sub(c.Balance(client, ctx, co.Policy)).Equal(expected), paid, " ", before.Sub(c.Balance(client, ctx, co.Policy)))
	c.Check("the entry holds it and keeps its vid", service(vsID).VerifiableService.ReservedVid == rotated && service(vsID).VerifiableService.Vid == vid)
	_, err = vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: rotated})
	c.Check("a reserved identifier matches no entry", c.Absent(err), err)
	err = register(co2, rotated)
	c.Check("another corporation cannot register a reserved identifier", lib.ErrIs(err, vstypes.ErrVidTaken), err)
	before = c.Balance(client, ctx, co.Policy)
	evs, err = update(func(m *vstypes.MsgUpdateVerifiableService) { m.ReservedVid = rotated })
	c.Check("the same string again changes nothing and costs nothing", err == nil && len(evs.First(vstypes.EventTypeUpdateVerifiableService)) == 0 &&
		before.Equal(c.Balance(client, ctx, co.Policy)), err)
	_, err = update(func(m *vstypes.MsgUpdateVerifiableService) { m.ReservedVid = vid })
	c.Check("the entry's own vid refused as reserved", lib.ErrIs(err, vstypes.ErrInvalidVid, "differ"), err)
	_, err = update(func(m *vstypes.MsgUpdateVerifiableService) { m.ReservedVid = service(co2.VsID).VerifiableService.Vid })
	c.Check("the vid of another corporation's entry refused as reserved", lib.ErrIs(err, vstypes.ErrVidTaken), err)
	for _, bad := range []string{"https://example.com/a", "did:web:example.com#key-1", "DID:web:example.com", "did:web:a%2fb", "did:web:example%2Ecom"} {
		_, err = update(func(m *vstypes.MsgUpdateVerifiableService) { m.ReservedVid = bad })
		c.Check("not a DID in its one spelling refused: "+bad, lib.ErrIs(err, vstypes.ErrInvalidVid, "is not a DID"), err)
	}
	_, err = update(func(m *vstypes.MsgUpdateVerifiableService) { m.ReservedVid, m.ReleaseReservedVid = rotated, true })
	c.Check("reserve and release together refused", lib.ErrHas(err, "release_reserved_vid is not given with reserved_vid"), err)

	// Rotate Verifiable Identifier is executed by the corporation alone, to the reserved identifier.
	_, err = co.Send(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.DelegateAddr, VsId: vsID, Vid: rotated})
	c.Check("rotation refused outside a proposal", lib.ErrIs(err, sdkerrors.ErrUnauthorized, "must be executed through a proposal of"), err)
	tooLong := params.Params.VidRotationMaxTransition + time.Second
	_, err = co.Propose(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.Policy, VsId: vsID, Vid: rotated, Transition: &tooLong})
	c.Check("transition above the maximum refused", lib.ErrHas(err, "vid_rotation_max_transition"), err)
	_, err = co.Propose(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.Policy, VsId: vsID, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("rotation to a string that is not the reserved one refused", lib.ErrHas(err, "must be the reserved_vid of the entry"), err)
	transition := time.Minute
	before = c.Balance(client, ctx, co.Policy)
	evs, err = co.Propose(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.Policy, VsId: vsID, Vid: rotated, Transition: &transition})
	rot := evs.First(vstypes.EventTypeRotateVerifiableIdentifier)
	c.Check("rotate the VID", err == nil && rot[vstypes.AttributeKeyFormer] == vid && rot[vstypes.AttributeKeyVid] == rotated && rot[vstypes.AttributeKeyTransitionUntil] != "", err, rot)
	c.Check("a rotation costs no creation fee", before.Equal(c.Balance(client, ctx, co.Policy)))
	_, errOld := vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: vid})
	byVid, errNew := vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: rotated})
	c.Check("the service resolves by its new VID only", c.Absent(errOld) && errNew == nil && byVid.VerifiableService.Id == vsID && byVid.VerifiableService.ReservedVid == vid, errOld, errNew)
	err = register(co2, vid)
	c.Check("the former string stays with the entry, as its reserved identifier", lib.ErrIs(err, vstypes.ErrVidTaken), err)

	zero := time.Duration(0)
	evs, err = co.Propose(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.Policy, VsId: vsID, Vid: vid, Transition: &zero})
	rot = evs.First(vstypes.EventTypeRotateVerifiableIdentifier)
	c.Check("rotate back with no new reservation", err == nil && rot[vstypes.AttributeKeyFormer] == rotated && rot[vstypes.AttributeKeyVid] == vid, err, rot)
	got = service(vsID)
	c.Check("the strings swapped back", got.VerifiableService.Vid == vid && got.VerifiableService.ReservedVid == rotated)

	// Release frees the string for any other corporation.
	before = c.Balance(client, ctx, co.Policy)
	evs, err = update(func(m *vstypes.MsgUpdateVerifiableService) { m.ReleaseReservedVid = true })
	upd = evs.First(vstypes.EventTypeUpdateVerifiableService)
	c.Check("release the reserved identifier", err == nil && upd[vstypes.AttributeKeyFormerReservedVid] == rotated && upd[vstypes.AttributeKeyReservedVid] == "" &&
		service(vsID).VerifiableService.ReservedVid == "" && before.Equal(c.Balance(client, ctx, co.Policy)), err, upd)
	evs, err = update(func(m *vstypes.MsgUpdateVerifiableService) { m.ReleaseReservedVid = true })
	upd = evs.First(vstypes.EventTypeUpdateVerifiableService)
	c.Check("a release with nothing reserved succeeds and emits the event", err == nil && upd[vstypes.AttributeKeyVsID] != "" &&
		upd[vstypes.AttributeKeyFormerReservedVid] == "" && upd[vstypes.AttributeKeyReservedVid] == "", err, upd)
	err = register(co2, rotated)
	c.Check("another corporation registers the released string", err == nil, err)
	return c.Err()
}
