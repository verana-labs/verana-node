package validation

import "strings"

// MaxDIDLength bounds a DID, as the spec's 512 characters of a vid.
const MaxDIDLength = 512

// IsValidDID reports whether s is a DID per the DID Core syntax, with no path,
// query or fragment, in the one spelling the spec asks for: "did" and the
// method name in lower case, percent-encodings in upper-case hexadecimal that
// do not encode a letter, a digit, ".", "-" or "_".
func IsValidDID(s string) bool {
	rest, ok := strings.CutPrefix(s, "did:")
	if !ok || len(s) > MaxDIDLength {
		return false
	}
	method, id, ok := strings.Cut(rest, ":")
	if !ok || method == "" {
		return false
	}
	for i := 0; i < len(method); i++ {
		if c := method[i]; !('a' <= c && c <= 'z' || isDigit(c)) {
			return false
		}
	}
	if id == "" || id[len(id)-1] == ':' {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c == '%':
			if i+2 >= len(id) || !isUpperHex(id[i+1]) || !isUpperHex(id[i+2]) || isPlainByte(hexValue(id[i+1])<<4|hexValue(id[i+2])) {
				return false
			}
			i += 2
		case isAlpha(c) || isDigit(c) || c == '.' || c == '-' || c == '_' || c == ':':
		default:
			return false
		}
	}
	return true
}

func isUpperHex(c byte) bool { return isDigit(c) || 'A' <= c && c <= 'F' }

func hexValue(c byte) byte {
	if isDigit(c) {
		return c - '0'
	}
	return c - 'A' + 10
}

// isPlainByte reports whether b is a letter, a digit, ".", "-" or "_", which
// a DID never percent-encodes.
func isPlainByte(b byte) bool {
	return isAlpha(b) || isDigit(b) || b == '.' || b == '-' || b == '_'
}
