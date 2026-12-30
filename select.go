package soup

import (
	"iter"

	"github.com/krmayankk/beautifulsoup-go/css"
)

// Selector is a CSS selector such as "h2 > a[href]". One that is used more than
// once only has to be read once this way. It can be used from several goroutines
// at the same time.
type Selector struct{ css *css.Selector }

// SelectorOptions change what a selector means. The zero value is all right.
type SelectorOptions = css.Options

// SelectorError is the type of all errors about selectors. It says what is wrong
// and where.
type SelectorError = css.SyntaxError

// CompileSelector reads a CSS selector. It can be anything that soupsieve
// understands, also what is not in the standard, such as :-soup-contains("text")
// and [name!=value].
func CompileSelector(selector string, o SelectorOptions) (*Selector, error) {
	s, err := css.Compile(selector, o)
	if err != nil {
		return nil, err
	}
	return &Selector{s}, nil
}

// String returns the text that the selector was made from.
func (s *Selector) String() string { return s.css.String() }

func (s *Selector) on(n *Node) *css.Matcher[*Node] { return css.NewMatcher(s.css, cssTree{}, n) }

// All iterates over the tags in n that match, in the order of the page. The loop
// must not change the page, unless SelectorOptions.NoCache is set.
func (s *Selector) All(n *Node) iter.Seq[*Node] {
	return func(yield func(*Node) bool) { s.on(n).All()(yield) }
}

// Select returns the tags in n that match, in the order of the page. It stops
// after limit results. 0 means that there is no limit.
func (s *Selector) Select(n *Node, limit int) []*Node {
	var found []*Node
	for tag := range s.All(n) {
		if found = append(found, tag); len(found) == limit {
			break
		}
	}
	return found
}

// SelectOne returns the first tag in n that matches, or nil.
func (s *Selector) SelectOne(n *Node) *Node {
	for tag := range s.All(n) {
		return tag
	}
	return nil
}

// Match reports whether n itself matches.
func (s *Selector) Match(n *Node) bool { return s.on(n).Match(n) }

// Filter returns the children of n that match.
func (s *Selector) Filter(n *Node) []*Node { return s.on(n).Filter() }

// Closest returns n if it matches, or else the closest tag around it that does,
// or nil.
func (s *Selector) Closest(n *Node) *Node { return s.on(n).Closest() }

// The following methods read the selector every time. The error, if there is one,
// is a *SelectorError.

// Select returns the tags in n that match a CSS selector, in the order of the
// page.
func (n *Node) Select(selector string) ([]*Node, error) {
	return withSelector(selector, func(s *Selector) []*Node { return s.Select(n, 0) })
}

// SelectOne returns the first tag in n that matches a CSS selector, or nil.
func (n *Node) SelectOne(selector string) (*Node, error) {
	return withSelector(selector, func(s *Selector) *Node { return s.SelectOne(n) })
}

// Match reports whether n itself matches a CSS selector.
func (n *Node) Match(selector string) (bool, error) {
	return withSelector(selector, func(s *Selector) bool { return s.Match(n) })
}

// Filter returns the children of n that match a CSS selector.
func (n *Node) Filter(selector string) ([]*Node, error) {
	return withSelector(selector, func(s *Selector) []*Node { return s.Filter(n) })
}

// Closest returns n if it matches a CSS selector, or else the closest tag around
// it that does, or nil.
func (n *Node) Closest(selector string) (*Node, error) {
	return withSelector(selector, func(s *Selector) *Node { return s.Closest(n) })
}

func withSelector[T any](selector string, use func(*Selector) T) (result T, err error) {
	s, err := CompileSelector(selector, SelectorOptions{})
	if err != nil {
		return result, err
	}
	return use(s), nil
}

// EscapeSelector writes a text so that it can be used as a name in a CSS
// selector, as in "#" + EscapeSelector("a.b").
func EscapeSelector(name string) string { return css.Escape(name) }

// cssTree shows a page to the package css.
type cssTree struct{}

func (cssTree) Kind(n *Node) css.Kind {
	switch n.Type {
	case DocumentNode:
		return css.Document
	case TagNode:
		return css.Tag
	case CDataNode:
		return css.CData
	case CommentNode, DeclarationNode, DoctypeNode, ProcessingInstructionNode:
		return css.Other
	}
	return css.Text
}

func (cssTree) Parent(n *Node) *Node          { return n.parent }
func (cssTree) FirstChild(n *Node) *Node      { return n.first }
func (cssTree) LastChild(n *Node) *Node       { return n.last }
func (cssTree) NextSibling(n *Node) *Node     { return n.next }
func (cssTree) PreviousSibling(n *Node) *Node { return n.prev }
func (cssTree) Name(n *Node) string           { return n.Name }
func (cssTree) Namespace(n *Node) string      { return n.Namespace }
func (cssTree) Text(n *Node) string           { return n.Data }
func (cssTree) Attributes(n *Node) int        { return len(n.Attrs.list) }

func (cssTree) AttributeName(n *Node, i int) (name, local, namespace string) {
	a := &n.Attrs.list[i]
	return a.Key, a.Name.Local, a.Name.Namespace
}

func (cssTree) AttributeValue(n *Node, i int) string { return n.Attrs.list[i].String() }

func (cssTree) AttributeWords(n *Node, i int) ([]string, bool) {
	words, ok := n.Attrs.list[i].Value.([]string)
	return words, ok
}

func (cssTree) IsXML(n *Node) bool {
	info := n.root().info
	return info != nil && info.XML
}
