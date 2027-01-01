package journeys

import (
	"context"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

func init() {
	Register(Journey{ID: 62, Area: "ec", Name: "Update Ecosystem: service entry move, transition window, no-op, ownership", Run: RunEcUpdateJourney})
}

// RunEcUpdateJourney covers MOD-ES-MSG-2: the move of an ecosystem to another service entry of its corporation,
// the transition window its event carries, the no-op on the same entry, and every precondition.
func RunEcUpdateJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	own, err := lib.NewCorporation(client, ctx, "ec62_own", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM, detypes.MsgType_MSG_TYPE_UPDATE_ECOSYSTEM,
		detypes.MsgType_MSG_TYPE_ARCHIVE_ECOSYSTEM, detypes.MsgType_MSG_TYPE_REGISTER_VERIFIABLE_SERVICE)
	if err != nil {
		return err
	}
	other, err := lib.NewCorporation(client, ctx, "ec62_other", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM)
	if err != nil {
		return err
	}
	_, strangerAddr, err := lib.Account(client, ctx, "ec62_stranger")
	if err != nil {
		return err
	}
	stranger, err := client.Account("ec62_stranger")
	if err != nil {
		return err
	}
	eco, err := own.CreateEcosystem(client, ctx)
	if err != nil {
		return err
	}
	otherEco, err := other.CreateEcosystem(client, ctx)
	if err != nil {
		return err
	}
	vs2, err := own.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}
	vs3, err := own.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}
	vsP, err := vstypes.NewQueryClient(client.Context()).Params(ctx, &vstypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	max := vsP.Params.VidRotationMaxTransition
	dur := func(d time.Duration) *time.Duration { return &d }
	msg := func(vsID uint64, transition *time.Duration) *ectypes.MsgUpdateEcosystem {
		return &ectypes.MsgUpdateEcosystem{Corporation: own.Policy, Signer: own.DelegateAddr, Id: eco, VsId: vsID, Transition: transition}
	}
	state := func() ectypes.EcosystemWithVersions {
		r, err := lib.QueryEcosystem(client, ctx, eco)
		if err != nil {
			c.Check("query ecosystem", false, err)
			return ectypes.EcosystemWithVersions{}
		}
		return r.Ecosystem
	}
	initial := state()

	// Preconditions of MOD-ES-MSG-2-2-1.
	_, err = other.Send(client, ctx, &ectypes.MsgUpdateEcosystem{Corporation: other.Policy, Signer: other.DelegateAddr, Id: otherEco, VsId: other.VsID})
	c.Check("delegate not authorized for Update Ecosystem refused", lib.ErrIs(err, detypes.ErrAuthzMsgTypeNotFound), err)
	m := msg(vs2, nil)
	m.Signer = strangerAddr
	_, err = lib.Send(client, ctx, stranger, m)
	c.Check("account with no delegate authorization refused", lib.ErrIs(err, detypes.ErrAuthzNotFound), err)
	refused := func(name string, m *ectypes.MsgUpdateEcosystem, want error) {
		_, err := own.Send(client, ctx, m)
		c.Check(name, lib.ErrHas(err, want.Error()), err)
	}
	m = msg(vs2, nil)
	m.Id = otherEco
	refused("ecosystem of another corporation refused", m, ectypes.ErrUnauthorizedDelegate)
	m = msg(vs2, nil)
	m.Id = 1 << 50
	refused("unknown ecosystem refused", m, ectypes.ErrEcosystemNotFound)
	m = msg(vs2, nil)
	m.Id = 0
	refused("missing id refused", m, ectypes.ErrInvalidSubject)
	refused("missing vs_id refused", msg(0, nil), ectypes.ErrInvalidSubject)
	refused("service entry of another corporation refused (VID ownership)", msg(other.VsID, nil), ectypes.ErrVerifiableServiceNotOwned)
	refused("unknown service entry refused", msg(1<<50, nil), vstypes.ErrVerifiableServiceNotFound)
	refused("transition beyond vid_rotation_max_transition refused", msg(vs2, dur(max+time.Second)), ectypes.ErrInvalidTransition)
	refused("negative transition refused", msg(vs2, dur(-time.Second)), ectypes.ErrInvalidTransition)
	refused("transition of a fraction of a second refused", msg(vs2, dur(1500*time.Millisecond)), ectypes.ErrInvalidTransition)
	c.Check("refused updates left the ecosystem on its entry", state().VsId == own.VsID, state().VsId)

	// moved sends m and checks the event and the new entry; transition is the expected window.
	moved := func(name string, send func() (lib.Events, error), former, to uint64, transition time.Duration) lib.Event {
		evs, err := send()
		ev := evs.First(ectypes.EventTypeUpdateEcosystem)
		now, _ := time.Parse(time.RFC3339, ev["now"])
		until, _ := time.Parse(time.RFC3339, ev["transition_until"])
		c.Check(name, err == nil && ev["module"] == ectypes.ModuleName && ev.Uint("ecosystem_id") == eco && ev.Uint("former_vs_id") == former &&
			ev.Uint("vs_id") == to && !now.IsZero() && until.Sub(now) == transition, err, ev)
		c.Check(name+": entry changed", state().VsId == to, state().VsId)
		return ev
	}
	moved("move to another entry; transition defaults to vid_rotation_max_transition", func() (lib.Events, error) {
		return own.Send(client, ctx, msg(vs2, nil))
	}, own.VsID, vs2, max)
	evs, err := own.Send(client, ctx, msg(vs2, dur(time.Hour)))
	c.Check("update to the same entry is a no-op without event", err == nil && len(evs.Of(ectypes.EventTypeUpdateEcosystem)) == 0 && state().VsId == vs2, err, evs)
	moved("explicit transition of one hour", func() (lib.Events, error) { return own.Send(client, ctx, msg(vs3, dur(time.Hour))) }, vs2, vs3, time.Hour)
	moved("transition equal to the maximum accepted", func() (lib.Events, error) { return own.Send(client, ctx, msg(vs2, dur(max))) }, vs3, vs2, max)
	moved("transition 0 ends the former identifier at once", func() (lib.Events, error) { return own.Send(client, ctx, msg(vs3, dur(0))) }, vs2, vs3, 0)

	// The group-proposal path.
	ev := moved("the corporation moves it through a group proposal", func() (lib.Events, error) {
		m := msg(own.VsID, nil)
		m.Signer = own.Policy
		return own.Propose(client, ctx, m)
	}, vs3, own.VsID, max)
	c.Check("the proposal path event carries the message", ev["msg"] != "", ev)

	// Archiving is informational: an archived ecosystem is still updated.
	if _, err := own.Send(client, ctx, &ectypes.MsgArchiveEcosystem{Corporation: own.Policy, Signer: own.DelegateAddr, Id: eco, Archive: true}); err != nil {
		return err
	}
	moved("an archived ecosystem is moved", func() (lib.Events, error) { return own.Send(client, ctx, msg(vs2, nil)) }, own.VsID, vs2, max)
	final := state()
	c.Check("the move changes nothing else", final.Id == initial.Id && final.Language == initial.Language && final.ActiveVersion == initial.ActiveVersion &&
		final.Created.Equal(initial.Created) && final.Archived && len(final.Versions) == len(initial.Versions), final)
	vid, err := lib.EcosystemVid(client, ctx, eco)
	reg, rerr := lib.QueryVerifiableService(client, ctx, vs2)
	c.Check("the ecosystem resolves to the identifier of its new entry", err == nil && rerr == nil && vid == reg.VerifiableService.Vid, err, rerr)
	return c.Err()
}
