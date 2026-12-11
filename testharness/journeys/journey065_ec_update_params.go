package journeys

import (
	"context"
	"strings"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	group "github.com/verana-labs/cosmos-group"

	"github.com/verana-labs/verana-node/testharness/lib"
	ectypes "github.com/verana-labs/verana-node/x/ec/types"
)

func init() {
	Register(Journey{ID: 65, Area: "ec", Name: "Ecosystem Update Module Parameters: council only, and aborted since the module owns no parameter", Run: RunEcUpdateParamsJourney,
		Needs: []string{"council"}})
}

// RunEcUpdateParamsJourney covers MOD-ES-MSG-4: the Ecosystem module owns no parameter group, so its Update
// Module Parameters aborts on any key, and only the council may send it.
func RunEcUpdateParamsJourney(ctx context.Context, client cosmosclient.Client) error {
	var c lib.Checks
	acct, addr, err := lib.Account(client, ctx, "ec65_signer")
	if err != nil {
		return err
	}
	_, err = lib.Send(client, ctx, acct, &ectypes.MsgUpdateParams{Signer: addr})
	c.Check("Update Module Parameters signed by another account than the council refused", lib.ErrIs(err, ectypes.ErrInvalidSigner), err)

	result, logs, _, err := lib.EcCouncilProposal(client, ctx, "update ec params", &ectypes.MsgUpdateParams{Signer: lib.CouncilAuthority()})
	c.Check("the council's Update Module Parameters aborts: the module owns no parameter", err == nil && result == group.PROPOSAL_EXECUTOR_RESULT_FAILURE &&
		strings.Contains(logs, ectypes.ErrNoParams.Error()), err, result, logs)

	p, err := ectypes.NewQueryClient(client.Context()).Params(ctx, &ectypes.QueryParamsRequest{})
	c.Check("ec Params still empty", err == nil && p.Params.Equal(ectypes.Params{}), err, p)
	return c.Err()
}
