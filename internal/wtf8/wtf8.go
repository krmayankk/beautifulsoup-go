// Package wtf8 reads and writes JSON strings without losing lone surrogates.
//
// JSON can name half of a surrogate pair, as in "\ud800". That is not a
// character, so encoding/json replaces it with U+FFFD. Here it is kept as the
// three bytes that UTF-8 would use for that number, a scheme known as WTF-8.
package wtf8

import (
	"fmt"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// String is a string that keeps lone surrogates when it goes through
// encoding/json.
type String string

// UnmarshalJSON implements json.Unmarshaler.
func (s *String) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	if len(b) < 2 || b[0] != '"' || b[len(b)-1] != '"' {
		return fmt.Errorf("wtf8: expected a JSON string, got %s", b)
	}
	b = b[1 : len(b)-1]
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		if b[i] != '\\' {
			out = append(out, b[i])
			i++
			continue
		}
		if i+1 >= len(b) {
			return fmt.Errorf("wtf8: unfinished escape in JSON string")
		}
		c := b[i+1]
		if c == 'u' {
			r, ok := hex4(b[i:])
			if !ok {
				return fmt.Errorf("wtf8: bad \\u escape in JSON string")
			}
			i += 6
			if low, ok := hex4(b[i:]); ok {
				if pair := utf16.DecodeRune(r, low); pair != utf8.RuneError {
					r = pair
					i += 6
				}
			}
			out = appendRune(out, r)
			continue
		}
		switch c {
		case 'b':
			c = '\b'
		case 'f':
			c = '\f'
		case 'n':
			c = '\n'
		case 'r':
			c = '\r'
		case 't':
			c = '\t'
		case '"', '\\', '/':
		default:
			return fmt.Errorf("wtf8: bad escape \\%c in JSON string", c)
		}
		out = append(out, c)
		i += 2
	}
	*s = String(out)
	return nil
}

// MarshalJSON implements json.Marshaler.
func (s String) MarshalJSON() ([]byte, error) {
	return AppendQuoted(nil, string(s)), nil
}

// AppendQuoted appends s to b as a JSON string in plain ASCII. Lone surrogates
// become \ud800-style escapes. Other bytes that are not UTF-8 become \ufffd.
func AppendQuoted(b []byte, s string) []byte {
	b = append(b, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			switch {
			case c == '"' || c == '\\':
				b = append(b, '\\', c)
			case c < ' ' || c == 0x7F:
				b = appendEscape(b, rune(c))
			default:
				b = append(b, c)
			}
			continue
		}
		if r, ok := surrogate(s[i:]); ok {
			b = appendEscape(b, r)
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r > 0xFFFF {
			high, low := utf16.EncodeRune(r)
			b = appendEscape(b, high)
			r = low
		}
		b = appendEscape(b, r)
	}
	return append(b, '"')
}

// DecodeRune returns the first character of s and its size, like the function in
// unicode/utf8. But it also returns lone surrogates, which have three bytes.
func DecodeRune(s string) (rune, int) {
	if r, ok := surrogate(s); ok {
		return r, 3
	}
	return utf8.DecodeRuneInString(s)
}

// surrogate reports whether s starts with a surrogate written as three bytes.
func surrogate(s string) (rune, bool) {
	if len(s) < 3 || s[0] != 0xED || s[1]&0xE0 != 0xA0 || s[2]&0xC0 != 0x80 {
		return 0, false
	}
	return 0xD000 | rune(s[1]&0x3F)<<6 | rune(s[2]&0x3F), true
}

func appendRune(b []byte, r rune) []byte {
	if utf16.IsSurrogate(r) {
		return append(b, 0xED, 0x80|byte(r>>6)&0x3F, 0x80|byte(r)&0x3F)
	}
	return utf8.AppendRune(b, r)
}

func appendEscape(b []byte, r rune) []byte {
	const digits = "0123456789abcdef"
	return append(b, '\\', 'u', digits[r>>12&15], digits[r>>8&15], digits[r>>4&15], digits[r&15])
}

// hex4 reads a \uXXXX escape at the start of b.
func hex4(b []byte) (rune, bool) {
	if len(b) < 6 || b[0] != '\\' || b[1] != 'u' {
		return 0, false
	}
	n, err := strconv.ParseUint(string(b[2:6]), 16, 16)
	return rune(n), err == nil
}
