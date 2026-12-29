package soup

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The expected results in this file are what Beautiful Soup answers.

func TestHTMLParser(t *testing.T) {
	for _, c := range []struct{ html, want string }{
		// Tags and attributes.
		{"<P CLASS='a  b' x=1 x=2 y>", `<p class="a b" x="2" y=""></p>`},
		{"<br><br/></br><br></br>", "<br/><br/><br/>"},
		{"<a b/c=1/>d", `<a b="" c="1/">d</a>`},
		{"<a b= \"c>d", `<a "c="" b="">d</a>`},
		{"<a b==\"c>d", `<a b='="c'>d</a>`},
		{"<a b=\"c>d", ""},
		{"a<b", "a"},
		{"<a\x00b>c", "&lt;a\x00b&gt;c"},
		{"<i><b>1</i>2</b>3", "<i><b>1</b></i>23"},
		{"</ p >1</ >2</>3</9>", "1<!-- -->23<!--9-->"},
		{"<script><b></i>&amp;</ script >&amp;", "<script><b></i>&amp;</script>&amp;"},
		{"<style><b>", "<style><b></style>"},
		// References. The odd ones are like this in the original.
		{"&eacute;&eacute-&zz;&#233;&#x80;&#0;", "é&amp;eacute-&amp;zzé€\uFFFD"},
		{"&amp", "&amp;amp"},
		{"x&a", "xa"},
		{"&#z; &eacute;", "&amp;#z; é"},
		{"&#z;&#z; &eacute;", "&amp;#z;&amp;#z; &amp;eacute;"},
		{"<a b='&eacute;&eacute&eacute=&ampx&#65&#1;&zz;'>", `<a b="éé&amp;eacute=&amp;ampxA&amp;zz;"></a>`},
		// Other markup.
		{"<!--a--><!----><!--b-- ><!--c", "<!--a--><!-- --><!--b--><!--c-->"},
		{"<!DOCTYPE html><!doctype><!x><!y", "<!DOCTYPE html>\n<!DOCTYPE  >\n<!--x--><!--y-->"},
		{"<?a?><![CDATA[<b>]] >&<![CDATA[c", "<?a?><![CDATA[<b>]]>&amp;<![CDATA[c]]>"},
		// White space.
		{"<b> \t </b> \n <pre> \n </pre>", "<b> </b>\n<pre> \n </pre>"},
	} {
		if got := page(c.html).String(); got != c.want {
			t.Errorf("%q:\n got %q\nwant %q", c.html, got, c.want)
		}
	}
}

func TestLineNumbers(t *testing.T) {
	soup := page("\n   <p>\n\n<a>é<b>text</b>")
	for name, want := range map[string][2]int{"p": {2, 3}, "a": {4, 0}, "b": {4, 4}} {
		n := soup.Find(name)
		is(t, [2]int{n.Line, n.Column}, want)
	}
}

func TestParse(t *testing.T) {
	soup := Parse(`<!DOCTYPE html PUBLIC "a" "b"><meta charset=latin1><p class="a b">1<p>2<template><i>3</i></template><svg xlink:href=x>`)
	is(t, soup.String(), `<!DOCTYPE html PUBLIC "a" "b">`+"\n"+`<html><head><meta charset="utf-8"/></head><body>`+
		`<p class="a b">1</p><p>2<template><i>3</i></template><svg xlink:href="x"></svg></p></body></html>`)
	is(t, soup.Find("svg").Attrs.Get("xlink:href").Name.Local, "href")
	is(t, soup.Find("svg").Namespace, "http://www.w3.org/2000/svg")

	if _, err := ParseWith("", Options{Parser: "lxml"}); err == nil {
		t.Error("no error for an unknown parser")
	}
}

// In some documents the chain of elements goes through the document itself.
func TestDocumentInChain(t *testing.T) {
	doctype := Parse("<!DOCTYPE html><p>")
	is(t, doctype.NextElement(), nil)
	is(t, doctype.Contents()[0].PreviousElement(), nil)
	plain := Parse("<p>")
	is(t, plain.NextElement(), plain.Find("html"))
	is(t, plain.Find("html").PreviousElement(), plain)

	soup := page("<p>")
	is(t, soup.NextElement(), nil)
	first := must(soup.Insert(0, "text"))[0]
	is(t, soup.NextElement(), first)
	is(t, first.PreviousElement(), soup)
}

func TestImpossibleChanges(t *testing.T) {
	const html = "<a><b>1</b></a>"
	soup := page(html)
	a, b := soup.Find("a"), soup.Find("b")
	for name, change := range map[string]func() ([]*Node, error){
		"tag into its child":   func() ([]*Node, error) { return b.Append("x", a) },
		"document into itself": func() ([]*Node, error) { return b.InsertBefore(soup) },
		"nil":                  func() ([]*Node, error) { return b.Append("x", nil) },
		"nil node":             func() ([]*Node, error) { return b.Append((*Node)(nil)) },
		"number":               func() ([]*Node, error) { return b.Append(1) },
		"into a string":        func() ([]*Node, error) { return b.OnlyString().Append("x") },
		"negative position":    func() ([]*Node, error) { return b.Insert(-1, "x") },
		"wrap in itself":       func() ([]*Node, error) { _, err := b.Wrap(b); return nil, err },
		"wrap in a string":     func() ([]*Node, error) { _, err := b.Wrap(b.OnlyString()); return nil, err },
		"tag as a string":      func() ([]*Node, error) { return nil, b.SetStringNode(a) },
	} {
		if _, err := change(); err == nil {
			t.Errorf("%s: no error", name)
		}
		if got := soup.String(); got != html {
			t.Fatalf("%s: changed the page to %s", name, got)
		}
	}
}

func TestReplaceWithSibling(t *testing.T) {
	soup := page("<a></a><b></b><c></c>")
	must(soup.Find("c").ReplaceWith(soup.Find("a")))
	is(t, soup.String(), "<b></b><a></a>")
	must(soup.Find("a").ReplaceWith(soup.Find("b")))
	is(t, soup.String(), "<b></b>")
	must(soup.Find("b").ReplaceWith())
	is(t, soup.Len(), 0)
}

func TestPrettify(t *testing.T) {
	soup := page("<div> <p>a <b>b</b><br><!-- c --></p><pre> x <i>\ny</i></pre>\n</div>")
	is(t, soup.Prettify(), strings.TrimPrefix(`
<div>
 <p>
  a
  <b>
   b
  </b>
  <br/>
  <!-- c -->
 </p>
 <pre> x <i>
y</i></pre>
</div>
`, "\n"))
}

func TestQuotes(t *testing.T) {
	a := page("<a>").Find("a")
	a.SetAttr("x", `"&`)
	a.SetAttr("y", `"'`)
	a.SetAttr("z", nil)
	is(t, a.String(), `<a x='"&amp;' y="&quot;'" z></a>`)
	is(t, a.Format(Formatter{}), `<a x='"&' y="&quot;'" z></a>`)
}

// Strings that are not empty only count as text, and an empty string is only
// found by a filter for everything.
func TestEmptyStrings(t *testing.T) {
	soup := page("<a></a>")
	must(soup.Find("a").Append("", "x"))
	is(t, len(soup.FindAll(nil, Text(true))), 1)
	is(t, len(soup.FindAll(ElementFilter{})), 3)
}

func TestDeepPage(t *testing.T) {
	const depth = 100000
	html := strings.Repeat("<div>", depth) + "x"
	for _, parser := range []Parser{HTML5Lib, HTMLParser} {
		soup := must(ParseWith(html, Options{Parser: parser}))
		is(t, len(soup.FindAll("div")), depth)
		is(t, soup.Text(), "x")
		is(t, len(soup.String()) > depth*11, true)
		is(t, len(slices.Collect(soup.Find(nil, Text("x")).PreviousElements())) >= depth, true)
		soup.Decompose()
	}
}

func TestBytePages(t *testing.T) {
	far := strings.Repeat(" ", 1100)
	for _, c := range []struct {
		html           string
		o              Options
		encoding, text string
	}{
		{"\xe9", Options{Parser: HTML5Lib}, "windows-1252", "é"},
		{"é\xff", Options{Parser: HTMLParser}, "windows-1252", "Ã©ÿ"},
		{"<meta charset=koi8-r>\xf0", Options{Parser: HTML5Lib}, "koi8-r", "П"},
		{"<meta charset=koi8-r>\xf0", Options{Parser: HTMLParser}, "koi8-r", "П"},
		{"<meta charset=koi8-r>\xef\xe5", Options{Parser: HTML5Lib, Encoding: "iso-8859-8"}, "iso-8859-8", "ןו"},
		{"\xef\xbb\xbf<meta charset=koi8-r>é", Options{Parser: HTML5Lib}, "utf-8", "é"},
		{"\xff\xfe\xe9\x00", Options{Parser: HTML5Lib}, "utf-16le", "é"},
		{"\xff\xfe\xe9\x00", Options{Parser: HTMLParser}, "utf-16le", "é"},
		// Behind the first 1024 bytes only the parser finds a <meta>. Then it
		// starts again.
		{far + "<meta charset=koi8-r>\xf0", Options{Parser: HTML5Lib}, "koi8-r", "П"},
		{far + "<!--<meta charset=koi8-r>-->\xf0", Options{Parser: HTML5Lib}, "windows-1252", "ð"},
	} {
		soup := must(ParseReader(strings.NewReader(c.html), c.o))
		if got := strings.TrimSpace(soup.Text()); got != c.text || soup.Info().Encoding != c.encoding {
			t.Errorf("%.60q: got %q in %s, want %q in %s", c.html, got, soup.Info().Encoding, c.text, c.encoding)
		}
	}
	_, err := page("").Encode(PrintOptions{Encoding: "klingon"})
	is(t, errors.Is(err, ErrUnknownEncoding), true)
}

func Test_soup(t *testing.T) {
	class(t, "TestConstructor", testCases{
		{"test_short_unicode_input", func(t *testing.T) {
			is(t, page("<h1>éé</h1>").Find("h1").OnlyString().Data, "éé")
		}},
		{"test_embedded_null", func(t *testing.T) {
			is(t, page("<h1>foo\x00bar</h1>").Find("h1").OnlyString().Data, "foo\x00bar")
		}},
		{"test_exclude_encodings", func(t *testing.T) {
			soup := must(ParseBytes([]byte("Räksmörgås"), Options{Parser: HTMLParser, ExcludeEncodings: []string{"utf-8"}}))
			is(t, soup.Info().Encoding, "windows-1252")
		}},
		{"test_custom_builder_class", func(t *testing.T) {
			// The original makes the parser itself from a class, with the
			// options, or takes one that is ready and ignores the options. In
			// Go it is always one that is ready, and it gets the options.
			prepared := Attempt{Page{Text: "prepared markup"}, PageInfo{"original encoding", "declared encoding", true, false}}
			var fed Attempt
			var with *Options
			soup := must(ParseWith("", Options{Void: []string{"x"}, Builder: &fakeBuilder{
				attempts: []Attempt{prepared},
				build: func(a Attempt, doc *Node, o *Options) error {
					fed, with = a, o
					_, err := doc.Append(doc.NewTag("x", nil))
					return err
				},
			}}))
			is(t, fed.Page.Text, "prepared markup")
			same(t, with.Void, []string{"x"})
			is(t, *soup.Info(), prepared.Info)
			is(t, soup.String(), "<x/>")
		}},
		{"test_parser_markup_rejection", func(t *testing.T) {
			tries := 0
			soup, err := ParseWith("", Options{Builder: &fakeBuilder{
				attempts: make([]Attempt, 2),
				build: func(Attempt, *Node, *Options) error {
					tries++
					return fmt.Errorf("nope: %w", ErrRejected)
				},
			}})
			fails(t, soup, err)
			is(t, tries, 2)
			is(t, errors.Is(err, ErrRejected), true)
			is(t, strings.Contains(err.Error(), "another parser or encoding may help"), true)
		}},
		{"test_cdata_list_attributes", func(t *testing.T) {
			const html = `<a id=" an id " class=" a class "></a>`
			value := func(multiValued map[string][]string, key string) any {
				soup := must(ParseWith(html, Options{Parser: HTMLParser, MultiValued: multiValued}))
				return soup.Find("a").Attrs.Get(key).Value
			}
			// Only the list has lost its white space.
			is(t, value(nil, "id"), any(" an id "))
			same(t, value(nil, "class").([]string), []string{"a", "class"})
			// None in the original is an empty map here.
			is(t, value(map[string][]string{}, "class"), any(" a class "))
			for _, tag := range []string{"*", "a"} {
				other := map[string][]string{tag: {"id"}}
				same(t, value(other, "id").([]string), []string{"an", "id"})
				is(t, value(other, "class"), any(" a class "))
			}
		}},
		{"test_alternate_string_containers", func(t *testing.T) {
			const pString, bString = CustomNode, CustomNode + 1
			soup := must(ParseWith("<div>Hello.<p>Here is <b>some <i>bolded</i></b> text", Options{
				Parser: HTMLParser, StringTypes: map[string]NodeType{"b": bString, "p": pString}}))
			is(t, soup.Find("div").Contents()[0].Type, TextNode)
			is(t, soup.Find("p").Contents()[0].Type, pString)
			// The text in <i> is also in <b>.
			count := 0
			for n := range soup.Find("b").Descendants() {
				if n.IsString() {
					is(t, n.Type, bString)
					count++
				}
			}
			is(t, count, 2)
			// Behind </b> it is the type of <p> again.
			is(t, soup.Find("b").NextSibling().Type, pString)
		}},
	})

	class(t, "TestOutput", testCases{
		{"test_decode_xml_declaration", func(t *testing.T) {
			variants(t, []string{"utf-8", "utf-16"}, func(t *testing.T, encoding string) {
				soup := page("<tag></tag>")
				soup.Info().XML = true
				is(t, soup.Print(PrintOptions{Encoding: encoding}), `<?xml version="1.0" encoding="`+encoding+"\"?>\n<tag></tag>")
			})
		}},
		{"test_decode_xml_declaration_with_missing_or_python_internal_eventual_encoding", func(t *testing.T) {
			// These encodings exist only in Python. KeepMeta is what None is in
			// the original.
			variants(t, []PrintOptions{
				{Encoding: "idna"}, {Encoding: "mbcs"}, {Encoding: "oem"}, {Encoding: "palmos"}, {Encoding: "punycode"},
				{Encoding: "raw_unicode_escape"}, {Encoding: "undefined"}, {Encoding: "unicode_escape"},
				{Encoding: "raw-unicode-escape"}, {Encoding: "unicode-escape"}, {Encoding: "string-escape"},
				{Encoding: "string_escape"}, {KeepMeta: true},
			}, func(t *testing.T, o PrintOptions) {
				soup := page("<tag></tag>")
				soup.Info().XML = true
				is(t, soup.Print(o), "<?xml version=\"1.0\"?>\n<tag></tag>")
			})
		}},
		{"test", func(t *testing.T) {
			soup := page("<tag></tag>")
			is(t, string(must(soup.Encode(PrintOptions{Encoding: "utf-8"}))), "<tag></tag>")
			is(t, string(must(soup.Encode(PrintOptions{Encoding: "utf-8", Inner: true}))), "<tag></tag>")
			is(t, soup.InnerHTML(), "<tag></tag>")
			is(t, soup.Prettify(), "<tag>\n</tag>\n")
		}},
	})

	// warningsFor reads a page with the parser HTMLParser.
	warningsFor := func(html string) []Warning {
		o, list := warnings(Options{Parser: HTMLParser})
		must(ParseWith(html, o))
		return *list
	}
	class(t, "TestWarnings", testCases{
		{"test_warning_if_no_parser_specified", func(t *testing.T) {
			o, list := warnings(Options{})
			must(ParseWith("<a><b></b></a>", o))
			warned(t, *list, GuessedParser, "no parser was named")
		}},
		{"test_warning_if_parser_specified_too_vague", func(t *testing.T) {
			o, list := warnings(Options{Parser: "html"})
			must(ParseWith("<a><b></b></a>", o))
			warned(t, *list, GuessedParser, "no parser was named")
		}},
		{"test_no_warning_if_explicit_parser_specified", func(t *testing.T) {
			is(t, len(warningsFor("<a><b></b></a>")), 0)
		}},
		{"test_warning_if_strainer_filters_everything", func(t *testing.T) {
			o, list := warnings(Options{Parser: HTMLParser, ParseOnly: NewStrainer("a", Text("b"))})
			must(ParseWith("<a><b></b></a>", o))
			warned(t, *list, NothingAllowed, "ParseOnly excludes everything")
		}},
		{"test_resembles_filename_warning", func(t *testing.T) {
			variants(t, []string{
				"markup.html",
				"markup.htm",
				"markup.HTML",
				"markup.txt",
				"markup.xhtml",
				"markup.xml",
				"/home/user/file.txt",
				`c:\user\file.html\\server\share\path\file.XhTml`,
			}, func(t *testing.T, html string) {
				warned(t, warningsFor(html), LooksLikeAddress, "looks more like a filename")
			})
		}},
		{"test_resembles_filename_no_warning", func(t *testing.T) {
			variants(t, []string{
				"filename",
				"markuphtml",
				"markup.com",
				"",
				// Files of another kind.
				"markup.js",
				"markup.jpg",
				"markup.markup",
				// Files without a kind.
				"/home/user/file",
				`c:\user\file.html\\server\share\path\file`,
				// Both a colon and two slashes.
				"log message containing a url http://www.url.com/ right there.html",
				// Characters that are rare in the names of files.
				"two  consecutive  spaces.html",
				"two//consecutive//slashes.html",
				"looks/like/a/filename/but/oops/theres/a#comment.html",
				"two\nlines.html",
				"contains?.html",
				"contains*.html",
				"contains#.html",
				"contains&.html",
				"contains;.html",
				"contains>.html",
				"contains<.html",
				"contains$.html",
				"contains|.html",
				"contains:.html",
				":-at-the-front.html",
			}, func(t *testing.T, html string) { is(t, len(warningsFor(html)), 0) })
		}},
		{"test_url_warning_with_bytes_url", func(t *testing.T) {
			const url = "http://www.crummybytes.com/"
			o, list := warnings(Options{Parser: HTMLParser})
			must(ParseBytes([]byte(url), o))
			warned(t, *list, LooksLikeAddress, "looks more like a URL")
			is(t, strings.Contains((*list)[0].Message, url), false)
		}},
		{"test_url_warning_with_unicode_url", func(t *testing.T) {
			const url = "http://www.crummyunicode.com/"
			list := warningsFor(url)
			warned(t, list, LooksLikeAddress, "looks more like a URL")
			is(t, strings.Contains(list[0].Message, url), false)
		}},
		{"test_url_warning_with_bytes_and_space", func(t *testing.T) {
			o, list := warnings(Options{Parser: HTMLParser})
			must(ParseBytes([]byte("http://www.crummybytes.com/ is great"), o))
			is(t, len(*list), 0)
		}},
		{"test_url_warning_with_unicode_and_space", func(t *testing.T) {
			is(t, len(warningsFor("http://www.crummyunicode.com/ is great")), 0)
		}},
	})

	class(t, "TestSelectiveParsing", testCases{
		{"test_parse_with_soupstrainer", func(t *testing.T) {
			is(t, pageOnly("No<b>Yes</b><a>No<b>Yes <c>Yes</c></b>", NewStrainer("b")).String(), "<b>Yes</b><b>Yes <c>Yes</c></b>")
		}},
	})

	class(t, "TestNewTag", testCases{
		{"test_new_tag", func(t *testing.T) {
			tag := page("").NewTag("foo", map[string]any{"bar": "baz", "name": "a name"})
			is(t, tag.Type, TagNode)
			is(t, tag.Name, "foo")
			is(t, tag.String(), `<foo bar="baz" name="a name"></foo>`)
			is(t, tag.Parent(), nil)
			is(t, tag.OnlyString(), nil)
			// In the original the text is an argument of new_tag.
			for _, text := range []string{"txt", ""} {
				must(0, tag.SetString(text))
				is(t, tag.OnlyString().Data, text)
			}
		}},
		{"test_tag_inherits_self_closing_rules_from_builder", func(t *testing.T) {
			soup := page("")
			is(t, soup.NewTag("br", nil).String(), "<br/>")
			is(t, soup.NewTag("p", nil).String(), "<p></p>")
		}},
	})

	class(t, "TestNewString", testCases{
		{"test_new_string_creates_navigablestring", func(t *testing.T) {
			s := NewString(TextNode, "foo")
			is(t, s.Data, "foo")
			is(t, s.Type, TextNode)
			is(t, s.IsString(), true)
		}},
		{"test_new_string_can_create_navigablestring_subclass", func(t *testing.T) {
			s := NewString(CommentNode, "foo")
			is(t, s.Data, "foo")
			is(t, s.Type, CommentNode)
		}},
	})

	const sacre = `<html><head><meta charset="utf-8"/></head><body><foo>Sacré bleu!</foo></body></html>`
	class(t, "TestEncodingConversion", testCases{
		{"test_ascii_in_unicode_out", func(t *testing.T) {
			// ASCII is also UTF-8.
			soup := must(ParseBytes([]byte("<foo>a</foo>"), Options{Parser: HTMLParser}))
			is(t, soup.String(), "<foo>a</foo>")
			is(t, soup.Info().Encoding, "utf-8")
		}},
		{"test_unicode_in_unicode_out", func(t *testing.T) {
			soup := page(sacre)
			is(t, soup.String(), sacre)
			is(t, soup.Find("foo").OnlyString().Data, "Sacr\u00e9 bleu!")
			is(t, soup.Info().Encoding, "")
		}},
		{"test_utf8_in_unicode_out", func(t *testing.T) {
			soup := must(ParseBytes([]byte(sacre), Options{Parser: HTMLParser}))
			is(t, soup.String(), sacre)
			is(t, soup.Find("foo").OnlyString().Data, "Sacr\u00e9 bleu!")
			is(t, soup.Info().Encoding, "utf-8")
		}},
		{"test_utf8_out", func(t *testing.T) {
			is(t, string(must(page(sacre).Encode(PrintOptions{Encoding: "utf-8"}))), sacre)
		}},
	})
}

func FuzzHTMLParser(f *testing.F) {
	for _, s := range []string{"<a b='c'>&amp;</a>", "<!--", "<![CDATA[x]]>", "<script></", "&#x", "<a =", "<a b=\"", "</a b>", "<!doctype"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, html string) {
		soup := page(html)
		// Forwards and backwards the chain has to be the same.
		forwards := slices.Collect(soup.Descendants())
		if len(forwards) == 0 {
			return
		}
		last := forwards[len(forwards)-1]
		backwards := slices.Collect(last.SelfAnd(last.PreviousElements()))
		slices.Reverse(backwards)
		if !slices.Equal(forwards, backwards) {
			t.Error("the chain is broken")
		}
		_ = soup.Prettify()
	})
}
