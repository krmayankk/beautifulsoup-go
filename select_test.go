package soup

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/krmayankk/beautifulsoup-go/css"
)

// These tests are about what the original tests of Beautiful Soup in css_test.go
// leave out.

func compileSelector(t *testing.T, selector string, o SelectorOptions) *Selector {
	t.Helper()
	s, err := CompileSelector(selector, o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSelectorNamespaces(t *testing.T) {
	doc := Parse(`<a id=html href=x></a><svg><a id=svg xlink:href=y></a><linearGradient id=g /></svg>`)
	o := SelectorOptions{Namespaces: map[string]string{
		"s": "http://www.w3.org/2000/svg", "x": "http://www.w3.org/1999/xlink"}}
	for selector, want := range map[string][]string{
		"a":              {"html", "svg"},
		"s|a":            {"svg"},
		"*|a:not(s|a)":   {"html"},
		"[x|href]":       {"svg"},
		"[*|href]":       {"html", "svg"},
		"unknown|a":      nil,
		"lineargradient": nil, // in SVG capital letters matter
		"linearGradient": {"g"},
	} {
		t.Log(selector)
		selectsIDs(t, compileSelector(t, selector, o).Select(doc, 0), want...)
	}
}

func TestSelectorOptions(t *testing.T) {
	doc := page("<h1 id=1></h1><h2 id=2><b id=3><i id=4></i></b></h2>")
	custom := []css.Custom{{Name: ":--head", Selector: "h1, h2"}, {Name: ":--full", Selector: ":--head:not(:empty)"}}
	selectsIDs(t, compileSelector(t, ":--full", SelectorOptions{Custom: custom}).Select(doc, 0), "2")
	selectsIDs(t, compileSelector(t, ":has(> b > i)", SelectorOptions{NoStrict: true}).Select(doc, 0), "2")

	for _, c := range []struct {
		selector string
		o        SelectorOptions
	}{
		{":--full", SelectorOptions{}},
		{":--a", SelectorOptions{Custom: []css.Custom{{Name: ":--a", Selector: ":--a"}}}},
		{"a", SelectorOptions{Custom: []css.Custom{{Name: ":a", Selector: "a"}}}},
		{":has(> b > i)", SelectorOptions{}},
		{`b:h\61s(i)`, SelectorOptions{Ignore: []string{":HAS"}}},
		{"b", SelectorOptions{Ignore: []string{"has"}}},
		{"a b c d", SelectorOptions{MaxParts: 3}},
	} {
		_, err := CompileSelector(c.selector, c.o)
		if e := new(SelectorError); !errors.As(err, &e) {
			t.Errorf("%s: got the error %v, want a *SelectorError", c.selector, err)
		}
	}
}

func TestSelectorError(t *testing.T) {
	_, err := CompileSelector("é,\nb  [c", SelectorOptions{})
	is(t, err.Error(), `css: this is not a complete attribute selector (line 2, column 4 of "é,\nb  [c")`)
}

func TestSelectorNoCache(t *testing.T) {
	doc := page("<p id=1></p><p id=2></p><p id=3></p>")
	s := compileSelector(t, "p:first-child, .on ~ p", SelectorOptions{NoCache: true})
	var got []string
	for p := range s.All(doc) {
		got = append(got, id(p))
		p.SetAttr("class", "on")
	}
	same(t, got, []string{"1", "2", "3"})
}

// A selector must not find anything in a string, and not fail either.
func TestSelectorOnString(t *testing.T) {
	text := page("<p>x").Find("p").Contents()[0]
	is(t, len(must(text.Select("*"))), 0)
	is(t, must(text.SelectOne("*")), nil)
	is(t, must(text.Match("*")), false)
	is(t, len(must(text.Filter("*"))), 0)
	is(t, len(must(page("").Select(":root, :scope, *"))), 0)
}

// The time must not explode for pages that are very deep or very wide.
func TestSelectorSpeed(t *testing.T) {
	const size = 20000
	start := time.Now()
	for _, html := range []string{
		strings.Repeat("<div>", size) + "x",
		strings.Repeat("<div>x</div>", size),
		"<form>" + strings.Repeat("<input type=radio name=a><select><option>x</select>", size/2),
	} {
		doc := page(html)
		for _, selector := range []string{"div div div p", "div ~ div ~ p", ":has(p)", ":has(~ p)", ":nth-last-child(2n of :nth-child(odd))",
			`:-soup-contains("y")`, ":only-of-type", ":lang(en)", ":dir(rtl)", "[id]:checked, :default, :indeterminate[id]", "[id]:disabled",
			":read-write", "div > div > p"} {
			must(doc.Select(selector))
			if d := time.Since(start); d > time.Minute {
				t.Fatalf("%s: this takes too long", selector)
			}
		}
	}
	t.Log(time.Since(start))
}
