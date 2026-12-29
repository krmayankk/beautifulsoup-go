package engine

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Options change how a page is read.
type Options struct {
	// Scripting reads the page as a browser does that runs scripts. The
	// scripts are not run, but the contents of <noscript> become plain text.
	Scripting bool
	// Meta is called for every <meta> outside of foreign content, because it
	// can name the encoding of the page. If it returns true, reading stops
	// there. Nil is allowed.
	Meta func(*Node) (stop bool)
}

// Parse reads a page and returns its document. There is no wrong HTML: every
// text becomes a tree, the same one that a browser would build.
func Parse(html string, options Options) *Node {
	b := newBuilder(html, options)
	b.run()
	return b.doc
}

// ParseFragment reads HTML as if it were set as the innerHTML of the element
// context. It returns a DocumentNode that holds the result, and does not change
// context.
func ParseFragment(html string, context *Node, options Options) *Node {
	b := newBuilder(html, options)
	b.context = context
	if context.Namespace == HTMLNamespace {
		b.z.State = b.contentState(context.Data)
	}
	root := &Node{Type: ElementNode, Data: "html", Namespace: HTMLNamespace}
	b.doc.AppendChild(root)
	b.push(root)
	if context.isHTML("template") {
		b.templateModes = append(b.templateModes, inTemplate)
	}
	b.resetMode()
	for n := context; n != nil && b.form == nil; n = n.Parent {
		if n.isHTML("form") {
			b.form = n
		}
	}
	b.run()

	result := &Node{Type: DocumentNode}
	for root.FirstChild != nil {
		result.AppendChild(root.FirstChild)
	}
	return result
}

// builder turns tokens into a tree, as in the section "Tree construction" of
// the HTML standard. The names follow those of the standard.
type builder struct {
	z       *Tokenizer
	doc     *Node
	context *Node // of a fragment, or else nil
	options Options

	mode, originalMode mode
	templateModes      []mode

	stack []*Node // the open elements, starting with <html>
	// opened counts the open HTML elements by name. In a deep tree that saves
	// long searches for an element that is not there.
	opened map[string]int

	// formatting is the list of active formatting elements, such as <b>, that
	// go on after a wrongly placed end tag. A nil is a marker.
	formatting []*Node

	head, form *Node

	quirks     bool
	framesetOK bool
	foster     bool // put what does not belong into a table in front of it
	skipLF     bool // the next token loses its first character if that is a line feed
	tableText  strings.Builder

	// at is the offset behind what was read last, and where is its line and column.
	at    int
	where position

	stopped bool // by Options.Meta

	// text collects the data of textNode, the text node written to last. A
	// text can come in very many small pieces.
	textNode *Node
	text     []byte
}

func newBuilder(html string, options Options) *builder {
	return &builder{
		z:          NewTokenizer(html),
		doc:        &Node{Type: DocumentNode},
		options:    options,
		opened:     make(map[string]int),
		framesetOK: true,
	}
}

func (b *builder) run() {
	for {
		n := b.adjustedCurrent()
		b.z.AllowCDATA = n != nil && n.Namespace != HTMLNamespace
		t := b.z.Next()
		skipLF := b.skipLF
		b.skipLF = false
		if t.Type != TextToken {
			b.at = t.End
			b.dispatch(&t)
			if t.Type == EOFToken || b.stopped {
				break
			}
			continue
		}
		if skipLF {
			t.Data = strings.TrimPrefix(t.Data, "\n")
		}
		for t.Data != "" {
			// Some modes treat white space in a different way. They get it
			// in pieces of their own.
			piece := t
			if b.mode.splitsText() && !b.isForeign(&t) {
				piece.Data = t.Data[:runLength(t.Data)]
			}
			b.at = t.End
			if n := runLength(t.Data); isSpace(t.Data[0]) || t.Data[0] == 0 {
				// html5lib reads these characters on their own too.
				b.at -= len(t.Data) - n
			}
			t.Data = t.Data[len(piece.Data):]
			b.dispatch(&piece)
		}
	}
	b.flushText()
	for _, n := range b.stack {
		n.open = false
	}
}

// runLength returns how long the text starts with characters of the same kind:
// white space, U+0000, or anything else.
func runLength(s string) int {
	kind := func(c byte) int {
		switch {
		case isSpace(c):
			return 0
		case c == 0:
			return 1
		}
		return 2
	}
	i := 1
	for i < len(s) && kind(s[i]) == kind(s[0]) {
		i++
	}
	return i
}

func isBlank(s string) bool {
	return strings.Trim(s, " \n\t\f") == ""
}

// dispatch hands a token to the rules for the current mode, again and again
// until one of them has dealt with it.
func (b *builder) dispatch(t *Token) {
	for {
		if b.isForeign(t) {
			if foreignContent(b, t) {
				return
			}
		} else if rules[b.mode](b, t) {
			return
		}
	}
}

// isForeign reports whether a token follows the rules for SVG and MathML.
func (b *builder) isForeign(t *Token) bool {
	n := b.adjustedCurrent()
	if n == nil || n.Namespace == HTMLNamespace || t.Type == EOFToken {
		return false
	}
	start, text := t.Type == StartTagToken, t.Type == TextToken
	switch {
	case n.isMathMLText() && (text || start && t.Data != "mglyph" && t.Data != "malignmark"),
		n.Namespace == MathMLNamespace && n.Data == "annotation-xml" && start && t.Data == "svg",
		n.isHTMLIntegration() && (text || start):
		return false
	}
	return true
}

// The stack of open elements.

func (b *builder) current() *Node { return b.stack[len(b.stack)-1] }

// adjustedCurrent is the current node, or the context of a fragment while
// nothing in the fragment is open. It is nil if there is neither.
func (b *builder) adjustedCurrent() *Node {
	switch {
	case len(b.stack) == 0:
		return nil
	case len(b.stack) == 1 && b.context != nil:
		return b.context
	}
	return b.current()
}

func (b *builder) push(n *Node) { b.pushAt(len(b.stack), n) }

func (b *builder) pushAt(i int, n *Node) {
	b.stack = slices.Insert(b.stack, i, n)
	b.count(n, 1)
}

func (b *builder) pop() { b.removeAt(len(b.stack) - 1) }

func (b *builder) removeAt(i int) {
	b.count(b.stack[i], -1)
	b.stack = slices.Delete(b.stack, i, i+1)
}

func (b *builder) count(n *Node, change int) {
	n.open = change > 0
	if n.Namespace == HTMLNamespace {
		b.opened[n.Data] += change
	}
}

// removeOpen takes n off the stack, wherever it is.
func (b *builder) removeOpen(n *Node) {
	if n.open {
		b.removeAt(b.indexOf(n))
	}
}

// indexOf returns the position of an open element, or -1. It looks from the
// end, where the element most likely is.
func (b *builder) indexOf(n *Node) int {
	for i := len(b.stack) - 1; i >= 0; i-- {
		if b.stack[i] == n {
			return i
		}
	}
	return -1
}

// popUntil closes elements up to and including an HTML element with one of the
// names.
func (b *builder) popUntil(names ...string) {
	for len(b.stack) > 0 {
		n := b.current()
		b.pop()
		if n.isHTML(names...) {
			return
		}
	}
}

// clearTo closes elements until the current one has one of the names. It is
// used with names of parts of tables.
func (b *builder) clearTo(names ...string) {
	for len(b.stack) > 1 && !b.current().isHTML("template", "html") && !b.current().isHTML(names...) {
		b.pop()
	}
}

// closeImplied closes elements whose end tags may be left out, except one.
func (b *builder) closeImplied(except string) {
	for n := b.current(); n.Namespace == HTMLNamespace && impliedEnds[n.Data] && n.Data != except; n = b.current() {
		b.pop()
	}
}

func (b *builder) hasOpen(names ...string) bool {
	for _, name := range names {
		if b.opened[name] > 0 {
			return true
		}
	}
	return false
}

// A scope says how far to look for an open element.
type scope int

const (
	usualScope scope = iota
	listScope
	buttonScope
	tableScope
	selectScope
)

// ends reports whether the search in the scope does not go beyond n.
func (s scope) ends(n *Node) bool {
	switch s {
	case tableScope:
		return n.isHTML("html", "table", "template")
	case selectScope:
		return !n.isHTML("optgroup", "option")
	case listScope:
		if n.isHTML("ol", "ul") {
			return true
		}
	case buttonScope:
		if n.isHTML("button") {
			return true
		}
	}
	if n.Namespace == HTMLNamespace {
		return scopeEnds[n.Data]
	}
	return n.isSpecial()
}

// inScope reports whether one of the names is open in the scope.
func (b *builder) inScope(s scope, names ...string) bool {
	if !b.hasOpen(names...) {
		return false
	}
	for i := len(b.stack) - 1; i >= 0; i-- {
		if b.stack[i].isHTML(names...) {
			return true
		}
		if s.ends(b.stack[i]) {
			return false
		}
	}
	return false
}

// isInScope reports whether this very element is open in the usual scope.
func (b *builder) isInScope(n *Node) bool {
	if !n.open {
		return false
	}
	for i := len(b.stack) - 1; i >= 0; i-- {
		if b.stack[i] == n {
			return true
		}
		if usualScope.ends(b.stack[i]) {
			return false
		}
	}
	return false
}

// Putting nodes into the tree.

// place finds out where a node goes that belongs into target: into parent, in
// front of its child next, or at the end if next is nil.
func (b *builder) place(target *Node) (parent, next *Node) {
	if b.foster && target.isHTML("table", "tbody", "tfoot", "thead", "tr") {
		parent = b.stack[0]
		for i := len(b.stack) - 1; i > 0; i-- {
			n := b.stack[i]
			if n.isHTML("template") {
				parent = n
				break
			}
			if n.isHTML("table") {
				if n.Parent != nil {
					return n.Parent, n
				}
				parent = b.stack[i-1]
				break
			}
		}
		target = parent
	}
	if target.Content != nil {
		target = target.Content
	}
	return target, nil
}

func (b *builder) insert(n *Node) {
	parent, next := b.place(b.current())
	parent.InsertBefore(n, next)
}

func (b *builder) insertText(s string) {
	if s == "" {
		return
	}
	parent, next := b.place(b.current())
	last := parent.LastChild
	if next != nil {
		last = next.PrevSibling
	}
	if last == nil || last.Type != TextNode {
		last = &Node{Type: TextNode}
		parent.InsertBefore(last, next)
	}
	if last != b.textNode {
		b.flushText()
		b.textNode = last
		b.text = append(b.text, last.Data...)
	}
	b.text = append(b.text, s...)
}

func (b *builder) flushText() {
	if b.textNode != nil {
		b.textNode.Data = string(b.text)
		b.textNode, b.text = nil, b.text[:0]
	}
}

func comment(t *Token) *Node { return &Node{Type: CommentNode, Data: t.Data} }

func newElement(name, namespace string, attrs []Attr) *Node {
	n := &Node{Type: ElementNode, Data: name, Namespace: namespace, Attrs: attrs}
	if n.isHTML("template") {
		n.Content = &Node{Type: DocumentNode}
	}
	return n
}

// position is a place in the normalised input.
type position struct{ offset, line, column int }

// locate notes in n where the reader is.
func (b *builder) locate(n *Node) {
	p := &b.where
	if b.at > p.offset {
		text := b.z.Input()[p.offset:b.at]
		if i := strings.LastIndexByte(text, '\n'); i >= 0 {
			p.line += strings.Count(text, "\n")
			p.column = 0
			text = text[i+1:]
		}
		p.column += utf8.RuneCountInString(text)
		p.offset = b.at
	}
	n.Line, n.Column = p.line+1, p.column-1
}

// open inserts an element for a start tag and leaves it open.
func (b *builder) open(t *Token) *Node {
	n := newElement(t.Data, HTMLNamespace, t.Attrs)
	b.locate(n)
	b.insert(n)
	b.push(n)
	return n
}

// openName does the same for a tag that is not in the page.
func (b *builder) openName(name string) *Node { return b.open(&Token{Data: name}) }

// openVoid inserts an element that has no contents.
func (b *builder) openVoid(t *Token) *Node {
	n := b.open(t)
	b.pop()
	return n
}

// openForeign inserts an SVG or MathML element.
func (b *builder) openForeign(t *Token, namespace string) {
	name := t.Data
	if namespace == SVGNamespace {
		if s, ok := svgTags[name]; ok {
			name = s
		}
	}
	for i := range t.Attrs {
		a := &t.Attrs[i]
		a.Namespace = foreignAttrs[a.Name]
		if namespace == MathMLNamespace && a.Name == "definitionurl" {
			a.Name = "definitionURL"
		} else if s, ok := svgAttrs[a.Name]; ok && namespace == SVGNamespace {
			a.Name = s
		}
	}
	n := newElement(name, namespace, t.Attrs)
	b.locate(n)
	b.insert(n)
	if !t.SelfClosing {
		b.push(n)
	}
}

// openText inserts an element that can only contain text.
func (b *builder) openText(t *Token, content State) {
	b.open(t)
	b.z.State = content
	b.originalMode = b.mode
	b.mode = inText
}

// contentState returns what kind of content an HTML element has.
func (b *builder) contentState(name string) State {
	switch name {
	case "title", "textarea":
		return RCDATA
	case "style", "xmp", "iframe", "noembed", "noframes":
		return RAWTEXT
	case "noscript":
		if b.options.Scripting {
			return RAWTEXT
		}
	case "script":
		return ScriptData
	case "plaintext":
		return PLAINTEXT
	}
	return Data
}

// addAttrs gives n those attributes that it does not have yet.
func addAttrs(n *Node, attrs []Attr) {
	for _, a := range attrs {
		if !hasAttr(n.Attrs, a.Name) {
			n.Attrs = append(n.Attrs, a)
		}
	}
}

// The list of active formatting elements.

// pushFormatting adds an element. Of elements that are all the same, only the
// last three are kept.
func (b *builder) pushFormatting(n *Node) {
	same := 0
	for i := len(b.formatting) - 1; i >= 0 && b.formatting[i] != nil; i-- {
		if f := b.formatting[i]; f.Data == n.Data && sameAttrs(f.Attrs, n.Attrs) {
			if same++; same == 3 {
				b.formatting = slices.Delete(b.formatting, i, i+1)
				break
			}
		}
	}
	b.formatting = append(b.formatting, n)
}

func sameAttrs(a, b []Attr) bool {
	if len(a) != len(b) {
		return false
	}
	if slices.Equal(a, b) {
		return true
	}
	values := make(map[string]string, len(a))
	for _, x := range a {
		values[x.Name] = x.Value
	}
	for _, x := range b {
		if v, ok := values[x.Name]; !ok || v != x.Value {
			return false
		}
	}
	return true
}

func (b *builder) pushMarker() { b.formatting = append(b.formatting, nil) }

func (b *builder) clearToMarker() {
	for len(b.formatting) > 0 {
		last := b.formatting[len(b.formatting)-1]
		b.formatting = b.formatting[:len(b.formatting)-1]
		if last == nil {
			return
		}
	}
}

// findFormatting returns the position of the last element with a name behind
// the last marker, or -1.
func (b *builder) findFormatting(name string) int {
	for i := len(b.formatting) - 1; i >= 0 && b.formatting[i] != nil; i-- {
		if b.formatting[i].Data == name {
			return i
		}
	}
	return -1
}

func (b *builder) removeFormatting(n *Node) {
	if i := slices.Index(b.formatting, n); i >= 0 {
		b.formatting = slices.Delete(b.formatting, i, i+1)
	}
}

func copyElement(n *Node) *Node {
	return newElement(n.Data, n.Namespace, slices.Clone(n.Attrs))
}

// reconstruct opens the formatting elements again that were closed although
// they should go on.
func (b *builder) reconstruct() {
	i := len(b.formatting)
	for i > 0 && b.formatting[i-1] != nil && !b.formatting[i-1].open {
		i--
	}
	for ; i < len(b.formatting); i++ {
		n := copyElement(b.formatting[i])
		b.locate(n)
		b.insert(n)
		b.push(n)
		b.formatting[i] = n
	}
}

// adoptionAgency deals with the end tag of a formatting element, which may be
// in the wrong place. In "<b>1<p>2</b>3" both texts become bold, but not the 3.
// It returns false if the tag is to be treated like any other.
func (b *builder) adoptionAgency(name string) bool {
	if n := b.current(); n.isHTML(name) && !slices.Contains(b.formatting, n) {
		b.pop()
		return true
	}
	for range 8 {
		at := b.findFormatting(name)
		if at < 0 {
			return false
		}
		element := b.formatting[at]
		if !element.open {
			b.formatting = slices.Delete(b.formatting, at, at+1)
			return true
		}
		if !b.isInScope(element) {
			return true
		}
		start := b.indexOf(element)
		end := start + 1
		for end < len(b.stack) && !b.stack[end].isSpecial() {
			end++
		}
		if end == len(b.stack) {
			for len(b.stack) > start {
				b.pop()
			}
			b.formatting = slices.Delete(b.formatting, at, at+1)
			return true
		}

		furthest, ancestor := b.stack[end], b.stack[start-1]
		last := furthest
		bookmark := at + 1 // where the copy of element goes in the list
		for i, count := end-1, 1; i > start; i, count = i-1, count+1 {
			n := b.stack[i]
			f := slices.Index(b.formatting, n)
			if f >= 0 && count > 3 {
				b.formatting = slices.Delete(b.formatting, f, f+1)
				if f < bookmark {
					bookmark--
				}
				f = -1
			}
			if f < 0 {
				b.removeAt(i)
				continue
			}
			c := copyElement(n)
			b.formatting[f] = c
			b.count(n, -1)
			b.stack[i] = c
			b.count(c, 1)
			if last == furthest {
				bookmark = f + 1
			}
			c.AppendChild(last)
			last = c
		}
		last.Remove()
		parent, next := b.place(ancestor)
		parent.InsertBefore(last, next)

		c := copyElement(element)
		for furthest.FirstChild != nil {
			c.AppendChild(furthest.FirstChild)
		}
		furthest.AppendChild(c)

		b.formatting = slices.Insert(b.formatting, bookmark, c)
		b.removeFormatting(element)
		b.removeOpen(element)
		b.pushAt(b.indexOf(furthest)+1, c)
	}
	return true
}

// resetMode finds the mode that fits the open elements.
func (b *builder) resetMode() {
	b.mode = b.fittingMode()
}

func (b *builder) fittingMode() mode {
	for i := len(b.stack) - 1; i >= 0; i-- {
		n, last := b.stack[i], i == 0
		if last && b.context != nil {
			n = b.context
		}
		if n.Namespace != HTMLNamespace {
			continue
		}
		switch n.Data {
		case "select":
			for j := i - 1; j > 0; j-- {
				if b.stack[j].isHTML("template") {
					break
				}
				if b.stack[j].isHTML("table") {
					return inSelectInTable
				}
			}
			return inSelect
		case "td", "th":
			if !last {
				return inCell
			}
		case "tr":
			return inRow
		case "tbody", "thead", "tfoot":
			return inTableBody
		case "caption":
			return inCaption
		case "colgroup":
			return inColumnGroup
		case "table":
			return inTable
		case "template":
			return b.templateModes[len(b.templateModes)-1]
		case "head":
			if !last {
				return inHead
			}
		case "body":
			return inBody
		case "frameset":
			return inFrameset
		case "html":
			if b.head == nil {
				return beforeHead
			}
			return afterHead
		}
	}
	return inBody
}
