package soup

import (
	"iter"
	"slices"
	"strings"
	"unicode"
)

// textTypes are the strings that count as text if nothing else is asked for.
var textTypes = []NodeType{TextNode, CDataNode}

// AllStrings names every type of string.
var AllStrings = []NodeType{TextNode, CDataNode, CommentNode, DeclarationNode, DoctypeNode,
	ProcessingInstructionNode, StylesheetNode, ScriptNode, TemplateStringNode, RubyTextNode, RubyParenthesisNode}

// TextOptions change what GetText returns.
type TextOptions struct {
	// Separator goes between the strings.
	Separator string
	// Strip removes the white space around every string, and leaves out
	// strings that have nothing else.
	Strip bool
	// Types are the strings to use, such as TextNode and CommentNode, or
	// AllStrings. Without them it is normal text, but inside of a tag such as
	// <script> the kind of string that belongs there.
	Types []NodeType
}

// Text returns all text in n.
func (n *Node) Text() string { return n.GetText(TextOptions{}) }

// GetText returns the text in n in another way than Text.
func (n *Node) GetText(o TextOptions) string {
	var b strings.Builder
	separator := ""
	for s := range n.Strings(o.Types...) {
		text := s.Data
		if o.Strip {
			if text = strip(text); text == "" {
				continue
			}
		}
		b.WriteString(separator)
		b.WriteString(text)
		separator = o.Separator
	}
	return b.String()
}

// Strings iterates over the strings in n that have one of the types. Without
// types it uses the same strings as Text.
func (n *Node) Strings(types ...NodeType) iter.Seq[*Node] {
	if len(types) == 0 {
		types = textTypes
		if n.strings != nil {
			types = n.strings
		}
	}
	return func(yield func(*Node) bool) {
		if n.IsString() {
			if n.Data != "" && slices.Contains(types, n.Type) {
				yield(n)
			}
			return
		}
		for d := range n.Descendants() {
			if d.IsString() && slices.Contains(types, d.Type) && !yield(d) {
				return
			}
		}
	}
}

// StrippedStrings iterates over the text in n without the white space around
// every string. It leaves out strings that have nothing else.
func (n *Node) StrippedStrings() iter.Seq[string] {
	return func(yield func(string) bool) {
		for s := range n.Strings() {
			if text := strip(s.Data); text != "" && !yield(text) {
				return
			}
		}
	}
}

// OnlyString returns the string in n if there is nothing else in it, even if
// that is deeper down, as in <a><b>text</b></a>. Otherwise it returns nil. The
// only string of a string is the string itself.
func (n *Node) OnlyString() *Node {
	for !n.IsString() {
		if n.length != 1 {
			return nil
		}
		n = n.first
	}
	return n
}

// isSpace reports whether Python calls a character white space. That is a few
// more than unicode.IsSpace.
func isSpace(r rune) bool { return unicode.IsSpace(r) || 0x1C <= r && r <= 0x1F }

func strip(s string) string { return strings.TrimFunc(s, isSpace) }
