// Package council checks the signer of the messages only a group's proposal
// executes: the council's, and a corporation's non-delegable ones.
package council

import (
	"bytes"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"

	"github.com/verana-labs/verana-node/util/events"
)

// CheckSigner returns invalid unless signer is the council account. The decoded
// addresses are compared, since bech32 accepts both letter cases.
func CheckSigner(council, signer string, invalid *errorsmod.Error) error {
	prefix, want, err := bech32.DecodeAndConvert(council)
	if err == nil {
		got, err := sdk.GetFromBech32(signer, prefix)
		if err == nil && bytes.Equal(got, want) {
			return nil
		}
	}
	return errorsmod.Wrapf(invalid, "invalid signer; expected %s, got %s", council, signer)
}

// CheckProposal returns ErrUnauthorized unless ctx executes a message of a
// proposal of the group policy account policy: neither x/authz nor another
// group's proposal executes a non-delegable message.
func CheckProposal(ctx sdk.Context, policy string) error {
	want, err := sdk.AccAddressFromBech32(policy)
	if err == nil && bytes.Equal(want, events.ProposalPolicy(ctx)) {
		return nil
	}
	return errorsmod.Wrapf(sdkerrors.ErrUnauthorized, "must be executed through a proposal of %s", policy)
}
