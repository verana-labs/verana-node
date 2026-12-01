package council_test

import (
	"context"
	"strings"
	"testing"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/council"
	"github.com/verana-labs/verana-node/util/events"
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

func TestCheckProposal(t *testing.T) {
	policy := sdk.AccAddress([]byte("corporation_a_policy"))
	other := sdk.AccAddress([]byte("corporation_b_policy"))
	ctx := sdk.Context{}.WithContext(context.Background())
	own := events.WithProposalPolicy(ctx, policy)

	require.NoError(t, council.CheckProposal(own, policy.String()))
	require.NoError(t, council.CheckProposal(own, strings.ToUpper(policy.String())), "bech32 accepts both cases")
	require.ErrorIs(t, council.CheckProposal(ctx, policy.String()), sdkerrors.ErrUnauthorized, "outside any proposal")
	require.ErrorIs(t, council.CheckProposal(events.WithProposalPolicy(ctx, other), policy.String()), sdkerrors.ErrUnauthorized, "inside another policy's proposal")
	require.ErrorIs(t, council.CheckProposal(events.WithProposal(ctx), policy.String()), sdkerrors.ErrUnauthorized, "a mark with no policy")
	require.ErrorIs(t, council.CheckProposal(own, "not-an-address"), sdkerrors.ErrUnauthorized)
	require.ErrorIs(t, council.CheckProposal(own, ""), sdkerrors.ErrUnauthorized)
}
