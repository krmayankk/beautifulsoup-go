package charset

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// readUTF8 is stricter than it looks: of a broken character, one U+FFFD stands
// for all bytes that could have been the start of a character.
func readUTF8(out, b []byte) ([]byte, int, result) {
	r, size := utf8.DecodeRune(b)
	if r != utf8.RuneError || size > 1 {
		return append(out, b[:size]...), size, good
	}
	need, low, high := 0, byte(0x80), byte(0xBF)
	switch c := b[0]; {
	case 0xC2 <= c && c <= 0xDF:
		need = 2
	case 0xE0 <= c && c <= 0xEF:
		need = 3
		if c == 0xE0 {
			low = 0xA0
		} else if c == 0xED {
			high = 0x9F
		}
	case 0xF0 <= c && c <= 0xF4:
		need = 4
		if c == 0xF0 {
			low = 0x90
		} else if c == 0xF4 {
			high = 0x8F
		}
	default:
		return out, 1, bad
	}
	size = 1
	for size < need && size < len(b) && low <= b[size] && b[size] <= high {
		size++
		low, high = 0x80, 0xBF
	}
	if size == len(b) {
		return out, size, truncated
	}
	return out, size, bad
}

func writeUTF8(out []byte, text string) ([]byte, int) {
	r, size := wtf8.DecodeRune(text)
	if utf16.IsSurrogate(r) {
		return out, 0
	}
	return utf8.AppendRune(out, r), size
}

type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

var (
	littleEndian byteOrder = binary.LittleEndian
	bigEndian    byteOrder = binary.BigEndian
)

// wide makes UTF-16 and UTF-32, which have 2 and 4 bytes per unit. If the text
// has a mark, that says what the order of the bytes is.
func wide(unit int, marked bool, order byteOrder) *Encoding {
	mark := ""
	if marked {
		mark = "\xFF\xFE\x00\x00"[:unit]
	}
	read, write := read16, write16
	if unit == 4 {
		read, write = read32, write32
	}
	return &Encoding{
		reader: func(b []byte) (int, readFunc) {
			skip, order := 0, order
			if marked && len(b) >= unit {
				switch string(b[:unit]) {
				case mark:
					skip = unit
				case "\x00\x00\xFE\xFF"[4-unit:]:
					skip, order = unit, bigEndian
				}
			}
			return skip, func(out, b []byte) ([]byte, int, result) { return read(order, out, b) }
		},
		writer: plain(mark, func(out []byte, text string) ([]byte, int) {
			r, size := wtf8.DecodeRune(text)
			if utf16.IsSurrogate(r) {
				return out, 0
			}
			return write(order, out, r), size
		}),
	}
}

func read16(order byteOrder, out, b []byte) ([]byte, int, result) {
	if len(b) < 2 {
		return out, len(b), truncated
	}
	r := rune(order.Uint16(b))
	if !utf16.IsSurrogate(r) {
		return utf8.AppendRune(out, r), 2, good
	}
	if r >= 0xDC00 {
		return out, 2, bad
	}
	if len(b) < 4 {
		return out, len(b), truncated
	}
	if pair := utf16.DecodeRune(r, rune(order.Uint16(b[2:]))); pair != utf8.RuneError {
		return utf8.AppendRune(out, pair), 4, good
	}
	return out, 2, bad
}

func write16(order byteOrder, out []byte, r rune) []byte {
	if r > 0xFFFF {
		high, low := utf16.EncodeRune(r)
		return order.AppendUint16(order.AppendUint16(out, uint16(high)), uint16(low))
	}
	return order.AppendUint16(out, uint16(r))
}

func read32(order byteOrder, out, b []byte) ([]byte, int, result) {
	if len(b) < 4 {
		return out, len(b), truncated
	}
	n := order.Uint32(b)
	if n > 0x10FFFF || utf16.IsSurrogate(rune(n)) {
		return out, 4, bad
	}
	return utf8.AppendRune(out, rune(n)), 4, good
}

func write32(order byteOrder, out []byte, r rune) []byte { return order.AppendUint32(out, uint32(r)) }

// runes returns the characters of a text.
func runes(text string) []rune {
	list := make([]rune, 0, len(text))
	for text != "" {
		r, size := wtf8.DecodeRune(text)
		list = append(list, r)
		text = text[size:]
	}
	return list
}

func unicodeEscape(text string) []byte {
	var out []byte
	for _, r := range runes(text) {
		switch {
		case r == '\t':
			out = append(out, `\t`...)
		case r == '\n':
			out = append(out, `\n`...)
		case r == '\r':
			out = append(out, `\r`...)
		case r == '\\':
			out = append(out, `\\`...)
		case r < ' ' || 0x7F <= r && r < 0x100:
			out = fmt.Appendf(out, `\x%02x`, r)
		case r < 0x7F:
			out = append(out, byte(r))
		default:
			out = appendEscape(out, r)
		}
	}
	return out
}

func rawUnicodeEscape(text string) []byte {
	var out []byte
	for _, r := range runes(text) {
		if r < 0x100 {
			out = append(out, byte(r))
		} else {
			out = appendEscape(out, r)
		}
	}
	return out
}

func appendEscape(out []byte, r rune) []byte {
	if r > 0xFFFF {
		return fmt.Appendf(out, `\U%08x`, r)
	}
	return fmt.Appendf(out, `\u%04x`, r)
}

// punycode follows RFC 3492.
func punycode(text string) []byte {
	const base, tmin, tmax, skew, damp = 36, 1, 26, 38, 700
	const digits = "abcdefghijklmnopqrstuvwxyz0123456789"
	chars := runes(text)
	var out []byte
	for _, r := range chars {
		if r < utf8.RuneSelf {
			out = append(out, byte(r))
		}
	}
	done := len(out)
	first := true
	if done > 0 {
		out = append(out, '-')
	}
	bias, delta, n := 72, 0, rune(0x80)
	for done < len(chars) {
		next := rune(0x10FFFF)
		for _, r := range chars {
			if r >= n && r < next {
				next = r
			}
		}
		delta += int(next-n) * (done + 1)
		n = next
		for _, r := range chars {
			if r < n {
				delta++
			}
			if r != n {
				continue
			}
			q := delta
			for k := base; ; k += base {
				t := min(max(k-bias, tmin), tmax)
				if q < t {
					out = append(out, digits[q])
					break
				}
				out = append(out, digits[t+(q-t)%(base-t)])
				q = (q - t) / (base - t)
			}
			if first {
				delta /= damp
				first = false
			} else {
				delta /= 2
			}
			done++
			delta += delta / done
			k := 0
			for ; delta > (base-tmin)*tmax/2; k += base {
				delta /= base - tmin
			}
			bias = k + (base-tmin+1)*delta/(delta+skew)
			delta = 0
		}
		delta++
		n++
	}
	return out
}

// OldEntities returns the names of characters that HTML 4 already had.
func OldEntities() []string { return strings.Fields(oldEntityNames) }
