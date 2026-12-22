// Package validation provides shared, compile-once validators for the data
// formats used across Verana modules (DID, Subresource Integrity digests,
// BCP-47 language tags, and URIs).
//
// Each module previously carried its own copy of these validators with subtly
// different regexes, so the same string could be accepted by one module and
// rejected by another. This package is the single source of truth: the regexes
// are compiled once at init and reused on every call. All validators are pure
// functions over their input (BCP-47 uses golang.org/x/text tables pinned by
// go.mod), so they are deterministic and safe to call from consensus paths.
package validation

import (
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/language"
)

// didRe enforces W3C DID Core syntax: `did:` <method-name> `:` <method-specific-id>,
// followed by an optional DID-URL fragment (`#...`) and/or query (`?...`).
//   - method-name is lowercase letters/digits only (per the spec).
//   - method-specific-id allows alphanumerics, `.` `_` `-` `:` `/` and `%`
//     (percent-encoding, e.g. did:webvh).
var didRe = regexp.MustCompile(`^did:[a-z0-9]+:[A-Za-z0-9._:/%\-]+(#[^\s]*)?(\?[^\s]*)?$`)

// IsValidDID reports whether s is a syntactically valid DID (or DID URL).
func IsValidDID(s string) bool { return didRe.MatchString(s) }

// sriDigestLength is the digest length of each accepted SRI hash algorithm.
var sriDigestLength = map[string]int{"sha384": 48, "sha512": 64}

var base64Re = regexp.MustCompile(`^[A-Za-z0-9+/]+={0,2}$`)

// IsValidDigestSRI reports whether s is exactly one SRI hash-expression with no
// option: sha384 or sha512, "-", then the padded standard base64 of a digest of
// that length.
func IsValidDigestSRI(s string) bool {
	alg, value, ok := strings.Cut(s, "-")
	n, known := sriDigestLength[alg]
	if !ok || !known || !base64Re.MatchString(value) {
		return false
	}
	digest, err := base64.StdEncoding.Strict().DecodeString(value)
	return err == nil && len(digest) == n
}

// MaxLanguageTagLength bounds a language tag, as the spec's string(17) language fields.
const MaxLanguageTagLength = 17

// IsValidBCP47 reports whether s is a well-formed BCP-47 language tag of at
// most MaxLanguageTagLength characters. It accepts well-formed tags even when a
// subtag value is not registered (BCP-47 requires well-formedness, not
// registration).
func IsValidBCP47(s string) bool {
	if s == "" || len(s) > MaxLanguageTagLength || !wellFormedLanguageTag(s) {
		return false
	}
	_, err := language.Parse(s)
	if err == nil {
		return true
	}
	// A ValueError means the tag is well-formed but references an unregistered
	// value — acceptable under BCP-47 well-formedness. Any other error is a
	// syntax error and must be rejected.
	var ve language.ValueError
	return errors.As(err, &ve)
}

var irregularLanguageTags = []string{
	"en-gb-oed", "i-ami", "i-bnn", "i-default", "i-enochian", "i-hak", "i-klingon", "i-lux", "i-mingo",
	"i-navajo", "i-pwn", "i-tao", "i-tay", "i-tsu", "sgn-be-fr", "sgn-be-nl", "sgn-ch-de",
}

// wellFormedLanguageTag matches the Language-Tag ABNF of RFC 5646 section 2.1.
func wellFormedLanguageTag(s string) bool {
	if slices.Contains(irregularLanguageTags, strings.ToLower(s)) {
		return true
	}
	sub := strings.Split(s, "-")
	for _, t := range sub {
		if len(t) == 0 || len(t) > 8 || !allOf(t, isAlnum) {
			return false
		}
	}
	isX := func(t string) bool { return t == "x" || t == "X" }
	if isX(sub[0]) {
		return len(sub) > 1
	}
	first := sub[0]
	if !allOf(first, isAlpha) || len(first) < 2 {
		return false
	}
	i := 1
	if len(first) <= 3 {
		for n := 0; n < 3 && i < len(sub) && len(sub[i]) == 3 && allOf(sub[i], isAlpha); n++ {
			i++
		}
	}
	if i < len(sub) && len(sub[i]) == 4 && allOf(sub[i], isAlpha) {
		i++
	}
	if i < len(sub) && (len(sub[i]) == 2 && allOf(sub[i], isAlpha) || len(sub[i]) == 3 && allOf(sub[i], isDigit)) {
		i++
	}
	for i < len(sub) && (len(sub[i]) >= 5 || len(sub[i]) == 4 && isDigit(sub[i][0])) {
		i++
	}
	for i < len(sub) && len(sub[i]) == 1 && !isX(sub[i]) {
		i++
		start := i
		for i < len(sub) && len(sub[i]) >= 2 {
			i++
		}
		if i == start {
			return false
		}
	}
	if i < len(sub) && isX(sub[i]) {
		return len(sub)-i > 1
	}
	return i == len(sub)
}

func isAlpha(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isAlnum(c byte) bool { return isAlpha(c) || isDigit(c) }

func allOf(s string, f func(byte) bool) bool {
	for i := 0; i < len(s); i++ {
		if !f(s[i]) {
			return false
		}
	}
	return true
}

// MaxDocURLLength bounds a document URL, as the spec's string(512) url fields.
const MaxDocURLLength = 512

// IsValidDocURL reports whether s is an RFC 3986 URI of at most MaxDocURLLength
// characters, without fragment, whose scheme is written "https" or "ipfs" in
// lower case; an https URI has a non-empty host.
func IsValidDocURL(s string) bool {
	if len(s) > MaxDocURLLength || strings.Contains(s, "#") || !IsURI(s) {
		return false
	}
	switch {
	case strings.HasPrefix(s, "ipfs:"):
		return true
	case strings.HasPrefix(s, "https:"):
		u, err := url.Parse(s)
		return err == nil && u.Hostname() != ""
	}
	return false
}

// IsValidURI reports whether s is a non-empty absolute URI (any scheme), broader
// than IsValidDocURL. Used where the spec asks for a "valid URI" (MOD-CS-MSG-5).
func IsValidURI(s string) bool {
	if s == "" {
		return false
	}
	u, err := url.ParseRequestURI(s)
	return err == nil && u.Scheme != ""
}
