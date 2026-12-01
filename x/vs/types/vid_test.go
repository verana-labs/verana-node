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
		"https://example.com/a/b?c=d#frag",
		"https://[2001:db8::1]:8443/x",
		"urn:uuid:6e8bc430-9c3a-11d9-9669-0800200c9a66",
		"https://user:pass@example.com:8080/x",
		"https://example.com:/x",
		"https://[::ffff:192.0.2.1]/x",
		"did:x:" + strings.Repeat("a", 506),
	} {
		require.NoError(t, types.ValidateVid(vid), vid)
	}
	for _, vid := range []string{
		"",
		"did:x:" + strings.Repeat("a", 507),
		"example.com",
		":no-scheme",
		"1did:web:x",
		"did:web:ex ample",
		"did:web:<x>",
		"did:web:x%2",
		"did:web:x%zz",
		"https://x/#a#b",
		"did:web:x/[y]",
		"did:web:x\n",
		"https://[",
		"https://[::1/x",
		"https://[::1]:80[/",
		"https://]x",
		"foo://a]b/",
		"https://host:port/x",
		"https://host:8080:9/x",
		"https://a@b@c/",
		"https://us[er@host/x",
		"https://[]/x",
		"https://[zzz]/x",
		"https://[192.0.2.1]/x",
		"https://[v.x]/x",
	} {
		require.ErrorIs(t, types.ValidateVid(vid), types.ErrInvalidVid, vid)
	}
}
