package engine

import (
	"strings"
)

// Namespaces of elements and attributes.
const (
	HTMLNamespace   = "http://www.w3.org/1999/xhtml"
	SVGNamespace    = "http://www.w3.org/2000/svg"
	MathMLNamespace = "http://www.w3.org/1998/Math/MathML"
	XLinkNamespace  = "http://www.w3.org/1999/xlink"
	XMLNamespace    = "http://www.w3.org/XML/1998/namespace"
	XMLNSNamespace  = "http://www.w3.org/2000/xmlns/"
)

// NodeType is the kind of a Node.
type NodeType int

const (
	// DocumentNode is the root of a page, of a fragment, or of the contents
	// of a <template>.
	DocumentNode NodeType = iota
	DoctypeNode
	ElementNode
	TextNode
	CommentNode
)

// Node is one node of the tree. The links between nodes are kept right by
// InsertBefore, AppendChild and Remove.
type Node struct {
	Type NodeType
	// Data is the text of a text or comment node, and the name of an element
	// or doctype.
	Data string
	// Namespace is the namespace of an element, such as HTMLNamespace.
	Namespace string
	// Attrs are the attributes of an element in their original order.
	Attrs []Attr
	// Content holds what is inside a <template>. The HTML standard keeps it
	// apart from the children, and it is nil for all other elements.
	Content *Node
	// PublicID and SystemID are nil if a doctype does not have them.
	PublicID, SystemID *string

	// Line and Column say where the reader was when it made an element: at the
	// last character of the start tag, or somewhere behind it if the tag is not
	// in the page. The first line is 1, the first column 0, and an element at
	// the very start has the column -1. Line is 0 for the copies that repair
	// wrongly nested elements.
	Line, Column int

	Parent, FirstChild, LastChild, PrevSibling, NextSibling *Node

	// open says that the element is on the builder's stack of open elements.
	open bool
}

// Attr returns the value of an attribute, and whether there is one.
func (n *Node) Attr(name string) (string, bool) {
	for _, a := range n.Attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// AppendChild makes child the last child of n. It takes it away from where it
// was before.
func (n *Node) AppendChild(child *Node) { n.InsertBefore(child, nil) }

// InsertBefore puts child into n, in front of its child next, or at the end if
// next is nil. It takes child away from where it was before.
func (n *Node) InsertBefore(child, next *Node) {
	if child == next {
		return
	}
	child.Remove()
	prev := n.LastChild
	if next != nil {
		prev = next.PrevSibling
		next.PrevSibling = child
	} else {
		n.LastChild = child
	}
	if prev != nil {
		prev.NextSibling = child
	} else {
		n.FirstChild = child
	}
	child.Parent, child.PrevSibling, child.NextSibling = n, prev, next
}

// Remove takes n, with everything in it, out of its parent.
func (n *Node) Remove() {
	if n.Parent == nil {
		return
	}
	if n.PrevSibling != nil {
		n.PrevSibling.NextSibling = n.NextSibling
	} else {
		n.Parent.FirstChild = n.NextSibling
	}
	if n.NextSibling != nil {
		n.NextSibling.PrevSibling = n.PrevSibling
	} else {
		n.Parent.LastChild = n.PrevSibling
	}
	n.Parent, n.PrevSibling, n.NextSibling = nil, nil, nil
}

// isHTML reports whether n is an HTML element with one of the names.
func (n *Node) isHTML(names ...string) bool {
	if n.Namespace != HTMLNamespace {
		return false
	}
	for _, name := range names {
		if n.Data == name {
			return true
		}
	}
	return false
}

// isMathMLText reports whether n is an element in which MathML has plain text.
func (n *Node) isMathMLText() bool {
	return n.Namespace == MathMLNamespace && mathMLText[n.Data]
}

// isHTMLIntegration reports whether HTML may be inside n, although n itself is
// not HTML.
func (n *Node) isHTMLIntegration() bool {
	switch n.Namespace {
	case SVGNamespace:
		return svgWithHTML[n.Data]
	case MathMLNamespace:
		if n.Data == "annotation-xml" {
			encoding, _ := n.Attr("encoding")
			encoding = lowerASCII(encoding)
			return encoding == "text/html" || encoding == "application/xhtml+xml"
		}
	}
	return false
}

// isSpecial reports whether the standard calls n special: it is not closed by
// the end tag of an element around it.
func (n *Node) isSpecial() bool {
	switch n.Namespace {
	case HTMLNamespace:
		return special[n.Data]
	case MathMLNamespace:
		return mathMLText[n.Data] || n.Data == "annotation-xml"
	case SVGNamespace:
		return svgWithHTML[n.Data]
	}
	return false
}

// nameSet makes a set of the names in a list with spaces between them.
func nameSet(names string) map[string]bool {
	set := make(map[string]bool)
	for _, name := range strings.Fields(names) {
		set[name] = true
	}
	return set
}
