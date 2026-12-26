package journeys

import (
	"context"
	"strings"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	detypes "github.com/verana-labs/verana-node/x/de/types"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
)

func init() {
	Register(Journey{ID: 65, Area: "ec", Name: "Ecosystem Update Module Parameters: council only, the creation fee and its effect", Run: RunEcUpdateParamsJourney,
		Needs: []string{"council"}})
}

// RunEcUpdateParamsJourney covers MOD-ES-MSG-4 and List Module Parameters: only the council may update
// ecosystem_creation_fee, the keys must name parameters of the module, and the new fee is what the next Create
// Ecosystem costs. The parameter is restored at the end.
func RunEcUpdateParamsJourney(ctx context.Context, client cosmosclient.Client) (err error) {
	var c lib.Checks
	q := ectypes.NewQueryClient(client.Context())
	p0, err := q.Params(ctx, &ectypes.QueryParamsRequest{})
	if err != nil {
		return err
	}
	orig, council := p0.Params, lib.CouncilAuthority()
	keys := []string{"ecosystem_creation_fee"}
	acct, addr, err := lib.Account(client, ctx, "ec65_signer")
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, acct, &ectypes.MsgUpdateParams{Signer: addr, Params: orig, Keys: keys})
	c.Check("Update Module Parameters signed by another account than the council refused", lib.ErrIs(err, ectypes.ErrInvalidSigner), err)

	for name, ks := range map[string][]string{
		"no key":                  nil,
		"an unknown key":          {"epoch_length"},
		"a repeated key":          {"ecosystem_creation_fee", "ecosystem_creation_fee"},
		"a key of another module": {"corporation_creation_fee"},
	} {
		result, logs, _, err := lib.EcCouncilProposal(client, ctx, "ec params, "+name, &ectypes.MsgUpdateParams{Signer: council, Params: orig, Keys: ks})
		c.Check("the council's update with "+name+" aborts", err == nil && result == group.PROPOSAL_EXECUTOR_RESULT_FAILURE &&
			strings.Contains(logs, ectypes.ErrInvalidParams.Error()), err, result, logs)
	}

	next := orig
	next.EcosystemCreationFee = orig.EcosystemCreationFee + 7
	defer func() {
		var cancel context.CancelFunc
		ctx, cancel = lib.CleanupContext(ctx)
		defer cancel()
		result, _, _, rerr := lib.EcCouncilProposal(client, ctx, "restore ec params", &ectypes.MsgUpdateParams{Signer: council, Params: orig, Keys: keys})
		p, qerr := q.Params(ctx, &ectypes.QueryParamsRequest{})
		c.Check("council restores the parameter", rerr == nil && result == group.PROPOSAL_EXECUTOR_RESULT_SUCCESS && qerr == nil && p.Params.Equal(orig), rerr, qerr, p)
		if err == nil {
			err = c.Err()
		}
	}()
	result, logs, evs, err := lib.EcCouncilProposal(client, ctx, "raise ecosystem_creation_fee", &ectypes.MsgUpdateParams{Signer: council, Params: next, Keys: keys})
	ev := evs.First(ectypes.EventTypeUpdateModuleParameters)
	c.Check("the council updates ecosystem_creation_fee, the event carrying the parameters", err == nil && result == group.PROPOSAL_EXECUTOR_RESULT_SUCCESS &&
		ev["module"] == ectypes.ModuleName && ev["msg"] != "", err, result, logs, ev)
	p, err := q.Params(ctx, &ectypes.QueryParamsRequest{})
	c.Check("Params return the new fee", err == nil && p.Params.Equal(next), err, p)

	// The new fee, with the first document's, is what the next ecosystem costs, priced at the block rate.
	own, err := lib.NewCorporation(client, ctx, "ec65_own", detypes.MsgType_MSG_TYPE_CREATE_ECOSYSTEM)
	if err != nil {
		return err
	}
	fee, err := lib.EcCreationFee(client, ctx)
	if err != nil {
		return err
	}
	before := c.Balance(client, ctx, own.Policy)
	evs, err = own.Send(client, ctx, &ectypes.MsgCreateEcosystem{Corporation: own.Policy, Signer: own.DelegateAddr, VsId: own.VsID, Language: "en",
		DocUrl: lib.FixtureDocURL, DocDigestSri: lib.FixtureDocSRI})
	created := evs.First(ectypes.EventTypeCreateEcosystem)
	c.Check("the next ecosystem costs the new fee and the document fee", err == nil && created[ectypes.AttributeKeyCreationFee] == fee.String() &&
		before.Sub(c.Balance(client, ctx, own.Policy)).Equal(fee) && fee.IsPositive(), err, created, fee)
	return c.Err()
}
