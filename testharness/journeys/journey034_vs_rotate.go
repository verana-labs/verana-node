package journeys

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cosmossdk.io/math"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ditypes "github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 34, Area: "vs", Name: "Rotate Verifiable Identifier: transition windows, VID reuse and refusals", Run: RunVsRotateJourney})
}

// RunVsRotateJourney covers Rotate Verifiable Identifier: the transition window of the event (default,
// 0, the maximum), what a rotation leaves unchanged, the immediate reuse of a rotated-away VID and the
// refusals.
func RunVsRotateJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	vsQ := vstypes.NewQueryClient(client.Context())
	params, err := vsQ.Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	maxTransition := params.Params.VidRotationMaxTransition
	co, err := lib.NewCorporation(client, ctx, "vrot_c", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	v, vAddr, err := lib.Account(client, ctx, lib.Unique("vrot_vs"))
	if err != nil {
		return err
	}
	hour := time.Hour
	vid1 := lib.GenerateUniqueDID(client, ctx)
	e1, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{Vid: vid1, VsAccount: vAddr,
		VsAccountMsgTypes: []detypes.MsgType{detypes.MsgType_MSG_TYPE_STORE_DIGEST}, VsAccountSpendLimit: lib.Uvna(math.NewInt(5_000_000)),
		VsAccountPeriod: &hour, VsAccountFeeSpendLimit: lib.Uvna(math.NewInt(1_000_000))})
	if err != nil {
		return err
	}
	byVid := func(vid string) (uint64, error) {
		r, err := vsQ.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Vid: vid})
		if err != nil {
			return 0, err
		}
		return r.VerifiableService.Id, nil
	}
	store := func() ([]byte, error) {
		d := lib.Digest(lib.Unique("vrot"))
		_, err := lib.Send(client, ctx, v, &ditypes.MsgStoreDigest{Corporation: co.Policy, Signer: vAddr, Digest: d, VsId: e1})
		return d, err
	}
	rotate := func(id uint64, vid string, transition *time.Duration) (lib.Event, error) {
		evs, err := co.Propose(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.Policy, VsId: id, Vid: vid, Transition: transition})
		return evs.First(vstypes.EventTypeRotateVerifiableIdentifier), err
	}
	window := func(ev lib.Event) time.Duration {
		return lib.VsEventTime(ev, vstypes.AttributeKeyTransitionUntil).Sub(lib.VsEventTime(ev, vstypes.AttributeKeyNow))
	}
	d1, err := store()
	if err != nil {
		return err
	}
	before := lib.VsService(client, ctx, e1)
	if before == nil || before.Budget == nil {
		return fmt.Errorf("entry %d has no budget", e1)
	}

	// Default transition: vid_rotation_max_transition.
	vid2 := lib.GenerateUniqueDID(client, ctx)
	ev, err := rotate(e1, vid2, nil)
	c.Check("rotate through a corporation proposal", err == nil && ev.Uint(vstypes.AttributeKeyVsID) == e1 && ev[vstypes.AttributeKeyFormer] == vid1 &&
		ev[vstypes.AttributeKeyVid] == vid2, err, ev)
	c.Check("default transition window is vid_rotation_max_transition", window(ev) == maxTransition, window(ev), " != ", maxTransition)
	c.Check("proposal event carries the message", strings.Contains(ev["msg"], vid2), ev)
	_, errOld := byVid(vid1)
	id, errNew := byVid(vid2)
	c.Check("the former VID no longer resolves, the new one does", status.Code(errOld) == codes.NotFound && errNew == nil && id == e1, errOld, errNew)
	after := lib.VsService(client, ctx, e1)
	c.Check("owner, creation time, VS account and configuration unchanged", after != nil && after.VerifiableService.Vid == vid2 &&
		after.VerifiableService.CorporationId == co.ID && after.VerifiableService.Created.Equal(before.VerifiableService.Created) &&
		after.VerifiableService.VsAccount == vAddr && len(after.VerifiableService.MsgTypes) == 1 && *after.VerifiableService.Period == hour &&
		after.VerifiableService.FeeSpendLimit.Equal(before.VerifiableService.FeeSpendLimit), after)
	c.Check("budget unchanged", after != nil && after.Budget != nil && after.Budget.RemainingSpend.Equal(before.Budget.RemainingSpend) &&
		after.Budget.Expiration.Equal(*before.Budget.Expiration), after)
	dg, err := ditypes.NewQueryClient(client.Context()).GetDigest(ctx, &ditypes.QueryGetDigestRequest{Digest: d1})
	c.Check("digests anchored before the rotation keep their entry", err == nil && dg.Digest != nil && dg.Digest.VsId == e1, err, dg)
	_, err = store()
	c.Check("the VS account keeps acting for the entry", err == nil, err)

	// A rotated-away VID may be registered again at once.
	e2, err := co.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{Vid: vid1})
	c.Check("rotated-away VID registered by another entry", err == nil && e2 > 0, err)
	_, err = rotate(e1, vid1, nil)
	c.Check("rotation to the current VID of another entry refused", lib.ErrIs(err, vstypes.ErrVidTaken), err)
	_, err = rotate(e1, vid2, nil)
	c.Check("rotation to the entry's own current VID refused", lib.ErrIs(err, vstypes.ErrInvalidVid, "must differ"), err)
	vid5 := lib.GenerateUniqueDID(client, ctx)
	_, err = rotate(e2, vid5, nil)
	c.Check("rotate the second entry away", err == nil, err)
	ev, err = rotate(e2, vid1, nil)
	c.Check("and back to its former VID at once", err == nil && ev[vstypes.AttributeKeyFormer] == vid5 && ev[vstypes.AttributeKeyVid] == vid1, err, ev)

	// Transition 0 ends the former VID at once; the maximum is inclusive.
	zero := time.Duration(0)
	ev, err = rotate(e1, lib.GenerateUniqueDID(client, ctx), &zero)
	c.Check("transition 0: transition_until = now", err == nil && ev[vstypes.AttributeKeyTransitionUntil] != "" && window(ev) == 0, err, ev)
	ev, err = rotate(e1, lib.GenerateUniqueDID(client, ctx), &maxTransition)
	c.Check("transition equal to the maximum accepted", err == nil && window(ev) == maxTransition, err, ev)
	tooLong, negative := maxTransition+time.Second, -time.Second
	_, err = rotate(e1, lib.GenerateUniqueDID(client, ctx), &tooLong)
	c.Check("transition above the maximum refused", lib.ErrIs(err, vstypes.ErrInvalidTransition, "exceeds vid_rotation_max_transition"), err)
	_, err = rotate(e1, lib.GenerateUniqueDID(client, ctx), &negative)
	c.Check("negative transition refused", lib.ErrIs(err, vstypes.ErrInvalidTransition), err)

	// Refusals.
	_, err = rotate(e1, "not a uri", nil)
	c.Check("VID that is not an RFC 3986 URI refused", lib.ErrIs(err, vstypes.ErrInvalidVid), err)
	_, err = rotate(1<<62, lib.GenerateUniqueDID(client, ctx), nil)
	c.Check("unknown entry refused", lib.ErrIs(err, vstypes.ErrVerifiableServiceNotFound), err)
	var foreign uint64
	for id := uint64(1); id < e1 && foreign == 0; id++ {
		if r := lib.VsService(client, ctx, id); r != nil && r.VerifiableService.CorporationId != co.ID {
			foreign = id
		}
	}
	_, err = rotate(foreign, lib.GenerateUniqueDID(client, ctx), nil)
	c.Check("entry of another corporation refused", foreign > 0 && lib.ErrIs(err, vstypes.ErrNotOwner), foreign, err)
	_, err = co.Send(client, ctx, &vstypes.MsgRotateVerifiableIdentifier{Signer: co.DelegateAddr, VsId: e1, Vid: lib.GenerateUniqueDID(client, ctx)})
	c.Check("not delegable: a delegate signing it refused", lib.ErrIs(err, sdkerrors.ErrUnauthorized, "must be executed through a proposal of"), err)

	// The corporation's own entry rotates like any other; the corporation keeps referencing it.
	own := lib.GenerateUniqueDID(client, ctx)
	_, err = rotate(co.VsID, own, nil)
	id, errNew = byVid(own)
	corp, errCo := lib.QueryCorporation(client, ctx, co.ID)
	c.Check("rotate the corporation's own VID", err == nil && errNew == nil && id == co.VsID && errCo == nil && corp.Corporation.VsId == co.VsID, err, errNew, errCo)
	return c.Err()
}
