package journeys

import (
	"context"
	"fmt"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// RunAccreditationsJourney covers root accreditations and their successor, self-created entries
// under a root, Set Accreditation Effective Until, the expiry sweep and Revoke Accreditation.
func RunAccreditationsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "acr_e", nil, nil,
		detypes.MsgType_MSG_TYPE_SET_ACCREDITATION_EFFECTIVE_UNTIL, detypes.MsgType_MSG_TYPE_REVOKE_ACCREDITATION)
	if err != nil {
		return err
	}
	p, err := lib.NewParticipant(client, ctx, "acr_p", e.ID, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION)
	if err != nil {
		return err
	}
	acQ := actypes.NewQueryClient(client.Context())
	exists := func(id uint64) bool {
		_, err := acQ.GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{Id: id})
		return !c.Absent(err)
	}
	roots := func() string {
		r, err := acQ.ListAccreditations(ctx, &actypes.QueryListAccreditationsRequest{VsId: e.VsID, SchemaId: e.SchemaID, Role: tdtypes.AccreditationRole_ECOSYSTEM})
		if err != nil {
			return err.Error()
		}
		var ids []uint64
		for _, a := range r.Accreditations {
			ids = append(ids, a.Id)
		}
		return fmt.Sprint(ids)
	}
	at := func(t time.Time) *time.Time { return &t }
	root := func(from, until *time.Time) (lib.Events, error) {
		return e.Send(client, ctx, &actypes.MsgCreateRootAccreditation{Corporation: e.Policy, Signer: e.DelegateAddr, SchemaId: e.SchemaID, VsId: e.VsID,
			EffectiveFrom: from, EffectiveUntil: until, IssuanceFees: 2})
	}
	selfCreate := func(vsID, validator uint64, until time.Time) (lib.Events, error) {
		return p.Send(client, ctx, &actypes.MsgSelfCreateAccreditation{Corporation: p.Policy, Signer: p.DelegateAddr, Role: tdtypes.AccreditationRole_ISSUER,
			ValidatorAccreditationId: validator, VsId: vsID, EffectiveUntil: &until})
	}
	t0, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	t0 = t0.Truncate(time.Second)
	start, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return err
	}

	// A schema holds a current root and at most one successor, without overlap.
	evs, err := root(nil, at(t0.Add(120*time.Second)))
	ev := evs.First(actypes.EventTypeCreateRootAccreditation)
	r1 := ev.Uint("accreditation_id")
	c.Check("create root R1 in force now", err == nil && ev["role"] == "ECOSYSTEM" && ev.Uint("vs_id") == e.VsID && ev["effective_from"] != "", err, ev)
	evs, err = root(at(t0.Add(120*time.Second)), at(t0.Add(240*time.Second)))
	r2 := evs.First(actypes.EventTypeCreateRootAccreditation).Uint("accreditation_id")
	c.Check("create successor root R2", err == nil && r2 > r1, err)
	_, err = root(at(t0.Add(240*time.Second)), at(t0.Add(360*time.Second)))
	c.Check("a third root refused while R1 and R2 stand", lib.ErrHas(err, "already holds a current root and a successor"), err)
	_, err = root(at(t0.Add(130*time.Second)), at(t0.Add(180*time.Second)))
	c.Check("an overlapping root refused", lib.ErrIs(err, actypes.ErrOverlap), err)
	c.Check("schema lists R1 and R2", roots() == fmt.Sprint([]uint64{r1, r2}), roots())
	_, err = p.Propose(client, ctx, &actypes.MsgCreateRootAccreditation{Corporation: p.Policy, Signer: p.Policy, SchemaId: e.SchemaID, VsId: p.VsID})
	c.Check("a root refused to a corporation not controlling the ecosystem", lib.ErrHas(err, "does not control ecosystem"), err)

	// Self-created entries stay within their root.
	evs, err = selfCreate(p.VsID, r1, t0.Add(110*time.Second))
	ev = evs.First(actypes.EventTypeSelfCreateAccreditation)
	issuer := ev.Uint("accreditation_id")
	c.Check("self-create an ISSUER entry under R1", err == nil && ev["role"] == "ISSUER" && ev.Uint("validator_accreditation_id") == r1, err, ev)
	_, err = selfCreate(p.VsID, r1, t0.Add(100*time.Second))
	c.Check("an overlapping self-created entry refused", lib.ErrIs(err, actypes.ErrOverlap), err)
	vs2, err := p.RegisterService(client, ctx, &vstypes.MsgRegisterVerifiableService{})
	if err != nil {
		return err
	}
	_, err = selfCreate(vs2, r1, t0.Add(150*time.Second))
	c.Check("a self-created entry beyond its root refused", lib.ErrHas(err, "invalid effective window"), err)

	// Set Accreditation Effective Until moves the end of R1 without overlapping R2.
	setUntil := func(id uint64, until time.Time) (lib.Events, error) {
		return e.Send(client, ctx, &actypes.MsgSetAccreditationEffectiveUntil{Corporation: e.Policy, Signer: e.DelegateAddr, Id: id, EffectiveUntil: &until})
	}
	_, err = setUntil(r1, t0.Add(180*time.Second))
	c.Check("extending R1 into R2 refused", lib.ErrIs(err, actypes.ErrOverlap), err)
	end := t0.Add(115 * time.Second)
	evs, err = setUntil(r1, end)
	c.Check("reduce R1", err == nil && evs.First(actypes.EventTypeSetAccreditationEffectiveUntil)["effective_until"] == end.UTC().Format(time.RFC3339), err, evs.First(actypes.EventTypeSetAccreditationEffectiveUntil))

	// The expiry sweep deletes R1 and the entry under it.
	if err := lib.WaitForBlockTime(client, ctx, end.Add(2*time.Second)); err != nil {
		return err
	}
	c.Check("expired R1 and its ISSUER entry swept", !exists(r1) && !exists(issuer))
	now, err := client.LatestBlockHeight(ctx)
	if err != nil {
		return err
	}
	expired := map[uint64]lib.Event{}
	for h := start + 1; h <= now; h++ {
		evs, err := lib.BlockEvents(client, ctx, h)
		if err != nil {
			return err
		}
		for _, x := range evs.Of(actypes.EventTypeExpireAccreditation) {
			expired[x.Uint("accreditation_id")] = x
		}
	}
	xr, xi := expired[r1], expired[issuer]
	c.Check("expire_accreditation events for both", xr != nil && xi != nil && xr["effective_until"] == end.UTC().Format(time.RFC3339) &&
		xr.Uint("vs_id") == e.VsID && xr["role"] == "ECOSYSTEM" && xi["effective_until"] == t0.Add(110*time.Second).UTC().Format(time.RFC3339) &&
		xi.Uint("vs_id") == p.VsID && xi.Uint("schema_id") == e.SchemaID && xi["role"] == "ISSUER", expired)
	d, err := lib.AcDeposit(client, ctx, p.VsID, e.SchemaID, tdtypes.AccreditationRole_ISSUER)
	c.Check("the deposit the swept entry left empty is deleted", err == nil && d == nil, err, d)
	c.Check("schema lists R2", roots() == fmt.Sprint([]uint64{r2}), roots())

	evs, err = root(at(t0.Add(240*time.Second)), at(t0.Add(360*time.Second)))
	r3 := evs.First(actypes.EventTypeCreateRootAccreditation).Uint("accreditation_id")
	c.Check("the next successor accepted once R1 is gone", err == nil && r3 > 0, err)
	evs, err = e.Send(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: e.Policy, Signer: e.DelegateAddr, Id: r2})
	c.Check("controller revokes R2", err == nil && evs.First(actypes.EventTypeRevokeAccreditation).Uint("accreditation_id") == r2, err)
	c.Check("R2 deleted, schema lists R3", !exists(r2) && roots() == fmt.Sprint([]uint64{r3}), roots())
	_, err = p.Propose(client, ctx, &actypes.MsgRevokeAccreditation{Corporation: p.Policy, Signer: p.Policy, Id: r3})
	c.Check("revocation refused to another corporation", lib.ErrHas(err, "may not revoke"), err)
	return c.Err()
}
