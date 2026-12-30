package soup

import (
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/krmayankk/beautifulsoup-go/engine"
	"github.com/krmayankk/beautifulsoup-go/internal/charset"
)

// The functions here replace characters by references such as "&amp;". They can
// be used as Formatter.Escape.

// EscapeXML replaces only what has a meaning in HTML and XML: "&", "<" and ">".
func EscapeXML(s string) string { return xmlEscaper.Replace(s) }

var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// EscapeXMLKeepReferences does the same, but leaves an "&" alone if it starts
// something that looks like a reference.
func EscapeXMLKeepReferences(s string) string {
	var b strings.Builder
	done := 0
	for _, m := range reference.FindAllStringIndex(s, -1) {
		if strings.HasPrefix(s[m[0]:], "&#X") {
			continue // the original knows only the small x here
		}
		b.WriteString(EscapeXML(s[done:m[0]]))
		b.WriteString(s[m[0]:m[1]])
		done = m[1]
	}
	return b.String() + EscapeXML(s[done:])
}

// EscapeHTML replaces every character that has a name in HTML, such as "é" by
// "&eacute;". Other ASCII characters than "&", "<" and ">" stay as they are.
func EscapeHTML(s string) string { return replaceNamed(s, true) }

// EscapeHTML5 does the same, but leaves an "&" alone where HTML5 allows that. So
// it replaces only those that seem to start a reference.
func EscapeHTML5(s string) string {
	return replaceNamed(escapeReferences(s, func(string) bool { return true }), false)
}

// EscapeHTML5Keep does the same as EscapeHTML5, but leaves references with a
// known name as they are, such as "&eacute;".
func EscapeHTML5Keep(s string) string {
	return replaceNamed(escapeReferences(s, func(name string) bool {
		_, known := engine.Entity(name + ";")
		return !known
	}), false)
}

// reference finds what looks like a reference.
var reference = regexp.MustCompile(`&(#\p{Nd}+|#[xX][0-9a-fA-F]+|[\pL\pN_]+);`)

// escapeReferences replaces the "&" of references for which wanted returns true.
func escapeReferences(s string, wanted func(name string) bool) string {
	if !strings.Contains(s, "&") {
		return s
	}
	return reference.ReplaceAllStringFunc(s, func(r string) string {
		if wanted(r[1 : len(r)-1]) {
			return "&amp;" + r[1:]
		}
		return r
	})
}

// QuoteAttr puts double quotes around the value of an attribute, or single ones
// if there are double quotes in it. If there are both, the double ones in the
// value become "&quot;".
func QuoteAttr(value string) string {
	if !strings.Contains(value, `"`) {
		return `"` + value + `"`
	}
	if !strings.Contains(value, "'") {
		return "'" + value + "'"
	}
	return `"` + strings.ReplaceAll(value, `"`, "&quot;") + `"`
}

// characterNames has the names of characters, and of pairs such as U+2267
// U+0338, where the second character changes the meaning of the first. The names
// end in ";".
type characterNames struct {
	single map[rune]string
	pairs  map[[2]rune]string
}

var names = sync.OnceValue(func() characterNames {
	n := characterNames{make(map[rune]string), make(map[[2]rune]string)}
	for name, text := range engine.Entities() {
		name = strings.TrimSuffix(name, ";") + ";"
		first, size := utf8.DecodeRuneInString(text)
		if size == len(text) {
			if first >= utf8.RuneSelf || first == '<' || first == '>' {
				// Of several names, the original takes the last one.
				n.single[first] = max(n.single[first], name)
			}
		} else if second, _ := utf8.DecodeRuneInString(text[size:]); first >= utf8.RuneSelf || second >= utf8.RuneSelf {
			pair := [2]rune{first, second}
			n.pairs[pair] = max(n.pairs[pair], name)
		}
	}
	// But the names that HTML 4 already had are better known.
	for _, name := range charset.OldEntities() {
		text, _ := engine.Entity(name + ";")
		r, _ := utf8.DecodeRuneInString(text)
		if _, ok := n.single[r]; ok {
			n.single[r] = name + ";"
		}
	}
	return n
})

// replaceNamed replaces the characters that have a name, and "&" if ampersand
// is true.
func replaceNamed(s string, ampersand bool) string {
	var b strings.Builder
	done := 0 // so much of s is in b
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		// Most of the text is ASCII, which has a name only in pairs.
		next := byte(0)
		if i+size < len(s) {
			next = s[i+size]
		}
		if r < utf8.RuneSelf && r != '<' && r != '>' && r != '&' && next < utf8.RuneSelf {
			i++
			continue
		}
		name := ""
		if r == '&' {
			if ampersand {
				name = "amp;"
			}
		} else {
			second, secondSize := utf8.DecodeRuneInString(s[i+size:])
			if pair, ok := names().pairs[[2]rune{r, second}]; ok {
				name = pair
				size += secondSize
			} else {
				name = names().single[r]
			}
		}
		if name != "" {
			b.WriteString(s[done:i])
			b.WriteString("&" + name)
			done = i + size
		}
		i += size
	}
	if done == 0 {
		return s
	}
	b.WriteString(s[done:])
	return b.String()
}
