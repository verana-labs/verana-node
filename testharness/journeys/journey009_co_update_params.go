package journeys

import (
	"context"
	"fmt"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	cotypes "github.com/verana-labs/verana-node/x/co/types"
)

func init() {
	Register(Journey{ID: 9, Area: "co", Name: "co Update Module Parameters: council only, no parameter to set", Run: RunCoUpdateParamsJourney, Needs: []string{"council"}})
}

// RunCoUpdateParamsJourney covers Update Module Parameters of co [MOD-CO-MSG-3]: only the council account
// may sign it, and since the module defines no parameter, no key exists and every update aborts
// [MOD-CO-MSG-3-2-1], the parameters staying empty [MOD-CO-QRY-3].
func RunCoUpdateParamsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	cooluser := lib.GetAccount(client, lib.COOLUSER_NAME)
	coolAddr, err := cooluser.Address(lib.GetAddressPrefix())
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, cooluser, &cotypes.MsgUpdateParams{Signer: coolAddr})
	c.Check("update signed by an account refused", lib.ErrIs(err, cotypes.ErrInvalidSigner, "expected "+lib.CouncilAuthority()), err)
	a, err := lib.NewCorporation(client, ctx, "co9")
	if err != nil {
		return err
	}
	_, err = a.Propose(client, ctx, &cotypes.MsgUpdateParams{Signer: a.Policy})
	c.Check("update executed by a corporation's proposal refused", lib.ErrIs(err, cotypes.ErrInvalidSigner), err)

	evs, err := lib.CoCouncilExec(client, ctx, "update co params", &cotypes.MsgUpdateParams{Signer: lib.CouncilAuthority()})
	exec := evs.First("cosmos.group.v1.EventExec")
	c.Check("council proposal executes and the update aborts: no parameter exists", err == nil &&
		exec["result"] == group.PROPOSAL_EXECUTOR_RESULT_FAILURE.String() && lib.ErrHas(fmt.Errorf("%s", exec["logs"]), cotypes.ErrNoParams.Error()), err, exec)
	p, err := cotypes.NewQueryClient(client.Context()).Params(ctx, &cotypes.QueryParamsRequest{})
	c.Check("parameters still empty", err == nil && p.Params.Equal(cotypes.Params{}), err, p)
	return c.Err()
}
