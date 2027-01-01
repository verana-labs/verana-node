package types_test

import (
	"testing"

	"github.com/verana-labs/verana-node/testutil/paramcheck"
	"github.com/verana-labs/verana-node/x/ac/types"
)

func TestParams_UpdateSetsEveryField(t *testing.T) {
	cur := types.DefaultParams()
	paramcheck.RequireSetters(t, cur, types.NewParams(3), cur.Update)
}
