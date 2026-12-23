package journeys

import (
	"context"
	"strings"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
)

func init() {
	Register(Journey{ID: 9, Area: "co", Name: "co Update Module Parameters: council only, the creation fee and its effect", Run: RunCoUpdateParamsJourney, Needs: []string{"council"}})
}

// RunCoUpdateParamsJourney covers Update Module Parameters of co [MOD-CO-MSG-3] and List Module Parameters
// [MOD-CO-QRY-3]: only the council account may sign it, the keys must name parameters of the module, and
// a new corporation_creation_fee is the fee the next Create Corporation pays. The parameter is restored at the end.
func RunCoUpdateParamsJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	q := cotypes.NewQueryClient(client.Context())
	p0, err := q.Params(ctx, &cotypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	orig, council := p0.Params, lib.CouncilAuthority()
	keys := []string{"corporation_creation_fee"}
	cooluser := lib.GetAccount(client, lib.COOLUSER_NAME)
	coolAddr, err := cooluser.Address(lib.GetAddressPrefix())
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, cooluser, &cotypes.MsgUpdateParams{Signer: coolAddr, Params: orig, Keys: keys})
	c.Check("update signed by an account refused", lib.ErrIs(err, cotypes.ErrInvalidSigner, "expected "+council), err)
	a, err := lib.NewCorporation(client, ctx, "co9")
	if err != nil {
		return err
	}
	_, err = a.Propose(client, ctx, &cotypes.MsgUpdateParams{Signer: a.Policy, Params: orig, Keys: keys})
	c.Check("update executed by a corporation's proposal refused", lib.ErrIs(err, cotypes.ErrInvalidSigner), err)

	for name, ks := range map[string][]string{
		"no key":                        nil,
		"an unknown key":                {"epoch_length"},
		"a repeated key":                {"corporation_creation_fee", "corporation_creation_fee"},
		"a key of another module":       {"vs_creation_fee"},
		"a key of the ecosystem module": {"ecosystem_creation_fee"},
	} {
		evs, err := lib.CoCouncilExec(client, ctx, "co params, "+name, &cotypes.MsgUpdateParams{Signer: council, Params: orig, Keys: ks})
		exec := evs.First("cosmos.group.v1.EventExec")
		c.Check("the council's update with "+name+" aborts", err == nil && exec["result"] == group.PROPOSAL_EXECUTOR_RESULT_FAILURE.String() &&
			strings.Contains(exec["logs"], cotypes.ErrInvalidParams.Error()), err, exec)
	}

	next := orig
	next.CorporationCreationFee = orig.CorporationCreationFee + 7
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		evs, rerr := lib.CoCouncilExec(client, ctx, "restore co params", &cotypes.MsgUpdateParams{Signer: council, Params: orig, Keys: keys})
		p, qerr := q.Params(ctx, &cotypes.QueryParamsRequest{})
		c.Check("council restores the parameter", rerr == nil && evs.First("cosmos.group.v1.EventExec")["result"] == group.PROPOSAL_EXECUTOR_RESULT_SUCCESS.String() &&
			qerr == nil && p.Params.Equal(orig), rerr, qerr, p)
		if err == nil {
			err = c.Err()
		}
	}()
	evs, err := lib.CoCouncilExec(client, ctx, "raise corporation_creation_fee", &cotypes.MsgUpdateParams{Signer: council, Params: next, Keys: keys})
	ev := evs.First(cotypes.EventTypeUpdateModuleParameters)
	c.Check("council updates corporation_creation_fee, the event carrying the parameters", err == nil && ev["module"] == cotypes.ModuleName && ev["msg"] != "", err, ev)
	p, err := q.Params(ctx, &cotypes.QueryParamsRequest{})
	c.Check("Params return the new fee", err == nil && p.Params.Equal(next), err, p)

	// The new fee is the one the next corporation pays, priced at the block rate, with its first document and no identifier.
	fees, err := lib.QueryNativeFees(client, ctx)
	if err != nil {
		return err
	}
	creator, creatorAddr, err := lib.Account(client, ctx, lib.Unique("co9_creator"))
	if err != nil {
		return err
	}
	before := c.Balance(client, ctx, creatorAddr)
	_, _, created, err := lib.CreateCorporation(client, ctx, creator, []string{creatorAddr}, "1", time.Minute, "", "en", lib.FixtureDocURL, lib.FixtureDocSRI)
	if err != nil {
		return err
	}
	want := fees.Corporation.Add(fees.GfDocument)
	c.Check("the next corporation pays the new creation fee and the document fee", created[cotypes.AttributeKeyCreationFee] == want.String() &&
		before.Sub(c.Balance(client, ctx, creatorAddr)).GTE(want) && fees.Corporation.IsPositive(), created, want)
	return c.Err()
}
