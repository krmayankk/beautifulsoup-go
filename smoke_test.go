package soup

import (
	"slices"
	"strings"
	"testing"
)

// smoke tests one of the parsers. The tests are those of the classes
// TreeBuilderSmokeTest and HTMLTreeBuilderSmokeTest of the original, which has
// them in the file tests/__init__.py.
type smoke struct {
	parser Parser
	// document returns how a page with this HTML is printed.
	document func(html string) string
}

// read reads a page and does not allow any warning.
func (s smoke) read(t *testing.T, html string) *Node {
	t.Helper()
	return s.readWith(t, html, Options{})
}

func (s smoke) readWith(t *testing.T, html string, o Options) *Node {
	t.Helper()
	o.Parser = s.parser
	o, list := warnings(o)
	soup := must(ParseWith(html, o))
	is(t, len(*list), 0)
	return soup
}

func (s smoke) readBytes(t *testing.T, html, encoding string) *Node {
	t.Helper()
	o, list := warnings(Options{Parser: s.parser, Encoding: encoding})
	soup := must(ParseBytes([]byte(html), o))
	is(t, len(*list), 0)
	return soup
}

// prints checks how a page is printed.
func (s smoke) prints(t *testing.T, html, want string) {
	t.Helper()
	soup := s.read(t, html)
	is(t, soup.String(), s.document(want))
	linked(t, soup)
}

func (s smoke) printsSame(t *testing.T, html string) {
	t.Helper()
	s.prints(t, html, html)
}

// doctype checks that a doctype is kept.
func (s smoke) doctype(t *testing.T, doctype string) {
	t.Helper()
	soup := s.read(t, "<!DOCTYPE "+doctype+">\n<p>foo</p>")
	first := soup.Contents()[0]
	is(t, first.Type, DoctypeNode)
	is(t, first.Data, doctype)
	is(t, strings.HasPrefix(encodeAs(soup, "utf8"), "<!DOCTYPE "+doctype+">"), true)
	is(t, soup.Find("p").Contents()[0].Data, "foo")
}

func encodeAs(n *Node, encoding string) string {
	return string(must(n.Encode(PrintOptions{Encoding: encoding})))
}

// with returns the tests with some of them replaced and others added.
func (tests testCases) with(others testCases) testCases {
	tests = slices.Clone(tests)
	for _, other := range others {
		i := slices.IndexFunc(tests, func(c struct {
			name string
			run  func(t *testing.T)
		}) bool {
			return c.name == other.name
		})
		if i == -1 {
			tests = append(tests, other)
		} else {
			tests[i] = other
		}
	}
	return tests
}

// html5References are references, the characters they mean, and how those are
// printed with names.
var html5References = [][3]string{
	{"&RightArrowLeftArrow;", "\u21c4", "&rlarr;"},
	{"&models;", "\u22a7", "&models;"},
	{"&Nfr;", "\U0001d511", "&Nfr;"},
	{"&ngeqq;", "\u2267\u0338", "&ngeqq;"},
	{"&not;", "\u00ac", "&not;"},
	{"&Not;", "\u2aec", "&Not;"},
	{"&quot;", `"`, `"`},
	{"&there4;", "\u2234", "&there4;"},
	{"&Therefore;", "\u2234", "&there4;"},
	{"&therefore;", "\u2234", "&there4;"},
	{"&fjlig;", "fj", "fj"},
	{"&sqcup;", "\u2294", "&sqcup;"},
	{"&sqcups;", "\u2294\ufe00", "&sqcups;"},
	{"&apos;", "'", "'"},
	{"&verbar;", "|", "|"},
}

func (s smoke) references(t *testing.T) {
	for _, c := range html5References {
		div := s.read(t, "<div>"+c[0]+"</div>").Find("div")
		is(t, encodeAs(div, ""), "<div>"+c[1]+"</div>")
		is(t, string(must(div.Encode(PrintOptions{Formatter: &Named}))), "<div>"+c[2]+"</div>")
	}
}

const sjisMeta = `<meta content="text/html; charset=x-sjis" http-equiv="Content-type"/>`

func (s smoke) tests() testCases {
	return testCases{
		{"test_attribute_not_multi_valued", func(t *testing.T) {
			// The first one is None in the original.
			variants(t, []map[string][]string{{}, {}, {"b": {"class"}}, {"*": {"notclass"}}}, func(t *testing.T, lists map[string][]string) {
				soup := s.readWith(t, `<html xmlns="http://www.w3.org/1999/xhtml"><a class="a b c"></html>`, Options{MultiValued: lists})
				is(t, soup.Find("a").Attrs.Get("class").Value, any("a b c"))
			})
		}},
		{"test_attribute_multi_valued", func(t *testing.T) {
			variants(t, []map[string][]string{{"a": {"class"}}, {"*": {"class"}}}, func(t *testing.T, lists map[string][]string) {
				soup := s.readWith(t, `<a class="a b c">`, Options{MultiValued: lists})
				same(t, soup.Find("a").Attrs.Get("class").Value.([]string), []string{"a", "b", "c"})
			})
		}},
		{"test_invalid_doctype", func(t *testing.T) {
			// It only matters that nothing breaks.
			linked(t, s.read(t, "<![if word]>content<![endif]>"))
			linked(t, s.read(t, "<!DOCTYPE html]ff>"))
		}},
		{"test_doctype_filtered", func(t *testing.T) {
			soup := s.readWith(t, "<!DOCTYPE html>\n<html>\n</html>", Options{ParseOnly: NewStrainer("html")})
			for n := range soup.Descendants() {
				is(t, n.Type != DoctypeNode, true)
			}
		}},
		{"test_empty_element_tags", func(t *testing.T) {
			soup := s.read(t, "")
			for _, name := range strings.Fields("area base br col embed hr img input keygen link menuitem meta param source track wbr spacer frame") {
				is(t, soup.NewTag(name, nil).IsVoid(), true)
			}
			s.prints(t, "<br/><br/><br/>", "<br/><br/><br/>")
			s.prints(t, "<br /><br /><br />", "<br/><br/><br/>")
		}},
		{"test_special_string_containers", func(t *testing.T) {
			soup := s.read(t, "<style>Some CSS</style><script>Some Javascript</script>")
			is(t, soup.Find("style").OnlyString().Type, StylesheetNode)
			is(t, soup.Find("script").OnlyString().Type, ScriptNode)
			// This looks like a comment, but is none.
			css := s.read(t, "<style><!--Some CSS--></style>").Find("style").OnlyString()
			is(t, css.Type, StylesheetNode)
			is(t, css.Data, "<!--Some CSS-->")
		}},
		{"test_normal_doctypes", func(t *testing.T) {
			s.doctype(t, "html")
			s.doctype(t, `html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN"`)
		}},
		{"test_empty_doctype", func(t *testing.T) {
			first := s.read(t, "<!DOCTYPE>").Contents()[0]
			is(t, first.Type, DoctypeNode)
			is(t, strings.TrimSpace(first.Data), "")
		}},
		{"test_mixed_case_doctype", func(t *testing.T) {
			for _, word := range []string{"doctype", "DocType"} {
				soup := s.read(t, "<!"+word+" html>\n<p>foo</p>")
				is(t, soup.Contents()[0].Type, DoctypeNode)
				is(t, soup.Contents()[0].Data, "html")
				is(t, strings.HasPrefix(encodeAs(soup, "utf8"), "<!DOCTYPE html>"), true)
				is(t, soup.Find("p").Contents()[0].Data, "foo")
			}
		}},
		{"test_public_doctype_with_url", func(t *testing.T) {
			s.doctype(t, `html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd"`)
		}},
		{"test_system_doctype", func(t *testing.T) { s.doctype(t, `foo SYSTEM "http://www.example.com/"`) }},
		{"test_namespaced_system_doctype", func(t *testing.T) { s.doctype(t, `xsl:stylesheet SYSTEM "htmlent.dtd"`) }},
		{"test_namespaced_public_doctype", func(t *testing.T) { s.doctype(t, `xsl:stylesheet PUBLIC "htmlent.dtd"`) }},
		{"test_real_xhtml_document", func(t *testing.T) {
			const html = `<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN">
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Hello.</title></head>
<body>Goodbye.</body>
</html>`
			// There is no warning about XML, because this is HTML too.
			got := encodeAs(s.readBytes(t, html, ""), "utf-8")
			is(t, strings.ReplaceAll(got, "\n", ""), strings.ReplaceAll(html, "\n", ""))
		}},
		{"test_namespaced_html", func(t *testing.T) {
			soup := s.readBytes(t, "<ns1:foo>content</ns1:foo><ns1:foo/><ns2:foo/>", "")
			is(t, len(soup.FindAll("ns1:foo")), 2)
		}},
		{"test_detect_xml_parsed_as_html", func(t *testing.T) {
			o, list := warnings(Options{Parser: s.parser})
			soup := must(ParseBytes([]byte(`<?xml version="1.0" encoding="utf-8"?><tag>string</tag>`), o))
			is(t, soup.Find("tag").OnlyString().Data, "string")
			warned(t, *list, XMLParsedAsHTML, xmlMessage)
		}},
		{"test_processing_instruction", func(t *testing.T) {
			const html = "<?PITarget PIContent?>"
			is(t, s.read(t, html).String(), html)
			is(t, encodeAs(s.readBytes(t, html, ""), "utf8"), html)
		}},
		{"test_deepcopy", func(t *testing.T) {
			// The original copies the parser, because it is a part of every
			// document. Here it has nothing in it that could be shared by
			// mistake, and a copy of it reads pages just as well.
			b := Builders.Lookup(string(s.parser))
			is(t, must(ParseWith("<p>a", Options{Builder: b})).String(), s.document("<p>a</p>"))
		}},
		{"test_p_tag_is_never_empty_element", func(t *testing.T) {
			p := s.read(t, "<p/>").Find("p")
			is(t, p.IsVoid(), false)
			is(t, p.String(), "<p></p>")
		}},
		{"test_unclosed_tags_get_closed", func(t *testing.T) {
			s.prints(t, "<p>", "<p></p>")
			s.prints(t, "<b>", "<b></b>")
			s.prints(t, "<br>", "<br/>")
		}},
		{"test_br_is_always_empty_element_tag", func(t *testing.T) {
			br := s.read(t, "<br></br>").Find("br")
			is(t, br.IsVoid(), true)
			is(t, br.String(), "<br/>")
		}},
		{"test_nested_formatting_elements", func(t *testing.T) { s.printsSame(t, "<em><em></em></em>") }},
		{"test_double_head", func(t *testing.T) {
			soup := s.read(t, `<!DOCTYPE html>
<html>
<head>
<title>Ordinary HEAD element test</title>
</head>
<script type="text/javascript">
alert("Help!");
</script>
<body>
Hello, world!
</body>
</html>
`)
			typ, _ := soup.Find("script").Attr("type")
			is(t, typ, "text/javascript")
		}},
		{"test_comment", func(t *testing.T) {
			const html = "<p>foo<!--foobar-->baz</p>"
			s.printsSame(t, html)
			soup := s.read(t, html)
			comment := soup.Find(nil, Text("foobar"))
			is(t, comment.Type, CommentNode)
			is(t, soup.Find(nil, Text("foo")).NextElement(), comment)
			is(t, soup.Find(nil, Text("baz")).PreviousElement(), comment)
		}},
		{"test_preserved_whitespace_in_pre_and_textarea", func(t *testing.T) {
			const pre, textarea = "<pre>a   z</pre>\n", "<textarea> woo\nwoo  </textarea>\n"
			s.printsSame(t, pre)
			s.printsSame(t, textarea)
			is(t, s.read(t, pre).Find("pre").Prettify(), pre)
			is(t, s.read(t, textarea).Find("textarea").Prettify(), textarea)
			is(t, s.read(t, "<textarea></textarea>").Find("textarea").Prettify(), "<textarea></textarea>\n")
		}},
		{"test_nested_inline_elements", func(t *testing.T) {
			s.printsSame(t, "<b>Inside a B tag</b>")
			s.printsSame(t, "<p>A <i>nested <b>tag</b></i></p>")
			s.printsSame(t, "<p>A <a>doubly <i>nested <b>tag</b></i></a></p>")
		}},
		{"test_nested_block_level_elements", func(t *testing.T) {
			quote := s.read(t, "<blockquote><p><b>Foo</b></p></blockquote>").Find("blockquote")
			is(t, quote.Find("p").Find("b").OnlyString().Data, "Foo")
			is(t, quote.Find("b").OnlyString().Data, "Foo")
		}},
		{"test_correctly_nested_tables", func(t *testing.T) {
			s.prints(t, `<table id="1"><tr><td>Here's another table:<table id="2"><tr><td>foo</td></tr></table></td>`,
				`<table id="1"><tr><td>Here's another table:<table id="2"><tr><td>foo</td></tr></table></td></tr></table>`)
			s.printsSame(t, "<table><thead><tr><td>Foo</td></tr></thead>"+
				"<tbody><tr><td>Bar</td></tr></tbody><tfoot><tr><td>Baz</td></tr></tfoot></table>")
		}},
		{"test_multivalued_attribute_with_whitespace", func(t *testing.T) {
			soup := s.read(t, "<div class=\" foo bar\t \"></a>")
			div := soup.Find("div")
			same(t, div.AttrList("class"), []string{"foo", "bar"})
			// A search does not see the extra white space either.
			is(t, soup.Find("div", Class("foo bar")), div)
		}},
		{"test_deeply_nested_multivalued_attribute", func(t *testing.T) {
			soup := s.read(t, `<table><div><div class="css"></div></div></table>`)
			same(t, soup.Find("div").Find("div").Attrs.Get("class").Value.([]string), []string{"css"})
		}},
		{"test_multivalued_attribute_on_html", func(t *testing.T) {
			soup := s.read(t, `<html class="a b"></html>`)
			same(t, soup.Find("html").Attrs.Get("class").Value.([]string), []string{"a", "b"})
		}},
		{"test_angle_brackets_in_attribute_values_are_escaped", func(t *testing.T) {
			s.prints(t, `<a b="<a>"></a>`, `<a b="&lt;a&gt;"></a>`)
		}},
		{"test_strings_resembling_character_entity_references", func(t *testing.T) {
			s.prints(t, "<p>&bull; AT&T is in the s&p 500</p>", "<p>\u2022 AT&amp;T is in the s&amp;p 500</p>")
		}},
		{"test_apos_entity", func(t *testing.T) { s.prints(t, "<p>Bob&apos;s Bar</p>", "<p>Bob's Bar</p>") }},
		{"test_entities_in_foreign_document_encoding", func(t *testing.T) {
			// The first two are numbers of Windows-1252, the last one exists
			// only in Unicode.
			soup := s.read(t, "<p>&#147;Hello&#148; &#45;&#9731;</p>")
			is(t, soup.Find("p").OnlyString().Data, "“Hello” -☃")
		}},
		{"test_entities_in_attributes_converted_to_unicode", func(t *testing.T) {
			for _, reference := range []string{"&#241;", "&#xf1;", "&#Xf1;", "&ntilde;"} {
				s.prints(t, `<p id="pi`+reference+`ata"></p>`, "<p id=\"pi\u00f1ata\"></p>")
			}
		}},
		{"test_entities_in_text_converted_to_unicode", func(t *testing.T) {
			for _, reference := range []string{"&#241;", "&#xf1;", "&#Xf1;", "&ntilde;"} {
				s.prints(t, "<p>pi"+reference+"ata</p>", "<p>pi\u00f1ata</p>")
			}
		}},
		{"test_quot_entity_converted_to_quotation_mark", func(t *testing.T) {
			s.prints(t, "<p>I said &quot;good day!&quot;</p>", `<p>I said "good day!"</p>`)
		}},
		{"test_out_of_range_entity", func(t *testing.T) {
			s.prints(t, "&#10000000000000;", "\uFFFD")
			s.prints(t, "&#x10000000000000;", "\uFFFD")
			s.prints(t, "&#1000000000;", "\uFFFD")
		}},
		{"test_self_closing_tags_of_both_types", func(t *testing.T) {
			p := s.read(t, "<p>Plain void: X<br>Y</p><p>Self-close: A<br />B<br />C</p>").FindAll("p")
			is(t, len(p), 2)
			is(t, p[0].Len(), 3)
			is(t, p[1].Len(), 5)
		}},
		{"test_multipart_strings", func(t *testing.T) {
			soup := s.read(t, "<html><h2>\nfoo</h2><p></p></html>")
			is(t, soup.Find("h2").OnlyString().NextElement().Name, "p")
			is(t, soup.Find("p").Name, "p")
			linked(t, soup)
		}},
		{"test_invalid_html_entity", func(t *testing.T) {
			is(t, s.read(t, "<p>a &nosuchentity b</p>").Find("p").String(), "<p>a &amp;nosuchentity b</p>")
			is(t, s.read(t, "<p>a &nosuchentity; b</p>").Find("p").String(), "<p>a &amp;nosuchentity; b</p>")
		}},
		{"test_head_tag_between_head_and_body", func(t *testing.T) {
			soup := s.read(t, "<html><head></head>\n  <link></link>\n  <body>foo</body>\n</html>\n")
			is(t, soup.Find("html").Find("body") != nil, true)
			linked(t, soup)
		}},
		{"test_multiple_copies_of_a_tag", func(t *testing.T) {
			linked(t, s.read(t, `<!DOCTYPE html>
<html>
 <body>
   <article id="a" >
   <div><a href="1"></div>
   <footer>
     <a href="2"></a>
   </footer>
  </article>
  </body>
</html>
`))
		}},
		{"test_basic_namespaces", func(t *testing.T) {
			const html = `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:mathml="http://www.w3.org/1998/Math/MathML" ` +
				`xmlns:svg="http://www.w3.org/2000/svg"><head></head><body><mathml:msqrt>4</mathml:msqrt><b svg:fill="red"></b></body></html>`
			soup := s.readBytes(t, html, "")
			is(t, encodeAs(soup, ""), html)
			for key, want := range map[string]string{
				"xmlns":        "http://www.w3.org/1999/xhtml",
				"xmlns:mathml": "http://www.w3.org/1998/Math/MathML",
				"xmlns:svg":    "http://www.w3.org/2000/svg",
			} {
				got, _ := soup.Find("html").Attr(key)
				is(t, got, want)
			}
		}},
		{"test_multivalued_attribute_value_becomes_list", func(t *testing.T) {
			soup := s.readBytes(t, `<a class="foo bar">`, "")
			same(t, soup.Find("a").Attrs.Get("class").Value.([]string), []string{"foo", "bar"})
		}},
		{"test_can_parse_unicode_document", func(t *testing.T) {
			// The page says that it is in an encoding without "é". That does
			// not matter, because it is already a text.
			soup := s.read(t, `<html><head><meta encoding="euc-jp"></head><body>Sacré bleu!</body>`)
			is(t, soup.Find("body").OnlyString().Data, "Sacré bleu!")
		}},
		{"test_soupstrainer", func(t *testing.T) {
			soup := s.readWith(t, "A <b>bold</b> <meta/> <i>statement</i>", Options{ParseOnly: NewStrainer("b")})
			is(t, soup.String(), "<b>bold</b>")
		}},
		{"test_single_quote_attribute_values_become_double_quotes", func(t *testing.T) {
			s.prints(t, "<foo attr='bar'></foo>", `<foo attr="bar"></foo>`)
		}},
		{"test_attribute_values_with_nested_quotes_are_left_alone", func(t *testing.T) {
			s.printsSame(t, `<foo attr='bar "brawls" happen'>a</foo>`)
		}},
		{"test_attribute_values_with_double_nested_quotes_get_quoted", func(t *testing.T) {
			foo := s.read(t, `<foo attr='bar "brawls" happen'>a</foo>`).Find("foo")
			foo.SetAttr("attr", `Brawls happen at "Bob's Bar"`)
			is(t, foo.String(), `<foo attr="Brawls happen at &quot;Bob's Bar&quot;">a</foo>`)
			s.printsSame(t, foo.String())
		}},
		{"test_ampersand_in_attribute_value_gets_escaped", func(t *testing.T) {
			s.prints(t, `<this is="really messed up & stuff"></this>`, `<this is="really messed up &amp; stuff"></this>`)
			s.prints(t, `<a href="http://example.org?a=1&b=2;3">foo</a>`, `<a href="http://example.org?a=1&amp;b=2;3">foo</a>`)
		}},
		{"test_escaped_ampersand_in_attribute_value_is_left_alone", func(t *testing.T) {
			s.printsSame(t, `<a href="http://example.org?a=1&amp;b=2;3"></a>`)
		}},
		{"test_entities_in_strings_converted_during_parsing", func(t *testing.T) {
			s.prints(t, "<p>&lt;&lt;sacr&eacute;&#32;bleu!&gt;&gt;</p>", "<p>&lt;&lt;sacré bleu!&gt;&gt;</p>")
		}},
		{"test_smart_quotes_converted_on_the_way_in", func(t *testing.T) {
			soup := s.readBytes(t, "<p>\x91Foo\x92</p>", "windows-1252")
			is(t, soup.Find("p").OnlyString().Data, "‘Foo’")
		}},
		{"test_non_breaking_spaces_converted_on_the_way_in", func(t *testing.T) {
			is(t, s.read(t, "<a>&nbsp;&nbsp;</a>").Find("a").OnlyString().Data, "\u00a0\u00a0")
		}},
		{"test_entities_converted_on_the_way_out", func(t *testing.T) {
			soup := s.read(t, "<p>&lt;&lt;sacr&eacute;&#32;bleu!&gt;&gt;</p>")
			is(t, encodeAs(soup.Find("p"), "utf-8"), "<p>&lt;&lt;sacré bleu!&gt;&gt;</p>")
		}},
		{"test_real_iso_8859_document", func(t *testing.T) {
			const html = `<html><head><meta content="text/html; charset=ISO-8859-1" http-equiv="Content-type"/></head><body><p>Sacr%s bleu!</p></body></html>`
			soup := s.readBytes(t, strings.Replace(html, "%s", "\xe9", 1), "")
			want := strings.Replace(html, "%s", "é", 1)
			is(t, encodeAs(soup, "utf-8"), strings.Replace(want, "ISO-8859-1", "utf-8", 1))
		}},
		{"test_real_shift_jis_document", func(t *testing.T) {
			const text = "\x82\xb1\x82\xea\x82\xcdShift-JIS\x82\xc5\x83R\x81[\x83f" +
				"\x83B\x83\x93\x83O\x82\xb3\x82\xea\x82\xbd\x93\xfa\x96{\x8c" +
				"\xea\x82\xcc\x83t\x83@\x83C\x83\x8b\x82\xc5\x82\xb7\x81B"
			html := func(text string) string {
				return "<html><head></head><body><pre>" + text + "</pre></body></html>"
			}
			d := DecodePage([]byte(html(text)), DecodeOptions{Known: []string{"shift-jis"}})
			is(t, d.Encoding, "shift-jis")
			soup := s.read(t, d.Text)
			is(t, encodeAs(soup, "utf-8"), html("これはShift-JISでコーディングされた日本語のファイルです。"))
			is(t, encodeAs(soup, "shift-jis"), html(text))
			is(t, DecodePage([]byte(encodeAs(soup, "euc_jp")), DecodeOptions{Known: []string{"euc_jp"}}).Text, d.Text)
		}},
		{"test_real_hebrew_document", func(t *testing.T) {
			html := func(text string) string {
				return "<html><head><title>Hebrew (ISO 8859-8) in Visual Directionality</title></head>" +
					"<body><h1>Hebrew (ISO 8859-8) in Visual Directionality</h1>" + text + "</body></html>"
			}
			soup := s.readBytes(t, html("\xed\xe5\xec\xf9"), "iso8859-8")
			is(t, strings.Replace(soup.Info().Encoding, "iso8859", "iso-8859", 1), "iso-8859-8")
			is(t, encodeAs(soup, "utf-8"), html("\u05dd\u05d5\u05dc\u05e9"))
		}},
		{"test_meta_tag_reflects_current_encoding", func(t *testing.T) {
			soup := s.read(t, "<html><head>\n"+sjisMeta+"\n<meta http-equiv=\"Content-language\" content=\"ja\"/></head><body>Shift-JIS markup goes here.")
			meta := soup.Find("meta", Attr("http-equiv", "Content-type"))
			content, _ := meta.Attr("content")
			is(t, content, "text/html; charset=x-sjis")
			for _, encoding := range []string{"utf8", "shift-jis"} {
				is(t, strings.Contains(encodeAs(meta, encoding), `content="text/html; charset=`+encoding+`"`), true)
			}
		}},
		{"test_html5_style_meta_tag_reflects_current_encoding", func(t *testing.T) {
			soup := s.read(t, "<html><head>\n<meta id=\"encoding\" charset=\"x-sjis\" />\n"+
				"<meta http-equiv=\"Content-language\" content=\"ja\"/></head><body>Shift-JIS markup goes here.")
			meta := soup.Find("meta", ID("encoding"))
			charset, _ := meta.Attr("charset")
			is(t, charset, "x-sjis")
			for _, encoding := range []string{"utf8", "shift-jis"} {
				is(t, strings.Contains(encodeAs(meta, encoding), `charset="`+encoding+`"`), true)
			}
		}},
		{"test_python_specific_encodings_not_used_in_charset", func(t *testing.T) {
			// These encodings exist only in Python, so a page must not name
			// them.
			soup := s.readBytes(t, `<meta charset="utf8"></head><meta id="encoding" charset="utf-8" />`, "")
			for _, encoding := range []string{"palmos", "punycode", "raw_unicode_escape", "raw-unicode-escape", "unicode_escape", "unicode-escape"} {
				got := encodeAs(soup, encoding)
				is(t, strings.Contains(got, `meta charset=""`), true)
				is(t, strings.Contains(got, encoding), false)
			}
		}},
		{"test_tag_with_no_attributes_can_have_attributes_added", func(t *testing.T) {
			a := s.read(t, "<a>text</a>").Find("a")
			a.SetAttr("foo", "bar")
			is(t, a.String(), `<a foo="bar">text</a>`)
		}},
		{"test_closing_tag_with_no_opening_tag", func(t *testing.T) {
			soup := s.read(t, "<body><div><p>text1</p></span>text2</div></body>")
			is(t, soup.Find("body").String(), "<body><div><p>text1</p>text2</div></body>")
		}},
		{"test_not_really_a_namespace", func(t *testing.T) {
			// It only matters that nothing breaks.
			soup := s.read(t, `<!DOCTYPE html><html lang="id"><head><noscript><img height="1" width="1" style="display:none" `+
				`src="http://example.com/" fbq('track', 'Purchase' , {value: 20000.00}); /></noscript></head><body></body>`)
			is(t, soup.Find("body").String() != "", true)
		}},
		{"test_worst_case", func(t *testing.T) { linked(t, s.read(t, badPage)) }},
		{"test_surrogate_in_character_reference", func(t *testing.T) {
			soup := s.read(t, "<html><body>&#55357;&#56551;</body></html>")
			is(t, soup.Find("body").OnlyString().Data, "\uFFFD\uFFFD")
			// Only the parser HTMLParser can tell that they were not in the
			// page.
			is(t, soup.Info().Replaced, false)
		}},
	}
}

// badPage is a page with many mistakes.
const badPage = `A bare string
<!DOCTYPE xsl:stylesheet SYSTEM "htmlent.dtd">
<!DOCTYPE xsl:stylesheet PUBLIC "htmlent.dtd">
<div><![CDATA[A CDATA section where it doesn't belong]]></div>
<div><svg><![CDATA[HTML5 does allow CDATA sections in SVG]]></svg></div>
<div>A <meta> tag</div>
<div>A <br> tag that supposedly has contents.</br></div>
<div>AT&T</div>
<div><textarea>Within a textarea, markup like <b> tags and <&<&amp; should be treated as literal</textarea></div>
<div><script>if (i < 2) { alert("<b>Markup within script tags should be treated as literal.</b>"); }</script></div>
<div>This numeric entity is missing the final semicolon: <x t="pi&#241ata"></div>
<div><a href="http://example.com/</a> that attribute value never got closed</div>
<div><a href="foo</a>, </a><a href="bar">that attribute value was closed by the subsequent tag</a></div>
<! This document starts with a bogus declaration ><div>a</div>
<div>This document contains <!an incomplete declaration <div>(do you see it?)</div>
<div>This document ends with <!an incomplete declaration
<div><a style={height:21px;}>That attribute value was bogus</a></div>
<! DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN">The doctype is invalid because it contains extra whitespace
<div><table><td nowrap>That boolean attribute had no value</td></table></div>
<div>Here's a nonexistent entity: &#foo; (do you see it?)</div>
<div>This document ends before the entity finishes: &gt
<div><p>Paragraphs shouldn't contain block display elements, but this one does: <dl><dt>you see?</dt></p>
<b b="20" a="1" b="10" a="2" a="3" a="4">Multiple values for the same attribute.</b>
<div><table><tr><td>Here's a table</td></tr></table></div>
<div><table id="1"><tr><td>Here's a nested table:<table id="2"><tr><td>foo</td></tr></table></td></div>
<div>This tag contains nothing but whitespace: <b>    </b></div>
<div><blockquote><p><b>This p tag is cut off by</blockquote></p>the end of the blockquote tag</div>
<div><table><div>This table contains bare markup</div></table></div>
<div><div id="1">
 <a href="link1">This link is never closed.
</div>
<div id="2">
 <div id="3">
   <a href="link2">This link is closed.</a>
  </div>
</div></div>
<div>This document contains a <!DOCTYPE surprise>surprise doctype</div>
<div><a><B><Cd><EFG>Mixed case tags are folded to lowercase</efg></CD></b></A></div>
<div><our☃>Tag name contains Unicode characters</our☃></div>
<div><a ☃="snowman">Attribute name contains Unicode characters</a></div>
<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
`
