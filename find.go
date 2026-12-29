package soup

import "iter"

// Every method below that finds something takes the same arguments.
//
// The first is a condition for the name of the tag. It can be
//
//   - a string such as "a",
//   - a *regexp.Regexp that matches some part of the name,
//   - a func(string) bool for the name, or a func(*Node) bool for the tag,
//   - a slice of these, of which one has to fit,
//   - nil or true for any tag,
//   - a Filter, which then decides alone. Only Limit and Direct work with it.
//
// The options add conditions, and all of them have to fit. Their values can be
// the same as for the name, except that a func(*Node) bool makes no sense.
// The value true asks for any value, false or nil for none at all.
//
// With Text as the only condition the methods find strings instead of tags.

// Option is a further condition for a search, or changes how it works.
type Option func(*query)

type query struct {
	name, text any
	attrs      []attrCondition
	limit      int
	direct     bool
}

type attrCondition struct {
	key   string
	value any
}

func newQuery(name any, options []Option) *query {
	q := &query{name: name}
	for _, o := range options {
		o(q)
	}
	return q
}

// Attr is a condition for the value of an attribute. In a list such as class it
// is enough if one item fits. If there are several conditions for the same
// attribute, one of them has to fit.
func Attr(key string, value any) Option {
	return func(q *query) { q.attrs = append(q.attrs, attrCondition{key, value}) }
}

// Class is a condition for the attribute class.
func Class(value any) Option { return Attr("class", value) }

// ID is a condition for the attribute id.
func ID(value any) Option { return Attr("id", value) }

// Text is a condition for a string. If there are conditions for a tag too, it
// is about the only string in that tag, see OnlyString.
func Text(value any) Option { return func(q *query) { q.text = value } }

// Limit ends the search after n results. 0 means that there is no limit.
func Limit(n int) Option { return func(q *query) { q.limit = n } }

// Direct makes Find and FindAll look only at the children, not deeper.
func Direct() Option { return func(q *query) { q.direct = true } }

func (q *query) run(nodes iter.Seq[*Node]) []*Node {
	f, ok := q.name.(Filter)
	if !ok {
		f = q.strainer()
	}
	return search(f, nodes, q.limit)
}

func (q *query) one(nodes iter.Seq[*Node]) *Node {
	q.limit = 1
	if found := q.run(nodes); len(found) > 0 {
		return found[0]
	}
	return nil
}

func (q *query) inside(n *Node) iter.Seq[*Node] {
	if q.direct {
		return n.Children()
	}
	return n.Descendants()
}

// FindAll returns everything in n that fits, in the order of the page.
func (n *Node) FindAll(name any, options ...Option) []*Node {
	q := newQuery(name, options)
	return q.run(q.inside(n))
}

// Find returns the first thing in n that fits, or nil.
func (n *Node) Find(name any, options ...Option) *Node {
	q := newQuery(name, options)
	return q.one(q.inside(n))
}

// FindAllNext searches the rest of the page after the start of n. See
// NextElements.
func (n *Node) FindAllNext(name any, options ...Option) []*Node {
	return newQuery(name, options).run(n.NextElements())
}

// FindNext returns the first result of FindAllNext, or nil.
func (n *Node) FindNext(name any, options ...Option) *Node {
	return newQuery(name, options).one(n.NextElements())
}

// FindAllPrevious searches everything that starts in front of n. The closest
// comes first.
func (n *Node) FindAllPrevious(name any, options ...Option) []*Node {
	return newQuery(name, options).run(n.PreviousElements())
}

// FindPrevious returns the first result of FindAllPrevious, or nil.
func (n *Node) FindPrevious(name any, options ...Option) *Node {
	return newQuery(name, options).one(n.PreviousElements())
}

// FindNextSiblings searches what follows n in the same parent.
func (n *Node) FindNextSiblings(name any, options ...Option) []*Node {
	return newQuery(name, options).run(n.NextSiblings())
}

// FindNextSibling returns the first result of FindNextSiblings, or nil.
func (n *Node) FindNextSibling(name any, options ...Option) *Node {
	return newQuery(name, options).one(n.NextSiblings())
}

// FindPreviousSiblings searches what is in front of n in the same parent. The
// closest comes first.
func (n *Node) FindPreviousSiblings(name any, options ...Option) []*Node {
	return newQuery(name, options).run(n.PreviousSiblings())
}

// FindPreviousSibling returns the first result of FindPreviousSiblings, or nil.
func (n *Node) FindPreviousSibling(name any, options ...Option) *Node {
	return newQuery(name, options).one(n.PreviousSiblings())
}

// FindParents searches the tags around n and the document. The closest comes
// first.
func (n *Node) FindParents(name any, options ...Option) []*Node {
	return newQuery(name, options).run(n.Parents())
}

// FindParent returns the first result of FindParents, or nil.
func (n *Node) FindParent(name any, options ...Option) *Node {
	return newQuery(name, options).one(n.Parents())
}
