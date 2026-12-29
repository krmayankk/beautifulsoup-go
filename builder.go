package soup

import (
	"errors"
	"slices"
	"sync"
)

// TreeBuilder is a parser: it turns a page into a document. This package has two
// of them, see Parser. With one of your own, other kinds of pages can become
// documents too.
type TreeBuilder interface {
	// Name is what Options.Parser calls it.
	Name() string
	// Features are words that describe it, such as "html" or "fast". The name
	// should be one of them.
	Features() []string
	// Prepare returns the ways in which the page could be read. They are tried
	// one after the other.
	Prepare(page Page, o *Options) []Attempt
	// Build puts the page into an empty document. For that it can use methods
	// of the document such as NewTag and Append. If the parser cannot make
	// anything of the page, the error has to wrap ErrRejected.
	Build(a Attempt, doc *Node, o *Options) error
}

// Page is what a TreeBuilder gets: a text, or bytes in an unknown encoding.
type Page struct {
	Text  string
	Bytes []byte // nil if the page is a text
}

// Attempt is a way to read a page.
type Attempt struct {
	Page Page
	// Info becomes the Node.Info of the document.
	Info PageInfo
}

// ErrRejected says that a parser could not read a page. The parsers of this
// package read everything, except bytes for which no encoding is left.
var ErrRejected = errors.New("the parser rejected the page")

// Registry finds parsers by their features. It can be used from several
// goroutines at the same time.
type Registry struct {
	mutex    sync.Mutex
	builders []TreeBuilder // the latest first
}

// Builders is the Registry that Options.Parser uses.
var Builders = newRegistry()

func newRegistry() *Registry {
	r := new(Registry)
	r.Register(htmlParser{})
	r.Register(html5lib{})
	return r
}

// Register adds a parser. It is preferred to those that are already there.
func (r *Registry) Register(b TreeBuilder) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.builders = slices.Insert(r.builders, 0, b)
}

// Lookup returns the latest parser that has all the features, or nil. Features
// that no parser has do not count, unless there are no others.
func (r *Registry) Lookup(features ...string) TreeBuilder {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	left := r.builders
	known := len(features) == 0
	for _, feature := range features {
		has := func(b TreeBuilder) bool { return slices.Contains(b.Features(), feature) }
		if !slices.ContainsFunc(r.builders, has) {
			continue
		}
		known = true
		var both []TreeBuilder
		for _, b := range left {
			if has(b) {
				both = append(both, b)
			}
		}
		left = both
	}
	if !known || len(left) == 0 {
		return nil
	}
	return left[0]
}
