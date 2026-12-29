package soup

import (
	"maps"
	"slices"
)

// Clone returns a copy of n with everything in it. The copy is not part of a
// tree.
func (n *Node) Clone() *Node {
	clone := n.cloneOne()
	to := clone
	from := n
	// The walk does not call itself, because a tree can be very deep.
	for {
		if from.first != nil {
			from = from.first
		} else {
			for from != n && from.next == nil {
				from, to = from.parent, to.parent
			}
			if from == n {
				return clone
			}
			from, to = from.next, to.parent
		}
		c := from.cloneOne()
		to.link(c, nil)
		to = c
	}
}

// cloneOne copies a node without its children.
func (n *Node) cloneOne() *Node {
	clone := *n
	clone.parent, clone.first, clone.last, clone.prev, clone.next = nil, nil, nil, nil, nil
	clone.length = 0
	if n.info != nil {
		info := *n.info
		clone.info = &info
	}
	clone.Attrs = Attributes{rules: n.Attrs.rules}
	for _, a := range n.Attrs.list {
		if list, ok := a.Value.([]string); ok {
			a.Value = slices.Clone(list)
		}
		clone.Attrs.list = append(clone.Attrs.list, a)
	}
	return &clone
}

// Equal reports whether two nodes look the same. Tags have to have the same name,
// attributes and contents, where the order of the attributes does not matter.
// Strings, of whatever type, have to have the same text.
func (n *Node) Equal(other *Node) bool {
	if n == nil || other == nil {
		return n == other
	}
	a, b := n, other
	for {
		if a.IsString() != b.IsString() || a.Data != b.Data || a.Name != b.Name || a.length != b.length ||
			!maps.EqualFunc(a.Attrs.values(), b.Attrs.values(), equalValues) {
			return false
		}
		if a.first != nil {
			a, b = a.first, b.first
			continue
		}
		for a != n && a.next == nil {
			a, b = a.parent, b.parent
		}
		if a == n {
			return true
		}
		a, b = a.next, b.next
	}
}

func (as *Attributes) values() map[string]Attribute {
	values := make(map[string]Attribute, len(as.list))
	for _, a := range as.list {
		values[a.Key] = a
	}
	return values
}

func equalValues(a, b Attribute) bool {
	aList, aIs := a.Value.([]string)
	bList, bIs := b.Value.([]string)
	if aIs || bIs {
		return aIs && bIs && slices.Equal(aList, bList)
	}
	return (a.Value == nil) == (b.Value == nil) && a.String() == b.String()
}
