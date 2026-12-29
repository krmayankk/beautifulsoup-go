// Package soup finds, changes and prints what is in web pages, even if their
// HTML is broken. It is a rewrite of the Python library Beautiful Soup.
//
//	page := soup.Parse(`<p class="intro">Hello <b>world</b>`)
//	fmt.Println(page.Find("p", soup.Class("intro")).Text()) // Hello world
package soup

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Parser is a way to read HTML.
type Parser string

const (
	// HTML5Lib reads a page as a browser does. It adds what is missing, such
	// as <html> and <body>.
	HTML5Lib Parser = "html5lib"
	// HTMLParser works like the simple parser that comes with Python. It takes
	// the tags as they are and adds none.
	HTMLParser Parser = "html.parser"
)

// Options change how a page is read. The zero value is all right.
type Options struct {
	// Parser is HTML5Lib if it is empty. It can also name features that the
	// parser should have, separated by spaces, such as "html strict". See
	// Registry.
	Parser Parser
	// Builder is used instead of Parser if it is not nil.
	Builder TreeBuilder
	// ParseOnly keeps everything out of the document that the filter does not
	// allow. HTML5Lib always reads the whole page and ignores it.
	ParseOnly Filter

	// These are only for pages that are bytes, as in ParseBytes. Encoding is
	// the one to try first, such as "latin1". DeclaredEncoding is tried after
	// a byte order mark, but before what the page says itself. The encodings
	// in ExcludeEncodings are never used. HTML5Lib ignores the last two.
	Encoding         string
	DeclaredEncoding string
	ExcludeEncodings []string

	// MultiValued names the attributes that hold a list of words, by tag. The
	// key "*" is for all tags. Nil stands for the usual ones, such as class.
	MultiValued map[string][]string
	// KeepSpace names the tags in which white space matters. Nil stands for
	// pre and textarea.
	KeepSpace []string
	// Void names the tags that have no contents and no end tag. Nil stands for
	// those of HTML, such as br.
	Void []string
	// StringTypes gives the text in some tags a type of its own, which can be
	// CustomNode or above. Nil stands for the usual ones, such as ScriptNode
	// for script. HTML5Lib never gives text such a type.
	StringTypes map[string]NodeType
	// OnDuplicate is called if a tag has an attribute more than once, with the
	// attributes so far. Nil stands for KeepLast. HTML5Lib always keeps the
	// first one.
	OnDuplicate func(attrs *Attributes, key, value string)
	// NoLineNumbers leaves out Node.Line and Node.Column.
	NoLineNumbers bool
	// Scripting reads the page as a browser does that runs scripts: the contents
	// of <noscript> are only a text. It is for HTML5Lib; the others ignore it.
	Scripting bool

	// Warn is called if something looks like a mistake. Nil ignores that.
	Warn func(Warning)
}

// KeepFirst is a function for Options.OnDuplicate.
func KeepFirst(attrs *Attributes, key, value string) {}

// KeepLast is a function for Options.OnDuplicate.
func KeepLast(attrs *Attributes, key, value string) { attrs.Set(key, value) }

func (o *Options) config() *config {
	conf := htmlConfig
	if o.MultiValued != nil {
		conf.multiValued = o.MultiValued
	}
	if o.KeepSpace != nil {
		conf.keepSpace = nameSet(strings.Join(o.KeepSpace, " "))
	}
	if o.Void != nil {
		conf.void = nameSet(strings.Join(o.Void, " "))
	}
	if o.StringTypes != nil {
		conf.containers = o.StringTypes
	}
	return &conf
}

// PageInfo says how a page was read.
type PageInfo struct {
	// Encoding is the one that a page of bytes was read with. It is empty if
	// the page was a string.
	Encoding string
	// DeclaredEncoding is the one that the page itself names. HTML5Lib does not
	// tell it.
	DeclaredEncoding string
	// Replaced says that there was something in the page that is no character,
	// and that U+FFFD is there now. HTML5Lib does not tell it.
	Replaced bool
	// XML makes the page print as an XML document. No parser here sets it.
	XML bool
}

// Info says how the document was read, and can be changed. It is nil for a node
// that is not a document.
func (n *Node) Info() *PageInfo { return n.info }

// Parse reads a page with the parser HTML5Lib. It returns the document.
func Parse(html string) *Node {
	doc, err := ParseWith(html, Options{Parser: HTML5Lib})
	if err != nil {
		panic(err) // HTML5Lib can read everything
	}
	return doc
}

// ParseWith reads a page in another way than Parse. With the parsers of this
// package, the only possible error is a parser that does not exist.
func ParseWith(html string, o Options) (*Node, error) {
	if o.Encoding != "" {
		o.warn(UselessOption, "the page is a string, so Encoding is ignored")
	}
	return parse(Page{Text: html}, &o)
}

// ParseBytes reads a page that can be in any encoding. It finds out which one
// that is, see PageInfo.
func ParseBytes(page []byte, o Options) (*Node, error) {
	if page == nil {
		page = []byte{}
	}
	return parse(Page{Bytes: page}, &o)
}

// ParseReader reads everything from r and does the same as ParseBytes.
func ParseReader(r io.Reader, o Options) (*Node, error) {
	page, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return ParseBytes(page, o)
}

func parse(page Page, o *Options) (*Node, error) {
	if o.ParseOnly != nil && o.ParseOnly.ExcludesEverything() {
		o.warn(NothingAllowed, "ParseOnly excludes everything")
	}
	builder := o.Builder
	if builder == nil {
		builder = Builders.Lookup(strings.Fields(string(cmp.Or(o.Parser, "html fast")))...)
		if builder == nil {
			return nil, fmt.Errorf("soup: unknown parser %q", string(o.Parser))
		}
		if string(o.Parser) != builder.Name() && page.size() > 0 {
			o.warn(GuessedParser, "no parser was named, so it is "+builder.Name())
		}
	}
	page.warnIfAddress(o)

	var rejected []error
	for _, a := range builder.Prepare(page, o) {
		doc := newDocument(o.config())
		doc.info = &a.Info
		err := builder.Build(a, doc, o)
		if err == nil {
			return doc, nil
		}
		if !errors.Is(err, ErrRejected) {
			return nil, err
		}
		rejected = append(rejected, err)
	}
	if rejected == nil {
		rejected = []error{ErrRejected}
	}
	return nil, fmt.Errorf("soup: another parser or encoding may help: %w", errors.Join(rejected...))
}

// htmlConfig is what Beautiful Soup knows about HTML.
var htmlConfig = config{
	multiValued: map[string][]string{
		"*":      {"class", "accesskey", "dropzone"},
		"a":      {"rel", "rev"},
		"link":   {"rel", "rev"},
		"td":     {"headers"},
		"th":     {"headers"},
		"form":   {"accept-charset"},
		"object": {"archive"},
		"area":   {"rel"},
		"icon":   {"sizes"},
		"iframe": {"sandbox"},
		"output": {"for"},
	},
	keepSpace: nameSet("pre textarea"),
	void: nameSet("area base br col embed hr img input keygen link menuitem meta param source track wbr " +
		"basefont bgsound command frame image isindex nextid spacer"),
	containers: map[string]NodeType{
		"rt":       RubyTextNode,
		"rp":       RubyParenthesisNode,
		"style":    StylesheetNode,
		"script":   ScriptNode,
		"template": TemplateStringNode,
	},
}

func nameSet(names string) map[string]bool {
	set := make(map[string]bool)
	for _, name := range strings.Fields(names) {
		set[name] = true
	}
	return set
}

func newDocument(conf *config) *Node {
	return &Node{Type: DocumentNode, Name: documentName, Hidden: true, conf: conf, info: &PageInfo{}}
}
