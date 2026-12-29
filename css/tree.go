package css

import "slices"

// Tree tells the package what a page looks like. N is the type of its nodes,
// such as a pointer. The zero value of N stands for no node.
type Tree[N comparable] interface {
	Kind(N) Kind
	Parent(N) N
	FirstChild(N) N
	LastChild(N) N
	NextSibling(N) N
	PreviousSibling(N) N

	// Name is the name of a tag without its prefix. Namespace is empty if the
	// parser does not tell it.
	Name(N) string
	Namespace(N) string
	// Text is what is in a text.
	Text(N) string

	// Attributes returns the number of attributes of a tag. The other methods
	// are about the one at a position.
	Attributes(N) int
	// AttributeName returns the whole name, and if the attribute is in a
	// namespace, that and the name without the prefix.
	AttributeName(n N, i int) (name, local, namespace string)
	AttributeValue(n N, i int) string
	// AttributeWords returns the words of a value that is a list. For others ok
	// is false.
	AttributeWords(n N, i int) (words []string, ok bool)

	// IsXML reports whether the node is part of an XML document.
	IsXML(N) bool
}

// Kind is the kind of a node.
type Kind int

const (
	// Other is something that selectors ignore, such as a comment.
	Other Kind = iota
	Document
	Tag
	Text
	CData
)

const (
	xhtmlNamespace = "http://www.w3.org/1999/xhtml"
	xmlNamespace   = "http://www.w3.org/XML/1998/namespace"
	svgNamespace   = "http://www.w3.org/2000/svg"
	xlinkNamespace = "http://www.w3.org/1999/xlink"
)

// The methods below move through the page. The contents of a <template> are not
// part of the page: they are only reached from the <template> itself, and nothing
// outside of it is reached from them. The methods of the Tree know no such limit.

func (m *Matcher[N]) isTag(n N) bool { return n != m.none && m.tree.Kind(n) == Tag }

func (m *Matcher[N]) isDocument(n N) bool { return n != m.none && m.tree.Kind(n) == Document }

// hasNamespaces reports whether the namespaces of tags are known.
func (m *Matcher[N]) hasNamespaces() bool { return m.xml || m.namespaced }

func (m *Matcher[N]) namespace(n N) string {
	if m.hasNamespaces() {
		return m.tree.Namespace(n)
	}
	return xhtmlNamespace
}

func (m *Matcher[N]) isHTML(n N) bool { return m.namespace(n) == xhtmlNamespace }

// name returns the name of a tag. In HTML it has no capital letters.
func (m *Matcher[N]) name(n N) string {
	if m.xml {
		return m.tree.Name(n)
	}
	return lower(m.tree.Name(n))
}

// htmlName returns the name of a tag of HTML, or nothing for other tags.
func (m *Matcher[N]) htmlName(n N) string {
	if !m.isHTML(n) {
		return ""
	}
	return m.name(n)
}

func (m *Matcher[N]) isTemplate(n N) bool {
	return len(m.tree.Name(n)) == len("template") && m.isTag(n) && m.htmlName(n) == "template"
}

// parent returns the tag around n.
func (m *Matcher[N]) parent(n N) N {
	p := m.tree.Parent(n)
	if p == m.none || m.isDocument(p) || m.isTemplate(p) {
		return m.none
	}
	return p
}

// firstChild returns the first child of any kind.
func (m *Matcher[N]) firstChild(n N) N {
	if m.isTemplate(n) {
		return m.none
	}
	return m.tree.FirstChild(n)
}

func (m *Matcher[N]) firstTag(n N) N { return m.tagFrom(m.firstChild(n)) }

func (m *Matcher[N]) nextTag(n N) N { return m.tagFrom(m.tree.NextSibling(n)) }

// tagFrom returns n or the first tag that follows it.
func (m *Matcher[N]) tagFrom(n N) N {
	for n != m.none && !m.isTag(n) {
		n = m.tree.NextSibling(n)
	}
	return n
}

func (m *Matcher[N]) previousTag(n N) N {
	for n = m.tree.PreviousSibling(n); n != m.none && !m.isTag(n); {
		n = m.tree.PreviousSibling(n)
	}
	return n
}

// walk calls enter for everything in top, in the order of the page. If enter
// returns false, the walk does not go into that node. It ends if stop is set. The
// function leave can be nil. It is called for a node after what is in it. The walk
// does not call itself, because a page can be very deep.
func (m *Matcher[N]) walk(top N, stop *bool, enter func(N) bool, leave func(N)) {
	n := m.tree.FirstChild(top)
	for n != m.none {
		inside := enter(n)
		if *stop {
			return
		}
		if inside {
			if first := m.firstChild(n); first != m.none {
				n = first
				continue
			}
		}
		for {
			if leave != nil {
				leave(n)
			}
			if next := m.tree.NextSibling(n); next != m.none {
				n = next
				break
			}
			if n = m.tree.Parent(n); n == top || n == m.none {
				return
			}
		}
	}
}

// attribute returns the value of an attribute without a prefix.
func (m *Matcher[N]) attribute(n N, name string) (string, bool) {
	if i := m.attributeAt(n, name); i >= 0 {
		return m.tree.AttributeValue(n, i), true
	}
	return "", false
}

func (m *Matcher[N]) hasAttribute(n N, name string) bool { return m.attributeAt(n, name) >= 0 }

func (m *Matcher[N]) attributeAt(n N, name string) int {
	for i := range m.tree.Attributes(n) {
		key, _, _ := m.tree.AttributeName(n, i)
		if key == name || !m.xml && lower(key) == name {
			return i
		}
	}
	return -1
}

// keyword returns the value of an attribute that has a fixed set of values.
func (m *Matcher[N]) keyword(n N, name string) string {
	value, _ := m.attribute(n, name)
	return lower(value)
}

// topOf returns the document, the <template> or the loose tag that n is in.
func (m *Matcher[N]) topOf(n N) N {
	return climb(m.tops, n, func(n N) (N, N, bool) {
		p := m.tree.Parent(n)
		switch {
		case p == m.none:
			return n, n, true
		case m.isTemplate(p):
			return p, p, true
		}
		return p, p, false
	})
}

// climb goes from n outwards until step returns a result. All nodes on the way
// have the same result, so it is kept for them.
func climb[N comparable, V any](known map[N]V, n N, step func(N) (next N, result V, done bool)) V {
	var way []N
	for {
		result, done := known[n]
		if !done {
			way = append(way, n)
			n, result, done = step(n)
		}
		if done {
			for _, w := range way {
				known[w] = result
			}
			return result
		}
	}
}

// ownText returns the text directly in n, in pieces with tags between them.
func (m *Matcher[N]) ownText(n N) []string {
	var pieces []string
	open := false
	for c := m.firstChild(n); c != m.none; c = m.tree.NextSibling(c) {
		switch m.tree.Kind(c) {
		case Text:
			if open {
				pieces[len(pieces)-1] += m.tree.Text(c)
			} else {
				pieces = append(pieces, m.tree.Text(c))
			}
			open = true
		case Tag:
			open = false
		}
	}
	return pieces
}

// is reports whether a word is one of the others.
func is(word string, others ...string) bool { return slices.Contains(others, word) }
