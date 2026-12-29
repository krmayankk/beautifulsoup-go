package soup

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ErrNoParent is returned if a node must be part of a tree for a change, but is
// not.
var ErrNoParent = errors.New("soup: the node has no parent")

// NewString makes a string that is not part of a tree yet. The type is
// TextNode, CommentNode or another type of string.
func NewString(typ NodeType, text string) *Node {
	if typ <= TagNode {
		panic("soup: NewString needs a type of string")
	}
	return &Node{Type: typ, Data: text}
}

// NewTag makes a tag that belongs to no document. So it does not know which
// attributes hold lists or that <br> has no contents. The method NewTag does.
func NewTag(name string, attrs map[string]any) *Node {
	n := &Node{Type: TagNode, Name: name, Attrs: Attributes{rules: htmlValues}}
	for _, key := range slices.Sorted(maps.Keys(attrs)) {
		n.Attrs.Set(key, attrs[key])
	}
	return n
}

// NewTag makes a tag that can be put into the document of n. The attributes can
// be nil.
func (n *Node) NewTag(name string, attrs map[string]any) *Node {
	if n.conf == nil {
		return NewTag(name, attrs)
	}
	var as Attributes
	for _, key := range slices.Sorted(maps.Keys(attrs)) {
		as.Set(key, attrs[key])
	}
	return n.conf.newTag(name, as)
}

func (c *config) newTag(name string, attrs Attributes) *Node {
	attrs.splitLists(name, c)
	n := &Node{Type: TagNode, Name: name, Attrs: attrs, conf: c, void: c.void[name]}
	if t, ok := c.containers[name]; ok {
		n.strings = []NodeType{t}
	}
	return n
}

// The methods that put something into the tree take strings, nodes, and slices
// of them. A string becomes a new TextNode. A node is moved from where it was
// before. Instead of a document its children are moved. If a method returns an
// error, it has changed nothing.

// items turns the arguments of such a method into nodes that can go into n.
func (n *Node) items(args []any) ([]*Node, error) {
	var nodes []*Node
	for _, arg := range args {
		switch v := arg.(type) {
		case string:
			nodes = append(nodes, NewString(TextNode, v))
		case *Node:
			nodes = append(nodes, v)
		case []string:
			for _, s := range v {
				nodes = append(nodes, NewString(TextNode, s))
			}
		case []*Node:
			nodes = append(nodes, v...)
		default:
			return nil, fmt.Errorf("soup: cannot insert a %T", arg)
		}
	}
	if n.IsString() {
		return nil, errors.New("soup: cannot insert into a string")
	}
	if slices.Contains(nodes, nil) {
		return nil, errors.New("soup: cannot insert nil")
	}
	for p := n; p != nil; p = p.parent {
		if slices.Contains(nodes, p) {
			return nil, errors.New("soup: cannot insert a node into itself")
		}
	}
	return nodes, nil
}

// Insert puts items into n, in front of the child at a position. Position 0 is
// the start, and Len or more is the end. It returns the inserted nodes.
func (n *Node) Insert(position int, items ...any) ([]*Node, error) {
	nodes, err := n.items(items)
	if err != nil {
		return nil, err
	}
	if position < 0 {
		return nil, fmt.Errorf("soup: negative position %d", position)
	}
	var inserted []*Node
	for i, c := range nodes {
		inserted = append(inserted, n.insert(position+i, c)...)
	}
	return inserted, nil
}

// Append puts items at the end of n. It returns the inserted nodes.
func (n *Node) Append(items ...any) ([]*Node, error) {
	nodes, err := n.items(items)
	if err != nil {
		return nil, err
	}
	var inserted []*Node
	for _, c := range nodes {
		inserted = append(inserted, n.insert(n.length, c)...)
	}
	return inserted, nil
}

// Extend moves everything that is in the tag other to the end of n. If other is
// a string, it moves the string itself.
func (n *Node) Extend(other *Node) ([]*Node, error) {
	if other == nil || other.IsString() {
		return n.Append(other)
	}
	return n.Append(other.Contents())
}

// insert puts one node into n. The position counts the children before the
// node is taken away from where it was.
func (n *Node) insert(position int, c *Node) []*Node {
	if c.Type == DocumentNode {
		children := c.Contents()
		for i, child := range children {
			n.insert(position+i, child)
		}
		return children
	}
	position = min(position, n.length)
	if c.parent == n {
		switch i := n.Index(c); {
		case i == position:
			return []*Node{c}
		case i < position:
			position--
		}
	}
	c.Extract()
	n.link(c, n.child(position))
	return []*Node{c}
}

// link puts c, which has no parent, in front of the child next, or at the end
// if next is nil.
func (n *Node) link(c, next *Node) {
	prev := n.last
	if next != nil {
		prev = next.prev
		next.prev = c
	} else {
		n.last = c
	}
	if prev != nil {
		prev.next = c
	} else {
		n.first = c
		n.linked = true
	}
	c.parent, c.prev, c.next = n, prev, next
	n.length++
}

// Extract takes n, with everything in it, out of the tree. It returns n.
func (n *Node) Extract() *Node {
	p := n.parent
	if p == nil {
		return n
	}
	if n.prev != nil {
		n.prev.next = n.next
	} else {
		p.first = n.next
	}
	if n.next != nil {
		n.next.prev = n.prev
	} else {
		p.last = n.prev
	}
	p.length--
	n.parent, n.prev, n.next = nil, nil, nil
	return n
}

// Decompose takes n out of the tree and destroys it and everything in it. Use
// Extract if n is still needed.
func (n *Node) Decompose() {
	n.Extract()
	for _, d := range slices.Collect(n.Descendants()) {
		d.destroy()
	}
	n.destroy()
}

func (n *Node) destroy() {
	*n = Node{Type: n.Type, Data: n.Data, decomposed: true}
}

// Decomposed reports whether n was destroyed by Decompose.
func (n *Node) Decomposed() bool { return n.decomposed }

// Clear takes everything out of n.
func (n *Node) Clear() {
	for c := range n.Children() {
		c.Extract()
	}
}

// DecomposeContents destroys everything in n, but not n.
func (n *Node) DecomposeContents() {
	for c := range n.Children() {
		c.Decompose()
	}
}

// ReplaceWith puts items where n is, and takes n out of the tree. It returns n.
func (n *Node) ReplaceWith(items ...any) (*Node, error) {
	p := n.parent
	if p == nil {
		return nil, ErrNoParent
	}
	nodes, err := p.items(items)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 1 && nodes[0] == n {
		return n, nil
	}
	i := p.Index(n)
	n.Extract()
	for _, c := range nodes {
		p.insert(i, c)
		i++
	}
	return n, nil
}

// Wrap puts the tag where n is, and n at the end of the tag. It returns the tag.
func (n *Node) Wrap(tag *Node) (*Node, error) {
	if tag == nil || tag.Type != TagNode {
		return nil, errors.New("soup: only a tag can be wrapped around a node")
	}
	if tag == n {
		return nil, errors.New("soup: cannot wrap a tag in itself")
	}
	if _, err := n.ReplaceWith(tag); err != nil {
		return nil, err
	}
	tag.insert(tag.length, n)
	return tag, nil
}

// Unwrap replaces n with what is in it. It returns n, which is empty then.
func (n *Node) Unwrap() (*Node, error) {
	p := n.parent
	if p == nil {
		return nil, ErrNoParent
	}
	next := n.next
	n.Extract()
	for c := range n.Children() {
		p.link(c.Extract(), next)
	}
	return n, nil
}

// InsertBefore puts items in front of n, in the same parent. It returns the
// inserted nodes.
func (n *Node) InsertBefore(items ...any) ([]*Node, error) { return n.insertBeside(0, items) }

// InsertAfter puts items behind n, in the same parent. It returns the inserted
// nodes.
func (n *Node) InsertAfter(items ...any) ([]*Node, error) { return n.insertBeside(1, items) }

func (n *Node) insertBeside(after int, items []any) ([]*Node, error) {
	p := n.parent
	if p == nil {
		return nil, ErrNoParent
	}
	nodes, err := p.items(items)
	if err != nil {
		return nil, err
	}
	if slices.Contains(nodes, n) {
		return nil, errors.New("soup: cannot insert a node beside itself")
	}
	var inserted []*Node
	for i, c := range nodes {
		c.Extract()
		inserted = append(inserted, p.insert(p.Index(n)+after*(i+1), c)...)
	}
	return inserted, nil
}

// SetString replaces everything in n with one text.
func (n *Node) SetString(text string) error { return n.SetStringNode(NewString(TextNode, text)) }

// SetStringNode replaces everything in n with a copy of a string, such as a
// comment.
func (n *Node) SetStringNode(s *Node) error {
	if s == nil || !s.IsString() {
		return errors.New("soup: only a string can be the string of a tag")
	}
	if n.IsString() {
		return errors.New("soup: cannot insert into a string")
	}
	s = NewString(s.Type, s.Data) // s can be in n
	n.Clear()
	n.link(s, nil)
	return nil
}

// Smooth joins texts that are next to each other, everywhere in n. The parsers
// never leave such texts, but changes can.
func (n *Node) Smooth() {
	joinable := func(n *Node) bool {
		return n != nil && (n.Type == TextNode || n.Type >= StylesheetNode)
	}
	for _, c := range slices.Collect(n.Descendants()) {
		if !joinable(c) || joinable(c.prev) || !joinable(c.next) {
			continue
		}
		var b strings.Builder
		b.WriteString(c.Data)
		for joinable(c.next) {
			b.WriteString(c.next.Extract().Data)
		}
		c.ReplaceWith(b.String())
	}
}
