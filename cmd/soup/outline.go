package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	soup "github.com/krmayankk/beautifulsoup-go"
)

// The outline of a page is what a model needs to find a selector: the tags with
// their attributes and the start of their texts. The system prompt of soup ask
// explains how it is written.

const (
	maxText   = 500    // characters of a text, if there is enough space
	maxValue  = 200    // characters of the value of an attribute
	maxDepth  = 100000 // tags inside each other
	maxIndent = 30
)

// part is a tag or a text.
type part struct {
	name     string // empty for a text
	text     string
	attrs    [][2]string
	kind     string // what repeated siblings have in common
	children []*part

	heading  bool // whether it is a heading
	headings bool // whether it is one or contains some

	// These are about the siblings of the same kind.
	index      int  // the position among them
	last       bool // whether none follows
	freshIndex int  // the position among those that have something new in them, or none
	headIndex  int  // the position among those with headings
}

const none = math.MaxInt

// outline is a page without everything that is never shown.
type outline struct {
	root   *part
	widest int // the most siblings of the same kind
}

func newOutline(doc *soup.Node) *outline {
	o := &outline{root: &part{}}
	o.addChildren(o.root, doc, 0)
	return o
}

var skippedTags = set(`script style svg link base`)

// Attributes that say how something looks or loads, but not what it is.
var skippedAttributes = set(`style srcset sizes nonce integrity crossorigin loading decoding fetchpriority
	referrerpolicy width height autocomplete tabindex cellpadding cellspacing border`)

var headingTags = set(`h1 h2 h3 h4 h5 h6 title`)

func set(words string) map[string]bool {
	m := make(map[string]bool)
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

func (o *outline) addChildren(p *part, n *soup.Node, depth int) {
	for c := range n.Children() {
		var child *part
		switch {
		case c.Type == soup.TextNode || c.Type == soup.CDataNode:
			if text := visible(c.Data); text != "" {
				child = &part{text: cut(text, maxText)}
			}
		case c.Type != soup.TagNode || skippedTags[c.Name]:
		case c.Name == "head":
			if title := c.Find("title"); title != nil {
				child = o.newTag(title, depth)
			}
		case depth >= maxDepth:
			child = &part{text: "…"}
		default:
			child = o.newTag(c, depth)
		}
		if child != nil {
			p.children = append(p.children, child)
			p.headings = p.headings || child.headings
		}
	}
	p.children = slices.Clip(p.children)
	o.compare(p.children)
}

func (o *outline) newTag(n *soup.Node, depth int) *part {
	p := &part{name: cut(visible(n.Name), 60)}
	if n.Prefix != "" {
		p.name = cut(visible(n.Prefix+":"+n.Name), 60)
	}
	role, _ := n.Attr("role")
	p.heading = headingTags[n.Name] || role == "heading"
	p.headings = p.heading
	p.kind = p.name
	inputType, _ := n.Attr("type")
	secret := n.Name == "input" && (strings.EqualFold(inputType, "hidden") || strings.EqualFold(inputType, "password"))
	for a := range n.Attrs.All() {
		name := strings.ToLower(visible(a.Key))
		if skippedAttributes[name] || strings.HasPrefix(name, "on") || name == "" {
			continue
		}
		if len(p.attrs) == 20 {
			p.attrs = append(p.attrs, [2]string{"…", ""})
			break
		}
		value := a.String()
		switch {
		case secret && name == "value", isSecretName(name),
			strings.HasPrefix(name, "data-") && (len(value) > 100 || strings.Contains(value, "{")):
			value = "…"
		case strings.HasPrefix(strings.TrimSpace(value), "data:"):
			value = "data:…"
		case name == "src" || name == "poster":
			if before, _, ok := strings.Cut(value, "?"); ok {
				value = before + "?…"
			}
		}
		value = cutValue(name, visible(value), maxValue)
		p.attrs = append(p.attrs, [2]string{cut(visible(a.Key), 60), value})
		if name == "class" {
			// Pages number some classes, as in "post-17 post".
			p.kind += "." + strings.Map(func(r rune) rune {
				if unicode.IsDigit(r) {
					return -1
				}
				return r
			}, value)
		}
	}
	o.addChildren(p, n, depth+1)
	return p
}

func isSecretName(name string) bool {
	for _, w := range []string{"token", "csrf", "secret", "password", "session"} {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

// cutValue shortens a value. In a list of classes, it cuts between two of them.
func cutValue(name, value string, limit int) string {
	short := cut(value, limit)
	if i := strings.LastIndexByte(short, ' '); name == "class" && short != value && i > 0 {
		return short[:i] + " …"
	}
	return short
}

// compare finds out which siblings are repeated.
func (o *outline) compare(siblings []*part) {
	type group struct {
		size, fresh, heads int
		last               *part
		seen               map[string]bool
	}
	groups := make(map[string]*group)
	for _, p := range siblings {
		g := groups[p.kind]
		if g == nil {
			g = &group{}
			groups[p.kind] = g
		}
		p.index, p.freshIndex, p.headIndex = g.size, none, none
		if p.headings {
			p.headIndex = g.heads
			g.heads++
		}
		if g.size == 1 {
			g.seen = make(map[string]bool)
			g.last.addNew(g.seen, 5)
		}
		if g.size > 0 && p.addNew(g.seen, 5) {
			p.freshIndex = g.fresh
			g.fresh++
		}
		g.last = p
		g.size++
		o.widest = max(o.widest, g.size)
	}
	for _, g := range groups {
		g.last.last = true
	}
}

// addNew adds the kinds of tags and attributes in p to those that were seen, and
// reports whether there is a new one.
func (p *part) addNew(seen map[string]bool, depth int) (fresh bool) {
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			fresh = true
		}
	}
	add(p.kind)
	for _, a := range p.attrs {
		add(p.name + " " + a[0])
	}
	if depth > 0 {
		for _, c := range p.children {
			if c.name != "" && c.addNew(seen, depth-1) {
				fresh = true
			}
		}
	}
	return fresh
}

// detail says how much of a page is shown.
type detail struct {
	// Of siblings of the same kind, these many are shown from the start, and
	// also the last one,
	first int
	// these many more that have something new in them,
	fresh int
	// and the headings of these many others.
	heads int
	// The number of characters of a text and of a value.
	text, value int
}

// text returns the outline with at most limit characters.
func (o *outline) text(limit int) string {
	all := o.widest
	full := detail{all, all, all, maxText, maxValue}
	if lines, ok := o.lines(full, limit); ok {
		return join(lines)
	}
	// Repeated siblings go first, then long texts, and headings last.
	for _, d := range []detail{
		{3, all, all, maxText, maxValue},
		{3, all, all, 200, 150},
		{3, 10, all, 100, 100},
		{3, 3, all, 60, 80},
		{3, 3, 100, 60, 80},
		{3, 1, 20, 60, 80},
		{2, 1, 5, 40, 60},
		{1, 0, 1, 40, 60},
	} {
		best, ok := o.lines(d, limit)
		if !ok {
			continue
		}
		// That was a large step. Take back what is not needed, in the opposite
		// order.
		grow := func(value *int, most int) {
			low, high := *value, most
			for low < high {
				*value = low + (high-low+1)/2
				if lines, ok := o.lines(d, limit); ok {
					best, low = lines, *value
				} else {
					high = *value - 1
				}
			}
			*value = low
		}
		grow(&d.heads, full.heads)
		grow(&d.text, full.text)
		grow(&d.value, full.value)
		grow(&d.fresh, full.fresh)
		grow(&d.first, full.first)
		return join(best)
	}
	lines, _ := o.lines(detail{1, 0, 1, 40, 60}, none)
	return join(choose(lines, limit))
}

// line is a line of the outline.
type line struct {
	depth   int
	text    string
	size    int // in characters, with the space in front and the line break
	heading bool
	parent  int // the line of the tag around it, or -1
}

func join(lines []line) string {
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(indent(l.depth))
		b.WriteString(l.text)
	}
	return b.String()
}

func indent(depth int) string {
	if depth <= maxIndent {
		return strings.Repeat(" ", depth)
	}
	return fmt.Sprintf("%s{%d} ", strings.Repeat(" ", maxIndent), depth)
}

// writer makes the lines.
type writer struct {
	detail
	lines []line
	left  int // characters; below 0 it stops
}

func (o *outline) lines(d detail, limit int) ([]line, bool) {
	w := &writer{detail: d, left: limit}
	w.children(o.root.children, 0, -1, false, false)
	return w.lines, w.left >= 0
}

// add adds a line and returns its position.
func (w *writer) add(depth int, text string, heading bool, parent int) int {
	size := len(indent(depth)) + utf8.RuneCountInString(text) + 1
	const maxLines = 1000000
	if w.left -= size; len(w.lines) >= maxLines {
		w.left = -1
	}
	if w.left >= 0 {
		w.lines = append(w.lines, line{depth, text, size, heading, parent})
	}
	return len(w.lines) - 1
}

// children writes siblings. With onlyHeadings, it leaves out everything that is
// not part of a heading.
func (w *writer) children(siblings []*part, depth, parent int, onlyHeadings, inHeading bool) {
	var cut []*part // the kinds that were left out since the last line
	count := 0
	mark := func() {
		if count == 0 {
			return
		}
		text := "…"
		if !onlyHeadings {
			names := make([]string, 0, 4)
			for _, p := range cut {
				if len(names) == 3 {
					names = append(names, "…")
					break
				}
				names = append(names, p.label())
			}
			text = fmt.Sprintf("… %d more: %s", count, strings.Join(names, ", "))
		}
		w.add(depth, text, false, parent)
		cut, count = nil, 0
	}
	for _, p := range siblings {
		if w.left < 0 {
			return
		}
		shown := p.index < w.first || p.last || p.freshIndex < w.fresh
		withHeadings := p.headings && (shown || p.headIndex < w.heads)
		switch {
		case withHeadings && (onlyHeadings || !shown):
			mark()
			w.part(p, depth, parent, true, inHeading)
		case shown && !onlyHeadings:
			mark()
			w.part(p, depth, parent, false, inHeading)
		default:
			count++
			if len(cut) < 4 && !slices.ContainsFunc(cut, func(c *part) bool { return c.kind == p.kind }) {
				cut = append(cut, p)
			}
		}
	}
	mark()
}

// part writes a text or a tag with everything in it.
func (w *writer) part(p *part, depth, parent int, onlyHeadings, inHeading bool) {
	if p.name == "" {
		w.add(depth, "| "+w.shortText(p, inHeading), inHeading, parent)
		return
	}
	// Tags with nothing but another tag in them share a line with it.
	const longLine = 300
	var b strings.Builder
	tag, times := "", 0
	flush := func() {
		if times > 3 {
			fmt.Fprintf(&b, "%s{×%d}", tag, times)
		} else {
			b.WriteString(strings.Repeat(tag, times))
		}
	}
	for {
		next := p.tag(w.value)
		if next != tag {
			flush()
			tag, times = next, 0
		}
		times++
		if p.heading {
			inHeading, onlyHeadings = true, false
		}
		if len(p.children) != 1 || p.children[0].name == "" || b.Len() > longLine {
			break
		}
		p = p.children[0]
	}
	flush()
	rest := p.children
	if len(rest) > 0 && rest[0].name == "" && !onlyHeadings {
		b.WriteString(w.shortText(rest[0], inHeading))
		rest = rest[1:]
	}
	position := w.add(depth, b.String(), inHeading, parent)
	w.children(rest, depth+1, position, onlyHeadings, inHeading)
}

func (w *writer) shortText(p *part, inHeading bool) string {
	if inHeading {
		return cut(p.text, max(w.text, 150))
	}
	return cut(p.text, w.text)
}

func (p *part) tag(limit int) string {
	var b strings.Builder
	b.WriteString("<" + p.name)
	size := 0
	for _, a := range p.attrs {
		if size += len(a[0]) + len(a[1]); size > 1500 {
			b.WriteString(" …")
			break
		}
		b.WriteString(" " + a[0])
		if a[1] != "" {
			b.WriteString(`="` + strings.ReplaceAll(cutValue(a[0], a[1], limit), `"`, `\"`) + `"`)
		}
	}
	b.WriteByte('>')
	return b.String()
}

// label names a kind of tag.
func (p *part) label() string {
	if p.name == "" {
		return "text"
	}
	short := &part{name: p.name}
	for _, a := range p.attrs {
		if a[0] == "class" {
			short.attrs = append(short.attrs, a)
		}
	}
	return short.tag(60)
}

// choose is for pages in which too much is there only once. It keeps lines with
// headings first, and then those that are the least deep. A line is only kept
// together with those of the tags around it.
func choose(lines []line, limit int) []line {
	keep := make([]bool, len(lines))
	// Something is cut next to each kept line at most once, which needs a mark.
	const mark = maxIndent + 14
	left := limit - mark
	add := func(i, reserve int) bool {
		var missing []int
		size := 0
		for ; i >= 0 && !keep[i]; i = lines[i].parent {
			missing = append(missing, i)
			if size += lines[i].size + mark; size > left-reserve {
				return false
			}
		}
		for _, j := range missing {
			keep[j] = true
		}
		left -= size
		return true
	}
	order := make([]int, len(lines))
	for i := range lines {
		order[i] = i
		// A few other lines have to show what is around so many headings.
		if lines[i].heading && !add(i, limit/8) {
			break
		}
	}
	slices.SortStableFunc(order, func(i, j int) int { return lines[i].depth - lines[j].depth })
	for _, i := range order {
		if !add(i, 0) && left < 2*mark {
			break
		}
	}

	var chosen []line
	cutting := false
	for i, l := range lines {
		if keep[i] {
			chosen = append(chosen, l)
		} else if !cutting {
			chosen = append(chosen, line{depth: l.depth, text: "…"})
		}
		cutting = !keep[i]
	}
	return chosen
}
