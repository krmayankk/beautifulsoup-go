package soup

import (
	"slices"
	"testing"
)

func Test_tag(t *testing.T) {
	stripped := TextOptions{Strip: true}
	class(t, "TestTag", testCases{
		{"test__should_pretty_print", func(t *testing.T) {
			// The original also gets the indentation here, or None if there is
			// none. In Go that question does not come up, because the method is
			// only asked about text that is made pretty.
			tag := NewTag("a_tag", nil)
			is(t, tag.shouldPrettyPrint(), true)
			tag.conf = &config{}
			is(t, tag.shouldPrettyPrint(), true)
			tag.conf = &config{keepSpace: nameSet("some_other_tag")}
			is(t, tag.shouldPrettyPrint(), true)
			tag.conf = &config{keepSpace: nameSet("some_other_tag a_tag")}
			is(t, tag.shouldPrettyPrint(), false)
		}},
		{"test_len", func(t *testing.T) {
			soup := page("<top>1<b>2</b>3</top>")
			is(t, len(soup.Contents()), 1)
			is(t, soup.Len(), 1)
			is(t, soup.Find("top").Len(), 3)
			is(t, len(soup.Find("top").Contents()), 3)
		}},
		{"test_has_attr", func(t *testing.T) {
			foo := page("<foo attr='bar'>").Find("foo")
			is(t, foo.HasAttr("attr"), true)
			is(t, foo.HasAttr("attr2"), false)
		}},
		{"test_attributes_come_out_in_alphabetical_order", func(t *testing.T) {
			is(t, page(`<b a="1" z="5" m="3" f="2" y="4"></b>`).String(), `<b a="1" f="2" m="3" y="4" z="5"></b>`)
		}},
		{"test_string", func(t *testing.T) {
			is(t, page("<b>foo</b>").Find("b").OnlyString().Data, "foo")
		}},
		{"test_empty_tag_has_no_string", func(t *testing.T) {
			is(t, page("<b></b>").Find("b").OnlyString(), nil)
		}},
		{"test_tag_with_multiple_children_has_no_string", func(t *testing.T) {
			is(t, page("<a>foo<b></b><b></b></b>").Find("b").OnlyString(), nil)
			is(t, page("<a>foo<b></b>bar</b>").Find("b").OnlyString(), nil)
			a := page("<a>foo</b>").Find("a")
			must(a.Insert(1, "bar"))
			is(t, a.OnlyString(), nil)
		}},
		{"test_tag_with_recursive_string_has_string", func(t *testing.T) {
			soup := page("<a><b>foo</b></a>")
			is(t, soup.Find("a").OnlyString().Data, "foo")
			is(t, soup.OnlyString().Data, "foo")
		}},
		{"test_lack_of_string", func(t *testing.T) {
			is(t, page("<b>f<i>e</i>o</b>").Find("b").OnlyString(), nil)
			is(t, page("<b></b>").Find("b").OnlyString(), nil)
		}},
		{"test_all_text", func(t *testing.T) {
			a := page("<a>a<b>r</b>   <r> t </r></a>").Find("a")
			is(t, a.Text(), "ar  t ")
			is(t, a.GetText(stripped), "art")
			is(t, a.GetText(TextOptions{Separator: ","}), "a,r, , t ")
			is(t, a.GetText(TextOptions{Separator: ",", Strip: true}), "a,r,t")
		}},
		{"test_get_text_ignores_special_string_containers", func(t *testing.T) {
			soup := page("foo<!--IGNORE-->bar")
			is(t, soup.Text(), "foobar")
			is(t, soup.GetText(TextOptions{Types: []NodeType{TextNode, CommentNode}}), "fooIGNOREbar")
			is(t, soup.GetText(TextOptions{Types: AllStrings}), "fooIGNOREbar")
			is(t, page("foo<style>CSS</style><script>Javascript</script>bar").Text(), "foobar")
		}},
		{"test_all_strings_ignores_special_string_containers", func(t *testing.T) {
			same(t, data(page("foo<!--IGNORE-->bar").Strings()), []string{"foo", "bar"})
			same(t, data(page("foo<style>CSS</style><script>Javascript</script>bar").Strings()), []string{"foo", "bar"})
		}},
		{"test_string_methods_inside_special_string_container_tags", func(t *testing.T) {
			style := page("<div>a<style>Some CSS</style></div>")
			template := page("<div>a<template><p>Templated <b>text</b>.</p><!--With a comment.--></template></div>")
			script := page("<div>a<script><!--a comment-->Some text</script></div>")
			for _, soup := range []*Node{style, template, script} {
				is(t, soup.Find("div").Text(), "a")
				same(t, data(soup.Find("div").Strings()), []string{"a"})
			}
			is(t, style.Find("style").Text(), "Some CSS")
			same(t, data(style.Find("style").Strings()), []string{"Some CSS"})
			// The comment in the template is a real comment.
			is(t, template.Find("template").Text(), "Templated text.")
			same(t, data(template.Find("template").Strings()), []string{"Templated ", "text", "."})
			// The one in the script is only text.
			is(t, script.Find("script").Text(), "<!--a comment-->Some text")
			same(t, data(script.Find("script").Strings()), []string{"<!--a comment-->Some text"})
		}},
	})
	class(t, "TestMultiValuedAttributes", testCases{
		{"test_single_value_becomes_list", func(t *testing.T) {
			same(t, page("<a class='foo'>").Find("a").Attrs.Get("class").Value.([]string), []string{"foo"})
		}},
		{"test_multiple_values_becomes_list", func(t *testing.T) {
			same(t, page("<a class='foo bar'>").Find("a").AttrList("class"), []string{"foo", "bar"})
		}},
		{"test_multiple_values_separated_by_weird_whitespace", func(t *testing.T) {
			same(t, page("<a class='foo\tbar\nbaz'>").Find("a").AttrList("class"), []string{"foo", "bar", "baz"})
		}},
		{"test_attributes_joined_into_string_on_output", func(t *testing.T) {
			is(t, page("<a class='foo\tbar'>").Find("a").String(), `<a class="foo bar"></a>`)
		}},
		{"test_get_attribute_list", func(t *testing.T) {
			a := page("<a id='abc def'>").Find("a")
			same(t, a.AttrList("id"), []string{"abc def"})
			same(t, a.AttrList("no such attribute"), nil)
		}},
		{"test_accept_charset", func(t *testing.T) {
			form := page(`<form accept-charset="ISO-8859-1 UTF-8">`).Find("form")
			same(t, form.AttrList("accept-charset"), []string{"ISO-8859-1", "UTF-8"})
		}},
		{"test_cdata_attribute_applying_only_to_one_tag", func(t *testing.T) {
			a := page(`<a accept-charset="ISO-8859-1 UTF-8"></a>`).Find("a")
			is(t, a.Attrs.Get("accept-charset").Value, any("ISO-8859-1 UTF-8"))
		}},
		{"test_customization", func(t *testing.T) {
			soup := must(ParseWith(`<a class="foo" id="bar">`,
				Options{Parser: HTMLParser, MultiValued: map[string][]string{"*": {"id"}}}))
			attrs := soup.Find("a").Attrs
			is(t, attrs.Get("class").Value, any("foo"))
			is(t, slices.Equal(attrs.Get("id").Value.([]string), []string{"bar"}), true)
		}},
		{"test_hidden_tag_is_invisible", func(t *testing.T) {
			soup := page(`<div id="1"><span id="2">a string</span></div>`)
			soup.Find("span").Hidden = true
			is(t, soup.Find("div").String(), `<div id="1">a string</div>`)
		}},
	})
}
