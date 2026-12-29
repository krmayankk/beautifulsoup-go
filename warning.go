package soup

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Warning says that something looks like a mistake. The page is read anyway.
type Warning struct {
	Kind    WarningKind
	Message string
}

func (w Warning) String() string { return w.Message }

// WarningKind is the reason for a Warning.
type WarningKind int

const (
	// GuessedParser: Options.Parser does not name a parser.
	GuessedParser WarningKind = iota
	// LooksLikeAddress: the page seems to be the address of a page, or the name
	// of a file.
	LooksLikeAddress
	// XMLParsedAsHTML: the page seems to be XML.
	XMLParsedAsHTML
	// NothingAllowed: Options.ParseOnly does not allow anything.
	NothingAllowed
	// UselessOption: an option has no effect here.
	UselessOption
)

const xmlMessage = "the page looks like XML, but it is read as HTML"

func (o *Options) warn(kind WarningKind, message string) {
	if o.Warn != nil {
		o.Warn(Warning{kind, message})
	}
}

func (p *Page) size() int { return len(p.Text) + len(p.Bytes) }

// start returns at least the first n characters.
func (p *Page) start(n int) []byte {
	if p.Bytes != nil {
		return p.Bytes[:min(n, len(p.Bytes))]
	}
	end := 0
	for i := range p.Text {
		if n == 0 {
			break
		}
		n--
		_, size := utf8.DecodeRuneInString(p.Text[i:])
		end = i + size
	}
	return []byte(p.Text[:end])
}

// warnIfAddress warns about a page that is only a web address or the name of a
// file. Beginners often think that this would load the page.
func (p *Page) warnIfAddress(o *Options) {
	const longest = 256
	text := string(p.start(longest))
	if len(text) < p.size() || strings.ContainsAny(text, "<\n") {
		return
	}
	switch {
	case (strings.HasPrefix(text, "http:") || strings.HasPrefix(text, "https:")) && !strings.Contains(text, " "):
		o.warn(LooksLikeAddress, "the page looks more like a URL than like HTML")
	case looksLikeFile(text):
		o.warn(LooksLikeAddress, "the page looks more like a filename than like HTML")
	}
}

func looksLikeFile(text string) bool {
	if !slices.ContainsFunc([]string{".html", ".htm", ".xml", ".xhtml", ".txt"}, func(end string) bool {
		return len(text) >= len(end) && strings.EqualFold(text[len(text)-len(end):], end)
	}) {
		return false
	}
	if strings.ContainsAny(text, "?*#&;>$|") || strings.Contains(text, "//") || strings.Contains(text, "  ") {
		return false
	}
	// A colon is only all right behind the letter of a drive.
	colon := strings.LastIndexByte(text, ':')
	return colon == -1 || colon == 1 && text[0] != ':'
}

var htmlTag = regexp.MustCompile(`(?i)<[^ +]html`)

// looksLikeXML reports whether the page starts as XML and has no <html> near the
// start, as XHTML has.
func (p *Page) looksLikeXML() bool {
	start := p.start(500)
	return bytes.HasPrefix(start, []byte("<?xml")) && !htmlTag.Match(start)
}
