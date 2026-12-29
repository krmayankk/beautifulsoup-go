package engine

import (
	"io"
	"slices"
	"strings"
)

// Dump writes the tree below n in the format of html5lib-tests: one line for
// every node and attribute, each starting with "| ", and each level indented
// by two more spaces.
//
// Every node or attribute is one call of w.Write. The indentation makes the
// dump of a very deep tree huge, so it is never held in memory as a whole.
func (n *Node) Dump(w io.Writer) error {
	d := dumper{w: w}
	d.children(n, 0)
	return d.err
}

type dumper struct {
	w   io.Writer
	buf []byte
	err error // the first one
}

func (d *dumper) children(n *Node, depth int) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case DoctypeNode:
			ids := ""
			if public, system := deref(c.PublicID), deref(c.SystemID); public != "" || system != "" {
				ids = ` "` + public + `" "` + system + `"`
			}
			d.line(depth, "<!DOCTYPE ", c.Data, ids, ">")
		case TextNode:
			d.line(depth, `"`, c.Data, `"`)
		case CommentNode:
			d.line(depth, "<!-- ", c.Data, " -->")
		case ElementNode:
			d.line(depth, "<", prefix(c.Namespace), c.Data, ">")
			d.attrs(c.Attrs, depth+1)
			if c.Content != nil {
				d.line(depth+1, "content")
				d.children(c.Content, depth+2)
			}
			d.children(c, depth+1)
		}
	}
}

func (d *dumper) attrs(attrs []Attr, depth int) {
	type line struct{ name, value string }
	lines := make([]line, len(attrs))
	for i, a := range attrs {
		name := a.Name
		if a.Namespace != "" {
			name = prefix(a.Namespace) + name[strings.IndexByte(name, ':')+1:]
		}
		lines[i] = line{name, a.Value}
	}
	slices.SortFunc(lines, func(a, b line) int { return compareUTF16(a.name, b.name) })
	for _, l := range lines {
		d.line(depth, l.name, `="`, l.value, `"`)
	}
}

func (d *dumper) line(depth int, parts ...string) {
	const spaces = "                                                                "
	if d.err != nil {
		return
	}
	d.buf = append(d.buf[:0], "| "...)
	for n := 2 * depth; n > 0; n -= len(spaces) {
		d.buf = append(d.buf, spaces[:min(n, len(spaces))]...)
	}
	for _, p := range parts {
		d.buf = append(d.buf, p...)
	}
	d.buf = append(d.buf, '\n')
	_, d.err = d.w.Write(d.buf)
}

// prefix is what the format puts in front of names in a namespace.
func prefix(namespace string) string {
	switch namespace {
	case SVGNamespace:
		return "svg "
	case MathMLNamespace:
		return "math "
	case XLinkNamespace:
		return "xlink "
	case XMLNamespace:
		return "xml "
	case XMLNSNamespace:
		return "xmlns "
	}
	return ""
}

// compareUTF16 compares two strings by their UTF-16 code units. That is the
// order of the bytes of UTF-8, except that characters above U+FFFF come before
// U+E000 to U+FFFF, because UTF-16 writes them as surrogates.
func compareUTF16(a, b string) int {
	for i := 0; i < min(len(a), len(b)); i++ {
		if x, y := a[i], b[i]; x != y {
			if x >= 0xEE && y >= 0xEE && (x >= 0xF0) != (y >= 0xF0) {
				x, y = y, x
			}
			return int(x) - int(y)
		}
	}
	return len(a) - len(b)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
