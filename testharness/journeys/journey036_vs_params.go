package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 36, Area: "vs", Name: "vs Update Module Parameters and the vs_account_fee_period of de: council only, validation and effect", Run: RunVsParamsJourney,
		Needs: []string{"council"}})
}

// RunVsParamsJourney covers Update Module Parameters of the Verifiable Service module: refused to any signer
// but the council, invalid values refused, and the effect of each parameter: the creation fee, and the
// default and maximum transition of a rotation. It covers the same message of the Delegation module for the
// period of the VS account fee allowances granted afterwards. The parameters are restored at the end.
func RunVsParamsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	vsQ := vstypes.NewQueryClient(client.Context())
	p0, err := vsQ.Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	deQ := detypes.NewQueryClient(client.Context())
	d0, err := deQ.Params(ctx, &detypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	orig, origDe, council := p0.Params, d0.Params, lib.CouncilAuthority()
	co, err := lib.NewCorporation(client, ctx, "vp_c", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE,
		detypes.MsgType_MSG_TYPE_UPDATE_VERIFIABLE_SERVICE, detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM)
	if err != nil {
		return err
	}
	_, xAddr, err := lib.Account(client, ctx, lib.Unique("vp_x"))
	if err != nil {
		return err
	}
	z, zAddr, err := lib.Account(client, ctx, lib.Unique("vp_z"))
	if err != nil {
		return err
	}
	stranger, strangerAddr, err := lib.Account(client, ctx, lib.Unique("vp_stranger"))
	if err != nil {
		return err
	}
	digest := []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}
	period := func(grantee string) time.Duration {
		a, _, err := lib.VsFeeAllowance(client, ctx, co.Policy, grantee)
		if err != nil {
			return 0
		}
		return a.Period
	}
	balance := func(addr string) math.Int { return c.Balance(client, ctx, addr) }
	pool := lib.VsPoolAddress()
	eOld, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: xAddr, VsAccountMsgTypes: digest,
		VsAccountFeeSpendLimit: lib.Uvna(math.NewInt(1_000_000))})
	if err != nil {
		return err
	}
	c.Check("an allowance granted before the change runs on the current vs_account_fee_period", period(xAddr) == origDe.VsAccountFeePeriod, period(xAddr))

	// Only the council may update the parameters.
	_, err = lib.Send(client, ctx, stranger, &vstypes.MsgUpdateParams{Signer: strangerAddr, Params: orig, Keys: lib.VsParamKeys})
	c.Check("an account refused", lib.ErrIs(err, vstypes.ErrInvalidSigner), err)
	_, err = co.Propose(client, ctx, &vstypes.MsgUpdateParams{Signer: co.Policy, Params: orig, Keys: lib.VsParamKeys})
	c.Check("a corporation refused", lib.ErrIs(err, vstypes.ErrInvalidSigner), err)
	_, err = lib.Send(client, ctx, stranger, &detypes.MsgUpdateParams{Signer: strangerAddr, Params: origDe, Keys: lib.DeParamKeys})
	c.Check("de: an account refused", lib.ErrIs(err, detypes.ErrInvalidSigner), err)
	_, err = co.Propose(client, ctx, &detypes.MsgUpdateParams{Signer: co.Policy, Params: origDe, Keys: lib.DeParamKeys})
	c.Check("de: a corporation refused", lib.ErrIs(err, detypes.ErrInvalidSigner), err)

	// Invalid values refused, valid ones applied, in one council round.
	restored := false
	restore := func() ([]lib.VsCouncilResult, error) {
		return lib.VsCouncilDecide(client, ctx, "restore vs params", []sdk.Msg{&vstypes.MsgUpdateParams{Signer: council, Params: orig, Keys: lib.VsParamKeys}},
			[]sdk.Msg{&detypes.MsgUpdateParams{Signer: council, Params: origDe, Keys: lib.DeParamKeys}})
	}
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		if !restored {
			if _, err := restore(); err != nil {
				fmt.Printf("❌ restore the vs parameters: %v\n", err)
			}
		}
	}()
	noTransition, noFeePeriod := orig, origDe
	noTransition.VidRotationMaxTransition = 0
	noFeePeriod.VsAccountFeePeriod = 0
	next := vstypes.Params{VsCreationFee: 0, VidRotationMaxTransition: time.Hour, VsMaxPublishedCredentials: 0, VsMaxDocumentSize: 2048}
	nextDe := detypes.Params{VsAccountFeePeriod: 30 * time.Second}
	results, err := lib.VsCouncilDecide(client, ctx, "vs params",
		[]sdk.Msg{&vstypes.MsgUpdateParams{Signer: council, Params: noTransition, Keys: []string{"vid_rotation_max_transition"}}},
		[]sdk.Msg{&detypes.MsgUpdateParams{Signer: council, Params: noFeePeriod, Keys: lib.DeParamKeys}},
		[]sdk.Msg{&vstypes.MsgUpdateParams{Signer: council, Params: next, Keys: lib.VsParamKeys}},
		[]sdk.Msg{&detypes.MsgUpdateParams{Signer: council, Params: nextDe, Keys: lib.DeParamKeys}})
	if err != nil {
		return err
	}
	c.Check("vid_rotation_max_transition 0 refused", !results[0].OK && strings.Contains(results[0].Log, "vid_rotation_max_transition must be a positive"), results[0].Log)
	c.Check("vs_account_fee_period 0 refused", !results[1].OK && strings.Contains(results[1].Log, "vs_account_fee_period must be a positive"), results[1].Log)
	ev := results[2].Events.First(vstypes.EventTypeUpdateModuleParameters)
	c.Check("council updates the vs parameters, the event carrying them", results[2].OK && ev["module"] == vstypes.ModuleName && strings.Contains(ev["msg"], `"3600s"`), results[2].Log, ev)
	evDe := results[3].Events.First(detypes.EventTypeUpdateModuleParameters)
	c.Check("council updates the de parameter, the event carrying it", results[3].OK && evDe["module"] == detypes.ModuleName && strings.Contains(evDe["msg"], `"30s"`), results[3].Log, evDe)
	p1, err := vsQ.Params(ctx, &vstypes.QueryParamsRequest{})
	c.Check("vs parameters query returns the new values", err == nil && p1.Params.Equal(next), err, p1)
	d1, err := deQ.Params(ctx, &detypes.QueryParamsRequest{})
	c.Check("de parameters query returns the new value", err == nil && d1.Params.Equal(nextDe), err, d1)
	if !results[2].OK || !results[3].OK {
		return c.Err()
	}

	// vs_creation_fee 0: registration moves no funds.
	before := balance(co.Policy)
	evs, err := co.Send(client, ctx, &vstypes.MsgRegisterVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, Vid: lib.GenerateUniqueDID(client, ctx)})
	reg := evs.First(vstypes.EventTypeRegisterVerifiableService)
	c.Check("registration with a zero creation fee is free", err == nil && reg[vstypes.AttributeKeyCreationFee] == "0" && reg[vstypes.AttributeKeyFundingAccount] == "" &&
		lib.VsTransferred(evs, co.Policy, pool).IsZero() && balance(co.Policy).Equal(before), err, reg)

	// vid_rotation_max_transition is the default and the bound of a rotation.
	rotate := func(transition *time.Duration) (lib.Event, error) {
		vid := lib.GenerateUniqueDID(client, ctx)
		_, err := co.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: eOld, ReservedVid: vid, VsAccount: xAddr,
			VsAccountMsgTypes: digest, VsAccountFeeSpendLimit: lib.Uvna(math.NewInt(1_000_000))})
		if err != nil {
			return nil, err
		}
		evs, err := co.Propose(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.Policy, VsId: eOld, Vid: vid, Transition: transition})
		return evs.First(vstypes.EventTypeRotateVerifiableIdentifier), err
	}
	ev, err = rotate(nil)
	window := lib.VsEventTime(ev, vstypes.AttributeKeyTransitionUntil).Sub(lib.VsEventTime(ev, vstypes.AttributeKeyNow))
	c.Check("default transition follows the new maximum", err == nil && window == next.VidRotationMaxTransition, err, ev)
	tooLong := next.VidRotationMaxTransition + time.Second
	_, err = rotate(&tooLong)
	c.Check("transition above the new maximum refused", lib.ErrIs(err, vstypes.ErrInvalidTransition), err)

	// vs_account_fee_period applies to allowances granted or adjusted afterwards.
	gp, err := lib.NetworkGasPrice(client, ctx)
	if err != nil {
		return err
	}
	store := func(vsID uint64) *ditypes.MsgStoreDigest {
		return &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: zAddr, Digest: lib.Digest(lib.Unique("vp")), VsId: vsID}
	}
	capGas := lib.GasCap(gp, store(0))
	capFee := lib.RequiredFee(gp.NetworkGasPriceNative, capGas)
	granted := lib.TxFee{Gas: capGas, Fee: lib.Uvna(capFee), Granter: co.Policy}
	eNew, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{VsAccount: zAddr, VsAccountMsgTypes: digest, VsAccountFeeSpendLimit: lib.Uvna(capFee)})
	if err != nil {
		return err
	}
	c.Check("a new allowance runs on the new period, the former keeps its own", period(zAddr) == nextDe.VsAccountFeePeriod && period(xAddr) == origDe.VsAccountFeePeriod,
		period(zAddr), " ", period(xAddr))
	corpBefore := balance(co.Policy)
	resp, err := lib.BroadcastWithFee(client, ctx, z, granted, store(eNew))
	c.Check("corporation pays one fee of the period", err == nil && resp != nil && resp.Code == 0, lib.VsOutcome(resp, err))
	resp, err = lib.BroadcastWithFee(client, ctx, z, granted, store(eNew))
	c.Check("a second fee in the same period refused", err == nil && lib.CodeIs(resp, feegrant.ErrFeeLimitExceeded), lib.VsOutcome(resp, err))
	a, _, err := lib.VsFeeAllowance(client, ctx, co.Policy, zAddr)
	if err != nil {
		return err
	}
	if err := lib.WaitForBlockTime(client, ctx, a.PeriodReset); err != nil {
		return err
	}
	resp, err = lib.BroadcastWithFee(client, ctx, z, granted, store(eNew))
	c.Check("the allowance resets with the next period", err == nil && resp != nil && resp.Code == 0, lib.VsOutcome(resp, err))
	nf, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	c.Check("corporation paid exactly two required fees and two digest creation fees", corpBefore.Sub(balance(co.Policy)).Equal(capFee.MulRaw(2).Add(nf.Digest.MulRaw(2))),
		corpBefore.Sub(balance(co.Policy)))
	_, err = co.Send(client, ctx, &vstypes.MsgUpdateVerifiableService{Corporation: co.Policy, Signer: co.DelegateAddr, VsId: eOld, VsAccount: xAddr,
		VsAccountMsgTypes: digest, VsAccountFeeSpendLimit: lib.Uvna(math.NewInt(2_000_000))})
	c.Check("the former allowance takes the new period at its entry's next change", err == nil && period(xAddr) == nextDe.VsAccountFeePeriod, err, period(xAddr))

	// Restore.
	results, err = restore()
	restored = err == nil
	c.Check("council restores the parameters", err == nil && len(results) == 2 && results[0].OK && results[1].OK, err, results)
	p2, err := vsQ.Params(ctx, &vstypes.QueryParamsRequest{})
	c.Check("vs parameters restored", err == nil && p2.Params.Equal(orig), err, p2)
	d2, err := deQ.Params(ctx, &detypes.QueryParamsRequest{})
	c.Check("de parameters restored", err == nil && d2.Params.Equal(origDe), err, d2)
	return c.Err()
}
