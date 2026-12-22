package types

import (
	"strings"

	"github.com/verana-labs/verana-node/util/validation"
)

// IsValidBCP47 reports whether s is a well-formed BCP 47 language tag.
func IsValidBCP47(s string) bool { return validation.IsValidBCP47(s) }

// IsValidDocURL reports whether s is a valid document URL.
func IsValidDocURL(s string) bool { return validation.IsValidDocURL(s) }

// LanguageKey is the key of a language tag in comparisons: BCP 47 tags are
// case-insensitive, and only ASCII case is folded.
func LanguageKey(tag string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, tag)
}
