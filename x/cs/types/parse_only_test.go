package types

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// parseOnly refuses exactly the patterns regexp.Compile refuses, with the same error,
// and a pattern it accepts matches as the compiled one does.
func TestParseOnly_SameVerdictAsCompile(t *testing.T) {
	patterns := []string{
		"", "a", "^(?=.*[A-Z]).+$", "([", "(?<n>x)", "(?P<n>a)(?P<n>b)", "x{1001}", "x{2,1}", "(a{500}){3}", "a**",
		`\pL{1000}`, `(?i)k{0,1000}`, `[\p{Foo}]`, `\8`, `\Q(\E`, "\xff", `[[:alpha:]]`, `[[:foo:]]`,
		"^" + strings.Repeat(strings.Repeat("(", 20)+strings.Repeat(")", 20)+"{0,1000}", 40) + "$",
	}
	atoms := []string{"a", "b", ".", `\d`, `\pL`, `\p{Greek}`, "[a-z]", "[^x]", "(", ")", "(?:", "(?i)", "|", "*", "+", "?",
		"{2}", "{0,1000}", "{1000}", "{1001}", "^", "$", `\`, "[", "]", "{", "}", `\b`, "(?P<x>", "(?=", `\Q`, `\E`, "Ā", "-"}
	r := rand.New(rand.NewSource(1))
	for range 20000 {
		var b strings.Builder
		for range 1 + r.Intn(12) {
			b.WriteString(atoms[r.Intn(len(atoms))])
		}
		patterns = append(patterns, b.String())
	}
	accepted := 0
	for _, p := range patterns {
		_, want := regexp.Compile(p)
		_, got := parseOnly(p)
		if want != nil {
			require.EqualError(t, got, want.Error(), p)
			continue
		}
		require.NoError(t, got, p)
		accepted++
	}
	require.Greater(t, accepted, 1000)

	re, err := parseOnly(`^[A-Za-z][-A-Za-z0-9.:_]*$`)
	require.NoError(t, err)
	require.True(t, re.MatchString("a-1"))
	require.False(t, re.MatchString("1a"))
}
