// Package engine reads messy HTML the way browsers do. It is a rewrite of
// html5lib that follows the HTML standard.
//
// Input is UTF-8. Lone surrogates written as three bytes (WTF-8) pass through
// unchanged, so that text which Python can hold survives here too.
package engine

import (
	"iter"
	"maps"
	"strings"
	"unicode/utf8"
)

// State says what kind of content the tokenizer is reading. It starts as Data,
// and goes back to Data after every tag. Whoever builds the tree changes it
// after start tags such as <title> or <script>.
type State int

const (
	Data State = iota
	RCDATA
	RAWTEXT
	ScriptData
	PLAINTEXT
	CDATASection
)

var stateNames = [...]string{
	Data:         "Data state",
	RCDATA:       "RCDATA state",
	RAWTEXT:      "RAWTEXT state",
	ScriptData:   "Script data state",
	PLAINTEXT:    "PLAINTEXT state",
	CDATASection: "CDATA section state",
}

// String returns the name that the HTML standard gives to the state.
func (s State) String() string {
	if s < 0 || int(s) >= len(stateNames) {
		return "unknown state"
	}
	return stateNames[s]
}

// StateByName finds a state by the name that the HTML standard gives to it.
func StateByName(name string) (State, bool) {
	for i, n := range stateNames {
		if n == name {
			return State(i), true
		}
	}
	return Data, false
}

// TokenType is the kind of a Token.
type TokenType int

const (
	EOFToken TokenType = iota
	TextToken
	StartTagToken
	EndTagToken
	CommentToken
	DoctypeToken
)

// Attr is one attribute of a start tag or an element.
type Attr struct {
	// Name is the whole name, such as "xlink:href".
	Name, Value string
	// Namespace is empty, except for a few attributes of SVG and MathML
	// elements, such as xlink:href, xml:lang and xmlns.
	Namespace string
}

// Token is one piece of a page.
type Token struct {
	Type TokenType
	// Data is the text of a text or comment token, and the name of a tag or
	// doctype. Text in the Data and CDATASection states can contain U+0000,
	// which the tree builder has to deal with.
	Data string
	// Attrs are the attributes of a start tag in their original order. Only
	// the first of several attributes with the same name is kept.
	Attrs []Attr
	// SelfClosing says that a tag ends in "/>".
	SelfClosing bool

	// NoName says that a doctype has no name at all.
	NoName bool
	// PublicID and SystemID are nil if a doctype does not have them.
	PublicID, SystemID *string
	// ForceQuirks says that a doctype is broken.
	ForceQuirks bool

	// End is the offset just behind the token in the normalised input.
	End int
}

// Tokenizer cuts a page into tokens. It reads no further than the token it
// returns, so its fields may be changed between two calls of Next.
type Tokenizer struct {
	// State is the kind of content that comes next.
	State State
	// LastStartTag is the name of the last start tag. In the RCDATA, RAWTEXT
	// and ScriptData states only the matching end tag counts as a tag.
	LastStartTag string
	// AllowCDATA says that "<![CDATA[" starts a CDATA section, which is so
	// inside SVG and MathML. Elsewhere it starts a comment.
	AllowCDATA bool

	src string
	pos int
}

// NewTokenizer returns a tokenizer for a page.
func NewTokenizer(html string) *Tokenizer {
	return &Tokenizer{src: normalizeNewlines(html)}
}

// Input returns the page with normalised newlines, which Token.End refers to.
func (z *Tokenizer) Input() string { return z.src }

// Next returns the next token. Text can come in several tokens in a row. At
// the end of the page Next returns an EOFToken, however often it is called.
func (z *Tokenizer) Next() Token {
	for z.pos < len(z.src) {
		var t Token
		var ok bool
		switch z.State {
		case RCDATA, RAWTEXT, ScriptData:
			t, ok = z.rawText()
		case PLAINTEXT:
			t, ok = textToken(replaceNull(z.src[z.pos:])), true
			z.pos = len(z.src)
		case CDATASection:
			t, ok = z.cdataSection()
		default:
			t, ok = z.data()
		}
		if ok {
			t.End = z.pos
			return t
		}
	}
	return Token{Type: EOFToken, End: z.pos}
}

func textToken(s string) Token { return Token{Type: TextToken, Data: s} }

// data reads one token in the Data state. It returns false if what it read
// produces no token.
func (z *Tokenizer) data() (Token, bool) {
	switch z.src[z.pos] {
	case '&':
		return textToken(z.charRef(false)), true
	case '<':
		return z.markup()
	}
	start := z.pos
	if n := strings.IndexAny(z.src[start:], "&<"); n >= 0 {
		z.pos += n
	} else {
		z.pos = len(z.src)
	}
	return textToken(z.src[start:z.pos]), true
}

// markup reads what starts with "<" in the Data state.
func (z *Tokenizer) markup() (Token, bool) {
	rest := z.src[z.pos+1:]
	switch {
	case rest == "":
	case isLetter(rest[0]):
		z.pos++
		return z.tag(StartTagToken)
	case rest[0] == '?':
		z.pos++
		return z.bogusComment(), true
	case rest[0] == '/':
		switch {
		case rest == "/":
			z.pos = len(z.src)
			return textToken("</"), true
		case isLetter(rest[1]):
			z.pos += 2
			return z.tag(EndTagToken)
		case rest[1] == '>':
			z.pos += 3
			return Token{}, false
		}
		z.pos += 2
		return z.bogusComment(), true
	case rest[0] == '!':
		z.pos += 2
		rest = rest[1:]
		switch {
		case strings.HasPrefix(rest, "--"):
			z.pos += 2
			return z.comment(), true
		case hasPrefixFold(rest, "doctype"):
			z.pos += len("doctype")
			return z.doctype(), true
		case z.AllowCDATA && strings.HasPrefix(rest, "[CDATA["):
			z.pos += len("[CDATA[")
			z.State = CDATASection
			return Token{}, false
		}
		return z.bogusComment(), true
	}
	z.pos++
	return textToken("<"), true
}

// bogusComment reads everything up to the next ">" as a comment.
func (z *Tokenizer) bogusComment() Token {
	return Token{Type: CommentToken, Data: replaceNull(z.through('>'))}
}

// comment reads a comment from behind its "<!--".
func (z *Tokenizer) comment() Token {
	rest := z.src[z.pos:]
	for _, end := range []string{">", "->"} {
		if strings.HasPrefix(rest, end) {
			z.pos += len(end)
			return Token{Type: CommentToken}
		}
	}
	for i := 0; ; i++ {
		n := strings.Index(rest[i:], "--")
		if n < 0 {
			break
		}
		i += n
		for _, end := range []string{"-->", "--!>"} {
			if strings.HasPrefix(rest[i:], end) {
				z.pos += i + len(end)
				return Token{Type: CommentToken, Data: replaceNull(rest[:i])}
			}
		}
	}
	// The page ends inside the comment. The start of an end mark is not text.
	z.pos = len(z.src)
	for _, end := range []string{"--!", "--", "-"} {
		if s, ok := strings.CutSuffix(rest, end); ok {
			rest = s
			break
		}
	}
	return Token{Type: CommentToken, Data: replaceNull(rest)}
}

// cdataSection reads a CDATA section up to and including its "]]>".
func (z *Tokenizer) cdataSection() (Token, bool) {
	text, _, found := strings.Cut(z.src[z.pos:], "]]>")
	z.pos += len(text)
	if found {
		z.pos += len("]]>")
		z.State = Data
	}
	return textToken(text), text != ""
}

// tag reads a tag from its name on. A tag that the page ends in is dropped.
func (z *Tokenizer) tag(typ TokenType) (Token, bool) {
	z.State = Data
	start := z.pos
	for z.pos < len(z.src) && !isSpace(z.src[z.pos]) && z.src[z.pos] != '/' && z.src[z.pos] != '>' {
		z.pos++
	}
	t := Token{Type: typ, Data: cleanName(z.src[start:z.pos])}
	var seen map[string]bool // only used when there are many attributes
	for {
		z.skipSpace()
		if z.pos >= len(z.src) {
			return Token{}, false
		}
		switch z.src[z.pos] {
		case '>':
			z.pos++
			if typ == StartTagToken {
				z.LastStartTag = t.Data
			}
			return t, true
		case '/':
			z.pos++
			if z.pos < len(z.src) && z.src[z.pos] == '>' {
				t.SelfClosing = true
			}
			continue
		}
		a, ok := z.attribute()
		if !ok {
			return Token{}, false
		}
		if typ == EndTagToken {
			continue
		}
		if len(t.Attrs) < 16 {
			if !hasAttr(t.Attrs, a.Name) {
				t.Attrs = append(t.Attrs, a)
			}
			continue
		}
		if seen == nil {
			seen = make(map[string]bool)
			for _, b := range t.Attrs {
				seen[b.Name] = true
			}
		}
		if !seen[a.Name] {
			seen[a.Name] = true
			t.Attrs = append(t.Attrs, a)
		}
	}
}

func hasAttr(attrs []Attr, name string) bool {
	for _, a := range attrs {
		if a.Name == name {
			return true
		}
	}
	return false
}

// attribute reads a name and, if there is one, its value. It returns false if
// the page ends inside a quoted value.
func (z *Tokenizer) attribute() (Attr, bool) {
	start := z.pos
	z.pos++ // whatever it is, even "=", the first character is part of the name
	for z.pos < len(z.src) && !isSpace(z.src[z.pos]) && strings.IndexByte("/>=", z.src[z.pos]) < 0 {
		z.pos++
	}
	a := Attr{Name: cleanName(z.src[start:z.pos])}
	z.skipSpace()
	if z.pos >= len(z.src) || z.src[z.pos] != '=' {
		return a, true
	}
	z.pos++
	z.skipSpace()
	if z.pos >= len(z.src) || z.src[z.pos] == '>' {
		return a, true
	}
	quote := z.src[z.pos]
	if quote != '"' && quote != '\'' {
		a.Value = z.attributeValue(func(c byte) bool { return isSpace(c) || c == '>' })
		return a, true
	}
	z.pos++
	a.Value = z.attributeValue(func(c byte) bool { return c == quote })
	if z.pos >= len(z.src) {
		return a, false
	}
	z.pos++
	return a, true
}

// attributeValue reads up to the first character that ends the value.
func (z *Tokenizer) attributeValue(ends func(byte) bool) string {
	var b strings.Builder
	start := z.pos
	for z.pos < len(z.src) && !ends(z.src[z.pos]) {
		if z.src[z.pos] == '&' {
			b.WriteString(replaceNull(z.src[start:z.pos]))
			b.WriteString(z.charRef(true))
			start = z.pos
		} else {
			z.pos++
		}
	}
	last := replaceNull(z.src[start:z.pos])
	if b.Len() == 0 {
		return last
	}
	b.WriteString(last)
	return b.String()
}

// doctype reads a doctype from behind its "<!doctype".
func (z *Tokenizer) doctype() Token {
	t := Token{Type: DoctypeToken}
	// broken skips the rest of a doctype that makes no sense.
	broken := func() Token {
		t.ForceQuirks = true
		z.through('>')
		return t
	}
	// done reports whether the doctype ends here, properly or not.
	done := func() bool {
		z.skipSpace()
		if z.pos >= len(z.src) {
			t.ForceQuirks = true
			return true
		}
		if z.src[z.pos] == '>' {
			z.pos++
			return true
		}
		return false
	}

	if done() {
		t.NoName, t.ForceQuirks = true, true
		return t
	}
	start := z.pos
	for z.pos < len(z.src) && !isSpace(z.src[z.pos]) && z.src[z.pos] != '>' {
		z.pos++
	}
	t.Data = cleanName(z.src[start:z.pos])
	if done() {
		return t
	}

	rest := z.src[z.pos:]
	public := hasPrefixFold(rest, "public")
	if !public && !hasPrefixFold(rest, "system") {
		return broken()
	}
	z.pos += len("public")
	z.skipSpace()
	if public {
		id, closed := z.quoted()
		t.PublicID = id
		if !closed {
			return broken()
		}
		if done() {
			return t
		}
	}
	id, closed := z.quoted()
	t.SystemID = id
	if !closed {
		return broken()
	}
	if !done() {
		z.through('>') // what follows is ignored, and does no harm
	}
	return t
}

// quoted reads a quoted identifier of a doctype. It returns nil if there is
// none, and false if there is none or if it is cut off by ">" or the end of
// the page.
func (z *Tokenizer) quoted() (*string, bool) {
	if z.pos >= len(z.src) || z.src[z.pos] != '"' && z.src[z.pos] != '\'' {
		return nil, false
	}
	quote := z.src[z.pos]
	z.pos++
	start := z.pos
	for z.pos < len(z.src) && z.src[z.pos] != quote && z.src[z.pos] != '>' {
		z.pos++
	}
	id := replaceNull(z.src[start:z.pos])
	if z.pos >= len(z.src) || z.src[z.pos] == '>' {
		return &id, false
	}
	z.pos++
	return &id, true
}

// rawText reads one token in the RCDATA, RAWTEXT and ScriptData states: either
// the end tag that closes the element, or text.
func (z *Tokenizer) rawText() (Token, bool) {
	if z.atClosingTag(z.pos) {
		z.pos += len("</")
		return z.tag(EndTagToken)
	}
	start := z.pos
	if z.State == ScriptData {
		z.pos = z.scriptEnd()
		return textToken(replaceNull(z.src[start:z.pos])), true
	}
	if z.State == RCDATA && z.src[z.pos] == '&' {
		return textToken(z.charRef(false)), true
	}
	for z.pos < len(z.src) {
		c := z.src[z.pos]
		if c == '<' && z.atClosingTag(z.pos) || c == '&' && z.State == RCDATA {
			break
		}
		z.pos++
	}
	return textToken(replaceNull(z.src[start:z.pos])), true
}

// atClosingTag reports whether the end tag for LastStartTag starts at i.
func (z *Tokenizer) atClosingTag(i int) bool {
	if !strings.HasPrefix(z.src[i:], "</") {
		return false
	}
	name, ended := z.word(i + 2)
	return ended && name != "" && lowerASCII(name) == z.LastStartTag
}

// word returns the letters at i, and whether they are followed by something
// that can end the name of a tag.
func (z *Tokenizer) word(i int) (string, bool) {
	end := i
	for end < len(z.src) && isLetter(z.src[end]) {
		end++
	}
	return z.src[i:end], end < len(z.src) && (isSpace(z.src[end]) || z.src[end] == '/' || z.src[end] == '>')
}

// scriptEnd returns where the text of a script ends. That is at its end tag,
// but inside "<!-- -->" a nested <script> needs an end tag of its own.
func (z *Tokenizer) scriptEnd() int {
	const (
		plain   = iota
		escaped // behind "<!--"
		nested  // behind "<!-- <script"
	)
	mode, dashes := plain, 0
	for i := z.pos; i < len(z.src); {
		c := z.src[i]
		if c == '<' && mode != nested && z.atClosingTag(i) {
			return i
		}
		switch {
		case mode == plain:
			if c == '<' && strings.HasPrefix(z.src[i:], "<!--") {
				mode, dashes = escaped, 2
				i += len("<!--")
				continue
			}
		case c == '-':
			dashes++
			i++
			continue
		case c == '>' && dashes >= 2:
			mode = plain
		case c == '<':
			name, next := i+1, nested
			if mode == nested {
				name, next = i+2, escaped
				if !strings.HasPrefix(z.src[i:], "</") {
					break
				}
			}
			word, ended := z.word(name)
			if ended && lowerASCII(word) == "script" {
				mode = next
				i = name + len(word) // the character behind it is skipped below
			}
		}
		dashes = 0
		i++
	}
	return len(z.src)
}

// charRef reads a character reference such as "&amp;" or "&#38;" and returns
// the text it stands for. If it is not one, charRef only reads the "&".
func (z *Tokenizer) charRef(inAttribute bool) string {
	z.pos++
	rest := z.src[z.pos:]
	if strings.HasPrefix(rest, "#") {
		if r, n := numericRef(rest); n > 0 {
			z.pos += n
			return string(r)
		}
		return "&"
	}
	n := 0
	for n < len(rest) && n < maxEntityName && isAlnum(rest[n]) {
		n++
	}
	if n < len(rest) && rest[n] == ';' {
		n++
	}
	for ; n > 0; n-- {
		text, ok := entities[rest[:n]]
		if !ok {
			continue
		}
		// Links such as "?a=1&copy=2" are full of these.
		if inAttribute && rest[n-1] != ';' && n < len(rest) && (rest[n] == '=' || isAlnum(rest[n])) {
			return "&"
		}
		z.pos += n
		return text
	}
	return "&"
}

// numericRef reads "#38;" or "#x26;" and returns the character and the length
// of what it read, which is 0 if there is no number.
func numericRef(s string) (rune, int) {
	i, base := 1, 10
	if i < len(s) && (s[i] == 'x' || s[i] == 'X') {
		i, base = 2, 16
	}
	start, n := i, 0
	for ; i < len(s); i++ {
		d := digit(s[i])
		if d >= base {
			break
		}
		if n <= utf8.MaxRune { // more digits cannot make it valid again
			n = n*base + d
		}
	}
	if i == start {
		return 0, 0
	}
	if i < len(s) && s[i] == ';' {
		i++
	}
	switch {
	case n == 0 || n > utf8.MaxRune || 0xD800 <= n && n <= 0xDFFF:
		return utf8.RuneError, i
	case 0x80 <= n && n <= 0x9F:
		return windows1252[n-0x80], i
	}
	return rune(n), i
}

// digit returns the value of a hexadecimal digit, or 16 if c is not one.
func digit(c byte) int {
	switch {
	case '0' <= c && c <= '9':
		return int(c - '0')
	case 'a' <= c && c <= 'f':
		return int(c-'a') + 10
	case 'A' <= c && c <= 'F':
		return int(c-'A') + 10
	}
	return 16
}

// windows1252 is what the numbers 0x80 to 0x9F stand for in old pages.
var windows1252 = [32]rune{
	0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178,
}

// through reads up to and including the next end, or to the end of the page,
// and returns what is before end.
func (z *Tokenizer) through(end byte) string {
	s, _, found := strings.Cut(z.src[z.pos:], string(end))
	z.pos += len(s)
	if found {
		z.pos++
	}
	return s
}

func (z *Tokenizer) skipSpace() {
	for z.pos < len(z.src) && isSpace(z.src[z.pos]) {
		z.pos++
	}
}

func normalizeNewlines(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// replaceNull replaces U+0000 with the replacement character.
func replaceNull(s string) string { return strings.ReplaceAll(s, "\x00", "\uFFFD") }

func cleanName(s string) string { return replaceNull(lowerASCII(s)) }

// lowerASCII only changes A to Z, unlike strings.ToLower.
func lowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if 'A' <= s[i] && s[i] <= 'Z' {
			b := []byte(s)
			for ; i < len(b); i++ {
				if 'A' <= b[i] && b[i] <= 'Z' {
					b[i] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// hasPrefixFold reports whether s starts with prefix, which is in lower case.
func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && lowerASCII(s[:len(prefix)]) == prefix
}

func isSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\f' }

func isLetter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

func isAlnum(c byte) bool { return isLetter(c) || '0' <= c && c <= '9' }

// Entity returns the characters that a name such as "eacute;" stands for in
// "&eacute;". Only some old names are also known without the ";".
func Entity(name string) (string, bool) {
	s, ok := entities[name]
	return s, ok
}

// Entities iterates over all names that Entity knows, and what they stand for.
func Entities() iter.Seq2[string, string] { return maps.All(entities) }
