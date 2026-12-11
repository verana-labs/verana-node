package journeys

import (
	"context"
	"fmt"

	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 7, Area: "co", Name: "Update Corporation: delegate and proposal paths, no-op, ownership and authorization", Run: RunCoUpdateCorporationJourney})
}

// RunCoUpdateCorporationJourney covers Update Corporation [MOD-CO-MSG-2]: a delegate and the corporation's own
// proposal point the corporation at another entry it owns; a no-op emits nothing; every other entry and
// every unauthorized signer is refused.
func RunCoUpdateCorporationJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	a, err := lib.NewCorporation(client, ctx, "co7_a", detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION, detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	b, err := lib.NewCorporation(client, ctx, "co7_b", detypes.MsgType_MSG_TYPE_UPDATE_CORPORATION)
	if err != nil {
		return err
	}
	x, err := lib.NewCorporation(client, ctx, "co7_x", detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	vq := vstypes.NewQueryClient(client.Context())
	vsOf := func(corp uint64) uint64 {
		co, err := lib.CoCorporation(client, ctx, corp)
		if err != nil {
			c.Check("query corporation", false, err)
		}
		return co.VsId
	}
	first := a.VsID
	firstVid, err := vq.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: first})
	if err != nil {
		return err
	}
	second, err := a.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}

	// A delegate points the corporation at its second entry.
	_, evs, err := lib.CoSend(client, ctx, a.Delegate, &cotypes.MsgUpdateCorporation{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: second})
	ev := evs.First(cotypes.EventTypeUpdateCorporation)
	c.Check("delegate updates the corporation's entry", err == nil && vsOf(a.ID) == second, err)
	c.Check("event carries the corporation, the former and the new entry", ev.Uint("corporation_id") == a.ID && ev.Uint("former_vs_id") == first &&
		ev.Uint("vs_id") == second && ev["module"] == "co" && ev["msg"] == "", ev)
	former, err := vq.GetVerifiableService(ctx, &vstypes.QueryGetVerifiableServiceRequest{Id: first})
	c.Check("former entry stays the corporation's, its VID unchanged", err == nil && former.VerifiableService.CorporationId == a.ID &&
		former.VerifiableService.Vid == firstVid.VerifiableService.Vid, err, former)

	// Setting the entry it already holds is a no-op that emits nothing.
	_, evs, err = lib.CoSend(client, ctx, a.Delegate, &cotypes.MsgUpdateCorporation{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: second})
	c.Check("same entry again succeeds without an event", err == nil && len(evs.Of(cotypes.EventTypeUpdateCorporation)) == 0 && vsOf(a.ID) == second, err, evs.Of(cotypes.EventTypeUpdateCorporation))

	// The corporation's own proposal moves it back.
	evs, err = a.Propose(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: a.Policy, Signer: a.Policy, VsId: first})
	ev = evs.First(cotypes.EventTypeUpdateCorporation)
	c.Check("corporation's proposal updates its entry", err == nil && vsOf(a.ID) == first, err)
	c.Check("proposal event carries the entries and the message", ev.Uint("former_vs_id") == second && ev.Uint("vs_id") == first &&
		lib.ErrHas(fmt.Errorf("%s", ev["msg"]), fmt.Sprintf(`"vs_id":"%d"`, first)), ev)

	// Entries it does not own, and malformed messages.
	_, err = a.Send(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: b.VsID})
	c.Check("entry of another corporation refused", lib.ErrIs(err, cotypes.ErrVerifiableServiceNotOwned, fmt.Sprintf("belongs to corporation %d", b.ID)), err)
	_, err = a.Send(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: a.Policy, Signer: a.DelegateAddr, VsId: 1 << 40})
	c.Check("unknown entry refused", lib.ErrIs(err, vstypes.ErrVerifiableServiceNotFound), err)
	_, err = a.Send(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: a.Policy, Signer: a.DelegateAddr})
	c.Check("missing vs_id refused", lib.ErrIs(err, cotypes.ErrInvalidVsID, "vs_id is required"), err)
	_, err = a.Send(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: "verana1notanaddress", Signer: a.DelegateAddr, VsId: second})
	c.Check("invalid corporation account refused", lib.ErrIs(err, sdkerrors.ErrInvalidAddress, "corporation"), err)

	// Signers the corporation did not authorize.
	_, err = a.Send(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: a.DelegateAddr, Signer: a.DelegateAddr, VsId: second})
	c.Check("account that is no corporation refused", lib.ErrIs(err, cotypes.ErrCorporationNotRegistered), err)
	_, err = b.Send(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: a.Policy, Signer: b.DelegateAddr, VsId: second})
	c.Check("delegate of another corporation refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	_, err = x.Send(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: x.Policy, Signer: x.DelegateAddr, VsId: x.VsID})
	c.Check("delegate not authorized for Update Corporation refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	_, err = b.Propose(client, ctx, &cotypes.MsgUpdateCorporation{Corporation: a.Policy, Signer: b.Policy, VsId: second})
	c.Check("proposal of another corporation refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	c.Check("corporation still points at its first entry", vsOf(a.ID) == first, vsOf(a.ID))
	return c.Err()
}
