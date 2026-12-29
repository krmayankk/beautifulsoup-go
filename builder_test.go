package soup

import "testing"

func Test_builder(t *testing.T) {
	class(t, "TestDetectsXMLParsedAsHTML", testCases{
		{"test_warn_if_markup_looks_like_xml", func(t *testing.T) {
			type looks struct {
				html string
				xml  bool
			}
			variants(t, []looks{
				{"No xml declaration", false},
				{"<html>obviously HTML</html", false},
				{"<?xml ><html>Actually XHTML</html>", false},
				{"<?xml>            <    html>Tricky XHTML</html>", false},
				{"<?xml ><no-html-tag>", true},
			}, func(t *testing.T, c looks) {
				for _, parser := range []Parser{HTMLParser, HTML5Lib} {
					fromText, w1 := warnings(Options{Parser: parser})
					must(ParseWith(c.html, fromText))
					fromBytes, w2 := warnings(Options{Parser: parser})
					must(ParseBytes([]byte(c.html), fromBytes))
					for _, list := range [][]Warning{*w1, *w2} {
						if c.xml {
							warned(t, list, XMLParsedAsHTML, "looks like XML")
						} else {
							is(t, len(list), 0)
						}
					}
				}
			})
		}},
	})
}
