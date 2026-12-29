package soup

import (
	"slices"
	"strings"
)

// Formatter changes how HTML is printed.
type Formatter struct {
	// Escape is called for every text and every value of an attribute, except
	// for text in the RawText tags. Nil leaves everything as it is, which can
	// give wrong HTML. There are ready functions, such as EscapeHTML.
	Escape func(string) string
	// RawText names the tags in which text is never escaped. Nil stands for
	// script and style, or for none if XML is true.
	RawText []string
	// XML prints by the rules of XML.
	XML bool
	// OpenVoid prints tags without contents as <br> instead of <br/>.
	OpenVoid bool
	// ShortEmpty prints an attribute with an empty value as a name only, such
	// as <option selected>.
	ShortEmpty bool
	// Attributes returns the attributes of a tag to print. Nil stands for all of
	// them, in the order of the alphabet.
	Attributes func(*Node) []Attribute

	indent    string
	hasIndent bool
}

// The ready formatters.
var (
	// Minimal is the usual one. It escapes only what has to be escaped.
	Minimal = Formatter{Escape: EscapeXML}
	// Named uses names such as "&eacute;" for all characters that have one.
	Named = Formatter{Escape: EscapeHTML}
	// HTML5 does the same, but prints the shorter forms that HTML5 allows.
	HTML5 = Formatter{Escape: EscapeHTML5, OpenVoid: true, ShortEmpty: true}
	// Unescaped escapes nothing, which can give wrong HTML.
	Unescaped = Formatter{}
)

// FormatterByName returns one of the ready formatters by the name that Beautiful
// Soup has for it: "minimal", "html", "html5", "html5-4.12" or "none".
func FormatterByName(name string) (f Formatter, ok bool) {
	switch name {
	case "minimal":
		return Minimal, true
	case "html":
		return Named, true
	case "html5":
		return HTML5, true
	case "html5-4.12": // as in the versions before 4.13
		return Formatter{Escape: EscapeHTML, OpenVoid: true, ShortEmpty: true}, true
	case "none":
		return Unescaped, true
	}
	return Formatter{}, false
}

// WithIndent returns a copy of f that indents every level by a number of spaces,
// or by a string such as "\t", when the page is made pretty. Nil and numbers
// below 1 stand for no indentation. Without this method, and for values of other
// types, it is one space.
func (f Formatter) WithIndent(indent any) Formatter {
	f.indent, f.hasIndent = "", true
	switch v := indent.(type) {
	case nil:
	case int:
		f.indent = strings.Repeat(" ", max(v, 0))
	case string:
		f.indent = v
	default:
		f.hasIndent = false
	}
	return f
}

func (f *Formatter) indentation() string {
	if f.hasIndent {
		return f.indent
	}
	return " "
}

// attributes returns the attributes of n as they are to be printed.
func (f *Formatter) attributes(n *Node) []Attribute {
	if f.Attributes != nil {
		return f.Attributes(n)
	}
	attrs := slices.SortedFunc(n.Attrs.All(), func(a, b Attribute) int { return strings.Compare(a.Key, b.Key) })
	if f.ShortEmpty {
		for i := range attrs {
			if _, list := attrs[i].Value.([]string); !list && attrs[i].String() == "" {
				attrs[i].Value = nil
			}
		}
	}
	return attrs
}

func (f *Formatter) escape(s string) string {
	if f.Escape == nil {
		return s
	}
	return f.Escape(s)
}

// text returns the text of a string as it is printed.
func (f *Formatter) text(n *Node) string {
	text := n.Data
	if n.parent == nil || !f.isRaw(n.parent.Name) {
		text = f.escape(text)
	}
	if m, ok := marks[n.Type]; ok {
		// Only text is escaped. The original calls the function here too, but
		// does not use the result.
		return m[0] + n.Data + m[1]
	}
	return text
}

func (f *Formatter) isRaw(tag string) bool {
	if f.RawText == nil {
		return !f.XML && (tag == "script" || tag == "style")
	}
	return slices.Contains(f.RawText, tag)
}

// marks are what stands around strings that are not text.
var marks = map[NodeType][2]string{
	CDataNode:                 {"<![CDATA[", "]]>"},
	CommentNode:               {"<!--", "-->"},
	DeclarationNode:           {"<?", "?>"},
	DoctypeNode:               {"<!DOCTYPE ", ">\n"},
	ProcessingInstructionNode: {"<?", ">"},
}
