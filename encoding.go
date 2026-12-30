package soup

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/krmayankk/beautifulsoup-go/internal/charset"
)

// DecodeOptions help to find out the encoding of a page.
type DecodeOptions struct {
	// Known are encodings to try before anything else.
	Known []string
	// User are encodings to try after a byte order mark, but before what the
	// page says itself.
	User []string
	// Exclude are encodings that are never used.
	Exclude []string
	// HTML looks for the encoding in <meta> tags too. Without it, only an XML
	// declaration at the start counts.
	HTML bool
	// SmartQuotes says what happens to the special characters of Windows, such
	// as curly quotes, if the encoding may have them.
	SmartQuotes SmartQuotes
}

// SmartQuotes is a way to write the special characters of Windows.
type SmartQuotes int

const (
	QuotesAsText  SmartQuotes = iota // as the characters that they are
	QuotesAsXML                      // as references such as &#x201C;
	QuotesAsHTML                     // as references such as &ldquo;
	QuotesAsASCII                    // as similar ASCII characters
)

// Decoded is a page as text.
type Decoded struct {
	Text string
	// Encoding is the one that the page was in. It is empty if none was found,
	// and then there is no text either.
	Encoding string
	// Declared is the encoding that the page names, if it was looked for.
	Declared string
	// Replaced says that some bytes are no text in this encoding, and that
	// U+FFFD is there now.
	Replaced bool
	// Tried are the encodings that were tried, including the last one.
	Tried []string
}

// DecodePage turns a page in an unknown encoding into text. ParseBytes does it
// too, but with the parser HTML5Lib it follows the rules for browsers instead.
func DecodePage(page []byte, o DecodeOptions) Decoded {
	page, marked := cutByteOrderMark(page)
	var d Decoded
	d.Declared = FindDeclaredEncoding(page, o.HTML, false)
	candidates := o.candidates(marked, d.Declared)
	for _, mode := range []charset.Mode{charset.Strict, charset.Replace} {
		var tried []string
		for _, name := range candidates {
			codec := codecName(name)
			if slices.Contains(tried, codec) || mode == charset.Replace && name == "ascii" {
				continue
			}
			tried = append(tried, codec)
			d.Tried = append(d.Tried, codec)
			e, err := charset.Lookup(codec)
			if err != nil {
				continue
			}
			text, ok := e.Decode(o.SmartQuotes.replace(page, codec), mode)
			if ok {
				d.Text, d.Encoding, d.Replaced = text, codec, mode == charset.Replace
				return d
			}
		}
	}
	return d
}

// candidates returns the encodings to try. The first are the most likely ones.
func (o *DecodeOptions) candidates(marked, declared string) []string {
	var list, seen []string
	for _, name := range slices.Concat(o.Known, []string{marked}, o.User, []string{declared, "utf-8", "windows-1252"}) {
		small := strings.ToLower(name)
		excluded := func(other string) bool { return strings.ToLower(other) == small }
		if name != "" && !slices.Contains(seen, small) && !slices.ContainsFunc(o.Exclude, excluded) {
			seen = append(seen, small)
			list = append(list, name)
		}
	}
	return list
}

// codecName returns the name under which an encoding is known here.
func codecName(name string) string {
	first := name
	switch name { // names that only web pages use
	case "macintosh":
		first = "mac-roman"
	case "x-sjis":
		first = "shift-jis"
	}
	for _, other := range []string{first, strings.ReplaceAll(name, "-", ""), strings.ReplaceAll(name, "-", "_")} {
		if _, err := charset.Lookup(other); err == nil {
			return strings.ToLower(other)
		}
	}
	return strings.ToLower(name)
}

// cutByteOrderMark returns the page without the mark that some programs put at
// the start, and the encoding that the mark stands for.
func cutByteOrderMark(page []byte) ([]byte, string) {
	wide := len(page) >= 4 && (page[2] != 0 || page[3] != 0)
	for _, m := range []struct {
		mark, encoding string
		ok             bool
	}{
		{"\xFE\xFF", "utf-16be", wide},
		{"\xFF\xFE", "utf-16le", wide},
		{"\xEF\xBB\xBF", "utf-8", true},
		{"\x00\x00\xFE\xFF", "utf-32be", true},
		{"\xFF\xFE\x00\x00", "utf-32le", true},
	} {
		if rest, ok := bytes.CutPrefix(page, []byte(m.mark)); ok && m.ok {
			return rest, m.encoding
		}
	}
	return page, ""
}

var (
	declaredXML  = regexp.MustCompile(`(?i)^[\s\v]*<\?.*encoding=['"](.*?)['"].*\?>`)
	declaredHTML = regexp.MustCompile(`(?i)<[\s\v]*meta[^>]+charset[\s\v]*=[\s\v]*["']?([^>]*?)[ /;'">]`)
)

// FindDeclaredEncoding returns the encoding that a page names itself, in small
// letters. That is in an XML declaration at the start, or if html is true, also
// in a <meta> tag. It looks only near the start of the page, or everywhere if
// all is true. It returns an empty string if there is nothing.
func FindDeclaredEncoding(page []byte, html, all bool) string {
	xmlEnd, htmlEnd := len(page), len(page)
	if !all {
		xmlEnd, htmlEnd = min(1024, len(page)), min(max(2048, len(page)/20), len(page))
	}
	m := declaredXML.FindSubmatch(page[:xmlEnd])
	if m == nil && html {
		m = declaredHTML.FindSubmatch(page[:htmlEnd])
	}
	if m == nil {
		return ""
	}
	var name strings.Builder
	for _, c := range m[1] {
		if c < utf8.RuneSelf {
			name.WriteByte(c)
		} else {
			name.WriteRune(utf8.RuneError)
		}
	}
	return strings.ToLower(name.String())
}

// windowsQuotes has what SmartQuotes makes of the bytes from 0x80 to 0x9F: the
// name for HTML and the ASCII characters. Some bytes mean nothing.
var windowsQuotes = [32][2]string{
	{"euro", "EUR"}, {"", " "}, {"sbquo", ","}, {"fnof", "f"},
	{"bdquo", ",,"}, {"hellip", "..."}, {"dagger", "+"}, {"Dagger", "++"},
	{"circ", "^"}, {"permil", "%"}, {"Scaron", "S"}, {"lsaquo", "<"},
	{"OElig", "OE"}, {"", "?"}, {"#x17D", "Z"}, {"", "?"},
	{"", "?"}, {"lsquo", "'"}, {"rsquo", "'"}, {"ldquo", `"`},
	{"rdquo", `"`}, {"bull", "*"}, {"ndash", "-"}, {"mdash", "--"},
	{"tilde", "~"}, {"trade", "(TM)"}, {"scaron", "s"}, {"rsaquo", ">"},
	{"oelig", "oe"}, {"", "?"}, {"#x17E", "z"}, {"Yuml", "Y"},
}

func (q SmartQuotes) replace(page []byte, encoding string) []byte {
	if q == QuotesAsText || !slices.Contains([]string{"windows-1252", "iso-8859-1", "iso-8859-2"}, encoding) {
		return page
	}
	out := make([]byte, 0, len(page))
	for _, c := range page {
		if c < 0x80 || c > 0x9F {
			out = append(out, c)
			continue
		}
		name, ascii := windowsQuotes[c-0x80][0], windowsQuotes[c-0x80][1]
		switch {
		case q == QuotesAsASCII || name == "":
			out = append(out, ascii...)
		case q == QuotesAsXML:
			out = fmt.Appendf(out, "&#x%X;", windows1252[c-0x80])
		default:
			out = append(out, "&"+name+";"...)
		}
	}
	return out
}

// windows1252 are the characters from 0x80 to 0x9F in Windows-1252. Those that
// it does not have stand for themselves.
var windows1252 = [32]rune{
	0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178,
}

// CharacterReference returns the character for a reference such as "&#233;". As
// in browsers, the numbers from 0x80 to 0x9F mean those of Windows-1252. For a
// number that is no character it returns U+FFFD and true.
func CharacterReference(number int) (text string, replaced bool) {
	switch {
	case number <= 0 || number > utf8.MaxRune || !utf8.ValidRune(rune(number)):
		return string(utf8.RuneError), true
	case number >= 0x80 && number < 0xA0:
		return string(windows1252[number-0x80]), false
	}
	return string(rune(number)), false
}

// Detwingle repairs a page in UTF-8 into which some text in Windows-1252 was
// copied. It returns the page in UTF-8 only.
func Detwingle(page []byte) []byte {
	out := make([]byte, 0, len(page))
	for i := 0; i < len(page); {
		c := page[i]
		size := 1
		switch {
		case 0xC2 <= c && c <= 0xDF:
			size = 2
		case 0xE0 <= c && c <= 0xEF:
			size = 3
		case 0xF0 <= c && c <= 0xF4:
			size = 4
		case c >= 0xA0:
			out = utf8.AppendRune(out, rune(c))
			i++
			continue
		case c >= 0x80 && windows1252[c-0x80] != rune(c):
			out = utf8.AppendRune(out, windows1252[c-0x80])
			i++
			continue
		}
		size = min(size, len(page)-i)
		out = append(out, page[i:i+size]...)
		i += size
	}
	return out
}

// ErrUnknownEncoding is returned for encodings that this package cannot write.
var ErrUnknownEncoding = errors.New("soup: unknown encoding")
