package css

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

type languageTest struct {
	c        *compound
	language string
}

// The parts of a language have up to 8 letters or digits. In a selector they can
// also be "*".
var (
	languageRange = regexp.MustCompile(`^(?:[a-zA-Z]{1,8}|\*)(?:-(?:[a-zA-Z0-9]{1,8}|\*))*$`)
	languageTag   = regexp.MustCompile(`^[a-zA-Z]{1,8}(?:-[a-zA-Z0-9]{1,8})*$`)
)

func (m *Matcher[N]) matchLanguage(n N, c *compound) bool {
	language := m.language(n)
	test := languageTest{c, language}
	matches, ok := m.languageTests[test]
	if !ok {
		matches = language == "" || languageTag.MatchString(language)
		for _, ranges := range c.langs {
			matches = matches && slices.ContainsFunc(ranges, func(r string) bool { return speaks(language, r) })
		}
		m.languageTests[test] = matches
	}
	return matches
}

// speaks reports whether a language such as "en-GB" is in a range such as "en" or
// "*-GB". Only the empty range fits an unknown language.
func speaks(language, wanted string) bool {
	if language == "" || wanted == "" {
		return language == wanted
	}
	if !languageRange.MatchString(wanted) {
		return false
	}
	ranges := strings.Split(lower(wanted), "-")
	parts := strings.Split(lower(language), "-")
	if ranges[0] != "*" && ranges[0] != parts[0] {
		return false
	}
	parts = parts[1:]
	for _, r := range ranges[1:] {
		if r == "*" {
			continue
		}
		// Parts can be left out, but not those behind a single letter.
		for {
			if len(parts) == 0 {
				return false
			}
			part := parts[0]
			parts = parts[1:]
			if part == r {
				break
			}
			if len(part) == 1 {
				return false
			}
		}
	}
	return true
}

// language returns the language that n is in, or nothing if it is unknown.
func (m *Matcher[N]) language(n N) string {
	return climb(m.languages, n, func(n N) (N, string, bool) {
		if language, ok := m.ownLanguage(n); ok {
			return n, language, true
		}
		p := m.parent(n)
		if p == m.none {
			return n, m.pageLanguage(n), true
		}
		return p, "", false
	})
}

func (m *Matcher[N]) ownLanguage(n N) (language string, ok bool) {
	namespace := m.namespace(n)
	hasLang := namespace == xhtmlNamespace || namespace == svgNamespace
	same := func(name string) bool { return name == "lang" || !m.xml && lower(name) == "lang" }
	for i := range m.tree.Attributes(n) {
		name, local, namespace := m.tree.AttributeName(n, i)
		if namespace == xmlNamespace && m.hasNamespaces() && same(local) {
			return m.tree.AttributeValue(n, i), true
		}
		if hasLang && namespace == "" && same(name) {
			language, ok = m.tree.AttributeValue(n, i), true
		}
	}
	return language, ok
}

// pageLanguage returns the language that a <meta> tag names. The argument is the
// outermost tag.
func (m *Matcher[N]) pageLanguage(top N) string {
	if m.xml && !(m.tree.Namespace(top) == xhtmlNamespace && m.tree.Name(top) == "html") {
		return ""
	}
	found := false
	for _, name := range []string{"html", "head"} {
		for c := m.firstTag(top); c != m.none; c = m.nextTag(c) {
			if m.htmlName(c) == name {
				top, found = c, true
				break
			}
		}
	}
	if !found {
		return ""
	}
	// The last one that names a language counts.
	for c := m.tree.LastChild(top); c != m.none; c = m.tree.PreviousSibling(c) {
		if !m.isTag(c) || m.htmlName(c) != "meta" {
			continue
		}
		names, content := false, ""
		for i := range m.tree.Attributes(c) {
			name, _, _ := m.tree.AttributeName(c, i)
			switch lower(name) {
			case "http-equiv":
				names = names || lower(m.tree.AttributeValue(c, i)) == "content-language"
			case "content":
				content = m.tree.AttributeValue(c, i)
			}
		}
		if words := strings.FieldsFunc(content, isSpace); names && len(words) > 0 && !strings.Contains(content, ",") {
			return words[0]
		}
	}
	return ""
}

func (m *Matcher[N]) matchDirection(n N, wanted flags) bool {
	if !m.html || wanted == isLTR|isRTL {
		return false
	}
	return m.direction(n) == wanted
}

// direction returns isLTR or isRTL.
func (m *Matcher[N]) direction(n N) flags {
	return climb(m.directions, n, func(n N) (N, flags, bool) {
		if m.isHTML(n) {
			if d := m.ownDirection(n); d != 0 {
				return n, d, true
			}
		}
		p := m.parent(n)
		if p == m.none {
			return n, isLTR, true
		}
		return p, 0, false
	})
}

// ownDirection returns the direction that a tag of HTML sets, or 0.
func (m *Matcher[N]) ownDirection(n N) flags {
	dir := m.keyword(n, "dir")
	switch dir {
	case "ltr":
		return isLTR
	case "rtl":
		return isRTL
	}
	auto := dir == "auto"
	switch m.name(n) {
	case "input":
		kind := m.keyword(n, "type")
		if kind == "tel" && !auto {
			return isLTR
		}
		if auto && !is(kind, "date", "month", "week", "time", "datetime-local", "number", "range", "color",
			"checkbox", "radio", "file", "image") {
			value, _ := m.attribute(n, "value")
			return cmp.Or(textDirection(value), isLTR)
		}
	case "textarea":
		if auto {
			return cmp.Or(textDirection(strings.Join(m.ownText(n), "")), isLTR)
		}
	case "bdi":
		auto = true
	}
	if auto {
		return cmp.Or(m.contentDirection(n), isLTR)
	}
	return 0
}

// contentDirection returns the direction of the first text in n that has one.
func (m *Matcher[N]) contentDirection(n N) flags {
	if m.isTemplate(n) {
		return 0
	}
	var d flags
	stop := false
	m.walk(n, &stop, func(n N) bool {
		switch m.tree.Kind(n) {
		case Tag:
			return !m.isHTML(n) || !is(m.name(n), "bdi", "script", "style", "textarea") &&
				!is(m.keyword(n, "dir"), "ltr", "rtl", "auto")
		case Text:
			d = textDirection(m.tree.Text(n))
			stop = d != 0
		}
		return false
	}, nil)
	return d
}

// textDirection returns the direction of the first character that has one.
func textDirection(s string) flags {
	for len(s) > 0 {
		r, size := wtf8.DecodeRune(s)
		s = s[size:]
		i, ok := slices.BinarySearch(bidiStarts, r)
		if !ok {
			i--
		}
		switch bidiDirections[i] {
		case 'L':
			return isLTR
		case 'R':
			return isRTL
		}
	}
	return 0
}
