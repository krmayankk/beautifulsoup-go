package soup

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/krmayankk/beautifulsoup-go/internal/charset"
)

// PrintOptions change how a page is printed.
type PrintOptions struct {
	// Formatter is Minimal if it is nil.
	Formatter *Formatter
	// Pretty puts every tag and every string on a line of its own. That adds
	// white space, which can change how the page looks.
	Pretty bool
	// Inner leaves out the tag itself, and prints only what is in it.
	Inner bool
	// Encoding is the one that the result will have, or utf-8 if it is empty.
	// If the page names its encoding in a <meta> tag, that is changed to it.
	Encoding string
	// KeepMeta leaves the encoding in <meta> tags as it was.
	KeepMeta bool
	// Strict makes Encode fail if a character does not exist in the encoding.
	// Otherwise it writes a reference such as "&#9731;".
	Strict bool
}

// String returns the HTML of a tag or document, and the plain text of a string.
func (n *Node) String() string {
	if n.IsString() {
		return n.Data
	}
	return n.HTML()
}

// HTML returns n as it is written in a page. Attributes come in the order of
// the alphabet.
func (n *Node) HTML() string { return n.Format(Minimal) }

// Format does the same as HTML with another Formatter.
func (n *Node) Format(f Formatter) string { return n.Print(PrintOptions{Formatter: &f}) }

// InnerHTML returns the HTML of what is in n.
func (n *Node) InnerHTML() string { return n.Print(PrintOptions{Inner: true}) }

// Prettify returns the HTML with every tag and every string on a line of its
// own. That adds white space, which can change how the page looks.
func (n *Node) Prettify() string { return n.Print(PrintOptions{Pretty: true}) }

// Print does the same as HTML in other ways.
func (n *Node) Print(o PrintOptions) string {
	p := printer{format: Minimal, pretty: o.Pretty, encoding: cmp.Or(o.Encoding, "utf-8"), keepMeta: o.KeepMeta}
	if o.Formatter != nil {
		p.format = *o.Formatter
	}
	if root := n.root(); root.info != nil && root.info.XML {
		p.format.XML = true
		if root == n && !o.Inner {
			p.b.WriteString(`<?xml version="1.0"`)
			if !o.KeepMeta && !slices.Contains(pythonEncodings, p.encoding) {
				p.b.WriteString(` encoding="` + p.encoding + `"`)
			}
			p.b.WriteString("?>\n")
		}
	}
	p.print(n, !n.Hidden && !o.Inner)
	return p.b.String()
}

// Encode does the same as Print, but returns the page in the encoding. The names
// of encodings are those of Python.
func (n *Node) Encode(o PrintOptions) ([]byte, error) {
	name := cmp.Or(o.Encoding, "utf-8")
	e, err := charset.Lookup(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrUnknownEncoding, name)
	}
	page, err := e.Encode(n.Print(o), o.Strict)
	if err != nil {
		return nil, fmt.Errorf("soup: %w", err)
	}
	return page, nil
}

func (n *Node) root() *Node {
	for n.parent != nil {
		n = n.parent
	}
	return n
}

type printer struct {
	b      strings.Builder
	format Formatter
	pretty bool

	encoding string // goes into <meta> tags
	keepMeta bool

	level int   // how far to indent
	exact *Node // the open tag in which white space has to stay as it is
}

// print writes everything in n, and n itself if self is true. It does not call
// itself, so that a very deep tree is no problem.
func (p *printer) print(n *Node, self bool) {
	if n.IsString() {
		p.piece(p.format.text(n), true, true)
		return
	}
	c := n
	if self {
		p.start(n)
	}
	for {
		if c.first != nil {
			c = c.first
		} else {
			for c != n && c.next == nil {
				c = c.parent
				if c != n || self {
					p.end(c)
				}
			}
			if c == n {
				return
			}
			c = c.next
		}
		if c.IsString() {
			p.piece(p.format.text(c), p.exact == nil, p.exact == nil)
		} else {
			p.start(c)
		}
	}
}

// start writes a start tag, and the end tag too if there is nothing in between.
func (p *printer) start(n *Node) {
	if n.IsVoid() {
		p.piece(p.tag(n), p.exact == nil, p.exact == nil)
		return
	}
	after := p.exact == nil
	if after && !n.shouldPrettyPrint() {
		p.piece(p.tag(n), true, false)
		p.exact = n
	} else {
		p.piece(p.tag(n), after, after)
	}
	p.level++
	if n.first == nil {
		p.end(n)
	}
}

func (p *printer) end(n *Node) {
	p.level--
	before := p.exact == nil
	if p.exact == n {
		p.exact = nil
	}
	if n.Hidden {
		return
	}
	p.piece("</"+n.fullName()+">", before, p.exact == nil)
}

// piece writes a tag or string. If the page is made pretty, before and after
// say whether a line may start and end there.
func (p *printer) piece(s string, before, after bool) {
	if p.pretty && (before || after) {
		if s = strip(s); s == "" {
			return
		}
		if before {
			for range p.level {
				p.b.WriteString(p.format.indentation())
			}
		}
		if after {
			s += "\n"
		}
	}
	p.b.WriteString(s)
}

// shouldPrettyPrint reports whether white space may be added in n.
func (n *Node) shouldPrettyPrint() bool { return n.conf == nil || !n.conf.keepSpace[n.Name] }

func (n *Node) fullName() string {
	if n.Prefix != "" {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

// tag returns a start tag.
func (p *printer) tag(n *Node) string {
	if n.Hidden {
		return ""
	}
	var b strings.Builder
	b.WriteString("<")
	b.WriteString(n.fullName())
	for _, a := range p.format.attributes(n) {
		b.WriteString(" ")
		b.WriteString(a.Key)
		if a.Value == nil {
			continue
		}
		value := a.String()
		if v, ok := a.Value.(encodingValue); ok && !p.keepMeta {
			value = v.substitute(p.encoding)
		}
		b.WriteString("=")
		b.WriteString(QuoteAttr(p.format.escape(value)))
	}
	if n.IsVoid() && !p.format.OpenVoid {
		b.WriteString("/")
	}
	b.WriteString(">")
	return b.String()
}
