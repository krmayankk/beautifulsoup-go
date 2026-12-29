package css

import (
	"iter"
	"slices"
	"strings"
)

// Matcher uses a Selector on one page. It remembers what it finds out, so that
// even large pages take little time. So the page must not change as long as the
// Matcher is used, except with Options.NoCache. A Matcher is for one goroutine.
type Matcher[N comparable] struct {
	tree       Tree[N]
	selector   *Selector
	namespaces map[string]string
	none       N // stands for no node

	start N // what the search is about
	scope N // what :scope matches
	root  N

	xml        bool
	html       bool // also for XHTML
	namespaced bool

	caches[N]
}

type caches[N comparable] struct {
	// These are about the relation of a compound to others. For ">" the first is
	// only about the tag itself.
	ancestors   map[pair[N]]bool // whether the tag matches or has an ancestor that does
	descendants map[pair[N]]bool // the same with a descendant
	siblings    map[pair[N]]int  // for a parent, the place of the outermost child that matches, or -1
	places      map[N]int        // of a node among its siblings
	nth         map[*nthTest]map[N]int

	tops           map[N]N
	languages      map[N]string
	languageTests  map[languageTest]bool
	directions     map[N]flags
	editable       map[N]bool
	forms          map[N]*formInfo[N]
	selects        map[N]N
	options        map[N]map[N]bool
	disabledOption map[disabledStep[N]]bool

	spans  map[N]span
	missed bool // a tag was not in spans before
}

type pair[N comparable] struct {
	c *compound
	n N
}

// NewMatcher prepares a search. It starts at a tag or a document.
func NewMatcher[N comparable](s *Selector, tree Tree[N], start N) *Matcher[N] {
	m := &Matcher[N]{tree: tree, selector: s, namespaces: s.namespaces, start: start}
	m.forget()
	top := start
	for {
		p := tree.Parent(top)
		if p == m.none || m.isDocument(p) {
			break
		}
		top = p
	}
	m.root = top
	if m.isDocument(top) {
		m.root = m.tagFrom(tree.FirstChild(top))
	}
	m.scope = start
	if start == top {
		m.scope = m.root
	}
	m.xml = tree.IsXML(top)
	m.html = !m.xml
	if m.root != m.none {
		namespace := tree.Namespace(m.root)
		m.namespaced = namespace != ""
		m.html = m.html || namespace == xhtmlNamespace
	}
	return m
}

func (m *Matcher[N]) forget() {
	m.caches = caches[N]{
		ancestors:      make(map[pair[N]]bool),
		descendants:    make(map[pair[N]]bool),
		siblings:       make(map[pair[N]]int),
		places:         make(map[N]int),
		nth:            make(map[*nthTest]map[N]int),
		tops:           make(map[N]N),
		languages:      make(map[N]string),
		languageTests:  make(map[languageTest]bool),
		directions:     make(map[N]flags),
		editable:       make(map[N]bool),
		forms:          make(map[N]*formInfo[N]),
		selects:        make(map[N]N),
		options:        make(map[N]map[N]bool),
		disabledOption: make(map[disabledStep[N]]bool),
		spans:          make(map[N]span),
	}
}

// All iterates over the tags inside of the start that match, in the order of the
// page. If the start is a <template>, that is how to reach its contents.
func (m *Matcher[N]) All() iter.Seq[N] {
	return func(yield func(N) bool) {
		stop := false
		m.walk(m.start, &stop, func(n N) bool {
			if m.Match(n) {
				stop = !yield(n)
			}
			return true
		}, nil)
	}
}

// Match reports whether a tag matches.
func (m *Matcher[N]) Match(n N) bool {
	if !m.isTag(n) {
		return false
	}
	if m.selector.noCache {
		m.forget()
	}
	return m.matchList(n, m.selector.list)
}

// Filter returns the children of the start that match.
func (m *Matcher[N]) Filter() []N {
	var found []N
	for c := m.tree.FirstChild(m.start); c != m.none; c = m.tree.NextSibling(c) {
		if m.Match(c) {
			found = append(found, c)
		}
	}
	return found
}

// Closest returns the start if it matches, or else the closest tag around it that
// does.
func (m *Matcher[N]) Closest() N {
	for n := m.start; n != m.none; n = m.parent(n) {
		if m.Match(n) {
			return n
		}
	}
	return m.none
}

func (m *Matcher[N]) matchList(n N, list *selectorList) bool {
	namespaces := m.namespaces
	if list.html {
		if !m.html {
			return false
		}
		m.namespaces = builtInNamespaces
	}
	matches := slices.ContainsFunc(list.parts, func(c *compound) bool { return m.match(n, c) })
	m.namespaces = namespaces
	return matches != list.not
}

// match checks a compound and everything that it is related to. Tests that are
// cheap come first.
func (m *Matcher[N]) match(n N, c *compound) bool {
	if c.never || c.tag != nil && !m.matchTag(n, c.tag) {
		return false
	}
	f := c.flags
	if f&isScope != 0 && n != m.scope || f&isRoot != 0 && !m.isRoot(n) {
		return false
	}
	for _, id := range c.ids {
		if value, _ := m.attribute(n, "id"); value != id {
			return false
		}
	}
	if len(c.classes) > 0 && !m.matchClasses(n, c.classes) {
		return false
	}
	for i := range c.attributes {
		if !m.matchAttribute(n, &c.attributes[i]) {
			return false
		}
	}
	switch {
	case f&isPlaceholderShown != 0 && !m.isPlaceholderShown(n),
		f&(isInRange|isOutOfRange) != 0 && !m.matchRange(n, f&isInRange != 0),
		f&isEmpty != 0 && !m.isEmpty(n),
		f&isDefined != 0 && !m.isDefined(n):
		return false
	}
	for _, nth := range c.nth {
		if position := m.position(n, nth); position == 0 || !nth.matches(position) {
			return false
		}
	}
	if len(c.langs) > 0 && !m.matchLanguage(n, c) || f&isEditable != 0 && !m.isEditable(n) {
		return false
	}
	for _, list := range c.lists {
		if !m.matchList(n, list) {
			return false
		}
	}
	if c.relation != nil && !m.matchRelation(n, c.relation) {
		return false
	}
	switch {
	case f&isDefaultButton != 0 && !m.isDefaultButton(n),
		f&isIndeterminate != 0 && !m.isIndeterminate(n),
		f&isChecked != 0 && !m.isChecked(n),
		f&isDisabledOption != 0 && !m.isDisabledOption(n),
		f&(isLTR|isRTL) != 0 && !m.matchDirection(n, f&(isLTR|isRTL)):
		return false
	}
	for _, contains := range c.contains {
		if !m.matchText(n, contains) {
			return false
		}
	}
	return true
}

// ignoresCase reports whether capital letters do not matter in the names of a
// tag and its attributes. That is only so in HTML, but not in SVG that is in it.
func (m *Matcher[N]) ignoresCase(n N) bool {
	return !m.xml && (!m.namespaced || m.tree.Namespace(n) == xhtmlNamespace)
}

func (m *Matcher[N]) matchTag(n N, t *tagTest) bool {
	if t.name != "*" {
		name := m.tree.Name(n)
		if name != t.name && (len(name) != len(t.name) || lower(name) != lower(t.name) || !m.ignoresCase(n)) {
			return false
		}
	}
	if !t.prefixed {
		namespace, ok := m.namespaces[""]
		return !ok || namespace == m.namespace(n)
	}
	switch t.prefix {
	case "*":
		return true
	case "":
		return m.namespace(n) == ""
	}
	namespace, ok := m.namespaces[t.prefix]
	return ok && namespace == m.namespace(n)
}

func (m *Matcher[N]) matchClasses(n N, classes []string) bool {
	i := m.attributeAt(n, "class")
	if i < 0 {
		return false
	}
	words, ok := m.tree.AttributeWords(n, i)
	if !ok {
		words = strings.FieldsFunc(m.tree.AttributeValue(n, i), isSpace)
	}
	for _, class := range classes {
		if !slices.Contains(words, class) {
			return false
		}
	}
	return true
}

// isSpace reports whether r is white space in HTML and CSS.
func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' }

func isBlank(s string) bool { return strings.TrimLeftFunc(s, isSpace) == "" }

func (m *Matcher[N]) matchAttribute(n N, a *attributeTest) bool {
	namespaces := m.hasNamespaces()
	whole := a.prefix == "" || a.prefix != "*" && !namespaces
	wanted := m.namespaces[a.prefix] // an unknown prefix fits no attribute
	ignoreCase := m.ignoresCase(n)
	same := func(name string) bool {
		return name == a.name || ignoreCase && len(name) == len(a.name) && lower(name) == lower(a.name)
	}
	for i := range m.tree.Attributes(n) {
		name, local, namespace := m.tree.AttributeName(n, i)
		switch {
		case whole:
			// Without a prefix in the selector the whole name has to fit. If the
			// page has no namespaces, a prefix in the selector is ignored.
			if same(name) {
				return m.matchValue(n, i, a)
			}
		case a.prefix == "*":
			// There can be more than one, such as href and xlink:href. One of
			// them has to fit, but for "!=" all of them.
			if namespace == "" {
				local = name
			}
			if same(local) && m.matchValue(n, i, a) != (a.op == '!') {
				return a.op != '!'
			}
		case wanted != "" && namespace == wanted && same(local):
			return m.matchValue(n, i, a)
		}
	}
	return a.op == '!'
}

func (m *Matcher[N]) matchValue(n N, i int, a *attributeTest) bool {
	if a.op == 0 {
		return true
	}
	value, wanted := m.tree.AttributeValue(n, i), a.value
	if a.ignoreCase && (!a.onlyHTML || !m.xml && m.isHTML(n)) {
		value, wanted = lower(value), a.lowered
	}
	switch a.op {
	case '=':
		return value == wanted
	case '!':
		return value != wanted
	case '^':
		return wanted != "" && strings.HasPrefix(value, wanted)
	case '$':
		return wanted != "" && strings.HasSuffix(value, wanted)
	case '*':
		return wanted != "" && strings.Contains(value, wanted)
	case '~':
		return slices.Contains(strings.FieldsFunc(value, isSpace), wanted)
	default: // '|'
		return strings.HasPrefix(value, wanted) && (len(value) == len(wanted) || value[len(wanted)] == '-')
	}
}

// isRoot reports whether n is the outermost tag and there is nothing next to it,
// except for white space and things such as comments.
func (m *Matcher[N]) isRoot(n N) bool {
	if n != m.root {
		return false
	}
	alone := func(step func(N) N) bool {
		for s := step(n); s != m.none; s = step(s) {
			switch m.tree.Kind(s) {
			case Tag, CData:
				return false
			case Text:
				if !isBlank(m.tree.Text(s)) {
					return false
				}
			}
		}
		return true
	}
	return alone(m.tree.PreviousSibling) && alone(m.tree.NextSibling)
}

func (m *Matcher[N]) isEmpty(n N) bool {
	for c := m.firstChild(n); c != m.none; c = m.tree.NextSibling(c) {
		if k := m.tree.Kind(c); k == Tag || k == Text && !isBlank(m.tree.Text(c)) {
			return false
		}
	}
	return true
}

// place returns the place of n among its siblings, from 0.
func (m *Matcher[N]) place(n N) int {
	if i, ok := m.places[n]; ok {
		return i
	}
	i := 0
	for s := m.tree.FirstChild(m.tree.Parent(n)); s != m.none; s = m.tree.NextSibling(s) {
		m.places[s] = i
		i++
	}
	return m.places[n]
}

// position returns the position that nth counts for n, from 1, or 0 if n does not
// count.
func (m *Matcher[N]) position(n N, nth *nthTest) int {
	counts := func(n N) bool { return nth.of == nil || m.matchList(n, nth.of) }
	parent := m.tree.Parent(n)
	if parent == m.none {
		if counts(n) {
			return 1
		}
		return 0
	}
	positions := m.nth[nth]
	if positions == nil {
		positions = make(map[N]int)
		m.nth[nth] = positions
	}
	if position, ok := positions[n]; ok {
		return position
	}
	first, step := m.tree.FirstChild(parent), m.tree.NextSibling
	if nth.last {
		first, step = m.tree.LastChild(parent), m.tree.PreviousSibling
	}
	type kind struct{ name, namespace string }
	total, totals := 0, make(map[kind]int)
	for s := first; s != m.none; s = step(s) {
		switch {
		case !m.isTag(s):
		case nth.ofType:
			k := kind{m.name(s), m.namespace(s)}
			totals[k]++
			positions[s] = totals[k]
		case counts(s):
			total++
			positions[s] = total
		default:
			positions[s] = 0
		}
	}
	return positions[n]
}

func (m *Matcher[N]) matchRelation(n N, c *compound) bool {
	if c.never {
		return false
	}
	switch c.step {
	case '>':
		if c.forward {
			for child := m.firstTag(n); child != m.none; child = m.nextTag(child) {
				if m.match(child, c) {
					return true
				}
			}
			return false
		}
		p := m.parent(n)
		if p == m.none {
			return false
		}
		// The siblings of n ask the same.
		key := pair[N]{c, p}
		matches, ok := m.ancestors[key]
		if !ok {
			matches = m.match(p, c)
			m.ancestors[key] = matches
		}
		return matches
	case '+':
		s := m.none
		if c.forward {
			s = m.nextTag(n)
		} else {
			s = m.previousTag(n)
		}
		return s != m.none && m.match(s, c)
	case '~':
		return m.hasSibling(n, c)
	}
	if c.forward {
		return m.hasDescendant(n, c)
	}
	return m.hasAncestor(n, c)
}

func (m *Matcher[N]) hasAncestor(n N, c *compound) bool {
	var way []N
	found := false
	for n = m.parent(n); n != m.none && !found; n = m.parent(n) {
		known, ok := m.ancestors[pair[N]{c, n}]
		if ok {
			found = known
			break
		}
		way = append(way, n)
		found = m.match(n, c)
	}
	for _, w := range way {
		m.ancestors[pair[N]{c, w}] = found
	}
	return found
}

func (m *Matcher[N]) hasDescendant(top N, c *compound) bool {
	n := m.firstTag(top)
	for n != m.none {
		found, known := m.descendants[pair[N]{c, n}]
		if !known {
			found = m.match(n, c)
		}
		if found {
			for ; n != top; n = m.tree.Parent(n) {
				m.descendants[pair[N]{c, n}] = true
			}
			return true
		}
		if !known {
			if child := m.firstTag(n); child != m.none {
				n = child
				continue
			}
		}
		for {
			m.descendants[pair[N]{c, n}] = false
			if next := m.nextTag(n); next != m.none {
				n = next
				break
			}
			if n = m.tree.Parent(n); n == top {
				return false
			}
		}
	}
	return false
}

// hasSibling looks for the matching sibling that is the furthest from the end
// where n would have to be. All siblings share that.
func (m *Matcher[N]) hasSibling(n N, c *compound) bool {
	parent := m.tree.Parent(n)
	if parent == m.none {
		return false
	}
	key := pair[N]{c, parent}
	outermost, ok := m.siblings[key]
	if !ok {
		first, step := m.tree.FirstChild(parent), m.tree.NextSibling
		if c.forward {
			first, step = m.tree.LastChild(parent), m.tree.PreviousSibling
		}
		outermost = -1
		for s := first; s != m.none; s = step(s) {
			if m.isTag(s) && m.match(s, c) {
				outermost = m.place(s)
				break
			}
		}
		m.siblings[key] = outermost
	}
	if outermost < 0 {
		return false
	}
	if c.forward {
		return m.place(n) < outermost
	}
	return m.place(n) > outermost
}

// span says where the text of a tag is in the text of a larger part of the page.
type span struct {
	in         *pageText
	start, end int
}

// pageText is the text of a part of the page, with the places of the texts that
// have been searched in it.
type pageText struct {
	text   string
	places map[string][]int
}

func (m *Matcher[N]) matchText(n N, c *containsTest) bool {
	if c.own {
		pieces := m.ownText(n)
		return slices.ContainsFunc(c.texts, func(text string) bool {
			return slices.ContainsFunc(pieces, func(piece string) bool { return strings.Contains(piece, text) })
		})
	}
	if slices.Contains(c.texts, "") {
		return true
	}
	s, ok := m.spans[n]
	if !ok {
		// Mostly the tags that follow are in this one or behind it. If that is not
		// enough, it is time to read everything.
		top := n
		if m.missed {
			top = m.topOf(n)
		}
		m.missed = true
		m.readText(top, top == n)
		s = m.spans[n]
	}
	return slices.ContainsFunc(c.texts, func(text string) bool {
		places, ok := s.in.places[text]
		if !ok {
			for from := 0; ; {
				i := strings.Index(s.in.text[from:], text)
				if i < 0 {
					break
				}
				places = append(places, from+i)
				from += i + 1
			}
			s.in.places[text] = places
		}
		i, _ := slices.BinarySearch(places, s.start)
		return i < len(places) && places[i]+len(text) <= s.end
	})
}

// readText fills spans for all tags in top, and for top itself if that is asked.
func (m *Matcher[N]) readText(top N, self bool) {
	in := &pageText{places: make(map[string][]int)}
	var b strings.Builder
	starts := []int{}
	stop := false
	if !self || !m.isTemplate(top) {
		m.walk(top, &stop, func(n N) bool {
			switch m.tree.Kind(n) {
			case Text:
				b.WriteString(m.tree.Text(n))
			case Tag:
				starts = append(starts, b.Len())
			}
			return true
		}, func(n N) {
			if m.isTag(n) {
				m.spans[n] = span{in, starts[len(starts)-1], b.Len()}
				starts = starts[:len(starts)-1]
			}
		})
	}
	if self {
		m.spans[top] = span{in, 0, b.Len()}
	}
	in.text = b.String()
}
