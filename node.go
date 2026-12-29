package soup

import (
	"iter"
	"slices"
)

// NodeType is the kind of a Node.
type NodeType int

const (
	// DocumentNode is the page itself, around everything else.
	DocumentNode NodeType = iota
	TagNode

	// All others are strings. TextNode is normal text.
	TextNode
	CDataNode
	CommentNode
	DeclarationNode
	DoctypeNode
	ProcessingInstructionNode

	// These are the texts inside <style>, <script>, <template>, <rt> and
	// <rp>. They are kept apart, because they are not what a reader sees. Only
	// the parser HTMLParser makes them.
	StylesheetNode
	ScriptNode
	TemplateStringNode
	RubyTextNode
	RubyParenthesisNode

	// CustomNode and everything above is free for types of your own, see
	// Options.StringTypes.
	CustomNode NodeType = 1000
)

// documentName is the name of a DocumentNode.
const documentName = "[document]"

// Node is a part of a page: the page itself, a tag, or a string such as a text
// or a comment.
//
// The methods that move through the tree return nil where there is nothing.
type Node struct {
	Type NodeType
	// Name is the name of a tag, without its Prefix.
	Name string
	// Prefix and Namespace are empty for most tags of a web page.
	Prefix, Namespace string
	Attrs             Attributes
	// Data is the text of a string.
	Data string
	// Hidden leaves a tag out when the page is printed, but not what is in it.
	Hidden bool
	// Line and Column say where the tag is in the page. The first line is 1, the
	// first column 0. With the parser HTMLParser it is the start of the start
	// tag. With HTML5Lib it is the end, or for a tag that is not in the page
	// the place where the parser added it, which can be column -1. Line is 0 if
	// the place is not known.
	Line, Column int

	parent, first, last, prev, next *Node
	length                          int // the number of children

	info *PageInfo // only in a document
	conf *config
	// void allows the tag to be written as <br/> while it is empty.
	void bool
	// strings are the types of string that count as the text of the tag. Nil
	// stands for textTypes.
	strings []NodeType

	decomposed bool
	// linked says that NextElement and PreviousElement go through a document.
	// In many documents the page starts at its first child instead, as in the
	// original.
	linked bool
}

// config is what tags know about the kind of document they belong to.
type config struct {
	// multiValued names the attributes that hold a list, by tag. The key "*"
	// is for all tags.
	multiValued map[string][]string
	// keepSpace, void and containers are sets of tag names: those in which
	// white space matters, those that have no contents, and those with a type
	// of string of their own.
	keepSpace, void map[string]bool
	containers      map[string]NodeType
}

// IsVoid reports whether n is printed as one tag, such as <br/>. That is so for
// some tags while there is nothing in them.
func (n *Node) IsVoid() bool { return n.void && n.first == nil }

// IsString reports whether n is a text, a comment or another kind of string.
func (n *Node) IsString() bool { return n.Type > TagNode }

// Parent returns the tag or document that n is in.
func (n *Node) Parent() *Node { return n.parent }

// NextSibling returns what follows n in the same parent.
func (n *Node) NextSibling() *Node { return n.next }

// PreviousSibling returns what is in front of n in the same parent.
func (n *Node) PreviousSibling() *Node { return n.prev }

// NextElement returns what comes after the start of n in the page: its first
// child, or else what follows it.
func (n *Node) NextElement() *Node {
	if n.Type == DocumentNode && !n.linked {
		return nil
	}
	if n.first != nil {
		return n.first
	}
	return n.following()
}

// following returns what comes after the end of n.
func (n *Node) following() *Node {
	for ; n != nil; n = n.parent {
		if n.next != nil {
			return n.next
		}
	}
	return nil
}

// PreviousElement is the opposite of NextElement.
func (n *Node) PreviousElement() *Node {
	if n.prev != nil {
		return n.prev.lastInside()
	}
	if p := n.parent; p != nil && (p.Type != DocumentNode || p.linked) {
		return p
	}
	return nil
}

// lastInside returns the last node inside n, or n itself if it is empty.
func (n *Node) lastInside() *Node {
	for n.last != nil {
		n = n.last
	}
	return n
}

// Len returns the number of children.
func (n *Node) Len() int { return n.length }

// Contents returns the children in a new slice.
func (n *Node) Contents() []*Node {
	return slices.AppendSeq(make([]*Node, 0, n.length), n.Children())
}

// Index returns the position of child in n, or -1 if it is somewhere else.
func (n *Node) Index(child *Node) int {
	if child == nil || child.parent != n {
		return -1
	}
	i := 0
	for c := child.prev; c != nil; c = c.prev {
		i++
	}
	return i
}

// child returns the child at a position, or nil after the last one.
func (n *Node) child(i int) *Node {
	if i >= n.length {
		return nil
	}
	c := n.first
	for ; i > 0; i-- {
		c = c.next
	}
	return c
}

// The iterators look up the next node before they yield one. So the loop may
// take the node out of the tree.

func walk(n *Node, step func(*Node) *Node) iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		for n := n; n != nil; {
			next := step(n)
			if !yield(n) {
				return
			}
			n = next
		}
	}
}

// Children iterates over what is directly in n.
func (n *Node) Children() iter.Seq[*Node] { return walk(n.first, (*Node).NextSibling) }

// Descendants iterates over everything in n, in the order of the page.
func (n *Node) Descendants() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		if n.first == nil {
			return
		}
		stop := n.following()
		for d := range walk(n.first, (*Node).NextElement) {
			if d == stop || !yield(d) {
				return
			}
		}
	}
}

// Parents iterates from the parent of n outwards. The document comes last.
func (n *Node) Parents() iter.Seq[*Node] { return walk(n.parent, (*Node).Parent) }

// NextSiblings iterates over what follows n in the same parent.
func (n *Node) NextSiblings() iter.Seq[*Node] { return walk(n.next, (*Node).NextSibling) }

// PreviousSiblings iterates backwards over what is in front of n in the same
// parent.
func (n *Node) PreviousSiblings() iter.Seq[*Node] { return walk(n.prev, (*Node).PreviousSibling) }

// NextElements iterates over the rest of the page, starting with what is in n.
func (n *Node) NextElements() iter.Seq[*Node] {
	return walk(n.NextElement(), (*Node).NextElement)
}

// PreviousElements iterates backwards over everything that starts in front of n.
func (n *Node) PreviousElements() iter.Seq[*Node] {
	return walk(n.PreviousElement(), (*Node).PreviousElement)
}

// SelfAnd iterates over n and then over others, as in n.SelfAnd(n.Parents()).
// It leaves n out if it is hidden, as a document is.
func (n *Node) SelfAnd(others iter.Seq[*Node]) iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		if !n.Hidden && !yield(n) {
			return
		}
		others(yield)
	}
}
