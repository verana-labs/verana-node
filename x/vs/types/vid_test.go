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
		"https://ex%61mple.com/",
		"foo://%41",
		"https://[v1.fe]/x",
		"https://[V1F.a:b]:8/x",
		"https://[::]/x",
		"https://[1:2:3:4:5:6:7:8]/x",
		"https://[1::]/x",
		"https://[1:2:3:4:5:6::8]/x",
		"https://192.0.2.1:80/x",
		"https://999.1.1.1/x",
		"file:///etc/hosts",
		"x:",
		"mailto:a@b.c?subject=x/y?z",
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
		"https://[v1.]/x",
		"https://[v1.%41]/x",
		"foo://host:8080:9/x",
		"foo://a:b:80/",
		"wss://a:b:1/",
		"a+b-c.d://::",
		"https://[fe80::1%25en0]/x",
		"http://[fe80::1%25e]",
		"https://[1:2:3:4:5:6:7:8:9]/x",
		"https://[1:2:3:4:5:6:7::8]/x",
		"https://[1::2::3]/x",
		"https://[12345::]/x",
		"https://[::1.2.3]/x",
		"https://[::01.2.3.4]/x",
		"https://[::256.2.3.4]/x",
		"https://[1.2.3.4::]/x",
		"https://[:1::]/x",
		"https://h:8a/x",
		"https://h/x y",
		"https://h/x|y",
		"https://h/x?a#b#c",
		"https://h\\x",
		"https://h/caf\u00e9",
	} {
		require.ErrorIs(t, types.ValidateVid(vid), types.ErrInvalidVid, vid)
	}
}
