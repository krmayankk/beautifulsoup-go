package soup

import (
	"strings"

	"github.com/krmayankk/beautifulsoup-go/engine"
)

// html5lib is the parser HTML5Lib. The package engine does most of the work.
type html5lib struct{}

func (html5lib) Name() string { return string(HTML5Lib) }

func (html5lib) Features() []string { return []string{"html5lib", "permissive", "html5", "html"} }

func (html5lib) Prepare(page Page, o *Options) []Attempt {
	if o.DeclaredEncoding != "" {
		o.warn(UselessOption, "the parser html5lib does not support DeclaredEncoding")
	}
	if len(o.ExcludeEncodings) > 0 {
		o.warn(UselessOption, "the parser html5lib does not support ExcludeEncodings")
	}
	if page.looksLikeXML() {
		o.warn(XMLParsedAsHTML, xmlMessage)
	}
	return []Attempt{{Page: page}}
}

func (html5lib) Build(a Attempt, doc *Node, o *Options) error {
	if o.ParseOnly != nil {
		o.warn(UselessOption, "the parser html5lib does not support ParseOnly, so it reads the whole page")
	}
	if a.Page.Bytes == nil {
		copyTree(engine.Parse(a.Page.Text, engine.Options{Scripting: o.Scripting}), doc, !o.NoLineNumbers)
		return nil
	}
	stream := newWebStream(a.Page.Bytes, o.Encoding)
	for {
		changed := false
		tree := engine.Parse(stream.text(), engine.Options{Scripting: o.Scripting, Meta: func(meta *engine.Node) bool {
			changed = stream.change(meta)
			return changed
		}})
		if !changed {
			copyTree(tree, doc, !o.NoLineNumbers)
			doc.info.Encoding = stream.name
			return nil
		}
	}
}

// copyTree copies a tree of the engine into an empty document. As in the
// original, the contents of a <template> are its children, and texts in tags such
// as <script> have no type of their own.
func copyTree(from *engine.Node, doc *Node, lines bool) {
	to := doc
	children := func(n *engine.Node) *engine.Node {
		if n.Content != nil {
			return n.Content.FirstChild
		}
		return n.FirstChild
	}
	// The walk does not call itself, because a tree can be very deep. The open
	// nodes are kept in a list, because the contents of a <template> do not know
	// their parent.
	var open []*engine.Node
	for c := children(from); ; {
		for c == nil {
			if len(open) == 0 {
				// In the original a doctype at the start is not linked to the
				// document, but everything else is.
				doc.linked = doc.first.Type != DoctypeNode
				return
			}
			c = open[len(open)-1].NextSibling
			open = open[:len(open)-1]
			to = to.parent
		}
		n := convert(c, doc.conf)
		if lines {
			n.Line, n.Column = c.Line, c.Column
		}
		to.link(n, nil)
		if first := children(c); first != nil {
			open = append(open, c)
			c, to = first, n
		} else {
			c = c.NextSibling
		}
	}
}

// convert copies one node of the engine without its children.
func convert(n *engine.Node, conf *config) *Node {
	switch n.Type {
	case engine.TextNode:
		return NewString(TextNode, n.Data)
	case engine.CommentNode:
		return NewString(CommentNode, n.Data)
	case engine.DoctypeNode:
		return NewString(DoctypeNode, doctype(n.Data, n.PublicID, n.SystemID))
	}
	var attrs Attributes
	for _, a := range n.Attrs {
		var name AttrName
		if a.Namespace != "" {
			prefix, local, ok := strings.Cut(a.Name, ":")
			if !ok {
				prefix, local = "", a.Name
			}
			name = AttrName{prefix, local, a.Namespace}
		}
		attrs.list = append(attrs.list, Attribute{Key: a.Name, Name: name, Value: a.Value})
	}
	tag := conf.newTag(n.Data, attrs)
	tag.Namespace = n.Namespace
	return tag
}

// doctype returns the text of a doctype. The identifiers are nil if they are
// not there.
func doctype(name string, public, system *string) string {
	switch {
	case public != nil && system != nil:
		return name + ` PUBLIC "` + *public + `" "` + *system + `"`
	case public != nil:
		return name + ` PUBLIC "` + *public + `"`
	case system != nil:
		return name + ` SYSTEM "` + *system + `"`
	}
	return name
}
