package keeper

import (
	"context"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/x/co/types"
)

// [MOD-CO-MSG-3] Update Module Parameters: the module owns no parameter, so any key aborts.
func (ms msgServer) UpdateParams(_ context.Context, msg *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	if err := council.CheckSigner(ms.GetAuthority(), msg.Signer, types.ErrInvalidSigner); err != nil {
		return nil, err
	}
	return nil, types.ErrNoParams
}
