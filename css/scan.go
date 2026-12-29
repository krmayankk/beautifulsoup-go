package css

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// The functions here read one part of a selector. They get the selector and the
// position where the part has to start, and return the position after it, or -1
// if there is no such part. They look at bytes: every character outside of ASCII
// can be in a name, so its bytes need no closer look.

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func startsName(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_' || c >= utf8.RuneSelf
}

func inName(c byte) bool { return startsName(c) || isDigit(c) || c == '-' }

func at(s string, i int, c byte) bool { return i < len(s) && s[i] == c }

// newline reads one line break, which can be "\r\n".
func newline(s string, i int) int {
	switch {
	case i >= len(s):
		return -1
	case s[i] == '\r' && at(s, i+1, '\n'):
		return i + 2
	case s[i] == '\n' || s[i] == '\r' || s[i] == '\f':
		return i + 1
	}
	return -1
}

// space reads one white space character.
func space(s string, i int) int {
	if at(s, i, ' ') || at(s, i, '\t') {
		return i + 1
	}
	return newline(s, i)
}

func comment(s string, i int) int {
	if !strings.HasPrefix(s[i:], "/*") {
		return -1
	}
	end := strings.Index(s[i+2:], "*/")
	if end < 0 {
		return -1
	}
	return i + 2 + end + 2
}

// skip reads any amount of white space and comments, also none.
func skip(s string, i int) int {
	for {
		next := space(s, i)
		if next < 0 {
			next = comment(s, i)
		}
		if next < 0 {
			return i
		}
		i = next
	}
}

// escaped reads a backslash and what belongs to it. In a quoted string that can
// be a line break. In a name it can be nothing, but only at the end.
func escaped(s string, i int, quoted bool) int {
	if !at(s, i, '\\') {
		return -1
	}
	i++
	if i == len(s) {
		if quoted {
			return -1
		}
		return i
	}
	if end := newline(s, i); end >= 0 {
		if quoted {
			return end
		}
		return -1
	}
	if !isHex(s[i]) {
		return i + 1
	}
	for start := i; i < len(s) && i < start+6 && isHex(s[i]); {
		i++
	}
	if end := space(s, i); end >= 0 {
		return end
	}
	return i
}

func identifier(s string, i int) int {
	if strings.HasPrefix(s[i:], "--") {
		i += 2
	} else {
		if at(s, i, '-') {
			i++
		}
		if i < len(s) && startsName(s[i]) {
			i++
		} else if i = escaped(s, i, false); i < 0 {
			return -1
		}
	}
	for i < len(s) {
		if inName(s[i]) {
			i++
			continue
		}
		end := escaped(s, i, false)
		if end < 0 {
			break
		}
		i = end
	}
	return i
}

// value reads a quoted string or an identifier.
func value(s string, i int) int {
	if !at(s, i, '"') && !at(s, i, '\'') {
		return identifier(s, i)
	}
	quote := s[i]
	i++
	for i < len(s) {
		switch s[i] {
		case quote:
			return i + 1
		case '\n', '\r', '\f':
			return -1
		case '\\':
			if i = escaped(s, i, true); i < 0 {
				return -1
			}
		default:
			i++
		}
	}
	return -1
}

// unescape returns what an identifier or a quoted string stands for.
func unescape(s string) string {
	quoted := s != "" && (s[0] == '"' || s[0] == '\'')
	if quoted {
		s = s[1 : len(s)-1]
	}
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			i++
			continue
		}
		end := escaped(s, i, quoted)
		switch {
		case i+1 == len(s):
			b.WriteRune(utf8.RuneError)
			end = len(s)
		case isHex(s[i+1]):
			n, _ := strconv.ParseUint(strings.TrimRight(s[i+1:end], " \t\r\n\f"), 16, 32) // at most 6 digits
			if n == 0 {
				n = utf8.RuneError
			}
			b.WriteRune(rune(n)) // writes U+FFFD for what is no character
		case newline(s, i+1) >= 0: // the string goes on in the next line
		default:
			b.WriteByte(s[i+1])
		}
		i = end
	}
	return b.String()
}

// normalize returns the name of a pseudo-class as it is compared.
func normalize(name string) string {
	return lower(unescape(strings.ReplaceAll(name, "\x00", "\uFFFD")))
}

// lower makes the letters of ASCII small, and no others.
func lower(s string) string {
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

// isCustomName reports whether a name after a colon starts with two dashes, as
// those of custom pseudo-classes do.
func isCustomName(name string) bool { return strings.HasPrefix(unescape(name), "--") }

type tokenKind int

const (
	consumedToken tokenKind = iota // means nothing
	closeToken                     // the ")" of a pseudo-class
	containsToken
	nthChildToken
	nthTypeToken
	langToken
	dirToken
	customToken
	pseudoToken
	pseudoElementToken
	ampToken
	atRuleToken
	idToken
	classToken
	tagToken
	attributeToken
	combineToken
)

// token is a part of a selector. Names and values in it have no escapes left.
type token struct {
	kind       tokenKind
	start, end int

	name   string // of a pseudo-class with its colon, or of something else
	prefix string // of a tag or an attribute
	// prefixed says that a tag has a prefix, which can be empty.
	prefixed bool
	open     bool     // a pseudo-class is followed by "("
	values   []string // of :lang, :dir and those for text
	op       string   // of an attribute, such as "^="
	flag     byte     // i or s, for an attribute
	nth      nthParts
	of       bool // an :nth-child goes on with "of"
	relation byte // a combinator, or 0 for white space
}

// nthParts are the parts of "-2n + 1". The signs are in the numbers.
type nthParts struct {
	a, b string // empty for 0
}

// next reads the token at i. It returns nil if there is nothing that makes sense.
func next(s string, i int) *token {
	if end := skip(s, i); at(s, end, ')') {
		return &token{kind: closeToken, start: i, end: end + 1}
	}
	t := &token{start: i}
	named := func(kind tokenKind) *token {
		if t.end = identifier(s, i+1); t.end < 0 {
			return nil
		}
		t.kind, t.name = kind, unescape(s[i+1:t.end])
		return t
	}
	switch s[i] {
	case ':':
		return nextPseudo(s, i)
	case '&':
		t.kind, t.end = ampToken, i+1
		return t
	case '@':
		return named(atRuleToken)
	case '#':
		return named(idToken)
	case '.':
		return named(classToken)
	case '[':
		return nextAttribute(s, i)
	}
	if t := nextTag(s, i); t != nil {
		return t
	}
	return nextCombinator(s, i)
}

// prefix reads a namespace prefix with its "|". The prefix can be missing or "*".
func prefix(s string, i int) int {
	if at(s, i, '*') {
		i++
	} else if end := identifier(s, i); end >= 0 {
		i = end
	}
	if at(s, i, '|') {
		return i + 1
	}
	return -1
}

func nextTag(s string, i int) *token {
	t := &token{kind: tagToken, start: i}
	if end := prefix(s, i); end >= 0 {
		t.prefix, t.prefixed = unescape(s[i:end-1]), true
		i = end
	}
	if at(s, i, '*') {
		t.end = i + 1
	} else if t.end = identifier(s, i); t.end < 0 {
		return nil
	}
	t.name = unescape(s[i:t.end])
	return t
}

func nextAttribute(s string, i int) *token {
	t := &token{kind: attributeToken, start: i}
	i = skip(s, i+1)
	if end := prefix(s, i); end >= 0 && !at(s, end, '=') {
		t.prefix = unescape(s[i : end-1])
		i = end
	}
	end := identifier(s, i)
	if end < 0 {
		return nil
	}
	t.name = unescape(s[i:end])
	i = skip(s, end)
	if op := i; i < len(s) && s[i] != ']' {
		if strings.IndexByte("!~^|*$", s[i]) >= 0 {
			i++
		}
		if !at(s, i, '=') {
			return nil
		}
		i++
		t.op = s[op:i]
		i = skip(s, i)
		if end = value(s, i); end < 0 {
			return nil
		}
		t.values = []string{unescape(s[i:end])}
		i = skip(s, end)
		if i < len(s) && strings.IndexByte("isIS", s[i]) >= 0 {
			t.flag = lower(s[i : i+1])[0]
			i = skip(s, i+1)
		}
	}
	if !at(s, i, ']') {
		return nil
	}
	t.end = i + 1
	return t
}

func nextCombinator(s string, i int) *token {
	t := &token{kind: combineToken, start: i}
	for end := i; end >= 0; end = comment(s, i) {
		i = end
	}
	// Only comments do not separate two parts of a selector.
	spaced := space(s, i) >= 0
	i = skip(s, i)
	if i < len(s) && strings.IndexByte(",+>~", s[i]) >= 0 {
		t.relation = s[i]
		i = skip(s, i+1)
	}
	t.end = i
	switch {
	case t.end == t.start:
		return nil
	case t.start == 0 || t.end == len(s):
		if t.relation != 0 {
			return nil // there is nothing to combine
		}
		t.kind = consumedToken
	case t.relation == 0 && !spaced:
		t.kind = consumedToken
	}
	return t
}

func nextPseudo(s string, i int) *token {
	end := identifier(s, i+1)
	if end < 0 {
		// Perhaps it is a pseudo-element, such as "::before".
		if at(s, i+1, ':') {
			if end = identifier(s, i+2); end >= 0 {
				return &token{kind: pseudoElementToken, start: i, end: end}
			}
		}
		return nil
	}
	t := &token{kind: pseudoToken, start: i, end: end, name: normalize(s[i:end])}
	custom := isCustomName(s[i+1 : end])
	if at(s, end, '(') {
		t.open = true
		t.end = skip(s, end+1)
		special := *t
		if special.arguments(s) {
			return &special
		}
	}
	if custom {
		t.kind, t.open, t.end = customToken, false, end
	}
	return t
}

// arguments reads what is in the parentheses of some pseudo-classes, and the ")".
// It reports whether that was possible.
func (t *token) arguments(s string) bool {
	i := t.end
	switch t.name {
	case ":contains", ":-soup-contains", ":-soup-contains-own", ":lang":
		t.kind = containsToken
		if t.name == ":lang" {
			t.kind = langToken
		}
		for {
			end := value(s, i)
			if end < 0 {
				return false
			}
			t.values = append(t.values, unescape(s[i:end]))
			i = skip(s, end)
			if !at(s, i, ',') {
				break
			}
			i = skip(s, i+1)
		}
	case ":dir":
		t.kind = dirToken
		end := identifier(s, i)
		if end < 0 {
			return false
		}
		t.values = []string{unescape(s[i:end])}
		i = skip(s, end)
	case ":nth-child", ":nth-last-child", ":nth-of-type", ":nth-last-of-type":
		t.kind = nthChildToken
		if strings.HasSuffix(t.name, "of-type") {
			t.kind = nthTypeToken
		}
		var end int
		if t.nth, end = scanNth(s, i); end < 0 {
			return false
		}
		i = skip(s, end)
		if t.kind == nthChildToken && i > end && len(s) >= i+2 && lower(s[i:i+2]) == "of" &&
			(len(s) == i+2 || !inName(s[i+2]) && s[i+2] != '\\') {
			t.of = true
			t.end = skip(s, i+2)
			return true
		}
	default:
		return false
	}
	t.end = i + 1
	return at(s, i, ')')
}

// scanNth reads something like "2n+1", "-n + 3", "4" or "odd".
func scanNth(s string, i int) (parts nthParts, end int) {
	for word, parts := range map[string]nthParts{"even": {"2", ""}, "odd": {"2", "1"}} {
		if len(s) >= i+len(word) && lower(s[i:i+len(word)]) == word {
			return parts, i + len(word)
		}
	}
	number := func() string {
		start := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		return s[start:i]
	}
	sign := func() string {
		if at(s, i, '-') || at(s, i, '+') {
			i++
			if s[i-1] == '-' {
				return "-"
			}
		}
		return ""
	}
	minus := sign()
	digits := number()
	if !at(s, i, 'n') && !at(s, i, 'N') {
		if digits == "" {
			return parts, -1
		}
		return nthParts{b: minus + digits}, i
	}
	i++
	if digits == "" {
		digits = "1"
	}
	parts.a = minus + digits
	end = i
	if i = skip(s, i); at(s, i, '-') || at(s, i, '+') {
		minus = sign()
		i = skip(s, i)
		if digits = number(); digits != "" {
			parts.b = minus + digits
			end = i
		}
	}
	return parts, end
}
