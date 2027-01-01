package validation_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/util/validation"
)

func TestIsValidDID(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"simple", "did:example:123", true},
		{"web with colons", "did:web:example.com:user:alice", true},
		{"key with dot dash underscore", "did:key:zABCdef-_.", true},
		{"upper-case percent-encoding", "did:webvh:example.com:q%20x", true},
		{"encoded slash upper-case", "did:web:example.com%2Fabc", true},
		{"encoded tilde is not a listed character", "did:web:a%7Eb", true},
		{"empty segments", "did:web:a::b", true},
		{"leading colon", "did:web::a", true},
		{"digits in method", "did:web3:abc", true},
		{"512 characters", "did:x:" + strings.Repeat("a", 506), true},
		{"513 characters", "did:x:" + strings.Repeat("a", 507), false},
		{"lower-case percent-encoding", "did:web:a%2fb", false},
		{"encoded dot", "did:web:example%2Ecom", false},
		{"encoded letter", "did:web:%41bc", false},
		{"encoded digit", "did:web:a%31", false},
		{"encoded dash", "did:web:a%2Db", false},
		{"encoded underscore", "did:web:a%5Fb", false},
		{"truncated percent-encoding", "did:web:a%2", false},
		{"non-hex percent-encoding", "did:web:a%zz", false},
		{"upper-case scheme", "DID:web:x", false},
		{"mixed-case scheme", "Did:web:x", false},
		{"path slash", "did:web:example.com/abc", false},
		{"fragment", "did:example:123#key-1", false},
		{"query", "did:example:123?versionId=1", false},
		{"ends with colon", "did:web:a:", false},
		{"only colon", "did:web::", false},
		{"empty", "", false},
		{"no scheme", "not-a-did", false},
		{"missing method", "did::missing-method", false},
		{"uppercase method rejected", "did:Example:upper", false},
		{"empty method-specific-id", "did:example:", false},
		{"no second colon", "did:example", false},
		{"whitespace", "did:example:ab cd", false},
		{"newline", "did:example:ab\n", false},
		{"non-ASCII", "did:example:caf\u00e9", false},
		{"https URI", "https://example.com/a", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, validation.IsValidDID(c.in), "input: %q", c.in)
		})
	}
}

func TestIsValidBCP47(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"en", true},
		{"en-US", true},
		{"EN-us", true},
		{"zh-Hant", true},
		{"zh-Hans-CN", true},
		{"zh-min-nan", true}, // extlang subtags
		{"sl-rozaj-biske", true},
		{"de-CH-1901", true},
		{"es-419", true},
		{"en-x-foo", true}, // private-use subtag
		{"x-whatever", true},
		{"zz-1234", true}, // well-formed: "1234" is a valid variant subtag
		{"en-a-bbb-x-a", true},
		{"i-klingon", true},           // irregular grandfathered tag
		{"hy-Latn-IT-arevela", false}, // 18 chars: above MaxLanguageTagLength
		{"", false},
		{"e", false},         // primary subtag too short
		{"abcdefghi", false}, // primary subtag too long (>8)
		{"123", false},       // primary subtag must start with a letter
		{"en-", false},       // trailing separator
		{"en_US", false},
		{"en-US_POSIX", false},
		{"i_klingon", false},
		{"sr_Latn_RS", false},
		{"en-a", false},      // extension without subtags
		{"en-x", false},      // private use without subtags
		{"abcd-efg", false},  // extlang only follows a 2-3 letter language
		{"en-US-001", false}, // second region
		{"en US", false},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			require.Equal(t, c.want, validation.IsValidBCP47(c.in), "input: %q", c.in)
		})
	}
}

func TestIsValidBCP47_LongTagRefusedFast(t *testing.T) {
	long := "en" + strings.Repeat("-abcdefgh", 80_000)
	start := time.Now()
	require.False(t, validation.IsValidBCP47(long))
	require.Less(t, time.Since(start), 10*time.Millisecond)
}

func TestIsValidDocURL(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"https://example.com", true},
		{"https://example.com/path?q=1", true},
		{"https://example.com/a%20b", true},
		{"https://[::1]:8080/x", true},
		{"ipfs://bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi/doc.pdf", true},
		{"ipfs:bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi", true},
		{"https://example.com/" + strings.Repeat("a", 512-len("https://example.com/")), true},
		{"", false},
		{"http://example.com", false},
		{"HTTPS://example.com", false},
		{"Https://example.com", false},
		{"IPFS://bafy", false},
		{"https://example.com/a#f", false},
		{"https://example.com/#", false},
		{"ipfs://bafy#f", false},
		{"https:///x", false},
		{"https://", false},
		{"https://:443/x", false},
		{"https://@/x", false},
		{"https:example.com", false},
		{"https:x", false},
		{"https://:80", false},
		{"https://u@:443/x", false},
		{"https://?q", false},
		{"https://ex%41mple.com/a", true},
		{"https://%65xample.com", true},
		{"https://a%20b.com/", true},
		{"https://[v1.a]/x", true},
		{"https://u:p@[::1]:443/x", true},
		{"https://example.com?q", true},
		{"ipfs:", true},
		{"ipfs://", true},
		{"https://example.com/" + strings.Repeat("a", 513-len("https://example.com/")), false},
		{"ftp://example.com", false},
		{"example.com", false},
		{"https://example.com/a b", false},
		{"https://example.com/\tx", false},
		{"https://example.com/\x7f", false},
		{"https://example.com/%zz", false},
		{"https://example.com/%2", false},
		{"https://example.com/caf\u00e9", false},
		{"https://example.com/a[b]", false},
		{"https://example.com/a|b", false},
		{"https://example.com/a\\b", false},
		{"https://example.com/<x>", false},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			require.Equal(t, c.want, validation.IsValidDocURL(c.in), "input: %q", c.in)
		})
	}
}

func TestIsValidDigestSRI(t *testing.T) {
	const (
		sha256 = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="
		sha384 = "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb"
		sha512 = "sha512-z4PhNX7vuL3xVChQ1m2AB9Yg5AULVxXcg/SpIdNs6c5H0NE8XYXysP+DGNKHfuwvY7kxvUdBeoGlODJ6+SfaPg=="
	)
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"sha256", sha256, false},
		{"sha384", sha384, true},
		{"sha512", sha512, true},
		{"two digests", sha384 + " " + sha512, false},
		{"two digests with tabs", sha384 + "\t \t" + sha512, false},
		{"empty", "", false},
		{"no algo prefix", "abcdef==", false},
		{"unsupported algo", "md5-deadbeef", false},
		{"upper-case algo", "SHA384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", false},
		{"wrong separator", "sha256:abc", false},
		{"bad chars", "sha384-!@#", false},
		{"empty body", "sha384-", false},
		{"short sha384", "sha384-Zm9vYg==", false},
		{"one character", "sha384-A", false},
		{"sha512 of a sha384 length", "sha512-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P24donTt6/529l+9Ua0vFImLlb", false},
		{"sha384 of a sha256 length", "sha384-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=", false},
		{"without padding", strings.TrimRight(sha512, "="), false},
		{"non-zero padding bits", strings.Replace(sha512, "Pg==", "Ph==", 1), false},
		{"base64url alphabet", "sha512-" + strings.NewReplacer("+", "-", "/", "_").Replace(sha512[len("sha512-"):]), false},
		{"line break in value", "sha384-OLBgp1GsljhM2TJ+sbHjaiH9txEUvgdDTAzHv2P2\n4donTt6/529l+9Ua0vFImLlb", false},
		{"one bad digest of two", sha384 + " sha384-A", false},
		{"option", sha384 + "?foo", false},
		{"leading space", " " + sha384, false},
		{"trailing space", sha384 + " ", false},
		{"newline separator", sha384 + "\n" + sha512, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, validation.IsValidDigestSRI(c.in), "input: %q", c.in)
		})
	}
}
