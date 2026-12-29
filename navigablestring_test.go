package soup

import (
	"slices"
	"testing"
)

func Test_navigablestring(t *testing.T) {
	class(t, "TestNavigableString", testCases{
		{"test_text_acquisition_methods", func(t *testing.T) {
			s := NewString(TextNode, "fee ")
			cdata := NewString(CDataNode, "fie ")
			comment := NewString(CommentNode, "foe ")

			is(t, s.Text(), "fee ")
			is(t, s.OnlyString(), s)
			is(t, s.GetText(TextOptions{Strip: true}), "fee")
			same(t, data(s.Strings()), []string{"fee "})
			same(t, slices.Collect(s.StrippedStrings()), []string{"fee"})

			is(t, cdata.Text(), "fie ")
			is(t, cdata.OnlyString(), cdata)
			is(t, cdata.GetText(TextOptions{Strip: true}), "fie")
			same(t, data(cdata.Strings()), []string{"fie "})
			same(t, slices.Collect(cdata.StrippedStrings()), []string{"fie"})

			// A comment is not text, unless you ask for it.
			is(t, comment.Text(), "")
			same(t, data(comment.Strings()), nil)
			same(t, slices.Collect(comment.StrippedStrings()), nil)
			is(t, comment.GetText(TextOptions{Strip: true, Types: []NodeType{CommentNode}}), "foe")
			is(t, comment.GetText(TextOptions{Types: []NodeType{CommentNode, TextNode}}), "foe ")
		}},
	})
	class(t, "TestNavigableStringSubclasses", testCases{
		{"test_cdata", func(t *testing.T) {
			soup := page("")
			cdata := NewString(CDataNode, "foo")
			must(soup.Insert(1, cdata))
			is(t, soup.String(), "<![CDATA[foo]]>")
			is(t, soup.Find(nil, Text("foo")), cdata)
			is(t, soup.Contents()[0].Data, "foo")
		}},
		{"test_cdata_is_never_formatted", func(t *testing.T) {
			count := 0
			increment := func(string) string {
				count++
				return "BITTER FAILURE"
			}
			soup := page("")
			must(soup.Insert(1, NewString(CDataNode, "<><><>")))
			is(t, soup.Format(Formatter{Escape: increment}), "<![CDATA[<><><>]]>")
			is(t, count, 1)
		}},
		{"test_doctype_ends_in_newline", func(t *testing.T) {
			soup := page("")
			must(soup.Insert(1, NewString(DoctypeNode, "foo")))
			is(t, soup.String(), "<!DOCTYPE foo>\n")
		}},
		{"test_declaration", func(t *testing.T) {
			is(t, NewString(DeclarationNode, "foo").HTML(), "<?foo?>")
		}},
		{"test_default_string_containers", func(t *testing.T) {
			soup := page("<div>text</div><script>text</script><style>text</style>")
			var types []NodeType
			for _, s := range soup.FindAll(nil, Text(true)) {
				types = append(types, s.Type)
			}
			same(t, types, []NodeType{TextNode, ScriptNode, StylesheetNode})

			// The template is a TemplateStringNode, although it is inside of a <p>.
			soup = page("<template>Some text<p>In a tag</p></template>Some text outside")
			template := soup.Find("template")
			count := 0
			for s := range template.Strings(AllStrings...) {
				is(t, s.Type, TemplateStringNode)
				count++
			}
			is(t, count, 2)
			is(t, template.NextSibling().Type, TextNode)

			markup := "<template>Some text<p>In a tag</p><!--with a comment--></template>"
			is(t, page(markup).Find("template").String(), markup)
		}},
		{"test_ruby_strings", func(t *testing.T) {
			soup := page("<ruby>漢 <rp>(</rp><rt>kan</rt><rp>)</rp> 字 <rp>(</rp><rt>ji</rt><rp>)</rp></ruby>")
			is(t, soup.Find("rp").OnlyString().Type, RubyParenthesisNode)
			is(t, soup.Find("rt").OnlyString().Type, RubyTextNode)
			is(t, soup.GetText(TextOptions{Strip: true}), "漢字")
			is(t, soup.GetText(TextOptions{Strip: true, Types: []NodeType{TextNode, RubyTextNode, RubyParenthesisNode}}),
				"漢(kan)字(ji)")
		}},
	})
}
