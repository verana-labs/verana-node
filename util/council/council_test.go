package council_test

import (
	"strings"
	"testing"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/council"
)

var errInvalidSigner = errorsmod.Register("councilt", 2, "expected council account as only signer")

func TestCheckSigner(t *testing.T) {
	account := sdk.AccAddress([]byte("council_policy______")).String()
	other := sdk.AccAddress([]byte("someone_else________")).String()

	require.NoError(t, council.CheckSigner(account, account, errInvalidSigner))
	require.NoError(t, council.CheckSigner(account, strings.ToUpper(account), errInvalidSigner), "bech32 accepts both cases")
	require.ErrorIs(t, council.CheckSigner(account, other, errInvalidSigner), errInvalidSigner)
	require.ErrorIs(t, council.CheckSigner(account, "not-an-address", errInvalidSigner), errInvalidSigner)
	otherPrefix, err := bech32.ConvertAndEncode("other", sdk.AccAddress([]byte("council_policy______")))
	require.NoError(t, err)
	require.ErrorIs(t, council.CheckSigner(account, otherPrefix, errInvalidSigner), errInvalidSigner, "same bytes under another prefix")
	require.ErrorIs(t, council.CheckSigner(account, "", errInvalidSigner), errInvalidSigner)
}
