package soup

import (
	"strings"
	"testing"
)

func Test_html5lib(t *testing.T) {
	s := smoke{HTML5Lib, func(html string) string {
		return "<html><head></head><body>" + html + "</body></html>"
	}}
	namespace := func(t *testing.T, html, want string, tags ...string) {
		soup := s.read(t, html)
		for _, tag := range tags {
			is(t, soup.Find(tag).Namespace, want)
		}
	}
	class(t, "TestHTML5LibBuilder", s.tests().with(testCases{
		// These are from the class HTML5TreeBuilderSmokeTest.
		{"test_real_xhtml_document", func(t *testing.T) {
			// The original does not test anything here, because XHTML is not
			// HTML5. This is what it answers.
			soup := s.readBytes(t, `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN">
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Hello.</title></head>
<body>Goodbye.</body>
</html>`, "")
			is(t, encodeAs(soup, "utf-8"), `<!--?xml version="1.0" encoding="utf-8"?--><!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN">
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Hello.</title></head>
<body>Goodbye.
</body></html>`)
		}},
		{"test_html_tags_have_namespace", func(t *testing.T) {
			namespace(t, "<a>", "http://www.w3.org/1999/xhtml", "a")
		}},
		{"test_svg_tags_have_namespace", func(t *testing.T) {
			namespace(t, "<svg><circle/></svg>", "http://www.w3.org/2000/svg", "svg", "circle")
		}},
		{"test_mathml_tags_have_namespace", func(t *testing.T) {
			namespace(t, "<math><msqrt>5</msqrt></math>", "http://www.w3.org/1998/Math/MathML", "math", "msqrt")
		}},
		{"test_xml_declaration_becomes_comment", func(t *testing.T) {
			first := s.read(t, `<?xml version="1.0" encoding="utf-8"?><html></html>`).Contents()[0]
			is(t, first.Type, CommentNode)
			is(t, first.Data, `?xml version="1.0" encoding="utf-8"?`)
			is(t, first.NextElement().Name, "html")
		}},

		// These are from the class TestHTML5LibBuilder itself.
		{"test_soupstrainer", func(t *testing.T) {
			o, list := warnings(Options{Parser: HTML5Lib, ParseOnly: NewStrainer("b")})
			soup := must(ParseWith("<p>A <b>bold</b> statement.</p>", o))
			is(t, soup.String(), s.document("<p>A <b>bold</b> statement.</p>"))
			warned(t, *list, UselessOption, "does not support ParseOnly")
		}},
		{"test_correctly_nested_tables", func(t *testing.T) {
			// This parser adds <tbody>.
			s.prints(t, `<table id="1"><tr><td>Here's another table:<table id="2"><tr><td>foo</td></tr></table></td>`,
				`<table id="1"><tbody><tr><td>Here's another table:`+
					`<table id="2"><tbody><tr><td>foo</td></tr></tbody></table></td></tr></tbody></table>`)
			s.printsSame(t, "<table><thead><tr><td>Foo</td></tr></thead>"+
				"<tbody><tr><td>Bar</td></tr></tbody><tfoot><tr><td>Baz</td></tr></tfoot></table>")
		}},
		{"test_xml_declaration_followed_by_doctype", func(t *testing.T) {
			soup := s.read(t, `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html>
  <head>
  </head>
  <body>
   <p>foo</p>
  </body>
</html>`)
			is(t, encodeAs(soup.Find("p"), ""), "<p>foo</p>")
		}},
		{"test_reparented_markup", func(t *testing.T) {
			soup := s.read(t, "<p><em>foo</p>\n<p>bar<a></a></em></p>")
			is(t, soup.Find("body").String(), "<body><p><em>foo</em></p><em>\n</em><p><em>bar<a></a></em></p></body>")
			is(t, len(soup.FindAll("p")), 2)
		}},
		{"test_reparented_markup_ends_with_whitespace", func(t *testing.T) {
			soup := s.read(t, "<p><em>foo</p>\n<p>bar<a></a></em></p>\n")
			is(t, soup.Find("body").String(), "<body><p><em>foo</em></p><em>\n</em><p><em>bar<a></a></em></p>\n</body>")
			is(t, len(soup.FindAll("p")), 2)
		}},
		{"test_reparented_markup_containing_identical_whitespace_nodes", func(t *testing.T) {
			soup := s.read(t, "<table> <tbody><tbody><ims></tbody> </table>")
			spaces, bodies := soup.FindAll(nil, Text(" ")), soup.FindAll("tbody")
			is(t, len(spaces), 2)
			is(t, len(bodies), 2)
			is(t, spaces[0].NextElement(), bodies[0])
			is(t, bodies[1].NextElement(), spaces[1])
		}},
		{"test_reparented_markup_containing_children", func(t *testing.T) {
			soup := s.read(t, "<div><a>aftermath<p><noscript>target</noscript>aftermath</a></p></div>")
			target := soup.Find(nil, Text("target"))
			is(t, soup.Find("noscript").NextElement(), target)
			// There are two copies of the other text. This is the second one.
			after := soup.FindAll(nil, Text("aftermath"))
			last := after[len(after)-1]
			is(t, target.NextElement(), last)
			is(t, last.PreviousElement(), target)
		}},
		{"test_processing_instruction", func(t *testing.T) {
			soup := s.readBytes(t, "<?PITarget PIContent?>", "")
			is(t, strings.HasPrefix(soup.String(), "<!--?PITarget PIContent?-->"), true)
		}},
		{"test_cloned_multivalue_node", func(t *testing.T) {
			a := s.readBytes(t, `<a class="my_class"><p></a>`, "").FindAll("a")
			is(t, len(a), 2)
			is(t, a[0].Equal(a[1]), true)
			is(t, a[0] == a[1], false)
		}},
		{"test_foster_parenting", func(t *testing.T) {
			soup := s.readBytes(t, "<table><td></tbody>A", "")
			is(t, soup.Find("body").String(), "<body>A<table><tbody><tr><td></td></tr></tbody></table></body>")
		}},
		{"test_extraction", func(t *testing.T) {
			soup := s.read(t, "\n<html><head></head>\n<style>\n</style><script></script><body><p>hello</p></body></html>\n")
			for _, name := range []string{"script", "style"} {
				for _, n := range soup.FindAll(name) {
					n.Extract()
				}
			}
			is(t, len(soup.FindAll("p")), 1)
			linked(t, soup)
		}},
		{"test_empty_comment", func(t *testing.T) {
			soup := s.read(t, "\n<html>\n<body>\n<form>\n<!----><input type=\"text\">\n</form>\n</body>\n</html>\n")
			is(t, len(soup.FindAll("form")), 1)
			is(t, len(soup.Find("form").FindAll("input")), 1)
		}},
		{"test_tracking_line_numbers", func(t *testing.T) {
			// This parser gives the end of the start tag.
			const html = "\n   <p>\n\n<sourceline>\n<b>text</b></sourceline><sourcepos></p>"
			p := s.read(t, html).Find("p")
			is(t, p.Line, 2)
			is(t, p.Column, 5)
			is(t, p.Find("sourceline").Name, "sourceline")
			p = s.readWith(t, html, Options{NoLineNumbers: true}).Find("p")
			is(t, p.Line, 0)
			is(t, p.Column, 0)
		}},
		{"test_special_string_containers", func(t *testing.T) {
			// The original does not test anything here, because this parser
			// does not support it. So all of it is normal text.
			soup := s.read(t, "<style>Some CSS</style><script>Some Javascript</script>")
			is(t, soup.Find("style").OnlyString().Type, TextNode)
			is(t, soup.Text(), "Some CSSSome Javascript")
		}},
		{"test_html5_attributes", s.references},
		{"test_prepare_markup_warnings", func(t *testing.T) {
			type useless struct {
				name string
				o    Options
			}
			variants(t, []useless{
				{"DeclaredEncoding", Options{Parser: HTML5Lib, DeclaredEncoding: "utf8"}},
				{"ExcludeEncodings", Options{Parser: HTML5Lib, ExcludeEncodings: []string{"utf8"}}},
			}, func(t *testing.T, c useless) {
				o, list := warnings(c.o)
				must(ParseBytes([]byte("a"), o))
				warned(t, *list, UselessOption, "does not support "+c.name)
			})
		}},
		{"test_doctype_filtered", func(t *testing.T) {
			// The original does not test anything here, because this parser
			// does not support ParseOnly. So the doctype stays.
			o, _ := warnings(Options{Parser: HTML5Lib, ParseOnly: NewStrainer("html")})
			is(t, must(ParseWith("<!DOCTYPE html>\n<html>\n</html>", o)).Contents()[0].Type, DoctypeNode)
		}},
	}))
}
