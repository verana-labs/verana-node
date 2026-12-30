package types

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// maxRepetitionProduct bounds the counts of nested counted repetitions, multiplied.
const maxRepetitionProduct = 1000

// checkRegexp accepts only the constructs of [TR-3], read as ECMA-262 reads them under the u flag, in one pass over
// the pattern with no time limit.
func checkRegexp(pattern string) error {
	p := &regexpParser{src: pattern}
	return p.parse()
}

type regexpParser struct {
	src string
	pos int
}

// regexpGroup is an open group: the largest product of counted repetitions inside it so far.
type regexpGroup struct {
	product int
}

// regexpAtom is the last atom, which a quantifier may follow: inner is the product inside it.
type regexpAtom struct {
	ok    bool
	inner int
}

func (p *regexpParser) fail(format string, args ...any) error {
	return fmt.Errorf("regular expression outside the limit at byte %d: %s", p.pos, fmt.Sprintf(format, args...))
}

func (p *regexpParser) peek() (rune, int) {
	if p.pos >= len(p.src) {
		return -1, 0
	}
	return utf8.DecodeRuneInString(p.src[p.pos:])
}

func (p *regexpParser) parse() error {
	stack := []regexpGroup{{product: 1}}
	var last regexpAtom
	atom := func(inner int) {
		top := &stack[len(stack)-1]
		top.product = max(top.product, inner)
		last = regexpAtom{ok: true, inner: inner}
	}
	for p.pos < len(p.src) {
		r, size := p.peek()
		switch r {
		case '(':
			p.pos++
			if strings.HasPrefix(p.src[p.pos:], "?:") {
				p.pos += 2
			} else if strings.HasPrefix(p.src[p.pos:], "?") {
				return p.fail("only ( and (?: open a group")
			}
			stack = append(stack, regexpGroup{product: 1})
			last = regexpAtom{}
		case ')':
			if len(stack) == 1 {
				return p.fail("unmatched )")
			}
			inner := stack[len(stack)-1].product
			stack = stack[:len(stack)-1]
			p.pos++
			atom(inner)
		case '|':
			p.pos++
			last = regexpAtom{}
		case '^', '$':
			p.pos++
			last = regexpAtom{}
		case '*', '+', '?', '{':
			if !last.ok {
				return p.fail("nothing to repeat")
			}
			count, err := p.quantifier()
			if err != nil {
				return err
			}
			product := last.inner * max(count, 1)
			if product > maxRepetitionProduct {
				return p.fail("counted repetitions multiply to more than %d", maxRepetitionProduct)
			}
			top := &stack[len(stack)-1]
			top.product = max(top.product, product)
			last = regexpAtom{}
		case '[':
			if err := p.class(); err != nil {
				return err
			}
			atom(1)
		case '\\':
			if _, err := p.escape(false); err != nil {
				return err
			}
			atom(1)
		case ']', '}':
			return p.fail("unescaped %c", r)
		default:
			p.pos += size
			atom(1)
		}
	}
	if len(stack) != 1 {
		return p.fail("unclosed (")
	}
	return nil
}

// quantifier reads *, +, ?, {n}, {n,} or {n,m}, then an optional ?, and returns its count: 0 for *, + and ?, n for
// {n} and {n,}, m for {n,m}, capped above maxRepetitionProduct.
func (p *regexpParser) quantifier() (int, error) {
	count := 0
	if p.src[p.pos] == '{' {
		p.pos++
		n, ok := p.digits()
		if !ok {
			return 0, p.fail("{ without a count")
		}
		count = cappedCount(n)
		if p.pos < len(p.src) && p.src[p.pos] == ',' {
			p.pos++
			if m, ok := p.digits(); ok {
				if compareDigits(n, m) > 0 {
					return 0, p.fail("{n,m} with n greater than m")
				}
				count = cappedCount(m)
			}
		}
		if p.pos >= len(p.src) || p.src[p.pos] != '}' {
			return 0, p.fail("unclosed {")
		}
	}
	p.pos++
	if p.pos < len(p.src) && p.src[p.pos] == '?' {
		p.pos++
	}
	return count, nil
}

func (p *regexpParser) digits() (string, bool) {
	start := p.pos
	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
	}
	return p.src[start:p.pos], p.pos > start
}

// cappedCount returns the value of a digit string, or maxRepetitionProduct+1 when it is larger.
func cappedCount(d string) int {
	d = strings.TrimLeft(d, "0")
	if len(d) > 4 {
		return maxRepetitionProduct + 1
	}
	n := 0
	for _, c := range d {
		n = n*10 + int(c-'0')
	}
	return min(n, maxRepetitionProduct+1)
}

func compareDigits(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

// class reads [...] or [^...] of characters, ranges and \d \w \s \D \W \S.
func (p *regexpParser) class() error {
	p.pos++
	if p.pos < len(p.src) && p.src[p.pos] == '^' {
		p.pos++
	}
	for {
		lo, isChar, end, err := p.classAtom()
		if err != nil || end {
			return err
		}
		if p.pos+1 < len(p.src) && p.src[p.pos] == '-' && p.src[p.pos+1] != ']' {
			p.pos++
			hi, hiIsChar, _, err := p.classAtom()
			if err != nil {
				return err
			}
			if !isChar || !hiIsChar {
				return p.fail("a range of a class escape")
			}
			if lo > hi {
				return p.fail("range out of order")
			}
		}
	}
}

// classAtom reads one atom of a class: a character (isChar, with its code point) or a class escape; end is true at ].
func (p *regexpParser) classAtom() (cp rune, isChar, end bool, err error) {
	r, size := p.peek()
	switch r {
	case -1:
		return 0, false, false, p.fail("unclosed [")
	case ']':
		p.pos++
		return 0, false, true, nil
	case '\\':
		cp, err := p.escape(true)
		return cp, cp >= 0, false, err
	}
	p.pos += size
	return r, true, false, nil
}

// escape reads an escape and returns its code point, or -1 for \d \w \s \D \W \S.
func (p *regexpParser) escape(inClass bool) (rune, error) {
	p.pos++
	r, size := p.peek()
	if r == -1 {
		return 0, p.fail("\\ at the end")
	}
	p.pos += size
	switch r {
	case 'd', 'w', 's', 'D', 'W', 'S':
		return -1, nil
	case 't':
		return '\t', nil
	case 'n':
		return '\n', nil
	case 'r':
		return '\r', nil
	case 'f':
		return '\f', nil
	case 'v':
		return '\v', nil
	case 'x':
		v, ok := p.hex(2)
		if !ok {
			return 0, p.fail("\\x without two hex digits")
		}
		return v, nil
	case 'u':
		return p.unicodeEscape()
	case '^', '$', '\\', '.', '*', '+', '?', '(', ')', '[', ']', '{', '}', '|', '/':
		return r, nil
	case '-':
		if inClass {
			return r, nil
		}
	}
	p.pos -= size
	return 0, p.fail("escape \\%c", r)
}

// unicodeEscape reads the rest of \uHHHH, of a pair \uHHHH\uHHHH of surrogates, or of \u{H...}.
func (p *regexpParser) unicodeEscape() (rune, error) {
	if p.pos < len(p.src) && p.src[p.pos] == '{' {
		p.pos++
		start := p.pos
		v := rune(0)
		for p.pos < len(p.src) && isHex(p.src[p.pos]) {
			v = v*16 + hexValue(p.src[p.pos])
			p.pos++
			if v > utf8.MaxRune {
				return 0, p.fail("\\u{} beyond U+10FFFF")
			}
		}
		if p.pos == start || p.pos >= len(p.src) || p.src[p.pos] != '}' {
			return 0, p.fail("malformed \\u{}")
		}
		p.pos++
		return v, nil
	}
	v, ok := p.hex(4)
	if !ok {
		return 0, p.fail("\\u without four hex digits")
	}
	if v >= 0xD800 && v <= 0xDBFF && strings.HasPrefix(p.src[p.pos:], `\u`) {
		save := p.pos
		p.pos += 2
		if lo, ok := p.hex(4); ok && lo >= 0xDC00 && lo <= 0xDFFF {
			return (v-0xD800)<<10 + (lo - 0xDC00) + 0x10000, nil
		}
		p.pos = save
	}
	return v, nil
}

func (p *regexpParser) hex(n int) (rune, bool) {
	if p.pos+n > len(p.src) {
		return 0, false
	}
	v := rune(0)
	for i := 0; i < n; i++ {
		c := p.src[p.pos+i]
		if !isHex(c) {
			return 0, false
		}
		v = v*16 + hexValue(c)
	}
	p.pos += n
	return v, true
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func hexValue(c byte) rune {
	switch {
	case c >= 'a':
		return rune(c-'a') + 10
	case c >= 'A':
		return rune(c-'A') + 10
	}
	return rune(c - '0')
}
