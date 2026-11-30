package types_test

import (
	"testing"
	"time"

	errorsmod "cosmossdk.io/errors"

	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/ac/types"
	tdtypes "github.com/verana-labs/verana-node/x/td/types"
)

func TestMsgsValidateBasic(t *testing.T) {
	addr := sdk.AccAddress("corporation_________").String()
	whole := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fraction := whole.Add(500 * time.Millisecond)

	tests := []struct {
		name string
		msg  interface{ ValidateBasic() error }
		ok   bool
	}{
		{"root", &types.MsgCreateRootAccreditation{Corporation: addr, Signer: addr, SchemaId: 1, VsId: 1, EffectiveFrom: &whole}, true},
		{"root without schema", &types.MsgCreateRootAccreditation{Corporation: addr, Signer: addr, VsId: 1}, false},
		{"root without service", &types.MsgCreateRootAccreditation{Corporation: addr, Signer: addr, SchemaId: 1}, false},
		{"root with sub-second effective_from", &types.MsgCreateRootAccreditation{Corporation: addr, Signer: addr, SchemaId: 1, VsId: 1, EffectiveFrom: &fraction}, false},
		{"root with a bad corporation", &types.MsgCreateRootAccreditation{Corporation: "x", Signer: addr, SchemaId: 1, VsId: 1}, false},
		{"revoke with a bad signer", &types.MsgRevokeAccreditation{Corporation: addr, Signer: "x", Id: 1}, false},
		{"set until", &types.MsgSetAccreditationEffectiveUntil{Corporation: addr, Signer: addr, Id: 1, EffectiveUntil: &whole}, true},
		{"set until without a value", &types.MsgSetAccreditationEffectiveUntil{Corporation: addr, Signer: addr, Id: 1}, false},
		{"set until sub-second", &types.MsgSetAccreditationEffectiveUntil{Corporation: addr, Signer: addr, Id: 1, EffectiveUntil: &fraction}, false},
		{"revoke", &types.MsgRevokeAccreditation{Corporation: addr, Signer: addr, Id: 1}, true},
		{"revoke without id", &types.MsgRevokeAccreditation{Corporation: addr, Signer: addr}, false},
		{"self create issuer", &types.MsgSelfCreateAccreditation{Corporation: addr, Signer: addr, Role: tdtypes.AccreditationRole_ISSUER, ValidatorAccreditationId: 1, VsId: 1, VerificationFees: 3}, true},
		{"self create holder", &types.MsgSelfCreateAccreditation{Corporation: addr, Signer: addr, Role: tdtypes.AccreditationRole_HOLDER, ValidatorAccreditationId: 1, VsId: 1}, false},
		{"self create verifier with fees", &types.MsgSelfCreateAccreditation{Corporation: addr, Signer: addr, Role: tdtypes.AccreditationRole_VERIFIER, ValidatorAccreditationId: 1, VsId: 1, ValidationFees: 1}, false},
		{"self create without validator", &types.MsgSelfCreateAccreditation{Corporation: addr, Signer: addr, Role: tdtypes.AccreditationRole_ISSUER, VsId: 1}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.ValidateBasic()
			if tc.ok {
				require.NoError(t, err)
			} else {
				require.True(t, errorsmod.IsOf(err, sdkerrors.ErrInvalidRequest, sdkerrors.ErrInvalidAddress), err)
			}
		})
	}
}
