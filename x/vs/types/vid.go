package types

import (
	"net/url"
	"strings"

	errorsmod "cosmossdk.io/errors"
)

// ValidateVid checks that vid is an RFC 3986 URI of at most MaxVidLength characters.
func ValidateVid(vid string) error {
	if vid == "" {
		return errorsmod.Wrap(ErrInvalidVid, "vid is required")
	}
	if len(vid) > MaxVidLength {
		return errorsmod.Wrapf(ErrInvalidVid, "vid exceeds %d characters", MaxVidLength)
	}
	if _, err := url.Parse(vid); err != nil || !isURI(vid) {
		return errorsmod.Wrapf(ErrInvalidVid, "%q is not an RFC 3986 URI", vid)
	}
	return nil
}

// isURI checks the RFC 3986 URI grammar at the character level: a scheme, then
// unreserved, reserved and percent-encoded characters, brackets only in the
// authority and at most one fragment.
func isURI(s string) bool {
	colon := strings.IndexByte(s, ':')
	if colon < 1 || !isAlpha(s[0]) {
		return false
	}
	for i := 1; i < colon; i++ {
		if c := s[i]; !isAlpha(c) && !isDigit(c) && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	rest := s[colon+1:]
	authorityEnd := 0
	if strings.HasPrefix(rest, "//") {
		authorityEnd = len(rest)
		if i := strings.IndexAny(rest[2:], "/?#"); i >= 0 {
			authorityEnd = i + 2
		}
		if !isAuthority(rest[2:authorityEnd]) {
			return false
		}
	}
	fragment := false
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		switch {
		case c == '%':
			if i+2 >= len(rest) || !isHex(rest[i+1]) || !isHex(rest[i+2]) {
				return false
			}
			i += 2
		case c == '#':
			if fragment {
				return false
			}
			fragment = true
		case c == '[' || c == ']':
			if i >= authorityEnd {
				return false
			}
		case isAlpha(c) || isDigit(c) || strings.IndexByte("-._~:/?@!$&'()*+,;=", c) >= 0:
		default:
			return false
		}
	}
	return true
}

// isAuthority checks what url.Parse accepts in an authority and RFC 3986 does
// not: a second "@" and a bracket outside an IP-literal host.
func isAuthority(a string) bool {
	if i := strings.IndexByte(a, '@'); i >= 0 {
		a = a[i+1:]
	}
	return strings.HasPrefix(a, "[") || !strings.ContainsAny(a, "@[]")
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isHex(c byte) bool   { return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }
