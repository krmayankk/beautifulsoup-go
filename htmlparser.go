package soup

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/krmayankk/beautifulsoup-go/engine"
)

// simpleParser is a rewrite of Python's html/parser.py, from Python 3.13, with
// the option convert_charrefs turned off, as Beautiful Soup uses it. It must
// have the same oddities. The names of the methods follow the original.
type simpleParser struct {
	simpleBuilder
	raw string
	// cdata is "script" or "style" inside of such a tag, or else empty.
	cdata string
	// line and column are the place of position at.
	line, column, at int
}

// htmlParser is the parser HTMLParser.
type htmlParser struct{}

func (htmlParser) Name() string { return string(HTMLParser) }

func (htmlParser) Features() []string { return []string{"html.parser", "html", "strict"} }

func (htmlParser) Prepare(page Page, o *Options) []Attempt {
	if page.Bytes == nil {
		return []Attempt{{Page: page}}
	}
	d := DecodePage(page.Bytes, DecodeOptions{
		Known:   nonEmpty(o.Encoding),
		User:    nonEmpty(o.DeclaredEncoding),
		Exclude: o.ExcludeEncodings,
		HTML:    true,
	})
	if d.Encoding == "" {
		return nil
	}
	return []Attempt{{
		Page: Page{Text: d.Text},
		Info: PageInfo{Encoding: d.Encoding, DeclaredEncoding: d.Declared, Replaced: d.Replaced},
	}}
}

func nonEmpty(name string) []string {
	if name == "" {
		return nil
	}
	return []string{name}
}

func (htmlParser) Build(a Attempt, doc *Node, o *Options) error {
	p := simpleParser{raw: a.Page.Text, line: 1}
	p.simpleBuilder = simpleBuilder{doc: doc, options: o, stack: []*Node{doc}, open: make(map[string]int), only: o.ParseOnly}
	// The first round stops where the end of the page could be the middle of
	// something. The second round knows that nothing follows.
	i := p.goAhead(0, false)
	p.goAhead(i, true)
	p.endData(TextNode)
	return nil
}

// goAhead reads from position i on, and returns how far it came.
func (p *simpleParser) goAhead(i int, end bool) int {
	raw := p.raw
	n := len(raw)
loop:
	for i < n {
		j := n
		if p.cdata != "" {
			if j = p.findCDATAEnd(i); j < 0 {
				break
			}
		} else if k := strings.IndexAny(raw[i:], "&<"); k >= 0 {
			j = i + k
		}
		if i < j {
			p.handleData(raw[i:j])
		}
		if i = j; i == n {
			break
		}
		rest := raw[i:]
		switch {
		case rest[0] == '<':
			k := p.parseMarkup(i, end)
			if k < 0 {
				if !end {
					break loop
				}
				p.handleUnfinished(rest)
				k = n
			}
			i = k
		case strings.HasPrefix(rest, "&#"):
			if name, k := matchCharRef(rest); k > 0 {
				p.handleCharRef(name)
				i += k
				continue
			}
			if strings.Contains(rest, ";") {
				p.handleData("&#")
				i += 2
			}
			break loop
		default: // '&'
			if name, k := matchEntityRef(rest); k > 0 {
				p.handleEntityRef(name)
				i += k
				continue
			}
			switch {
			case len(rest) > 1 && isLetter(rest[1]):
				if end && len(rest) == 2 {
					i++ // the original loses the "&" here
				}
				break loop
			case len(rest) > 1:
				p.handleData("&")
				i++
			default:
				break loop
			}
		}
	}
	if end && i < n {
		p.handleData(raw[i:])
		i = n
	}
	return i
}

// findCDATAEnd returns the position of the next end tag for p.cdata, or -1.
func (p *simpleParser) findCDATAEnd(i int) int {
	for {
		k := strings.Index(p.raw[i:], "</")
		if k < 0 {
			return -1
		}
		i += k
		if j := skipSpace(p.raw, i+2); len(p.raw)-j > len(p.cdata) && strings.EqualFold(p.raw[j:j+len(p.cdata)], p.cdata) {
			if j = skipSpace(p.raw, j+len(p.cdata)); j < len(p.raw) && p.raw[j] == '>' {
				return i
			}
		}
		i += 2
	}
}

// parseMarkup reads what starts with the "<" at i. It returns the end, or -1 if
// it is not finished.
func (p *simpleParser) parseMarkup(i int, end bool) int {
	rest := p.raw[i:]
	switch {
	case len(rest) > 1 && isLetter(rest[1]):
		return p.parseStartTag(i)
	case strings.HasPrefix(rest, "</"):
		return p.parseEndTag(i)
	case strings.HasPrefix(rest, "<!--"):
		start, stop := findClose(rest, 4, "--")
		if stop < 0 {
			return -1
		}
		p.handleString(CommentNode, rest[4:start])
		return i + stop
	case strings.HasPrefix(rest, "<?"):
		k := strings.IndexByte(rest, '>')
		if k < 0 {
			return -1
		}
		p.handleString(ProcessingInstructionNode, rest[2:k])
		return i + k + 1
	case strings.HasPrefix(rest, "<![CDATA["):
		start, stop := findClose(rest, 3, "]", "]")
		if stop < 0 {
			return -1
		}
		p.handleString(CDataNode, rest[len("<![CDATA["):start])
		return i + stop
	case strings.HasPrefix(rest, "<!"):
		k := strings.IndexByte(rest, '>')
		if k < 0 {
			return -1
		}
		p.handleDeclaration(rest[2:k])
		return i + k + 1
	case len(rest) > 1 || end:
		p.handleData("<")
		return i + 1
	}
	return -1
}

// handleUnfinished deals with markup that the end of the page has cut off.
func (p *simpleParser) handleUnfinished(rest string) {
	switch {
	case isLetter(rest[1]):
	case rest == "</":
		p.handleData("</")
	case strings.HasPrefix(rest, "</"):
		if !isLetter(rest[2]) {
			p.handleString(CommentNode, rest[2:])
		}
	case strings.HasPrefix(rest, "<!--"):
		text := rest[4:]
		for _, suffix := range []string{"--!", "--", "-"} {
			if s, ok := strings.CutSuffix(text, suffix); ok {
				text = s
				break
			}
		}
		p.handleString(CommentNode, text)
	case strings.HasPrefix(rest, "<![CDATA["):
		p.handleString(CDataNode, rest[len("<![CDATA["):])
	case strings.HasPrefix(rest, "<!"):
		p.handleDeclaration(rest[2:])
	default: // "<?"
		p.handleString(ProcessingInstructionNode, rest[2:])
	}
}

// handleDeclaration gets what is between "<!" and ">".
func (p *simpleParser) handleDeclaration(text string) {
	const doctype = "doctype"
	if len(text) < len(doctype) || !strings.EqualFold(text[:len(doctype)], doctype) {
		p.handleString(CommentNode, text)
		return
	}
	// The character after the word is dropped, whatever it is.
	text = text[len(doctype):]
	size := min(1, len(text))
	for size < len(text) && text[size]&0xC0 == 0x80 {
		size++
	}
	p.handleString(DoctypeNode, text[size:])
}

func (p *simpleParser) parseStartTag(i int) int {
	raw := p.raw
	// Find the end first. It is not where the attributes end if there is
	// something in the tag that makes no sense.
	nameEnd := tagNameEnd(raw, i+1)
	end := nameEnd
	for end < len(raw) && (raw[end] == '/' || spaceAt(raw, end) > 0) {
		end = skipSpace(raw, end)
		for end < len(raw) && raw[end] == '/' {
			end++
		}
	}
	for {
		a, ok := matchAttr(raw, end)
		if !ok {
			break
		}
		end = a.end
	}
	end = skipSpace(raw, end)
	switch {
	case end == len(raw):
		return -1
	case raw[end] == '>':
		end++
	case raw[end] == '/': // "/>", because matchAttr takes every other "/"
		end += 2
	case raw[end] == '=' || isLetter(raw[end]):
		return -1
	}

	name := lower(raw[i+1 : nameEnd])
	var attrs Attributes
	k := skipTagSpace(raw, nameEnd)
	for k < end {
		a, ok := matchAttr(raw, k)
		if !ok {
			break
		}
		key, value := lower(a.name), unescapeAttr(a.value)
		if p.options.OnDuplicate != nil && attrs.Get(key) != nil {
			p.options.OnDuplicate(&attrs, key, value)
		} else {
			attrs.Set(key, value)
		}
		k = a.end
	}
	closing := ""
	if k < end {
		closing = strip(raw[k:end])
	}
	if closing != ">" && closing != "/>" {
		p.handleData(raw[i:end])
		return end
	}
	line, column := p.position(i)
	if p.options.NoLineNumbers {
		line, column = 0, 0
	}
	tag := p.startTag(name, attrs, line, column)
	if !p.hasRoot {
		p.hasRoot = true
		if name != "html" && strings.HasPrefix(lower(p.instruction), "xml ") {
			p.options.warn(XMLParsedAsHTML, xmlMessage)
		}
	}
	if closing == "/>" {
		p.endTag(name)
		return end
	}
	if tag != nil && tag.void {
		p.endTag(name)
		p.alreadyClosed = append(p.alreadyClosed, name)
	}
	if name == "script" || name == "style" {
		p.cdata = name
	}
	return end
}

func (p *simpleParser) parseEndTag(i int) int {
	raw := p.raw
	k := strings.IndexByte(raw[i:], '>')
	if k < 0 {
		return -1
	}
	end := i + k + 1

	// A clean end tag is only a name with white space around it.
	start := skipSpace(raw, i+2)
	stop := start
	for isAlnum(raw[stop]) || strings.IndexByte("-.:_", raw[stop]) >= 0 {
		stop++
	}
	if isLetter(raw[start]) && skipSpace(raw, stop) == end-1 {
		name := lower(raw[start:stop])
		if p.cdata != "" && name != p.cdata {
			p.handleData(raw[i:end])
			return end
		}
		p.handleEndTag(name)
		p.cdata = ""
		return end
	}
	if p.cdata != "" {
		p.handleData(raw[i:end])
		return end
	}
	if !isLetter(raw[i+2]) {
		if raw[i+2] != '>' {
			p.handleString(CommentNode, raw[i+2:end-1])
		}
		return end
	}
	stop = tagNameEnd(raw, i+2)
	p.handleEndTag(lower(raw[i+2 : stop]))
	return stop + strings.IndexByte(raw[stop:], '>') + 1
}

// position returns the line and column of a place that is not in front of the
// one that was asked for last.
func (p *simpleParser) position(i int) (line, column int) {
	text := p.raw[p.at:i]
	if k := strings.LastIndexByte(text, '\n'); k >= 0 {
		p.line += strings.Count(text, "\n")
		p.column = 0
		text = text[k+1:]
	}
	p.column += utf8.RuneCountInString(text)
	p.at = i
	return p.line, p.column
}

// The original uses regular expressions for what follows. Some of them need
// features that the ones of Go do not have.

// tagNameEnd returns the end of the tag name that starts at i.
func tagNameEnd(s string, i int) int {
	if k := strings.IndexAny(s[i:], "\t\n\r\f />\x00"); k >= 0 {
		return i + k
	}
	return len(s)
}

// spaceAt returns the size of the white space character at i, or 0.
func spaceAt(s string, i int) int {
	if r, size := utf8.DecodeRuneInString(s[i:]); isSpace(r) {
		return size
	}
	return 0
}

func skipSpace(s string, i int) int {
	for i < len(s) {
		size := spaceAt(s, i)
		if size == 0 {
			break
		}
		i += size
	}
	return i
}

// skipTagSpace skips white space, and every "/" that has no ">" behind it.
func skipTagSpace(s string, i int) int {
	for {
		i = skipSpace(s, i)
		if i == len(s) || s[i] != '/' || strings.HasPrefix(s[i:], "/>") {
			return i
		}
		i++
	}
}

// findClose looks for the parts, followed by ">", with any white space in
// between. It returns where that starts and ends, or -1 twice.
func findClose(s string, i int, parts ...string) (start, end int) {
	for {
		k := strings.Index(s[i:], parts[0])
		if k < 0 {
			return -1, -1
		}
		i += k
		j, ok := i+len(parts[0]), true
		for _, part := range append(parts[1:len(parts):len(parts)], ">") {
			j = skipSpace(s, j)
			if ok = strings.HasPrefix(s[j:], part); !ok {
				break
			}
			j += len(part)
		}
		if ok {
			return i, j
		}
		i++
	}
}

type attrMatch struct {
	name, value string
	end         int // after the white space that follows
}

// matchAttr reads the attribute that starts at i. In front of it there has to
// be white space, a quote or a "/".
func matchAttr(s string, i int) (attrMatch, bool) {
	if i == len(s) || s[i] == '/' || s[i] == '>' || spaceAt(s, i) > 0 {
		return attrMatch{}, false
	}
	if before, _ := utf8.DecodeLastRuneInString(s[:i]); before != '\'' && before != '"' && before != '/' && !isSpace(before) {
		return attrMatch{}, false
	}
	// The first character can be a "=".
	_, size := utf8.DecodeRuneInString(s[i:])
	end := runEnd(s, i+size, "/=>")
	a := attrMatch{name: s[i:end], end: end}

	equals := skipSpace(s, end)
	after := equals
	for after < len(s) && s[after] == '=' {
		after++
	}
	if after > equals {
		start := skipSpace(s, after)
		if start == len(s) || s[start] != '"' && s[start] != '\'' {
			a.end = runEnd(s, start, ">")
			a.value = s[start:a.end]
		} else if k := strings.IndexByte(s[start+1:], s[start]); k >= 0 {
			a.value = s[start+1 : start+1+k]
			a.end = start + k + 2
		} else if start > after {
			// Without a closing quote, the value is the nothing in front of
			// the last white space.
			a.end = start
		} else if after-equals > 1 {
			// Or a "=" is part of the value.
			a.end = runEnd(s, after-1, ">")
			a.value = s[after-1 : a.end]
		}
	}
	a.end = skipTagSpace(s, a.end)
	return a, true
}

// runEnd returns the position of the next white space or stop character.
func runEnd(s string, i int, stops string) int {
	k := strings.IndexFunc(s[i:], func(r rune) bool { return isSpace(r) || strings.ContainsRune(stops, r) })
	if k < 0 {
		return len(s)
	}
	return i + k
}

// matchCharRef reads a reference such as "&#65;" or "&#x41;" at the start of s.
// It returns "65" or "x41" and the end, or 0. There has to be another character
// behind the number.
func matchCharRef(s string) (name string, end int) {
	i := 2
	isDigit := func(c byte) bool { return '0' <= c && c <= '9' }
	if len(s) > 2 && (s[2] == 'x' || s[2] == 'X') {
		i, isDigit = 3, isHex
	}
	first := i
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	if i == first || i == len(s) || isHex(s[i]) {
		return "", 0
	}
	return s[2:i], endOfRef(s, i)
}

// matchEntityRef does the same for a reference such as "&eacute;".
func matchEntityRef(s string) (name string, end int) {
	if len(s) < 2 || !isLetter(s[1]) {
		return "", 0
	}
	i := 2
	for i < len(s) && (isAlnum(s[i]) || s[i] == '-' || s[i] == '.') {
		i++
	}
	if i == len(s) {
		// The character behind the name can also be a "-" or "." at the end.
		if i = strings.LastIndexAny(s, "-."); i < 0 {
			return "", 0
		}
	}
	return s[1:i], endOfRef(s, i)
}

func endOfRef(s string, i int) int {
	if i < len(s) && s[i] == ';' {
		return i + 1
	}
	return i
}

// unescapeAttr replaces the references in the value of an attribute.
func unescapeAttr(s string) string {
	var b strings.Builder
	for {
		k := strings.IndexByte(s, '&')
		if k < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:k])
		s = s[k:]
		end, text := attrRef(s)
		b.WriteString(text)
		s = s[end:]
	}
}

// attrRef reads the reference that could be at the start of s. It returns its
// length and its text.
func attrRef(s string) (int, string) {
	i := 1
	if strings.HasPrefix(s, "&#") {
		base, isDigit := 10, func(c byte) bool { return '0' <= c && c <= '9' }
		i = 2
		if len(s) > 2 && (s[2] == 'x' || s[2] == 'X') {
			i, base, isDigit = 3, 16, isHex
		}
		first := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		if i == first {
			return 1, "&"
		}
		return endOfRef(s, i), attrCharacter(parseNumber(s[first:i], base))
	}
	if len(s) < 2 || !isLetter(s[1]) {
		return 1, "&"
	}
	for i < len(s) && isAlnum(s[i]) {
		i++
	}
	if i < len(s) && s[i] == '=' {
		return i, s[:i]
	}
	end := endOfRef(s, i)
	if text, ok := engine.Entity(s[1:end]); ok {
		return end, text
	}
	return end, s[:end]
}

// parseNumber returns a number that is too big as one that is no character.
func parseNumber(digits string, base int) rune {
	n, err := strconv.ParseInt(digits, base, 32)
	if err != nil {
		return unicode.MaxRune + 1
	}
	return rune(n)
}

// attrCharacter does it as Python does for attributes. It drops control
// characters and others that should not be in a page.
func attrCharacter(n rune) string {
	switch {
	case n >= 0x80 && n < 0xA0, n > unicode.MaxRune:
	case n > 0 && n < 0x20 && !strings.ContainsRune("\t\n\f\r", n), n == 0x7F,
		n >= 0xFDD0 && n <= 0xFDEF, n&0xFFFE == 0xFFFE:
		return ""
	}
	text, _ := CharacterReference(int(n))
	return text
}

func isLetter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

func isAlnum(c byte) bool { return isLetter(c) || '0' <= c && c <= '9' }

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// lower does the same as Python's str.lower. Unlike strings.ToLower it keeps
// bytes that are not UTF-8.
func lower(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == utf8.RuneError:
			_, size := utf8.DecodeRuneInString(s[i:])
			b.WriteString(s[i : i+size])
		case r == 'İ':
			b.WriteString("i\u0307")
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// simpleBuilder makes a tree from what simpleParser finds. It is the part of
// Beautiful Soup that works for html.parser.
type simpleBuilder struct {
	doc     *Node
	options *Options
	stack   []*Node        // the open tags, starting with the document
	open    map[string]int // how many of them have a name
	only    Filter

	// keepSpace is the number of open tags in which white space matters, and
	// containers holds the open tags that have a type of string of their own.
	keepSpace  int
	containers []NodeType

	// data collects a string that can come in pieces. Beautiful Soup makes a
	// difference between no piece and an empty one.
	data    strings.Builder
	hasData bool

	// alreadyClosed holds the names of tags such as <br> that were closed at
	// once. An end tag for them is ignored.
	alreadyClosed []string

	// instruction is the first processing instruction, if it is in front of the
	// first tag. It can show that the page is XML.
	instruction string
	hasRoot     bool
}

func (b *simpleBuilder) handleData(s string) {
	b.data.WriteString(s)
	b.hasData = true
}

func (b *simpleBuilder) handleCharRef(name string) {
	text, replaced, rest := dereference(name)
	if replaced {
		b.doc.info.Replaced = true
	}
	b.handleData(text + rest)
}

// dereference returns the character for a reference such as "233" or "xe9",
// and what is behind the number. It also says whether the character is only a
// U+FFFD because the number is wrong.
func dereference(name string) (text string, replaced bool, rest string) {
	base, isDigit := 10, func(c byte) bool { return '0' <= c && c <= '9' }
	if name != "" && (name[0] == 'x' || name[0] == 'X') {
		name, base, isDigit = name[1:], 16, isHex
	}
	end := 0
	for end < len(name) && isDigit(name[end]) {
		end++
	}
	if end == 0 {
		return "", false, name
	}
	text, replaced = CharacterReference(int(parseNumber(name[:end], base)))
	return text, replaced, name[end:]
}

func (b *simpleBuilder) handleEntityRef(name string) {
	text, ok := engine.Entity(name + ";")
	if !ok {
		text = "&" + name
	}
	b.handleData(text)
}

// handleString adds a string that is not text.
func (b *simpleBuilder) handleString(typ NodeType, s string) {
	if typ == ProcessingInstructionNode && !b.hasRoot && b.instruction == "" {
		b.instruction = s
	}
	b.endData(TextNode)
	b.handleData(s)
	b.endData(typ)
}

// endData adds the collected string to the tree.
func (b *simpleBuilder) endData(typ NodeType) {
	if !b.hasData {
		return
	}
	s := b.data.String()
	b.data.Reset()
	b.hasData = false
	if b.keepSpace == 0 && strings.Trim(s, " \n\t\f\r") == "" {
		if strings.Contains(s, "\n") {
			s = "\n"
		} else {
			s = " " // even if it was empty
		}
	}
	if len(b.stack) == 1 && b.only != nil && !b.only.AllowString(s) {
		return
	}
	if typ == TextNode && len(b.containers) > 0 {
		typ = b.containers[len(b.containers)-1]
	}
	b.add(NewString(typ, s))
}

// add puts a node into the innermost open tag.
func (b *simpleBuilder) add(n *Node) {
	b.stack[len(b.stack)-1].link(n, nil)
	b.doc.linked = false
}

// startTag opens a tag. It returns nil if the filter does not allow it.
func (b *simpleBuilder) startTag(name string, attrs Attributes, line, column int) *Node {
	b.endData(TextNode)
	if len(b.stack) == 1 && b.only != nil && !b.only.AllowTag("", name, &attrs) {
		return nil
	}
	conf := b.doc.conf
	n := conf.newTag(name, attrs)
	n.Line, n.Column = line, column
	b.add(n)
	b.stack = append(b.stack, n)
	b.open[name]++
	if conf.keepSpace[name] {
		b.keepSpace++
	}
	if t, ok := conf.containers[name]; ok {
		b.containers = append(b.containers, t)
	}
	return n
}

// handleEndTag is called for the end tags of the page.
func (b *simpleBuilder) handleEndTag(name string) {
	for i, closed := range b.alreadyClosed {
		if closed == name {
			b.alreadyClosed = append(b.alreadyClosed[:i], b.alreadyClosed[i+1:]...)
			return
		}
	}
	b.endTag(name)
}

// endTag closes the innermost open tag with a name and everything in it.
func (b *simpleBuilder) endTag(name string) {
	b.endData(TextNode)
	for b.open[name] > 0 {
		last := len(b.stack) - 1
		n := b.stack[last]
		b.stack = b.stack[:last]
		b.open[n.Name]--
		if b.doc.conf.keepSpace[n.Name] {
			b.keepSpace--
		}
		if _, ok := b.doc.conf.containers[n.Name]; ok {
			b.containers = b.containers[:len(b.containers)-1]
		}
		if n.Name == name {
			return
		}
	}
}
