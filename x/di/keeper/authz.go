package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"

	detypes "github.com/verana-labs/verana-node/x/de/types"
	"github.com/verana-labs/verana-node/x/di/types"
	vstypes "github.com/verana-labs/verana-node/x/vs/types"
)

// isVSAccount reports whether signer is the VS account of vs, in any bech32 spelling.
func isVSAccount(vs *vstypes.VerifiableService, signer sdk.AccAddress) bool {
	if vs.VsAccount == "" {
		return false
	}
	acc, err := sdk.AccAddressFromBech32(vs.VsAccount)
	return err == nil && acc.Equals(signer)
}

func vsView(vs *vstypes.VerifiableService) *detypes.VerifiableServiceView {
	return &detypes.VerifiableServiceView{
		Id:            vs.Id,
		CorporationId: vs.CorporationId,
		VsAccount:     vs.VsAccount,
		MsgTypes:      vs.MsgTypes,
		Period:        vs.Period,
		FeeSpendLimit: vs.FeeSpendLimit,
	}
}

// authorizeVSAccount runs AUTHZ-CHECK-3 and AUTHZ-CHECK-4 for signer, the VS
// account of entry vs, in the context of entry perm (nil for none).
func (k Keeper) authorizeVSAccount(ctx sdk.Context, co types.CorporationView, signer sdk.AccAddress, perm *detypes.AccreditationView, vs *vstypes.VerifiableService, msgType detypes.MsgType) error {
	view := vsView(vs)
	if err := k.de.CheckVSAccountAuthorization(ctx, co.Id, signer.String(), perm, view, msgType); err != nil {
		return err
	}
	return k.de.CheckVSAccountFeeGrant(ctx, co.PolicyAddress, view)
}
