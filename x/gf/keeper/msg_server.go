package keeper

import (
	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/x/gf/types"
)

type msgServer struct {
	Keeper
}

func NewMsgServerImpl(k Keeper) types.MsgServer {
	return &msgServer{Keeper: k}
}

var _ types.MsgServer = msgServer{}

// checkNetworkPath checks the council signer of the network path. The node
// has no network governance framework to act on yet.
func (ms msgServer) checkNetworkPath(signer string) error {
	if err := council.CheckSigner(ms.GetAuthority(), signer, types.ErrInvalidSigner); err != nil {
		return err
	}
	return types.ErrNetworkPathUnavailable
}
