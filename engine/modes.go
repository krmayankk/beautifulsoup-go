package engine

import (
	"strings"
)

// mode is what the standard calls the insertion mode: where in the page the
// builder is.
type mode int

const (
	initial mode = iota
	beforeHTML
	beforeHead
	inHead
	inHeadNoscript
	afterHead
	inBody
	inText
	inTable
	inTableText
	inCaption
	inColumnGroup
	inTableBody
	inRow
	inCell
	inSelect
	inSelectInTable
	inTemplate
	afterBody
	inFrameset
	afterFrameset
	afterAfterBody
	afterAfterFrameset
)

// rules has the rules of each mode. They return true when they are done with
// the token. False means that the token has to be looked at once more, now
// that the mode or the open elements have changed.
var rules [afterAfterFrameset + 1]func(b *builder, t *Token) bool

func init() { // not in the declaration, because the rules use each other
	rules = [...]func(b *builder, t *Token) bool{
		initial:            initialRules,
		beforeHTML:         beforeHTMLRules,
		beforeHead:         beforeHeadRules,
		inHead:             inHeadRules,
		inHeadNoscript:     inHeadNoscriptRules,
		afterHead:          afterHeadRules,
		inBody:             inBodyRules,
		inText:             inTextRules,
		inTable:            inTableRules,
		inTableText:        inTableTextRules,
		inCaption:          inCaptionRules,
		inColumnGroup:      inColumnGroupRules,
		inTableBody:        inTableBodyRules,
		inRow:              inRowRules,
		inCell:             inCellRules,
		inSelect:           inSelectRules,
		inSelectInTable:    inSelectInTableRules,
		inTemplate:         inTemplateRules,
		afterBody:          afterBodyRules,
		inFrameset:         inFramesetRules,
		afterFrameset:      afterFramesetRules,
		afterAfterBody:     afterAfterBodyRules,
		afterAfterFrameset: afterAfterFramesetRules,
	}
}

// splitsText reports whether the rules want white space, U+0000 and other text
// in separate tokens.
func (m mode) splitsText() bool {
	switch m {
	case initial, beforeHTML, beforeHead, inHead, inHeadNoscript, afterHead, inColumnGroup,
		afterBody, inFrameset, afterFrameset, afterAfterBody, afterAfterFrameset:
		return true
	}
	return false
}

func initialRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			return true
		}
	case CommentToken:
		b.doc.AppendChild(comment(t))
		return true
	case DoctypeToken:
		b.doc.AppendChild(&Node{Type: DoctypeNode, Data: t.Data, PublicID: t.PublicID, SystemID: t.SystemID})
		b.quirks = isQuirky(t)
		b.mode = beforeHTML
		return true
	}
	b.quirks = true
	b.mode = beforeHTML
	return false
}

func beforeHTMLRules(b *builder, t *Token) bool {
	root := &Token{Data: "html"}
	again := true
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			return true
		}
	case CommentToken:
		b.doc.AppendChild(comment(t))
		return true
	case DoctypeToken:
		return true
	case StartTagToken:
		if t.Data == "html" {
			root, again = t, false
		}
	case EndTagToken:
		switch t.Data {
		case "head", "body", "html", "br":
		default:
			return true
		}
	}
	n := newElement("html", HTMLNamespace, root.Attrs)
	b.locate(n)
	b.doc.AppendChild(n)
	b.push(n)
	b.mode = beforeHead
	return !again
}

func beforeHeadRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			return true
		}
	case CommentToken:
		b.insert(comment(t))
		return true
	case DoctypeToken:
		return true
	case StartTagToken:
		switch t.Data {
		case "html":
			return inBodyRules(b, t)
		case "head":
			b.head = b.open(t)
			b.mode = inHead
			return true
		}
	case EndTagToken:
		switch t.Data {
		case "head", "body", "html", "br":
		default:
			return true
		}
	}
	b.head = b.openName("head")
	b.mode = inHead
	return false
}

func inHeadRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			b.insertText(t.Data)
			return true
		}
	case CommentToken:
		b.insert(comment(t))
		return true
	case DoctypeToken:
		return true
	case StartTagToken:
		switch t.Data {
		case "html":
			return inBodyRules(b, t)
		case "base", "basefont", "bgsound", "link", "meta":
			n := b.openVoid(t)
			if t.Data == "meta" && b.options.Meta != nil {
				b.stopped = b.options.Meta(n)
			}
			return true
		case "title":
			b.openText(t, RCDATA)
			return true
		case "noscript":
			if b.options.Scripting {
				b.openText(t, RAWTEXT)
			} else {
				b.open(t)
				b.mode = inHeadNoscript
			}
			return true
		case "noframes", "style":
			b.openText(t, RAWTEXT)
			return true
		case "script":
			b.openText(t, ScriptData)
			return true
		case "template":
			b.open(t)
			b.pushMarker()
			b.framesetOK = false
			b.mode = inTemplate
			b.templateModes = append(b.templateModes, inTemplate)
			return true
		case "head":
			return true
		}
	case EndTagToken:
		switch t.Data {
		case "head":
			b.pop()
			b.mode = afterHead
			return true
		case "template":
			if b.hasOpen("template") {
				b.closeTemplate()
				b.resetMode()
			}
			return true
		case "body", "html", "br":
		default:
			return true
		}
	}
	b.pop() // <head>
	b.mode = afterHead
	return false
}

// closeTemplate closes the innermost open <template>.
func (b *builder) closeTemplate() {
	b.popUntil("template")
	b.clearToMarker()
	b.templateModes = b.templateModes[:len(b.templateModes)-1]
}

func inHeadNoscriptRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			return inHeadRules(b, t)
		}
	case CommentToken:
		return inHeadRules(b, t)
	case DoctypeToken:
		return true
	case StartTagToken:
		switch t.Data {
		case "html":
			return inBodyRules(b, t)
		case "basefont", "bgsound", "link", "meta", "noframes", "style":
			return inHeadRules(b, t)
		case "head", "noscript":
			return true
		}
	case EndTagToken:
		switch t.Data {
		case "noscript":
			b.pop()
			b.mode = inHead
			return true
		case "br":
		default:
			return true
		}
	}
	b.pop() // <noscript>
	b.mode = inHead
	return false
}

func afterHeadRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			b.insertText(t.Data)
			return true
		}
	case CommentToken:
		b.insert(comment(t))
		return true
	case DoctypeToken:
		return true
	case StartTagToken:
		switch t.Data {
		case "html":
			return inBodyRules(b, t)
		case "body":
			b.open(t)
			b.framesetOK = false
			b.mode = inBody
			return true
		case "frameset":
			b.open(t)
			b.mode = inFrameset
			return true
		case "base", "basefont", "bgsound", "link", "meta", "noframes", "script", "style", "template", "title":
			b.push(b.head)
			inHeadRules(b, t)
			b.removeOpen(b.head)
			return true
		case "head":
			return true
		}
	case EndTagToken:
		switch t.Data {
		case "template":
			return inHeadRules(b, t)
		case "body", "html", "br":
		default:
			return true
		}
	}
	b.openName("body")
	b.mode = inBody
	return false
}

func inBodyRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if s := strings.ReplaceAll(t.Data, "\x00", ""); s != "" {
			b.reconstruct()
			b.insertText(s)
			if !isBlank(s) {
				b.framesetOK = false
			}
		}
	case CommentToken:
		b.insert(comment(t))
	case StartTagToken:
		return b.startTagInBody(t)
	case EndTagToken:
		return b.endTagInBody(t)
	case EOFToken:
		if len(b.templateModes) > 0 {
			return inTemplateRules(b, t)
		}
	}
	return true
}

// closeP closes a <p> before something that cannot be inside one.
func (b *builder) closeP() {
	if b.inScope(buttonScope, "p") {
		b.closeImplied("p")
		b.popUntil("p")
	}
}

func (b *builder) startTagInBody(t *Token) bool {
	switch t.Data {
	case "html":
		if !b.hasOpen("template") {
			addAttrs(b.stack[0], t.Attrs)
		}
	case "base", "basefont", "bgsound", "link", "meta", "noframes", "script", "style", "template", "title":
		return inHeadRules(b, t)
	case "body":
		if len(b.stack) > 1 && b.stack[1].isHTML("body") && !b.hasOpen("template") {
			b.framesetOK = false
			addAttrs(b.stack[1], t.Attrs)
		}
	case "frameset":
		if len(b.stack) > 1 && b.stack[1].isHTML("body") && b.framesetOK {
			b.stack[1].Remove()
			for len(b.stack) > 1 {
				b.pop()
			}
			b.open(t)
			b.mode = inFrameset
		}
	case "address", "article", "aside", "blockquote", "center", "details", "dialog", "dir", "div",
		"dl", "fieldset", "figcaption", "figure", "footer", "header", "hgroup", "main", "menu",
		"nav", "ol", "p", "search", "section", "summary", "ul":
		b.closeP()
		b.open(t)
	case "h1", "h2", "h3", "h4", "h5", "h6":
		b.closeP()
		if b.current().isHTML("h1", "h2", "h3", "h4", "h5", "h6") {
			b.pop()
		}
		b.open(t)
	case "pre", "listing":
		b.closeP()
		b.open(t)
		b.skipLF = true
		b.framesetOK = false
	case "form":
		if b.form != nil && !b.hasOpen("template") {
			return true
		}
		b.closeP()
		n := b.open(t)
		if !b.hasOpen("template") {
			b.form = n
		}
	case "li":
		b.openItem(t, "li")
	case "dd", "dt":
		b.openItem(t, "dd", "dt")
	case "plaintext":
		b.closeP()
		b.open(t)
		b.z.State = PLAINTEXT
	case "button":
		if b.inScope(usualScope, "button") {
			b.closeImplied("")
			b.popUntil("button")
		}
		b.reconstruct()
		b.open(t)
		b.framesetOK = false
	case "a":
		if i := b.findFormatting("a"); i >= 0 {
			n := b.formatting[i]
			b.adoptionAgency("a")
			b.removeFormatting(n)
			b.removeOpen(n)
		}
		b.reconstruct()
		b.pushFormatting(b.open(t))
	case "b", "big", "code", "em", "font", "i", "s", "small", "strike", "strong", "tt", "u":
		b.reconstruct()
		b.pushFormatting(b.open(t))
	case "nobr":
		b.reconstruct()
		if b.inScope(usualScope, "nobr") {
			b.adoptionAgency("nobr")
			b.reconstruct()
		}
		b.pushFormatting(b.open(t))
	case "applet", "marquee", "object":
		b.reconstruct()
		b.open(t)
		b.pushMarker()
		b.framesetOK = false
	case "table":
		if !b.quirks {
			b.closeP()
		}
		b.open(t)
		b.framesetOK = false
		b.mode = inTable
	case "area", "br", "embed", "img", "keygen", "wbr":
		b.reconstruct()
		b.openVoid(t)
		b.framesetOK = false
	case "input":
		b.reconstruct()
		b.openVoid(t)
		if !isHidden(t) {
			b.framesetOK = false
		}
	case "param", "source", "track":
		b.openVoid(t)
	case "hr":
		b.closeP()
		b.openVoid(t)
		b.framesetOK = false
	case "image":
		t.Data = "img" // the standard says: "Don't ask."
		return false
	case "textarea":
		b.openText(t, RCDATA)
		b.skipLF = true
		b.framesetOK = false
	case "xmp":
		b.closeP()
		b.reconstruct()
		b.framesetOK = false
		b.openText(t, RAWTEXT)
	case "iframe":
		b.framesetOK = false
		b.openText(t, RAWTEXT)
	case "noembed":
		b.openText(t, RAWTEXT)
	case "select":
		b.reconstruct()
		b.open(t)
		b.framesetOK = false
		switch b.mode {
		case inTable, inCaption, inTableBody, inRow, inCell:
			b.mode = inSelectInTable
		default:
			b.mode = inSelect
		}
	case "optgroup", "option":
		if b.current().isHTML("option") {
			b.pop()
		}
		b.reconstruct()
		b.open(t)
	case "rb", "rtc":
		if b.inScope(usualScope, "ruby") {
			b.closeImplied("")
		}
		b.open(t)
	case "rp", "rt":
		if b.inScope(usualScope, "ruby") {
			b.closeImplied("rtc")
		}
		b.open(t)
	case "math":
		b.reconstruct()
		b.openForeign(t, MathMLNamespace)
	case "svg":
		b.reconstruct()
		b.openForeign(t, SVGNamespace)
	case "caption", "col", "colgroup", "frame", "head", "tbody", "td", "tfoot", "th", "thead", "tr":
	case "noscript":
		if b.options.Scripting {
			b.openText(t, RAWTEXT)
			break
		}
		fallthrough
	default:
		b.reconstruct()
		b.open(t)
	}
	return true
}

// openItem opens an item of a list, and closes the one before it, which has
// one of the names.
func (b *builder) openItem(t *Token, names ...string) {
	b.framesetOK = false
	if b.hasOpen(names...) {
		for i := len(b.stack) - 1; i >= 0; i-- {
			n := b.stack[i]
			if n.isHTML(names...) {
				b.closeImplied(n.Data)
				b.popUntil(n.Data)
				break
			}
			if n.isSpecial() && !n.isHTML("address", "div", "p") {
				break
			}
		}
	}
	b.closeP()
	b.open(t)
}

func isHidden(t *Token) bool {
	for _, a := range t.Attrs {
		if a.Name == "type" {
			return lowerASCII(a.Value) == "hidden"
		}
	}
	return false
}

// closeElement closes the innermost open element with one of the names, unless
// it is out of scope.
func (b *builder) closeElement(s scope, names ...string) {
	if b.inScope(s, names...) {
		b.closeImplied(names[0])
		b.popUntil(names...)
	}
}

func (b *builder) endTagInBody(t *Token) bool {
	switch t.Data {
	case "template":
		return inHeadRules(b, t)
	case "body", "html":
		if b.inScope(usualScope, "body") {
			b.mode = afterBody
			return t.Data == "body"
		}
	case "address", "article", "aside", "blockquote", "button", "center", "details", "dialog",
		"dir", "div", "dl", "fieldset", "figcaption", "figure", "footer", "header", "hgroup",
		"listing", "main", "menu", "nav", "ol", "pre", "search", "section", "summary", "ul",
		"dd", "dt":
		b.closeElement(usualScope, t.Data)
	case "form":
		if b.hasOpen("template") {
			b.closeElement(usualScope, "form")
			break
		}
		n := b.form
		b.form = nil
		if n != nil && b.isInScope(n) {
			b.closeImplied("")
			b.removeOpen(n)
		}
	case "p":
		if !b.inScope(buttonScope, "p") {
			b.openName("p")
		}
		b.closeP()
	case "li":
		b.closeElement(listScope, "li")
	case "h1", "h2", "h3", "h4", "h5", "h6":
		b.closeElement(usualScope, "h1", "h2", "h3", "h4", "h5", "h6")
	case "a", "b", "big", "code", "em", "font", "i", "nobr", "s", "small", "strike", "strong", "tt", "u":
		if !b.adoptionAgency(t.Data) {
			b.closeOther(t.Data)
		}
	case "applet", "marquee", "object":
		if b.inScope(usualScope, t.Data) {
			b.closeElement(usualScope, t.Data)
			b.clearToMarker()
		}
	case "br":
		return b.startTagInBody(&Token{Type: StartTagToken, Data: "br"})
	default:
		b.closeOther(t.Data)
	}
	return true
}

// closeOther closes an element that has no rules of its own.
func (b *builder) closeOther(name string) {
	if !b.hasOpen(name) {
		return
	}
	for i := len(b.stack) - 1; i > 0; i-- {
		n := b.stack[i]
		if n.isHTML(name) {
			for len(b.stack) > i {
				b.pop()
			}
			return
		}
		if n.isSpecial() {
			return
		}
	}
}

func inTextRules(b *builder, t *Token) bool {
	if t.Type == TextToken {
		b.insertText(t.Data)
		return true
	}
	b.pop()
	b.mode = b.originalMode
	return t.Type != EOFToken
}

func inTableRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if b.current().isHTML("table", "tbody", "template", "tfoot", "thead", "tr") {
			b.originalMode = b.mode
			b.mode = inTableText
			return false
		}
	case CommentToken:
		b.insert(comment(t))
		return true
	case DoctypeToken:
		return true
	case StartTagToken:
		switch t.Data {
		case "caption":
			b.clearTo("table")
			b.pushMarker()
			b.open(t)
			b.mode = inCaption
			return true
		case "colgroup":
			b.clearTo("table")
			b.open(t)
			b.mode = inColumnGroup
			return true
		case "col":
			b.clearTo("table")
			b.openName("colgroup")
			b.mode = inColumnGroup
			return false
		case "tbody", "tfoot", "thead":
			b.clearTo("table")
			b.open(t)
			b.mode = inTableBody
			return true
		case "td", "th", "tr":
			b.clearTo("table")
			b.openName("tbody")
			b.mode = inTableBody
			return false
		case "table":
			return !b.closeTable()
		case "style", "script", "template":
			return inHeadRules(b, t)
		case "input":
			if isHidden(t) {
				b.openVoid(t)
				return true
			}
		case "form":
			if b.form == nil && !b.hasOpen("template") {
				b.form = b.open(t)
				b.pop()
			}
			return true
		}
	case EndTagToken:
		switch t.Data {
		case "table":
			b.closeTable()
			return true
		case "body", "caption", "col", "colgroup", "html", "tbody", "td", "tfoot", "th", "thead", "tr":
			return true
		case "template":
			return inHeadRules(b, t)
		}
	case EOFToken:
		return inBodyRules(b, t)
	}
	return b.fosterInBody(t)
}

// fosterInBody puts what does not belong into a table in front of it.
func (b *builder) fosterInBody(t *Token) bool {
	b.foster = true
	defer func() { b.foster = false }()
	return inBodyRules(b, t)
}

// closeTable closes the innermost table and reports whether there was one.
func (b *builder) closeTable() bool {
	if !b.inScope(tableScope, "table") {
		return false
	}
	b.popUntil("table")
	b.resetMode()
	return true
}

func inTableTextRules(b *builder, t *Token) bool {
	if t.Type == TextToken {
		b.tableText.WriteString(strings.ReplaceAll(t.Data, "\x00", ""))
		return true
	}
	s := b.tableText.String()
	b.tableText.Reset()
	if isBlank(s) {
		b.insertText(s)
	} else {
		b.fosterInBody(&Token{Type: TextToken, Data: s})
	}
	b.mode = b.originalMode
	return false
}

func inCaptionRules(b *builder, t *Token) bool {
	switch t.Type {
	case StartTagToken:
		switch t.Data {
		case "caption", "col", "colgroup", "tbody", "td", "tfoot", "th", "thead", "tr":
			return !b.closeCaption()
		}
	case EndTagToken:
		switch t.Data {
		case "caption":
			b.closeCaption()
			return true
		case "table":
			return !b.closeCaption()
		case "body", "col", "colgroup", "html", "tbody", "td", "tfoot", "th", "thead", "tr":
			return true
		}
	}
	return inBodyRules(b, t)
}

func (b *builder) closeCaption() bool {
	if !b.inScope(tableScope, "caption") {
		return false
	}
	b.closeImplied("")
	b.popUntil("caption")
	b.clearToMarker()
	b.mode = inTable
	return true
}

func inColumnGroupRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			b.insertText(t.Data)
			return true
		}
	case CommentToken:
		b.insert(comment(t))
		return true
	case DoctypeToken:
		return true
	case StartTagToken:
		switch t.Data {
		case "html":
			return inBodyRules(b, t)
		case "col":
			b.openVoid(t)
			return true
		case "template":
			return inHeadRules(b, t)
		}
	case EndTagToken:
		switch t.Data {
		case "col":
			return true
		case "template":
			return inHeadRules(b, t)
		}
	case EOFToken:
		return inBodyRules(b, t)
	}
	if !b.current().isHTML("colgroup") {
		return true
	}
	b.pop()
	b.mode = inTable
	return t.Type == EndTagToken && t.Data == "colgroup"
}

func inTableBodyRules(b *builder, t *Token) bool {
	switch t.Type {
	case StartTagToken:
		switch t.Data {
		case "tr":
			b.clearTo("tbody", "tfoot", "thead")
			b.open(t)
			b.mode = inRow
			return true
		case "th", "td":
			b.clearTo("tbody", "tfoot", "thead")
			b.openName("tr")
			b.mode = inRow
			return false
		case "caption", "col", "colgroup", "tbody", "tfoot", "thead":
			return !b.closeTableBody("tbody", "tfoot", "thead")
		}
	case EndTagToken:
		switch t.Data {
		case "tbody", "tfoot", "thead":
			b.closeTableBody(t.Data)
			return true
		case "table":
			return !b.closeTableBody("tbody", "tfoot", "thead")
		case "body", "caption", "col", "colgroup", "html", "td", "th", "tr":
			return true
		}
	}
	return inTableRules(b, t)
}

func (b *builder) closeTableBody(names ...string) bool {
	if !b.inScope(tableScope, names...) {
		return false
	}
	b.clearTo("tbody", "tfoot", "thead")
	b.pop()
	b.mode = inTable
	return true
}

func inRowRules(b *builder, t *Token) bool {
	switch t.Type {
	case StartTagToken:
		switch t.Data {
		case "th", "td":
			b.clearTo("tr")
			b.open(t)
			b.mode = inCell
			b.pushMarker()
			return true
		case "caption", "col", "colgroup", "tbody", "tfoot", "thead", "tr":
			return !b.closeRow()
		}
	case EndTagToken:
		switch t.Data {
		case "tr":
			b.closeRow()
			return true
		case "table":
			return !b.closeRow()
		case "tbody", "tfoot", "thead":
			return !b.inScope(tableScope, t.Data) || !b.closeRow()
		case "body", "caption", "col", "colgroup", "html", "td", "th":
			return true
		}
	}
	return inTableRules(b, t)
}

func (b *builder) closeRow() bool {
	if !b.inScope(tableScope, "tr") {
		return false
	}
	b.clearTo("tr")
	b.pop()
	b.mode = inTableBody
	return true
}

func inCellRules(b *builder, t *Token) bool {
	switch t.Type {
	case StartTagToken:
		switch t.Data {
		case "caption", "col", "colgroup", "tbody", "td", "tfoot", "th", "thead", "tr":
			return !b.closeCell("td", "th")
		}
	case EndTagToken:
		switch t.Data {
		case "td", "th":
			b.closeCell(t.Data)
			return true
		case "body", "caption", "col", "colgroup", "html":
			return true
		case "table", "tbody", "tfoot", "thead", "tr":
			return !b.inScope(tableScope, t.Data) || !b.closeCell("td", "th")
		}
	}
	return inBodyRules(b, t)
}

func (b *builder) closeCell(names ...string) bool {
	if !b.inScope(tableScope, names...) {
		return false
	}
	b.closeImplied("")
	b.popUntil(names...)
	b.clearToMarker()
	b.mode = inRow
	return true
}

// The rules for <select> are those from before 2025. Since then the standard
// allows more elements in it, but html5lib and html5lib-tests do not yet.
func inSelectRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		b.insertText(strings.ReplaceAll(t.Data, "\x00", ""))
	case CommentToken:
		b.insert(comment(t))
	case StartTagToken:
		switch t.Data {
		case "html":
			return inBodyRules(b, t)
		case "option":
			b.popIf("option")
			b.open(t)
		case "optgroup":
			b.popIf("option")
			b.popIf("optgroup")
			b.open(t)
		case "hr":
			b.popIf("option")
			b.popIf("optgroup")
			b.openVoid(t)
		case "select":
			b.closeSelect()
		case "input", "keygen", "textarea":
			return !b.closeSelect()
		case "script", "template":
			return inHeadRules(b, t)
		}
	case EndTagToken:
		switch t.Data {
		case "optgroup":
			if len(b.stack) > 1 && b.stack[len(b.stack)-2].isHTML("optgroup") {
				b.popIf("option")
			}
			b.popIf("optgroup")
		case "option":
			b.popIf("option")
		case "select":
			b.closeSelect()
		case "template":
			return inHeadRules(b, t)
		}
	case EOFToken:
		return inBodyRules(b, t)
	}
	return true
}

func (b *builder) popIf(name string) {
	if b.current().isHTML(name) {
		b.pop()
	}
}

func (b *builder) closeSelect() bool {
	if !b.inScope(selectScope, "select") {
		return false
	}
	b.popUntil("select")
	b.resetMode()
	return true
}

func inSelectInTableRules(b *builder, t *Token) bool {
	switch t.Data {
	case "caption", "table", "tbody", "tfoot", "thead", "tr", "td", "th":
		if t.Type == StartTagToken || t.Type == EndTagToken && b.inScope(tableScope, t.Data) {
			b.popUntil("select")
			b.resetMode()
			return false
		}
		if t.Type == EndTagToken {
			return true
		}
	}
	return inSelectRules(b, t)
}

func inTemplateRules(b *builder, t *Token) bool {
	next := inBody
	switch t.Type {
	case StartTagToken:
		switch t.Data {
		case "base", "basefont", "bgsound", "link", "meta", "noframes", "script", "style", "template", "title":
			return inHeadRules(b, t)
		case "caption", "colgroup", "tbody", "tfoot", "thead":
			next = inTable
		case "col":
			next = inColumnGroup
		case "tr":
			next = inTableBody
		case "td", "th":
			next = inRow
		}
	case EndTagToken:
		if t.Data == "template" {
			return inHeadRules(b, t)
		}
		return true
	case EOFToken:
		if !b.hasOpen("template") {
			return true
		}
		b.closeTemplate()
		b.resetMode()
		return false
	default:
		return inBodyRules(b, t)
	}
	b.templateModes[len(b.templateModes)-1] = next
	b.mode = next
	return false
}

func afterBodyRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			return inBodyRules(b, t)
		}
	case CommentToken:
		b.stack[0].AppendChild(comment(t))
		return true
	case DoctypeToken, EOFToken:
		return true
	case StartTagToken:
		if t.Data == "html" {
			return inBodyRules(b, t)
		}
	case EndTagToken:
		if t.Data == "html" {
			if b.context == nil {
				b.mode = afterAfterBody
			}
			return true
		}
	}
	b.mode = inBody
	return false
}

func inFramesetRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			b.insertText(t.Data)
		}
	case CommentToken:
		b.insert(comment(t))
	case StartTagToken:
		switch t.Data {
		case "html":
			return inBodyRules(b, t)
		case "frameset":
			b.open(t)
		case "frame":
			b.openVoid(t)
		case "noframes":
			return inHeadRules(b, t)
		}
	case EndTagToken:
		if t.Data == "frameset" && len(b.stack) > 1 {
			b.pop()
			if b.context == nil && !b.current().isHTML("frameset") {
				b.mode = afterFrameset
			}
		}
	}
	return true
}

func afterFramesetRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			b.insertText(t.Data)
		}
	case CommentToken:
		b.insert(comment(t))
	case StartTagToken:
		switch t.Data {
		case "html":
			return inBodyRules(b, t)
		case "noframes":
			return inHeadRules(b, t)
		}
	case EndTagToken:
		if t.Data == "html" {
			b.mode = afterAfterFrameset
		}
	}
	return true
}

func afterAfterBodyRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			return inBodyRules(b, t)
		}
	case CommentToken:
		b.doc.AppendChild(comment(t))
		return true
	case DoctypeToken, EOFToken:
		return true
	case StartTagToken:
		if t.Data == "html" {
			return inBodyRules(b, t)
		}
	}
	b.mode = inBody
	return false
}

func afterAfterFramesetRules(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if isBlank(t.Data) {
			return inBodyRules(b, t)
		}
	case CommentToken:
		b.doc.AppendChild(comment(t))
	case StartTagToken:
		switch t.Data {
		case "html":
			return inBodyRules(b, t)
		case "noframes":
			return inHeadRules(b, t)
		}
	}
	return true
}

// foreignContent has the rules for what is inside SVG and MathML.
func foreignContent(b *builder, t *Token) bool {
	switch t.Type {
	case TextToken:
		if strings.Trim(t.Data, " \n\t\f\x00") != "" {
			b.framesetOK = false
		}
		b.insertText(replaceNull(t.Data))
	case CommentToken:
		b.insert(comment(t))
	case StartTagToken:
		if endsForeign[t.Data] ||
			t.Data == "font" && (hasAttr(t.Attrs, "color") || hasAttr(t.Attrs, "face") || hasAttr(t.Attrs, "size")) {
			return b.leaveForeign(t)
		}
		b.openForeign(t, b.adjustedCurrent().Namespace)
	case EndTagToken:
		if t.Data == "br" || t.Data == "p" {
			return b.leaveForeign(t)
		}
		for i := len(b.stack) - 1; i > 0; i-- {
			n := b.stack[i]
			if n.Namespace == HTMLNamespace {
				return rules[b.mode](b, t)
			}
			if lowerASCII(n.Data) == t.Data {
				for len(b.stack) > i {
					b.pop()
				}
				break
			}
		}
	}
	return true
}

// leaveForeign closes SVG and MathML before a tag that can only be HTML.
func (b *builder) leaveForeign(t *Token) bool {
	for n := b.current(); n.Namespace != HTMLNamespace && !n.isMathMLText() && !n.isHTMLIntegration(); n = b.current() {
		b.pop()
	}
	return rules[b.mode](b, t)
}
