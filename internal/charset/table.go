package charset

import (
	"strings"
	"unicode/utf8"

	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// none stands in the tables for bytes that mean nothing.
const none = utf8.RuneError

// singleTable is an encoding with one byte per character.
type singleTable struct {
	// chars has the characters for all bytes, or only for those from 0x80 on if
	// the others are ASCII.
	chars string
	// different has the characters that are not written as they are read.
	different []pair
}

// pair says that a character is written with a code, or not at all if that is 0.
type pair struct {
	char rune
	code uint32
}

func (t *singleTable) encoding() *Encoding {
	var chars [256]rune
	list := []rune(t.chars)
	for i := range chars[:256-len(list)] {
		chars[i] = rune(i)
	}
	copy(chars[256-len(list):], list)
	codes := make(map[rune]byte)
	for i, r := range chars {
		if r != none {
			codes[r] = byte(i)
		}
	}
	for _, d := range t.different {
		if d.code == 0 {
			delete(codes, d.char)
		} else {
			codes[d.char] = byte(d.code)
		}
	}
	return &Encoding{
		reader: func([]byte) (int, readFunc) {
			return 0, func(out, b []byte) ([]byte, int, result) {
				r := chars[b[0]]
				if r == none {
					return out, 1, bad
				}
				return utf8.AppendRune(out, r), 1, good
			}
		},
		writer: plain("", func(out []byte, text string) ([]byte, int) {
			r, size := wtf8.DecodeRune(text)
			c, ok := codes[r]
			if !ok {
				return out, 0
			}
			return append(out, c), size
		}),
	}
}

// multiTable is an encoding with ASCII and characters of two or three bytes.
type multiTable struct {
	rows []row
	// pairs are the codes that stand for two characters.
	pairs     []textCode
	different []pair
}

// row has the characters for codes that differ only in the last byte.
type row struct {
	// lead is what the codes start with. It is 0 for codes of one byte.
	lead  uint32
	first byte // the last byte of the first code
	chars string
}

type textCode struct {
	code uint32
	text string
}

// codeRange has the characters for a range of codes.
type codeRange struct {
	code int // counted from the first code of four bytes
	char rune
	size int
}

// codes is a multiTable that is ready to be used.
type codes struct {
	rows  map[uint32]runeRow
	pairs map[uint32]string
	write map[rune]uint32
	// starts has the pairs by their first character.
	starts map[rune][]textCode
}

type runeRow struct {
	first byte
	chars []rune
}

func (t *multiTable) build() *codes {
	c := &codes{
		rows:   make(map[uint32]runeRow),
		pairs:  make(map[uint32]string),
		write:  make(map[rune]uint32),
		starts: make(map[rune][]textCode),
	}
	for _, row := range t.rows {
		chars := []rune(row.chars)
		c.rows[row.lead] = runeRow{row.first, chars}
		for i, r := range chars {
			if _, ok := c.write[r]; !ok && r != none {
				c.write[r] = row.lead<<8 | uint32(row.first) + uint32(i)
			}
		}
	}
	for r := range rune(utf8.RuneSelf) {
		c.write[r] = uint32(r)
	}
	for _, d := range t.different {
		if d.code == 0 {
			delete(c.write, d.char)
		} else {
			c.write[d.char] = d.code
		}
	}
	for _, p := range t.pairs {
		c.pairs[p.code] = p.text
		r, _ := utf8.DecodeRuneInString(p.text)
		c.starts[r] = append(c.starts[r], p)
	}
	return c
}

// char returns the character with the code lead, last, or none.
func (c *codes) char(lead uint32, last byte) rune {
	row, ok := c.rows[lead]
	if !ok || last < row.first || int(last-row.first) >= len(row.chars) {
		return none
	}
	return row.chars[last-row.first]
}

func (c *codes) read(out, b []byte) ([]byte, int, result) {
	if b[0] < utf8.RuneSelf {
		return append(out, b[0]), 1, good
	}
	if r := c.char(0, b[0]); r != none {
		return utf8.AppendRune(out, r), 1, good
	}
	lead := uint32(b[0])
	if lead == 0x8F && c.rows[0x8FB0].chars != nil { // three bytes in euc_jp
		if len(b) < 3 {
			return out, len(b), truncated
		}
		if r := c.char(lead<<8|uint32(b[1]), b[2]); r != none {
			return utf8.AppendRune(out, r), 3, good
		}
		return out, 1, bad
	}
	if len(b) < 2 {
		if c.rows[0].chars != nil && c.rows[lead].chars == nil {
			// The encodings with single bytes know which bytes can start a
			// character. The others look at the second byte first.
			return out, 1, bad
		}
		return out, 1, truncated
	}
	if r := c.char(lead, b[1]); r != none {
		return utf8.AppendRune(out, r), 2, good
	}
	if text, ok := c.pairs[lead<<8|uint32(b[1])]; ok {
		return append(out, text...), 2, good
	}
	return out, 1, bad
}

func (c *codes) writeText(out []byte, text string) ([]byte, int) {
	r, size := wtf8.DecodeRune(text)
	for _, p := range c.starts[r] {
		if strings.HasPrefix(text, p.text) {
			return appendCode(out, p.code), len(p.text)
		}
	}
	code, ok := c.write[r]
	if !ok {
		return out, 0
	}
	return appendCode(out, code), size
}

func appendCode(out []byte, code uint32) []byte {
	for shift := 24; shift > 0; shift -= 8 {
		if code>>shift > 0 {
			out = append(out, byte(code>>shift))
		}
	}
	return append(out, byte(code))
}

func (t *multiTable) encoding(name string) *Encoding {
	c := t.build()
	read, write := c.read, c.writeText
	switch name {
	case "gb18030":
		read, write = gb18030(c)
	case "euc_kr":
		read, write = eucKR(c)
	}
	return &Encoding{
		reader: func([]byte) (int, readFunc) { return 0, read },
		writer: plain("", write),
	}
}

// gb18030 adds the characters that have four bytes.
func gb18030(c *codes) (readFunc, writeFunc) {
	read := func(out, b []byte) ([]byte, int, result) {
		if b[0] < utf8.RuneSelf || len(b) < 2 || b[1] < '0' || b[1] > '9' {
			return c.read(out, b)
		}
		if len(b) < 4 {
			return out, len(b), truncated
		}
		if b[0] == 0x80 || b[0] == 0xFF || b[2] < 0x81 || b[2] == 0xFF || b[3] < '0' || b[3] > '9' {
			return out, 1, bad
		}
		code := (((int(b[0])-0x81)*10+int(b[1]-'0'))*126+int(b[2])-0x81)*10 + int(b[3]-'0')
		for _, r := range gb18030Ranges {
			if r.code <= code && code < r.code+r.size {
				return utf8.AppendRune(out, r.char+rune(code-r.code)), 4, good
			}
		}
		return out, 1, bad
	}
	write := func(out []byte, text string) ([]byte, int) {
		if out, size := c.writeText(out, text); size > 0 {
			return out, size
		}
		char, size := wtf8.DecodeRune(text)
		for _, r := range gb18030Ranges {
			if r.char <= char && char < r.char+rune(r.size) {
				code := r.code + int(char-r.char)
				return append(out, byte(code/12600+0x81), byte(code/1260%10+'0'), byte(code/10%126+0x81), byte(code%10+'0')), size
			}
		}
		return out, 0
	}
	return read, write
}

// eucKR adds the Korean syllables that have eight bytes: a filler and the three
// parts of the syllable, each with 0xA4 in front.
func eucKR(c *codes) (readFunc, writeFunc) {
	read := func(out, b []byte) ([]byte, int, result) {
		if len(b) < 2 || b[0] != 0xA4 || b[1] != 0xD4 {
			return c.read(out, b)
		}
		if len(b) < 8 {
			return out, len(b), truncated
		}
		first := strings.IndexByte(jamoFirst, b[3])
		middle := strings.IndexByte(jamoMiddle, b[5])
		last := strings.IndexByte(jamoLast, b[7])
		if b[2] != 0xA4 || b[4] != 0xA4 || b[6] != 0xA4 || first < 0 || middle < 0 || last < 0 {
			return out, 1, bad
		}
		return utf8.AppendRune(out, 0xAC00+rune((first*21+middle)*28+last)), 8, good
	}
	write := func(out []byte, text string) ([]byte, int) {
		if out, size := c.writeText(out, text); size > 0 {
			return out, size
		}
		r, size := wtf8.DecodeRune(text)
		if r < 0xAC00 || r > 0xD7A3 {
			return out, 0
		}
		r -= 0xAC00
		return append(out, 0xA4, 0xD4, 0xA4, jamoFirst[r/588], 0xA4, jamoMiddle[r/28%21], 0xA4, jamoLast[r%28]), size
	}
	return read, write
}

// iso2022JP is the only encoding here in which the meaning of a byte depends on
// what came before. Escape sequences switch between sets of characters.
func iso2022JP(c *codes) *Encoding {
	const (
		ascii    = "\x1b(B"
		roman    = "\x1b(J"
		kanji    = "\x1b$B"
		oldKanji = "\x1b$@"
	)
	isEnd := func(b byte) bool { return 'A' <= b && b <= 'Z' || b == '@' }
	reader := func([]byte) (int, readFunc) {
		set, unknown := ascii, false
		return 0, func(out, b []byte) ([]byte, int, result) {
			if unknown { // inside of an escape sequence of another kind
				unknown = !isEnd(b[0])
				return utf8.AppendRune(out, rune(b[0])), 1, good
			}
			switch {
			case b[0] == 0x1B:
				if len(b) < 2 {
					return out, 1, truncated
				}
				if strings.IndexByte("()$.&", b[1]) < 0 {
					unknown = true
					return append(out, b[0]), 1, good
				}
				size := 1
				for size < 16 && size < len(b) && !isEnd(b[size]) {
					size++
				}
				if size == 16 {
					return out, 1, bad
				}
				if size == len(b) {
					return out, size, truncated
				}
				size++
				switch s := string(b[:size]); s {
				case ascii, roman, kanji, oldKanji:
					set = s
				case "\x1b)B", "\x1b)J", "\x1b$)B", "\x1b$)@", "\x1b.B", "\x1b.J", "\x1b$(B", "\x1b$(@":
					// These switch sets that are never used.
					if s == "\x1b$(B" || s == "\x1b$(@" {
						set = kanji
					}
				default:
					return out, size, bad
				}
				return out, size, good
			case b[0] < 0x20, b[0] < 0x80 && set == ascii:
				return append(out, b[0]), 1, good
			case b[0] >= 0x80:
				return out, 1, bad
			case set == roman:
				switch b[0] {
				case '\\':
					return append(out, "¥"...), 1, good
				case '~':
					return append(out, "‾"...), 1, good
				case 0x7F:
					return out, 1, bad
				}
				return append(out, b[0]), 1, good
			}
			if len(b) < 2 {
				return out, 1, truncated
			}
			if r := c.char(uint32(b[0])|0x80, b[1]|0x80); r != none && b[1] < 0x80 {
				return utf8.AppendRune(out, r), 2, good
			}
			return out, 2, bad
		}
	}
	writer := func() (string, writeFunc, func() string) {
		set := ascii
		write := func(out []byte, text string) ([]byte, int) {
			r, size := wtf8.DecodeRune(text)
			code, ok := c.write[r]
			need := kanji
			switch {
			case r < utf8.RuneSelf:
				need = ascii
			case code == '\\' || code == '~': // the yen sign and the overline
				need = roman
			case !ok || code < 0xA1A1 || code > 0xFFFF:
				return out, 0
			}
			if set != need {
				set = need
				out = append(out, set...)
			}
			return appendCode(out, code&0x7F7F), size
		}
		return "", write, func() string {
			if set != ascii {
				return ascii
			}
			return ""
		}
	}
	return &Encoding{reader: reader, writer: writer}
}
