package soup

import (
	"errors"
	"testing"
)

func Test_htmlparser(t *testing.T) {
	s := smoke{HTMLParser, func(html string) string { return html }}
	class(t, "TestHTMLParserTreeBuilder", s.tests().with(testCases{
		{"test_feed_raises_correct_exception_on_rejected_input", func(t *testing.T) {
			// The original makes the parser fail on purpose. The one here has
			// nothing inside that can fail. It rejects a page only if there is
			// no encoding left for it.
			soup, err := ParseBytes([]byte("é"), Options{Parser: HTMLParser, ExcludeEncodings: []string{"utf-8", "windows-1252"}})
			is(t, soup, nil)
			is(t, errors.Is(err, ErrRejected), true)
		}},
		// The original skips test_namespaced_system_doctype and
		// test_namespaced_public_doctype for this parser. But they pass, there
		// too, so they are among the tests for all parsers.
		{"test_redundant_empty_element_closing_tags", func(t *testing.T) {
			s.prints(t, "<br></br><br></br><br></br>", "<br/><br/><br/>")
			s.prints(t, "</br></br></br>", "")
		}},
		{"test_empty_element", func(t *testing.T) {
			// This also tests that nothing is lost at the end of the page.
			s.prints(t, "foo &# bar", "foo &amp;# bar")
		}},
		{"test_tracking_line_numbers", func(t *testing.T) {
			const html = "\n   <p>\n\n<sourceline>\n<b>text</b></sourceline><sourcepos></p>"
			p := s.read(t, html).Find("p")
			is(t, p.Line, 2)
			is(t, p.Column, 3)
			is(t, p.Find("sourceline").Name, "sourceline")
			p = s.readWith(t, html, Options{NoLineNumbers: true}).Find("p")
			is(t, p.Line, 0)
			is(t, p.Column, 0)
		}},
		{"test_on_duplicate_attribute", func(t *testing.T) {
			href := func(on func(*Attributes, string, string)) any {
				a := s.readWith(t, `<a class="cls" href="url1" href="url2" href="url3" id="id">`, Options{OnDuplicate: on}).Find("a")
				// The others are not touched.
				same(t, a.AttrList("class"), []string{"cls"})
				is(t, id(a), "id")
				return a.Attrs.Get("href").Value
			}
			is(t, href(nil), any("url3"))
			is(t, href(KeepLast), any("url3"))
			is(t, href(KeepFirst), any("url1"))
			// A function can do anything, such as keep them all.
			all := href(func(attrs *Attributes, key, value string) {
				attrs.Set(key, append(attrs.Get(key).List(), value))
			})
			same(t, all.([]string), []string{"url1", "url2", "url3"})
		}},
		{"test_html5_attributes", s.references},
		{"test_invalid_html_entity", func(t *testing.T) {
			// This parser does not see whether there is a semicolon.
			is(t, s.read(t, "<p>a &nosuchentity b</p>").Find("p").String(), "<p>a &amp;nosuchentity b</p>")
			is(t, s.read(t, "<p>a &nosuchentity; b</p>").Find("p").String(), "<p>a &amp;nosuchentity b</p>")
		}},
		{"test_surrogate_in_character_reference", func(t *testing.T) {
			soup := s.read(t, "<html><body>&#55357;&#56551;</body></html>")
			is(t, soup.Find("body").OnlyString().Data, "\uFFFD\uFFFD")
			is(t, soup.Info().Replaced, true)
		}},
	}))

	class(t, "TestBeautifulSoupHTMLParser", testCases{
		{"test_dereference_numeric_character_reference", func(t *testing.T) {
			for _, c := range []struct {
				name, text string
				replaced   bool
				rest       string
			}{
				{"64", "@", false, ""},
				{"x64", "d", false, ""},
				{"X64", "d", false, ""},
				{"64andsomeextra", "@", false, "andsomeextra"},
				{"", "", false, ""},
				{"00whee", "\uFFFD", true, "whee"},
				{"xfffdthatsit", "\uFFFD", false, "thatsit"},
				{"xabcdplussomeextra", "\uabcd", false, "plussomeextra"},
				{"obviouslynotnumeric", "", false, "obviouslynotnumeric"},
				// The original says that these are almost certainly wrong.
				{"xabcdandsomeextra", "\U000abcda", false, "ndsomeextra"},
				{"xffffffffffffffffffffffbeep", "\uFFFD", true, "p"},
			} {
				text, replaced, rest := dereference(c.name)
				is(t, text, c.text)
				is(t, replaced, c.replaced)
				is(t, rest, c.rest)
			}
		}},
	})
}
