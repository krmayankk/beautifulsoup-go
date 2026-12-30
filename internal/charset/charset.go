// Package charset turns bytes in many text encodings into UTF-8 and back. It
// does this exactly as Python does.
//
// The text can have lone surrogates, see package wtf8.
package charset

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// Encoding is a way to write text as bytes.
type Encoding struct {
	// name is the one that Python's files have, such as "iso8859_8".
	name string
	// reader starts to read a text. It returns the size of a mark at the start
	// that is not part of the text. It is nil for encodings that can only be
	// written.
	reader func(b []byte) (mark int, read readFunc)
	// writer starts to write a text, and returns the bytes that go in front of
	// it. The function end returns what goes behind it.
	writer func() (mark string, write writeFunc, end func() string)
	// writeAll does the whole work for encodings that have no writer.
	writeAll func(text string) []byte
}

// readFunc reads the character at the start of b, which is not empty. It
// appends it to out, and returns its size in b.
type readFunc func(out, b []byte) (longer []byte, size int, res result)

// writeFunc writes the character at the start of text and returns its size in
// text, which is 0 if the encoding does not have it.
type writeFunc func(out []byte, text string) (longer []byte, size int)

type result int

const (
	good      result = iota
	bad              // the bytes mean nothing
	truncated        // the text ends in the middle of a character
)

// Mode says what Decode does with bytes that mean nothing.
type Mode int

const (
	Strict  Mode = iota // it fails
	Replace             // it writes U+FFFD for them
	// Stream does the same as Replace, but UTF-8 and UTF-16 drop a character
	// that is cut off by the end of the text. So does Python when it reads a
	// file.
	Stream
)

// Decode returns the text as UTF-8. It reports false if that is not possible,
// which is so only in the mode Strict and for a few encodings.
func (e *Encoding) Decode(b []byte, mode Mode) (string, bool) {
	if e.reader == nil {
		return "", false
	}
	mark, read := e.reader(b)
	b = b[mark:]
	if n := len(b); mode == Stream && e.name == "utf_8" && n > 1 && b[n-2] == 0xED && 0xA0 <= b[n-1] && b[n-1] <= 0xBF {
		b = b[:n-2] // the start of a surrogate, which Python also takes for a character that was cut off
	}
	out := make([]byte, 0, len(b)+len(b)/2)
	for len(b) > 0 {
		var size int
		var res result
		out, size, res = read(out, b)
		if res != good {
			if mode == Strict {
				return "", false
			}
			if mode == Stream && res == truncated && strings.HasPrefix(e.name, "utf_") {
				break
			}
			out = append(out, "\uFFFD"...)
		}
		b = b[size:]
	}
	return string(out), true
}

// Encode returns the text in the encoding. A character that the encoding does
// not have becomes a reference such as "&#9731;", or an error if strict is true.
func (e *Encoding) Encode(text string, strict bool) ([]byte, error) {
	if e.writeAll != nil {
		return e.writeAll(text), nil
	}
	mark, write, end := e.writer()
	out := append(make([]byte, 0, len(text)+len(mark)), mark...)
	for text != "" {
		var size int
		if out, size = write(out, text); size > 0 {
			text = text[size:]
			continue
		}
		r, size := wtf8.DecodeRune(text)
		text = text[size:]
		reference := fmt.Sprintf("&#%d;", r)
		for i := range reference {
			ok := 0
			if !strict {
				out, ok = write(out, reference[i:])
			}
			if ok == 0 {
				return nil, fmt.Errorf("%s has no character U+%04X", e.name, r)
			}
		}
	}
	return append(out, end()...), nil
}

// ErrUnknown is returned for the name of an encoding that is not known.
var ErrUnknown = errors.New("unknown encoding")

// Lookup finds an encoding by one of the names that Python has for it. It does
// not matter how they are punctuated.
func Lookup(name string) (*Encoding, error) {
	name = normalize(name)
	names := []string{name}
	for _, alias := range []string{name, strings.ReplaceAll(name, ".", "_")} {
		if to, ok := aliases[alias]; ok {
			names = []string{to, name}
			break
		}
	}
	for _, name := range names {
		if e := byName(name); e != nil {
			return e, nil
		}
	}
	return nil, ErrUnknown
}

// normalize puts one "_" where a name has anything else than letters, digits
// and dots.
func normalize(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range name {
		if r != '.' && !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('_')
		}
		gap = false
		if r < utf8.RuneSelf {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// LookupWeb finds an encoding by a name that a web page may use, and returns
// the name that the Encoding standard gives to it. That can be another encoding
// than the one with this name in Python: browsers read iso-8859-1 as
// windows-1252.
func LookupWeb(label string) (string, *Encoding, error) {
	label = strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}, strings.Trim(label, "\t\n\f\r "))
	name, ok := webLabels[label]
	if !ok {
		return "", nil, ErrUnknown
	}
	codec := name
	if other, ok := webCodecs[name]; ok {
		codec = other
	}
	if name == "x-user-defined" || name == "replacement" {
		// This is not what the standard says, but what html5lib does with
		// version 0.6.1 of webencodings.
		codec = "latin_1"
	}
	e, err := Lookup(codec)
	return name, e, err
}

var (
	cache      = make(map[string]*Encoding)
	cacheMutex sync.Mutex
)

// byName returns the encoding that has this name in Python's files, or nil.
func byName(name string) *Encoding {
	cacheMutex.Lock()
	defer cacheMutex.Unlock()
	e, ok := cache[name]
	if !ok {
		e = newEncoding(name)
		if e == nil {
			return nil // and keep the cache small
		}
		e.name = name
		cache[name] = e
	}
	return e
}

func newEncoding(name string) *Encoding {
	if t, ok := singleTables[name]; ok {
		return t.encoding()
	}
	if t, ok := multiTables[name]; ok {
		return t.encoding(name)
	}
	switch name {
	case "latin_1":
		return singleTables["iso8859_1"].encoding()
	case "iso2022_jp":
		return iso2022JP(multiTables["euc_jp"].build())
	case "utf_8":
		return &Encoding{reader: func([]byte) (int, readFunc) { return 0, readUTF8 }, writer: plain("", writeUTF8)}
	case "utf_8_sig":
		return &Encoding{
			reader: func(b []byte) (int, readFunc) {
				if strings.HasPrefix(string(b[:min(3, len(b))]), "\uFEFF") {
					return 3, readUTF8
				}
				return 0, readUTF8
			},
			writer: plain("\uFEFF", writeUTF8),
		}
	case "utf_16":
		return wide(2, true, littleEndian)
	case "utf_16_le":
		return wide(2, false, littleEndian)
	case "utf_16_be":
		return wide(2, false, bigEndian)
	case "utf_32":
		return wide(4, true, littleEndian)
	case "utf_32_le":
		return wide(4, false, littleEndian)
	case "utf_32_be":
		return wide(4, false, bigEndian)
	case "punycode":
		return &Encoding{writeAll: punycode}
	case "unicode_escape":
		return &Encoding{writeAll: unicodeEscape}
	case "raw_unicode_escape":
		return &Encoding{writeAll: rawUnicodeEscape}
	}
	return nil
}

// plain is the writer of an encoding in which every character stands for itself.
func plain(mark string, write writeFunc) func() (string, writeFunc, func() string) {
	return func() (string, writeFunc, func() string) {
		return mark, write, func() string { return "" }
	}
}
