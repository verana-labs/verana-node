package types_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/verana-labs/verana-node/x/gf/types"
)

func TestIsValidBCP47(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"empty", "", false},
		{"too long", strings.Repeat("a", 18), false},
		{"single-letter primary invalid", "x", false},
		{"two-letter primary lowercase", "en", true},
		{"two-letter primary uppercase", "EN", true},
		{"primary + region", "en-US", true},
		{"primary + script + region", "zh-Hans-CN", true},
		{"primary with digit (invalid for first subtag)", "1en", false},
		{"primary too long", "abcdefghi", false},
		{"empty subtag", "en--US", false},
		{"subtag with symbol", "en-US!", false},
		{"subtag too long", "en-USAAAAAAA", false}, // second subtag is 9 chars (> 8 limit)
		{"trailing numeric non-subtag invalid", "en-US-001", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, types.IsValidBCP47(c.in), "input: %q", c.in)
		})
	}
}

func TestIsValidDocURL(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"empty", "", false},
		{"scheme missing", "example.com/path", false},
		{"host missing", "https://", false},
		{"https full", "https://example.com/path", true},
		{"http refused", "http://example.com", false},
		{"ipfs", "ipfs://bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi", true},
		{"fragment", "https://example.com/a#b", false},
		{"with port", "https://example.com:8080/path", true},
		{"with query", "https://example.com/path?q=1", true},
		{"malformed", "ht!tp://bad url", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, types.IsValidDocURL(c.in), "input: %q", c.in)
		})
	}
}

// DigestSRI validation now lives in util/validation; see
// util/validation/validation_test.go for its table-driven tests.
