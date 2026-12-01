package types

import (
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
	if !isURI(vid) {
		return errorsmod.Wrapf(ErrInvalidVid, "%q is not an RFC 3986 URI", vid)
	}
	return nil
}

// isURI checks the RFC 3986 URI grammar (appendix A), with no dependence on
// net/url: scheme ":" hier-part [ "?" query ] [ "#" fragment ].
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
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		if !isPart(rest[i+1:], ":@/?", true) {
			return false
		}
		rest = rest[:i]
	}
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		if !isPart(rest[i+1:], ":@/?", true) {
			return false
		}
		rest = rest[:i]
	}
	if strings.HasPrefix(rest, "//") {
		end := len(rest)
		if i := strings.IndexByte(rest[2:], '/'); i >= 0 {
			end = i + 2
		}
		if !isAuthority(rest[2:end]) {
			return false
		}
		rest = rest[end:]
	}
	return isPart(rest, ":@/", true)
}

// isAuthority checks [ userinfo "@" ] host [ ":" port ], where host is an
// IP-literal or a reg-name (which covers IPv4address).
func isAuthority(a string) bool {
	if i := strings.IndexByte(a, '@'); i >= 0 {
		if !isPart(a[:i], ":", true) {
			return false
		}
		a = a[i+1:]
	}
	port := ""
	if strings.HasPrefix(a, "[") {
		end := strings.IndexByte(a, ']')
		if end < 0 || !isIPLiteral(a[1:end]) {
			return false
		}
		port = a[end+1:]
		if port != "" {
			if port[0] != ':' {
				return false
			}
			port = port[1:]
		}
	} else {
		host := a
		if i := strings.IndexByte(a, ':'); i >= 0 {
			host, port = a[:i], a[i+1:]
		}
		if !isPart(host, "", true) {
			return false
		}
	}
	for i := 0; i < len(port); i++ {
		if !isDigit(port[i]) {
			return false
		}
	}
	return true
}

// isIPLiteral checks the inside of "[...]": an IPv6address or an IPvFuture.
func isIPLiteral(s string) bool {
	if s != "" && (s[0] == 'v' || s[0] == 'V') {
		dot := strings.IndexByte(s, '.')
		return dot > 1 && isHexRun(s[1:dot]) && s[dot+1:] != "" && isPart(s[dot+1:], ":", false)
	}
	head, tail, compressed := strings.Cut(s, "::")
	if !compressed {
		n, ok := h16Count(s, true)
		return ok && n == 8
	}
	nh, okh := h16Count(head, false)
	nt, okt := h16Count(tail, true)
	return okh && okt && nh+nt <= 7
}

// h16Count counts the 16-bit pieces of a ":"-separated list of h16; with ls32
// the last item may be an IPv4address, which counts two.
func h16Count(s string, ls32 bool) (int, bool) {
	if s == "" {
		return 0, true
	}
	items := strings.Split(s, ":")
	n := 0
	for i, h := range items {
		if ls32 && i == len(items)-1 && strings.Contains(h, ".") {
			if !isIPv4(h) {
				return 0, false
			}
			n += 2
			continue
		}
		if len(h) > 4 || !isHexRun(h) {
			return 0, false
		}
		n++
	}
	return n, true
}

// isIPv4 checks four dec-octets (0 to 255, no leading zero).
func isIPv4(s string) bool {
	octets := strings.Split(s, ".")
	if len(octets) != 4 {
		return false
	}
	for _, o := range octets {
		if o == "" || len(o) > 3 || (len(o) > 1 && o[0] == '0') {
			return false
		}
		v := 0
		for i := 0; i < len(o); i++ {
			if !isDigit(o[i]) {
				return false
			}
			v = v*10 + int(o[i]-'0')
		}
		if v > 255 {
			return false
		}
	}
	return true
}

// isPart checks that s holds only unreserved and sub-delims characters, the
// extra ones, and percent-encodings when pct is set.
func isPart(s, extra string, pct bool) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%':
			if !pct || i+2 >= len(s) || !isHex(s[i+1]) || !isHex(s[i+2]) {
				return false
			}
			i += 2
		case isAlpha(c) || isDigit(c) || strings.IndexByte("-._~!$&'()*+,;="+extra, c) >= 0:
		default:
			return false
		}
	}
	return true
}

func isHexRun(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isHex(s[i]) {
			return false
		}
	}
	return true
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isHex(c byte) bool   { return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }
