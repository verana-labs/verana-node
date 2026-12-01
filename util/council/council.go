// Package council checks the signer of the messages only the council executes.
package council

import (
	"bytes"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/bech32"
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
