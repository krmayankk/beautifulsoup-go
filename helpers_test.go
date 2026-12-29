package soup

import (
	"iter"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The tests in files such as tree_test.go are translated from Beautiful Soup's
// own tests and have the same names: test_find_tag of the class TestFind in
// test_tree.py is Test_tree/TestFind/test_find_tag. As in the original, they use
// the parser html.parser. The tests that make no sense in Go are listed in the
// folder leftout.
//
// The original compares tags by their contents. Here they are compared by
// identity, which is stricter.

// testCases are the tests of one class.
type testCases []struct {
	name string
	run  func(t *testing.T)
}

func class(t *testing.T, name string, cases testCases) {
	t.Run(name, func(t *testing.T) {
		for _, c := range cases {
			t.Run(c.name, c.run)
		}
	})
}

// page reads HTML as the original tests do.
func page(html string) *Node { return pageOnly(html, nil) }

func pageOnly(html string, only Filter) *Node {
	return must(ParseWith(html, Options{Parser: HTMLParser, ParseOnly: only}))
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func is[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func same[T comparable](t *testing.T, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func fails[T any](t *testing.T, _ T, err error) {
	t.Helper()
	if err == nil {
		t.Error("got no error")
	}
}

// strs returns the only string of every node, like the original's .string.
func strs(nodes []*Node) []string {
	var list []string
	for _, n := range nodes {
		if s := n.OnlyString(); s != nil {
			list = append(list, s.Data)
		} else {
			list = append(list, "None")
		}
	}
	return list
}

func selects(t *testing.T, nodes []*Node, want ...string) {
	t.Helper()
	same(t, strs(nodes), want)
}

func selectsIDs(t *testing.T, nodes []*Node, want ...string) {
	t.Helper()
	var ids []string
	for _, n := range nodes {
		ids = append(ids, id(n))
	}
	same(t, ids, want)
}

func id(n *Node) string {
	s, _ := n.Attr("id")
	return s
}

// ids returns the ids of the nodes that have one.
func ids(nodes iter.Seq[*Node]) []string {
	var list []string
	for n := range nodes {
		if s, ok := n.Attr("id"); ok {
			list = append(list, s)
		}
	}
	return list
}

func data(nodes iter.Seq[*Node]) []string {
	var list []string
	for n := range nodes {
		list = append(list, n.Data)
	}
	return list
}

// variants runs a test once for every case, as the original does for tests with
// parameters.
func variants[T any](t *testing.T, cases []T, run func(t *testing.T, c T)) {
	for i, c := range cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) { run(t, c) })
	}
}

// warnings returns options that add every warning to a list.
func warnings(o Options) (Options, *[]Warning) {
	list := new([]Warning)
	o.Warn = func(w Warning) { *list = append(*list, w) }
	return o, list
}

// warned checks that there was exactly one warning.
func warned(t *testing.T, list []Warning, kind WarningKind, text string) {
	t.Helper()
	if len(list) != 1 || list[0].Kind != kind || !strings.Contains(list[0].Message, text) {
		t.Errorf("got the warnings %q, want one with %q", list, text)
	}
}

// fakeBuilder is a TreeBuilder for tests.
type fakeBuilder struct {
	name     string
	features []string
	attempts []Attempt
	build    func(a Attempt, doc *Node, o *Options) error
}

func (b *fakeBuilder) Name() string                     { return b.name }
func (b *fakeBuilder) Features() []string               { return b.features }
func (b *fakeBuilder) Prepare(Page, *Options) []Attempt { return b.attempts }
func (b *fakeBuilder) Build(a Attempt, doc *Node, o *Options) error {
	return b.build(a, doc, o)
}

// linked checks all links between the nodes of a document. Like the original, it
// leaves out those between the document itself and its first child, which are only
// there in some cases, see TestDocumentInChain.
func linked(t *testing.T, doc *Node) {
	t.Helper()
	is(t, doc.Parent(), nil)
	is(t, doc.PreviousElement(), nil)
	is(t, doc.PreviousSibling(), nil)
	is(t, doc.NextSibling(), nil)
	var before *Node
	var check func(n *Node)
	check = func(n *Node) {
		var sibling *Node
		for _, c := range n.Contents() {
			is(t, c.Parent(), n)
			is(t, c.PreviousSibling(), sibling)
			if sibling != nil {
				is(t, sibling.NextSibling(), c)
			}
			if before != nil {
				is(t, c.PreviousElement(), before)
				is(t, before.NextElement(), c)
			}
			sibling, before = c, c
			check(c)
		}
		if sibling != nil {
			is(t, sibling.NextSibling(), nil)
		}
	}
	check(doc)
	if before != nil {
		is(t, before.NextElement(), nil)
	}
}
