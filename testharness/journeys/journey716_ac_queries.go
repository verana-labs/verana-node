package journeys

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/verana-labs/verana-node/testharness/lib"
	actypes "github.com/verana-labs/verana-node/x/ac/types"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func init() {
	Register(Journey{ID: 716, Area: "ac", Name: "Accreditation queries: List filters and limits, Get, Params", Run: RunAcQueriesJourney})
}

// RunAcQueriesJourney covers List Accreditations (the entries of a service entry, by id, filtered by
// schema, role and activity, bounded by response_max_size), Get Accreditation and the module parameters.
func RunAcQueriesJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	e, err := lib.NewEcosystem(client, ctx, "acl_e", nil, nil)
	if err != nil {
		return err
	}
	now, err := lib.BlockTime(client, ctx)
	if err != nil {
		return err
	}
	t0 := now.Truncate(time.Second)
	at := func(t time.Time) *time.Time { return &t }
	root, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: e.SchemaID, EffectiveUntil: at(t0.Add(time.Hour))})
	if err != nil {
		return err
	}
	successor, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: e.SchemaID, EffectiveFrom: at(t0.Add(time.Hour)), EffectiveUntil: at(t0.Add(2 * time.Hour))})
	if err != nil {
		return err
	}
	onboarded, err := e.CreateSchema(client, ctx, e.ID, acIssuerEcosystem)
	if err != nil {
		return err
	}
	onboardedRoot, err := e.CreateRoot(client, ctx, &actypes.MsgCreateRootAccreditation{SchemaId: onboarded})
	if err != nil {
		return err
	}
	a, err := lib.NewParticipant(client, ctx, "acl_a", e.ID, detypes.MsgType_MSG_TYPE_SELF_CREATE_ACCREDITATION, detypes.MsgType_MSG_TYPE_START_ONBOARDING)
	if err != nil {
		return err
	}
	self := func(role tdtypes.AccreditationRole, validator uint64, from, until time.Time) uint64 {
		m := &actypes.MsgSelfCreateAccreditation{Corporation: a.Policy, Signer: a.DelegateAddr, Role: role, ValidatorAccreditationId: validator, VsId: a.VsID, EffectiveUntil: &until}
		if from.After(t0) {
			m.EffectiveFrom = &from
		}
		evs, err := a.Send(client, ctx, m)
		if err != nil {
			c.Check("self-create an entry", false, err)
		}
		return evs.First(actypes.EventTypeSelfCreateAccreditation).Uint("accreditation_id")
	}
	issuer := self(acIssuer, root, t0, t0.Add(time.Hour))
	verifier := self(acVerifier, root, t0, t0.Add(time.Hour))
	future := self(acIssuer, successor, t0.Add(time.Hour), t0.Add(2*time.Hour))
	evs, err := a.Send(client, ctx, &actypes.MsgStartOnboarding{Corporation: a.Policy, Signer: a.DelegateAddr, Role: acIssuer, ValidatorAccreditationId: onboardedRoot, VsId: a.VsID})
	pending := evs.First(actypes.EventTypeStartOnboarding).Uint("accreditation_id")
	if err != nil {
		return err
	}
	acQ := actypes.NewQueryClient(client.Context())
	list := func(req *actypes.QueryListAccreditationsRequest) ([]uint64, error) {
		r, err := acQ.ListAccreditations(ctx, req)
		if err != nil {
			return nil, err
		}
		var ids []uint64
		for _, x := range r.Accreditations {
			ids = append(ids, x.Id)
		}
		return ids, nil
	}
	expect := func(name string, req *actypes.QueryListAccreditationsRequest, want ...uint64) {
		got, err := list(req)
		c.Check(name, err == nil && slices.Equal(got, want), err, fmt.Sprint(got), " != ", fmt.Sprint(want))
	}
	invalid := func(name string, req *actypes.QueryListAccreditationsRequest) {
		_, err := list(req)
		c.Check(name, status.Code(err) == codes.InvalidArgument, err)
	}

	// List Accreditations: the current entries of a service entry, by id, filtered.
	expect("all entries of the service entry, ordered by id", &actypes.QueryListAccreditationsRequest{VsId: a.VsID}, issuer, verifier, future, pending)
	expect("filtered by schema", &actypes.QueryListAccreditationsRequest{VsId: a.VsID, SchemaId: e.SchemaID}, issuer, verifier, future)
	expect("filtered by the other schema", &actypes.QueryListAccreditationsRequest{VsId: a.VsID, SchemaId: onboarded}, pending)
	expect("filtered by role", &actypes.QueryListAccreditationsRequest{VsId: a.VsID, Role: acIssuer}, issuer, future, pending)
	expect("filtered by schema and role", &actypes.QueryListAccreditationsRequest{VsId: a.VsID, SchemaId: e.SchemaID, Role: acVerifier}, verifier)
	expect("only the active ones: neither future nor pending", &actypes.QueryListAccreditationsRequest{VsId: a.VsID, OnlyValid: true}, issuer, verifier)
	expect("at most response_max_size, from the lowest id", &actypes.QueryListAccreditationsRequest{VsId: a.VsID, ResponseMaxSize: 2}, issuer, verifier)
	expect("response_max_size 1024 accepted", &actypes.QueryListAccreditationsRequest{VsId: a.VsID, ResponseMaxSize: 1024}, issuer, verifier, future, pending)
	expect("the roots of the controller's service entry", &actypes.QueryListAccreditationsRequest{VsId: e.VsID, SchemaId: e.SchemaID, Role: acEcosystem}, root, successor)
	expect("an unknown service entry lists nothing", &actypes.QueryListAccreditationsRequest{VsId: 1 << 40})
	invalid("vs_id is required", &actypes.QueryListAccreditationsRequest{SchemaId: e.SchemaID})
	invalid("response_max_size above 1024 refused", &actypes.QueryListAccreditationsRequest{VsId: a.VsID, ResponseMaxSize: 1025})
	invalid("an unknown role refused", &actypes.QueryListAccreditationsRequest{VsId: a.VsID, Role: tdtypes.AccreditationRole(99)})

	// Get Accreditation and the parameters.
	r, err := acQ.GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{Id: future})
	c.Check("get an entry by id", err == nil && r.Accreditation.Id == future && r.Accreditation.ValidatorAccreditationId == successor &&
		r.Accreditation.EffectiveFrom.Equal(t0.Add(time.Hour)), err, r)
	_, err = acQ.GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{})
	c.Check("get without an id refused", status.Code(err) == codes.InvalidArgument, err)
	_, err = acQ.GetAccreditation(ctx, &actypes.QueryGetAccreditationRequest{Id: 1 << 40})
	c.Check("an unknown entry is not found", status.Code(err) == codes.NotFound, err)
	p, err := acQ.Params(ctx, &actypes.QueryParamsRequest{})
	c.Check("module parameters within their range", err == nil && p.Params.AccreditationMaxEntriesPerParticipation >= 2 && p.Params.AccreditationMaxEntriesPerParticipation <= 64, err, p)
	return c.Err()
}
