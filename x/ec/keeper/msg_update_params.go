package keeper

import (
	"context"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/x/ec/types"
)

// [MOD-ES-MSG-4] Update Module Parameters: the module owns no parameter, so any key aborts.
func (ms msgServer) UpdateParams(_ context.Context, req *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if err := council.CheckSigner(ms.GetAuthority(), req.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	return nil, types.ErrNoParams
}
