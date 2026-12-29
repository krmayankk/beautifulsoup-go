package soup

import (
	"iter"
	"slices"
	"testing"
)

const cssPage = `
<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01//EN"
"http://www.w3.org/TR/html4/strict.dtd">
<html>
<head>
<title>The title</title>
<link rel="stylesheet" href="blah.css" type="text/css" id="l1">
</head>
<body>
<custom-dashed-tag class="dashed" id="dash1">Hello there.</custom-dashed-tag>
<div id="main" class="fancy">
<div id="inner">
<h1 id="header1">An H1</h1>
<p>Some text</p>
<p class="onep" id="p1">Some more text</p>
<h2 id="header2">An H2</h2>
<p class="class1 class2 class3" id="pmulti">Another</p>
<a href="http://bob.example.org/" rel="friend met" id="bob">Bob</a>
<h2 id="header3">Another H2</h2>
<a id="me" href="http://simonwillison.net/" rel="me">me</a>
<span class="s1">
<a href="#" id="s1a1">span1a1</a>
<a href="#" id="s1a2">span1a2 <span id="s1a2s1">test</span></a>
<span class="span2">
<a href="#" id="s2a1">span2a1</a>
</span>
<span class="span3"></span>
<custom-dashed-tag class="dashed" id="dash2"/>
<div data-tag="dashedvalue" id="data1"/>
</span>
</div>
<x id="xid">
<z id="zida"/>
<z id="zidab"/>
<z id="zidac"/>
</x>
<y id="yid">
<z id="zidb"/>
</y>
<p lang="en" id="lang-en">English</p>
<p lang="en-gb" id="lang-en-gb">English UK</p>
<p lang="en-us" id="lang-en-us">English US</p>
<p lang="fr" id="lang-fr">French</p>
</div>

<div id="footer">
</div>
`

func Test_css(t *testing.T) {
	soup := page(cssPage)
	selected := func(selector string) []*Node { return must(soup.Select(selector)) }
	// matches checks the ids of what a selector finds, in any order.
	matches := func(t *testing.T, found []*Node, want ...string) {
		t.Helper()
		var got []string
		for _, n := range found {
			got = append(got, id(n))
		}
		slices.Sort(got)
		slices.Sort(want)
		same(t, got, want)
	}
	// selectAll does that for lists of a selector and the ids it has to find.
	selectAll := func(t *testing.T, cases [][]string) {
		t.Helper()
		for _, c := range cases {
			t.Log(c[0])
			matches(t, selected(c[0]), c[1:]...)
		}
	}
	refuses := func(t *testing.T, selector string) {
		t.Helper()
		_, err := soup.Select(selector)
		if _, ok := err.(*SelectorError); !ok {
			t.Errorf("%s: got the error %v, want a *SelectorError", selector, err)
		}
	}

	class(t, "TestCSSSelectors", testCases{

		{"test_precompiled", func(t *testing.T) {
			sel := must(CompileSelector("div", SelectorOptions{}))
			divs := sel.Select(soup, 0)
			is(t, len(divs), 4)
			for _, div := range divs {
				is(t, div.Name, "div")
			}
			is(t, id(sel.SelectOne(soup)), "main")
		}},
		{"test_one_tag_one", func(t *testing.T) {
			titles := selected("title")
			is(t, len(titles), 1)
			is(t, titles[0].Name, "title")
			same(t, data(titles[0].Children()), []string{"The title"})
		}},
		{"test_one_tag_many", func(t *testing.T) {
			divs := selected("div")
			is(t, len(divs), 4)
			for _, div := range divs {
				is(t, div.Name, "div")
			}
			is(t, id(must(soup.SelectOne("div"))), "main")
		}},
		{"test_select_one_returns_none_if_no_match", func(t *testing.T) {
			is(t, must(soup.SelectOne("nonexistenttag")), nil)
		}},
		{"test_tag_in_tag_one", func(t *testing.T) {
			selectAll(t, [][]string{{"div div", "inner", "data1"}})
		}},
		{"test_tag_in_tag_many", func(t *testing.T) {
			for _, selector := range []string{"html div", "html body div", "body div"} {
				matches(t, selected(selector), "data1", "main", "inner", "footer")
			}
		}},
		{"test_limit", func(t *testing.T) {
			limited := func(selector string, limit int) []*Node {
				return must(CompileSelector(selector, SelectorOptions{})).Select(soup, limit)
			}
			matches(t, limited("html div", 1), "main")
			matches(t, limited("html body div", 2), "inner", "main")
			matches(t, limited("body div", 10), "data1", "main", "inner", "footer")
		}},
		{"test_tag_no_match", func(t *testing.T) {
			is(t, len(selected("del")), 0)
		}},
		{"test_invalid_tag", func(t *testing.T) {
			refuses(t, "tag%t")
		}},
		{"test_select_dashed_tag_ids", func(t *testing.T) {
			selectAll(t, [][]string{{"custom-dashed-tag", "dash1", "dash2"}})
		}},
		{"test_select_dashed_by_id", func(t *testing.T) {
			dashed := selected(`custom-dashed-tag[id="dash2"]`)
			is(t, dashed[0].Name, "custom-dashed-tag")
			is(t, id(dashed[0]), "dash2")
		}},
		{"test_dashed_tag_text", func(t *testing.T) {
			is(t, selected("body > custom-dashed-tag")[0].Text(), "Hello there.")
		}},
		{"test_select_dashed_matches_find_all", func(t *testing.T) {
			same(t, selected("custom-dashed-tag"), soup.FindAll("custom-dashed-tag"))
		}},
		{"test_header_tags", func(t *testing.T) {
			selectAll(t, [][]string{
				{"h1", "header1"},
				{"h2", "header2", "header3"},
			})
		}},
		{"test_class_one", func(t *testing.T) {
			for _, selector := range []string{".onep", "p.onep", "html p.onep"} {
				found := selected(selector)
				is(t, len(found), 1)
				is(t, found[0].Name, "p")
				same(t, found[0].AttrList("class"), []string{"onep"})
			}
		}},
		{"test_class_mismatched_tag", func(t *testing.T) {
			is(t, len(selected("div.onep")), 0)
		}},
		{"test_one_id", func(t *testing.T) {
			for _, selector := range []string{"div#inner", "#inner", "div div#inner"} {
				matches(t, selected(selector), "inner")
			}
		}},
		{"test_bad_id", func(t *testing.T) {
			is(t, len(selected("#doesnotexist")), 0)
		}},
		{"test_items_in_id", func(t *testing.T) {
			found := selected("div#inner p")
			is(t, len(found), 3)
			for _, p := range found {
				is(t, p.Name, "p")
			}
			same(t, found[1].AttrList("class"), []string{"onep"})
			is(t, found[0].HasAttr("class"), false)
		}},
		{"test_a_bunch_of_emptys", func(t *testing.T) {
			for _, selector := range []string{"div#main del", "div#main div.oops", "div div#main"} {
				is(t, len(selected(selector)), 0)
			}
		}},
		{"test_multi_class_support", func(t *testing.T) {
			for _, selector := range []string{".class1", "p.class1", ".class2", "p.class2", ".class3", "p.class3",
				"html p.class2", "div#inner .class2"} {
				matches(t, selected(selector), "pmulti")
			}
		}},
		{"test_multi_class_selection", func(t *testing.T) {
			for _, selector := range []string{".class1.class3", ".class3.class2", ".class1.class2.class3"} {
				matches(t, selected(selector), "pmulti")
			}
		}},
		{"test_child_selector", func(t *testing.T) {
			selectAll(t, [][]string{{".s1 > a", "s1a1", "s1a2"}})
			selectAll(t, [][]string{{".s1 > a span", "s1a2s1"}})
		}},
		{"test_child_selector_id", func(t *testing.T) {
			selectAll(t, [][]string{{".s1 > a#s1a2 span", "s1a2s1"}})
		}},
		{"test_attribute_equals", func(t *testing.T) {
			selectAll(t, [][]string{
				{`p[class="onep"]`, "p1"},
				{`p[id="p1"]`, "p1"},
				{`[class="onep"]`, "p1"},
				{`[id="p1"]`, "p1"},
				{`link[rel="stylesheet"]`, "l1"},
				{`link[type="text/css"]`, "l1"},
				{`link[href="blah.css"]`, "l1"},
				{`link[href="no-blah.css"]`},
				{`[rel="stylesheet"]`, "l1"},
				{`[type="text/css"]`, "l1"},
				{`[href="blah.css"]`, "l1"},
				{`[href="no-blah.css"]`},
				{`p[href="no-blah.css"]`},
				{`[href="no-blah.css"]`},
			})
		}},
		{"test_attribute_tilde", func(t *testing.T) {
			selectAll(t, [][]string{
				{`p[class~="class1"]`, "pmulti"},
				{`p[class~="class2"]`, "pmulti"},
				{`p[class~="class3"]`, "pmulti"},
				{`[class~="class1"]`, "pmulti"},
				{`[class~="class2"]`, "pmulti"},
				{`[class~="class3"]`, "pmulti"},
				{`a[rel~="friend"]`, "bob"},
				{`a[rel~="met"]`, "bob"},
				{`[rel~="friend"]`, "bob"},
				{`[rel~="met"]`, "bob"},
			})
		}},
		{"test_attribute_startswith", func(t *testing.T) {
			selectAll(t, [][]string{
				{`[rel^="style"]`, "l1"},
				{`link[rel^="style"]`, "l1"},
				{`notlink[rel^="notstyle"]`},
				{`[rel^="notstyle"]`},
				{`link[rel^="notstyle"]`},
				{`link[href^="bla"]`, "l1"},
				{`a[href^="http://"]`, "bob", "me"},
				{`[href^="http://"]`, "bob", "me"},
				{`[id^="p"]`, "pmulti", "p1"},
				{`[id^="m"]`, "me", "main"},
				{`div[id^="m"]`, "main"},
				{`a[id^="m"]`, "me"},
				{`div[data-tag^="dashed"]`, "data1"},
			})
		}},
		{"test_attribute_endswith", func(t *testing.T) {
			selectAll(t, [][]string{
				{`[href$=".css"]`, "l1"},
				{`link[href$=".css"]`, "l1"},
				{`link[id$="1"]`, "l1"},
				{`[id$="1"]`, "data1", "l1", "p1", "header1", "s1a1", "s2a1", "s1a2s1", "dash1"},
				{`div[id$="1"]`, "data1"},
				{`[id$="noending"]`},
			})
		}},
		{"test_attribute_contains", func(t *testing.T) {
			selectAll(t, [][]string{
				{`[rel*="style"]`, "l1"},
				{`link[rel*="style"]`, "l1"},
				{`notlink[rel*="notstyle"]`},
				{`[rel*="notstyle"]`},
				{`link[rel*="notstyle"]`},
				{`link[href*="bla"]`, "l1"},
				{`[href*="http://"]`, "bob", "me"},
				{`[id*="p"]`, "pmulti", "p1"},
				{`div[id*="m"]`, "main"},
				{`a[id*="m"]`, "me"},
				{`[href*=".css"]`, "l1"},
				{`link[href*=".css"]`, "l1"},
				{`link[id*="1"]`, "l1"},
				{`[id*="1"]`, "data1", "l1", "p1", "header1", "s1a1", "s1a2", "s2a1", "s1a2s1", "dash1"},
				{`div[id*="1"]`, "data1"},
				{`[id*="noending"]`},
				{`[href*="."]`, "bob", "me", "l1"},
				{`a[href*="."]`, "bob", "me"},
				{`link[href*="."]`, "l1"},
				{`div[id*="n"]`, "main", "inner"},
				{`div[id*="nn"]`, "inner"},
				{`div[data-tag*="edval"]`, "data1"},
			})
		}},
		{"test_attribute_exact_or_hypen", func(t *testing.T) {
			selectAll(t, [][]string{
				{`p[lang|="en"]`, "lang-en", "lang-en-gb", "lang-en-us"},
				{`[lang|="en"]`, "lang-en", "lang-en-gb", "lang-en-us"},
				{`p[lang|="fr"]`, "lang-fr"},
				{`p[lang|="gb"]`},
			})
		}},
		{"test_attribute_exists", func(t *testing.T) {
			selectAll(t, [][]string{
				{"[rel]", "l1", "bob", "me"},
				{"link[rel]", "l1"},
				{"a[rel]", "bob", "me"},
				{"[lang]", "lang-en", "lang-en-gb", "lang-en-us", "lang-fr"},
				{"p[class]", "p1", "pmulti"},
				{"[blah]"},
				{"p[blah]"},
				{"div[data-tag]", "data1"},
			})
		}},
		{"test_quoted_space_in_selector_name", func(t *testing.T) {
			styled := page(`<div style="display: wrong">nope</div>
        <div style="display: right">yes</div>
        `)
			selects(t, must(styled.Select(`div[style="display: right"]`)), "yes")
		}},
		{"test_unsupported_pseudoclass", func(t *testing.T) {
			refuses(t, "a:no-such-pseudoclass")
			refuses(t, "a:nth-of-type(a)")
		}},
		{"test_nth_of_type", func(t *testing.T) {
			selects(t, selected("div#inner p:nth-of-type(1)"), "Some text")
			selects(t, selected("div#inner p:nth-of-type(3)"), "Another")
			// There is no fourth paragraph, and none with the number zero.
			is(t, len(selected("div#inner p:nth-of-type(4)")), 0)
			is(t, len(selected("div p:nth-of-type(0)")), 0)
		}},
		{"test_nth_of_type_direct_descendant", func(t *testing.T) {
			selects(t, selected("div#inner > p:nth-of-type(1)"), "Some text")
		}},
		{"test_id_child_selector_nth_of_type", func(t *testing.T) {
			selectAll(t, [][]string{{"#inner > p:nth-of-type(2)", "p1"}})
		}},
		{"test_select_on_element", func(t *testing.T) {
			// The other tests search the whole page. This one searches in a tag, so
			// it does not find the <div id="footer">.
			selectsIDs(t, must(soup.Find("div", ID("main")).Select("div")), "inner", "data1")
		}},
		{"test_overspecified_child_id", func(t *testing.T) {
			selectAll(t, [][]string{{".fancy #inner", "inner"}})
			selectAll(t, [][]string{{".normal #inner"}})
		}},
		{"test_adjacent_sibling_selector", func(t *testing.T) {
			selectAll(t, [][]string{
				{"#p1 + h2", "header2"},
				{"#p1 + h2 + p", "pmulti"},
				{"#p1 + #header2 + .class1", "pmulti"},
				{"#p1 + p"},
			})
		}},
		{"test_general_sibling_selector", func(t *testing.T) {
			selectAll(t, [][]string{
				{"#p1 ~ h2", "header2", "header3"},
				{"#p1 ~ #header2", "header2"},
				{"#p1 ~ h2 + a", "me"},
				{`#p1 ~ h2 + [rel="me"]`, "me"},
				{"#inner ~ h2"},
			})
		}},
		{"test_dangling_combinator", func(t *testing.T) {
			refuses(t, "h1 >")
		}},
		{"test_sibling_combinator_wont_select_same_tag_twice", func(t *testing.T) {
			selectAll(t, [][]string{{"p[lang] ~ p", "lang-en-gb", "lang-en-us", "lang-fr"}})
		}},
		{"test_multiple_select", func(t *testing.T) {
			selectAll(t, [][]string{{"x, y", "xid", "yid"}})
		}},
		{"test_multiple_select_with_no_space", func(t *testing.T) {
			selectAll(t, [][]string{{"x,y", "xid", "yid"}})
		}},
		{"test_multiple_select_with_more_space", func(t *testing.T) {
			selectAll(t, [][]string{{"x,    y", "xid", "yid"}})
		}},
		{"test_multiple_select_duplicated", func(t *testing.T) {
			selectAll(t, [][]string{{"x, x", "xid"}})
		}},
		{"test_multiple_select_sibling", func(t *testing.T) {
			selectAll(t, [][]string{{"x, y ~ p[lang=fr]", "xid", "lang-fr"}})
		}},
		{"test_multiple_select_tag_and_direct_descendant", func(t *testing.T) {
			selectAll(t, [][]string{{"x, y > z", "xid", "zidb"}})
		}},
		{"test_multiple_select_direct_descendant_and_tags", func(t *testing.T) {
			selectAll(t, [][]string{{"div > x, y, z", "xid", "yid", "zida", "zidb", "zidab", "zidac"}})
		}},
		{"test_multiple_select_indirect_descendant", func(t *testing.T) {
			selectAll(t, [][]string{{"div x,y,  z", "xid", "yid", "zida", "zidb", "zidab", "zidac"}})
		}},
		{"test_invalid_multiple_select", func(t *testing.T) {
			refuses(t, ",x, y")
			refuses(t, "x,,y")
		}},
		{"test_multiple_select_attrs", func(t *testing.T) {
			selectAll(t, [][]string{{"p[lang=en], p[lang=en-gb]", "lang-en", "lang-en-gb"}})
		}},
		{"test_multiple_select_ids", func(t *testing.T) {
			selectAll(t, [][]string{{"x, y > z[id=zida], z[id=zidab], z[id=zidb]", "xid", "zidb", "zidab"}})
		}},
		{"test_multiple_select_nested", func(t *testing.T) {
			selectAll(t, [][]string{{"body > div > x, y > z", "xid", "zidb"}})
		}},
		{"test_select_duplicate_elements", func(t *testing.T) {
			// If there are equal tags in a page, a selector finds all of them. So
			// does FindAll.
			soup := page(`<div class="c1"/><div class="c2"/><div class="c1"/>`)
			found := must(soup.Select(".c1, .c2"))
			is(t, len(found), 3)
			same(t, soup.FindAll(nil, Class([]string{"c1", "c2"})), found)
		}},
		{"test_closest", func(t *testing.T) {
			inner, main := soup.Find("div", ID("inner")), soup.Find("div", ID("main"))
			is(t, must(inner.Closest("div[id=main]")), main)
		}},
		{"test_match", func(t *testing.T) {
			inner, main := soup.Find("div", ID("inner")), soup.Find("div", ID("main"))
			is(t, must(inner.Match("div[id=main]")), false)
			is(t, must(main.Match("div[id=main]")), true)
		}},
		{"test_iselect", func(t *testing.T) {
			var headers iter.Seq[*Node] = must(CompileSelector("h2", SelectorOptions{})).All(soup)
			same(t, ids(headers), []string{"header2", "header3"})
		}},
		{"test_filter", func(t *testing.T) {
			inner := soup.Find("div", ID("inner"))
			is(t, len(must(inner.Filter("h2"))), 2)
			selectsIDs(t, must(inner.Filter("h2[id=header3]")), "header3")
		}},
		{"test_escape", func(t *testing.T) {
			is(t, EscapeSelector(".foo#bar"), `\.foo\#bar`)
			is(t, EscapeSelector("()[]{}"), `\(\)\[\]\{\}`)
			is(t, EscapeSelector(".foo"), `\.foo`)
		}},
	})
}
