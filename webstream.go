package soup

import (
	"bytes"
	"strings"

	"github.com/krmayankk/beautifulsoup-go/engine"
	"github.com/krmayankk/beautifulsoup-go/internal/charset"
)

// webStream finds out the encoding of a page as html5lib does, which follows the
// rules for browsers. It has the names of the Encoding standard. In them
// iso-8859-1 is windows-1252, for example.
type webStream struct {
	page  []byte
	name  string
	codec *charset.Encoding
	// certain says that a <meta> in the page does not change the encoding.
	certain bool
}

func newWebStream(page []byte, known string) *webStream {
	s := &webStream{page: page}
	start := 0
	for _, m := range []struct{ mark, encoding string }{
		{"\xEF\xBB\xBF", "utf-8"},
		{"\xFF\xFE\x00\x00", ""}, // UTF-32, which browsers do not know
		{"\x00\x00\xFE\xFF", ""},
		{"\xFF\xFE", "utf-16le"},
		{"\xFE\xFF", "utf-16be"},
	} {
		if bytes.HasPrefix(page, []byte(m.mark)) {
			start = len(m.mark)
			s.certain = s.set(m.encoding)
			break
		}
	}
	if s.certain {
		s.page = page[start:]
		return s
	}
	if s.certain = s.set(known); s.certain {
		return s
	}
	near := page[start:min(start+1024, len(page))]
	if !s.set(notWide(scanForEncoding(near))) {
		s.set("windows-1252")
	}
	return s
}

func (s *webStream) set(label string) bool {
	name, codec, err := charset.LookupWeb(label)
	if err != nil {
		return false
	}
	s.name, s.codec = name, codec
	return true
}

func (s *webStream) text() string {
	text, _ := s.codec.Decode(s.page, charset.Stream)
	return text
}

// change is called for every <meta> in the page. It reports whether the page has
// to be read again, because it is in another encoding than it seemed.
func (s *webStream) change(meta *engine.Node) bool {
	if s.certain {
		return false
	}
	label, ok := meta.Attr("charset")
	if !ok {
		content, _ := meta.Attr("content")
		if equiv, _ := meta.Attr("http-equiv"); lower(equiv) != "content-type" {
			return false
		}
		label = encodingInContent(asciiLower(content))
	}
	name, _, err := charset.LookupWeb(label)
	if err != nil || strings.HasPrefix(name, "utf-16") {
		return false
	}
	s.certain = true
	if name == s.name {
		return false
	}
	return s.set(name)
}

// notWide returns UTF-8 instead of UTF-16. A page that can be read so far cannot
// be in UTF-16, whatever it says.
func notWide(label string) string {
	if name, _, err := charset.LookupWeb(label); err == nil && strings.HasPrefix(name, "utf-16") {
		return "utf-8"
	}
	return label
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

// metaScanner looks for a <meta> that names the encoding, without reading the
// page properly. It is a rewrite of html5lib's EncodingParser.
type metaScanner struct {
	s   string // in small letters
	pos int
}

// scanForEncoding returns the encoding, or an empty string.
func scanForEncoding(page []byte) string {
	m := metaScanner{s: asciiLower(string(page))}
	if !strings.Contains(m.s, "<meta") {
		return ""
	}
	for m.jump("<", 0) {
		rest := m.s[m.pos:]
		ok := true
		switch {
		case strings.HasPrefix(rest, "<!--"):
			m.pos += 4
			ok = m.jump("-->", 2)
		case strings.HasPrefix(rest, "<meta"):
			m.pos += 5
			var encoding string
			if encoding, ok = m.meta(); encoding != "" {
				return encoding
			}
		case strings.HasPrefix(rest, "</"):
			// The original skips a character here, so for "</p>" it does not
			// see a name.
			m.pos += 3
			if m.letter() {
				ok = m.tag()
			} else {
				m.pos--
				ok = m.jump(">", 0)
			}
		case strings.HasPrefix(rest, "<!"), strings.HasPrefix(rest, "<?"):
			m.pos += 2
			ok = m.jump(">", 0)
		default:
			m.pos++
			if m.letter() {
				ok = m.tag()
			}
		}
		if !ok {
			break
		}
		m.pos++
	}
	return ""
}

func (m *metaScanner) ended() bool { return m.pos >= len(m.s) }

func (m *metaScanner) letter() bool { return !m.ended() && isLetter(m.s[m.pos]) }

// jump goes to the next text, and then some characters further. It reports
// whether there is one.
func (m *metaScanner) jump(text string, further int) bool {
	if m.ended() {
		return false
	}
	i := strings.Index(m.s[m.pos:], text)
	if i < 0 {
		return false
	}
	m.pos += i + further
	return true
}

const webSpace = " \t\n\f\r"

// skip goes to the next character that is not one of these.
func (m *metaScanner) skip(chars string) {
	for !m.ended() && strings.IndexByte(chars, m.s[m.pos]) >= 0 {
		m.pos++
	}
}

// tag reads a start or end tag. The methods from here on return false for ok if
// the text ends too early.
func (m *metaScanner) tag() (ok bool) {
	i := strings.IndexAny(m.s[m.pos:], webSpace+"<>")
	if i < 0 {
		return false
	}
	m.pos += i
	if m.s[m.pos] == '<' {
		m.pos--
		return true
	}
	for {
		_, _, more, ok := m.attribute()
		if !ok || !more {
			return ok
		}
	}
}

// meta reads the attributes of a <meta>.
func (m *metaScanner) meta() (encoding string, ok bool) {
	if m.ended() {
		return "", false
	}
	if strings.IndexByte(webSpace, m.s[m.pos]) < 0 {
		return "", true
	}
	isType, pending := false, ""
	known := func(label string) bool {
		_, _, err := charset.LookupWeb(label)
		return err == nil
	}
	for {
		name, value, more, ok := m.attribute()
		if !ok || !more {
			return "", ok
		}
		switch name {
		case "http-equiv":
			if isType = value == "content-type"; isType && pending != "" {
				return pending, true
			}
		case "charset":
			if known(value) {
				return value, true
			}
		case "content":
			if label := encodingInContent(value); known(label) {
				if isType {
					return label, true
				}
				pending = label
			}
		}
	}
}

// attribute reads the next attribute. If more is false there is none.
func (m *metaScanner) attribute() (name, value string, more, ok bool) {
	if m.skip(webSpace + "/"); m.ended() {
		return "", "", false, false
	}
	if m.s[m.pos] == '>' {
		return "", "", false, true
	}
	start := m.pos
	for {
		c := m.s[m.pos]
		if c == '/' || c == '>' {
			return m.s[start:m.pos], "", true, true
		}
		if c == '=' && m.pos > start || strings.IndexByte(webSpace, c) >= 0 {
			break
		}
		if m.pos++; m.ended() {
			return "", "", false, false
		}
	}
	name = m.s[start:m.pos]
	if m.skip(webSpace); m.ended() {
		return "", "", false, false
	}
	if m.s[m.pos] != '=' {
		m.pos--
		return name, "", true, true
	}
	m.pos++
	if m.skip(webSpace); m.ended() {
		return "", "", false, false
	}
	switch c := m.s[m.pos]; c {
	case '>':
		return name, "", true, true
	case '"', '\'':
		start = m.pos + 1
		m.pos++
		if !m.jump(string(c), 1) || m.ended() {
			return "", "", false, false
		}
		return name, m.s[start : m.pos-1], true, true
	}
	start = m.pos
	i := strings.IndexAny(m.s[start:], webSpace+"<>")
	if i < 0 {
		return "", "", false, false
	}
	m.pos += i
	return name, m.s[start:m.pos], true, true
}

// encodingInContent returns the encoding from a value such as "text/html;
// charset=latin1". The value is in small letters.
func encodingInContent(value string) string {
	_, rest, ok := strings.Cut(value, "charset")
	rest, equals := strings.CutPrefix(strings.TrimLeft(rest, webSpace), "=")
	rest = strings.TrimLeft(rest, webSpace)
	if !ok || !equals || rest == "" {
		return ""
	}
	if rest[0] == '"' || rest[0] == '\'' {
		label, _, ok := strings.Cut(rest[1:], rest[:1])
		if !ok {
			return ""
		}
		return label
	}
	if i := strings.IndexAny(rest, webSpace); i >= 0 {
		return rest[:i]
	}
	return rest
}
