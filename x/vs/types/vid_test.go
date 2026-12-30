package types_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/vs/types"
)

func TestValidateVid(t *testing.T) {
	for _, vid := range []string{
		"did:web:example.com",
		"did:webvh:QmHash:example.com%3A8080:path",
		"did:web:example.com%2Fa",
		"did:key:z6Mk-_.",
		"did:x:" + strings.Repeat("a", 506),
	} {
		require.NoError(t, types.ValidateVid(vid), vid)
	}
	for _, vid := range []string{
		"",
		"did:x:" + strings.Repeat("a", 507),
		"example.com",
		"https://example.com/a",
		"urn:uuid:6e8bc430-9c3a-11d9-9669-0800200c9a66",
		"DID:web:x",
		"did:Web:x",
		"did:web:example%2Ecom",
		"did:web:a%2fb",
		"did:web:a%2",
		"did:web:ex ample",
		"did:web:x/y",
		"did:web:x?y=1",
		"did:web:x#key-1",
		"did:web:x:",
		"did:web:",
		"did:web:x\n",
		"did:web:café",
	} {
		require.ErrorIs(t, types.ValidateVid(vid), types.ErrInvalidVid, vid)
	}
}
