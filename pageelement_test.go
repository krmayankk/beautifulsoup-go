package soup

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func Test_pageelement(t *testing.T) {
	encode := func(n *Node, encoding string) string {
		return string(must(n.Encode(PrintOptions{Encoding: encoding})))
	}
	const snowman = "<b>\u2603</b>"
	class(t, "TestEncoding", testCases{
		{"test_unicode_string_can_be_encoded", func(t *testing.T) {
			is(t, encode(page(snowman).Find("b").OnlyString(), "utf-8"), "\u2603")
		}},
		{"test_tag_containing_unicode_string_can_be_encoded", func(t *testing.T) {
			is(t, encode(page(snowman).Find("b"), "utf-8"), snowman)
		}},
		{"test_encoding_substitutes_unrecognized_characters_by_default", func(t *testing.T) {
			is(t, encode(page(snowman).Find("b"), "ascii"), "<b>&#9731;</b>")
		}},
		{"test_encoding_can_be_made_strict", func(t *testing.T) {
			got, err := page(snowman).Encode(PrintOptions{Encoding: "ascii", Strict: true})
			fails(t, got, err)
		}},
		{"test_decode_contents", func(t *testing.T) {
			is(t, page(snowman).Find("b").InnerHTML(), "\u2603")
		}},
		{"test_encode_contents", func(t *testing.T) {
			got := must(page(snowman).Find("b").Encode(PrintOptions{Encoding: "utf8", Inner: true}))
			is(t, string(got), "\u2603")
		}},
		{"test_encode_deeply_nested_document", func(t *testing.T) {
			// The original uses 1001 tags, where Python cannot call functions
			// any deeper. Go could, so there are more here.
			const depth = 100_000
			got := must(page(strings.Repeat("<span>", depth)).Encode(PrintOptions{}))
			is(t, bytes.Count(got, []byte("<span>")), depth)
		}},
		{"test_repr", func(t *testing.T) {
			is(t, page(snowman).String(), snowman)
		}},
	})

	const sacre = "<b>&lt;&lt;Sacré bleu!&gt;&gt;</b>"
	upper := Formatter{Escape: strings.ToUpper}
	class(t, "TestFormatters", testCases{
		{"test_default_formatter_is_minimal", func(t *testing.T) {
			is(t, page(sacre).HTML(), sacre)
			is(t, page(sacre).Print(PrintOptions{}), sacre)
		}},
		{"test_formatter_html", func(t *testing.T) {
			is(t, page("<br>"+sacre).Format(Named), "<br/><b>&lt;&lt;Sacr&eacute; bleu!&gt;&gt;</b>")
		}},
		{"test_formatter_html5", func(t *testing.T) {
			is(t, page("<br>"+sacre).Format(HTML5), "<br><b>&lt;&lt;Sacr&eacute; bleu!&gt;&gt;</b>")
		}},
		{"test_formatter_minimal", func(t *testing.T) {
			is(t, page(sacre).Format(Minimal), sacre)
		}},
		{"test_formatter_null", func(t *testing.T) {
			is(t, page(sacre).Format(Unescaped), "<b><<Sacré bleu!>></b>")
		}},
		{"test_formatter_custom", func(t *testing.T) {
			is(t, page("<b>&lt;foo&gt;</b><b>bar</b><br/>").Format(upper), "<b><FOO></b><b>BAR</b><br/>")
		}},
		{"test_formatter_is_run_on_attribute_values", func(t *testing.T) {
			const html = `<a href="http://a.com?a=b&c=é">e</a>`
			a := page(html).Find("a")
			is(t, a.HTML(), `<a href="http://a.com?a=b&amp;c=é">e</a>`)
			is(t, a.Format(Minimal), `<a href="http://a.com?a=b&amp;c=é">e</a>`)
			is(t, a.Format(Named), `<a href="http://a.com?a=b&amp;c=&eacute;">e</a>`)
			is(t, a.Format(Unescaped), html)
			is(t, a.Format(upper), `<a href="HTTP://A.COM?A=B&C=É">E</a>`)
		}},
		{"test_formatter_skips_script_tag_for_html_documents", func(t *testing.T) {
			got := encode(page("\n  <script type=\"text/javascript\">\n   console.log(\"< < hey > > \");\n  </script>\n"), "")
			is(t, strings.Contains(got, "< < hey > >"), true)
		}},
		{"test_formatter_skips_style_tag_for_html_documents", func(t *testing.T) {
			got := encode(page("\n  <style type=\"text/css\">\n   console.log(\"< < hey > > \");\n  </style>\n"), "")
			is(t, strings.Contains(got, "< < hey > >"), true)
		}},
		{"test_prettify_leaves_preformatted_text_alone", func(t *testing.T) {
			div := page("<div>  foo  <pre>  \tbar\n  \n  </pre>  baz  <textarea> eee\nfff\t</textarea></div>").Find("div")
			is(t, div.Prettify(), "<div>\n foo\n <pre>  \tbar\n  \n  </pre>\n baz\n <textarea> eee\nfff\t</textarea>\n</div>\n")
		}},
		{"test_prettify_handles_nested_string_literal_tags", func(t *testing.T) {
			// Nothing inside of the first <pre> changes. The first </pre> is
			// not its end, because it is in a <script>.
			const pre = "<pre><code>some\n<script><pre>code</pre></script> for you \n</code></pre>"
			is(t, page("<div>"+pre+"</div>").Find("div").Prettify(), "<div>\n "+pre+"\n</div>\n")
		}},
		{"test_prettify_accepts_formatter_function", func(t *testing.T) {
			got := page("<html><body>foo</body></html>").Print(PrintOptions{Formatter: &upper, Pretty: true})
			is(t, strings.Contains(got, "FOO"), true)
		}},
		{"test_prettify_outputs_unicode_by_default", func(t *testing.T) {
			// The original tests the type of the result. In Go there are two
			// methods instead, and the compiler knows their types.
			var got string = page("<a></a>").Prettify()
			is(t, got, "<a>\n</a>\n")
		}},
		{"test_prettify_can_encode_data", func(t *testing.T) {
			var got []byte = must(page("<a></a>").Encode(PrintOptions{Pretty: true, Encoding: "utf-8"}))
			is(t, string(got), "<a>\n</a>\n")
		}},
		{"test_html_entity_substitution_off_by_default", func(t *testing.T) {
			is(t, encode(page("<b>Sacré bleu!</b>").Find("b"), "utf-8"), "<b>Sacré bleu!</b>")
		}},
		{"test_encoding_substitution", func(t *testing.T) {
			soup := page(`<meta content="text/html; charset=x-sjis" http-equiv="Content-type"/>`)
			content, _ := soup.Find("meta").Attr("content")
			is(t, content, "text/html; charset=x-sjis")
			for _, encoding := range []string{"utf-8", "euc_jp", "shift-jis"} {
				is(t, strings.Contains(encode(soup, encoding), "charset="+encoding), true)
			}
			utf16 := DecodePage([]byte(encode(soup, "utf-16")), DecodeOptions{Known: []string{"utf-16"}})
			is(t, strings.Contains(utf16.Text, "charset=utf-16"), true)
		}},
		{"test_encoding_substitution_doesnt_happen_if_tag_is_strained", func(t *testing.T) {
			soup := pageOnly(`<head><meta content="text/html; charset=x-sjis" http-equiv="Content-type"/></head><pre>foo</pre>`, NewStrainer("pre"))
			is(t, soup.Contents()[0].Name, "pre")
		}},
	})

	const w3c = `<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.0 Transitional//EN"
"http://www.w3.org/TR/REC-html40/transitional.dtd">
<html>
<head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8">
<title>Beautiful Soup: We called him Tortoise because he taught us.</title>
<link rev="made" href="mailto:leonardr@segfault.org">
<meta name="Description" content="Beautiful Soup: an HTML parser optimized for screen-scraping.">
<meta name="generator" content="Markov Approximation 1.4 (module: leonardr)">
<meta name="author" content="Leonard Richardson">
</head>
<body>
<a href="foo">foo</a>
<a href="foo"><b>bar</b></a>
</body>
</html>`
	class(t, "TestPersistence", testCases{
		{"test_deepcopy_identity", func(t *testing.T) {
			soup := page(w3c)
			clone := soup.Clone()
			is(t, clone.HTML(), soup.HTML())
			linked(t, clone)
		}},
		{"test_copy_deeply_nested_document", func(t *testing.T) {
			soup := page(strings.Repeat("<span>", 100_000))
			is(t, soup.Clone().Equal(soup), true)
		}},
		{"test_copy_preserves_encoding", func(t *testing.T) {
			soup := must(ParseBytes([]byte("<p>&nbsp;</p>"), Options{Parser: HTMLParser}))
			clone := soup.Clone()
			is(t, clone.String(), "<p>\u00a0</p>")
			is(t, clone.Info().Encoding, soup.Info().Encoding)
			is(t, clone.Info().Encoding, "utf-8")
		}},
		{"test_copy_preserves_builder_information", func(t *testing.T) {
			soup := must(ParseWith("<p></p>", Options{Parser: HTMLParser, Void: []string{"p"}, KeepSpace: []string{"p"}}))
			tag := soup.Find("p")
			tag.Line, tag.Column = 10, 33
			clone := tag.Clone()
			is(t, clone.Line, 10)
			is(t, clone.Column, 33)
			is(t, clone.IsVoid(), true)
			is(t, clone.shouldPrettyPrint(), false)
			// This holds the attributes with lists and the types of strings.
			is(t, clone.conf, tag.conf)
		}},
		{"test_copy_navigablestring_is_not_attached_to_tree", func(t *testing.T) {
			s := page("<b>Foo<a></a></b><b>Bar</b>").Find(nil, Text("Foo"))
			clone := s.Clone()
			is(t, clone.Equal(s), true)
			is(t, clone.Parent(), nil)
			is(t, clone.NextElement(), nil)
			is(t, s.NextSibling() != nil, true)
			is(t, clone.NextSibling(), nil)
			is(t, clone.PreviousElement(), nil)
		}},
		{"test_copy_navigablestring_subclass_has_same_type", func(t *testing.T) {
			s := page("<b><!--Foo--></b>").OnlyString()
			clone := s.Clone()
			is(t, clone.Equal(s), true)
			is(t, clone.Type, CommentNode)
		}},
		{"test_copy_entire_soup", func(t *testing.T) {
			soup := page("<div><b>Foo<a></a></b><b>Bar</b></div>end")
			is(t, soup.Clone().Equal(soup), true)
		}},
		{"test_copy_tag_copies_contents", func(t *testing.T) {
			div := page("<div class='a b c'><b>Foo<a></a></b><b>Bar</b></div>end").Find("div")
			clone := div.Clone()
			is(t, clone.String(), div.String())
			is(t, clone.Equal(div), true)
			is(t, clone != div, true)

			// The copy is in no tree.
			is(t, clone.Parent(), nil)
			is(t, clone.PreviousElement(), nil)
			is(t, clone.Find(nil, Text("Bar")).NextElement(), nil)
			is(t, div.Find(nil, Text("Bar")).NextElement() != nil, true)

			// The lists of attributes are copies too.
			list := div.Attrs.Get("class").Value.([]string)
			list[0] = "x"
			div.SetAttr("class", append(list, "d"))
			same(t, div.AttrList("class"), []string{"x", "b", "c", "d"})
			same(t, clone.AttrList("class"), []string{"a", "b", "c"})
		}},
	})

	class(t, "TestEquality", testCases{
		{"test_comparison", func(t *testing.T) {
			// In Go "==" asks whether it is the same node. The method Equal is
			// the comparison of the original.
			soup := page("<a>string</a> <a>string</a>")
			a, s := soup.FindAll("a"), soup.FindAll(nil, Text("string"))
			is(t, a[0].Equal(a[1]), true)
			is(t, a[0] == a[1], false)
			is(t, s[0].Equal(s[1]), true)
			is(t, s[0].Data, "string")
			is(t, a[0].Equal(s[0]), false)
		}},
	})

	class(t, "TestElementCreation", testCases{
		{"test_new_tag", func(t *testing.T) {
			// The original uses a class of its own for attributes to see that a
			// new tag knows how its document was read. Here the options say
			// that a tag <name> has no contents and that attr1 is a list.
			soup := must(ParseWith("<a href='foo'>", Options{
				Parser: HTMLParser, Void: []string{"name"}, MultiValued: map[string][]string{"name": {"attr1"}}}))
			a := soup.Find("a")
			tag := a.NewTag("name", map[string]any{"attr1": "value1", "attr2": "value2"})
			is(t, tag.Parent(), nil)
			is(t, tag.IsVoid(), true)
			is(t, tag.conf, a.conf)

			tag.Prefix, tag.Namespace, tag.Line, tag.Column = "nsprefix", "namespace", 10, 5
			must(0, tag.SetString("contents"))
			is(t, tag.Namespace, "namespace")
			is(t, tag.String(), `<nsprefix:name attr1="value1" attr2="value2">contents</nsprefix:name>`)
			is(t, tag.Line, 10)
			is(t, tag.Column, 5)
			is(t, tag.OnlyString().Data, "contents")

			// The original cannot make a new tag from one that is in no tree. It
			// has to find the document for that. Here the tag itself is enough.
			is(t, tag.NewTag("name", nil).IsVoid(), true)
		}},
		{"test_new_string", func(t *testing.T) {
			// The original also tests that a document can have a class of its
			// own for comments. In Go there are no such classes, and so a new
			// string needs no document.
			s := NewString(CommentNode, "a new string")
			is(t, s.Parent(), nil)
			is(t, s.NextElement(), nil)
			is(t, s.Type, CommentNode)
			is(t, s.Data, "a new string")
			a := page("<a href='foo'>").Find("a")
			must(a.Append(s))
			is(t, slices.Contains(a.Contents(), s), true)
			is(t, a.String(), `<a href="foo"><!--a new string--></a>`)
		}},
	})
}
