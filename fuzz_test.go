package soup

import (
	"errors"
	"os"
	"testing"
)

// These pages were found by fuzzing tools. The original skips all of these tests
// if lxml is not installed, and those with "html5lib" in their name always.
func Test_fuzz(t *testing.T) {
	read := func(t *testing.T, name string) []byte {
		t.Helper()
		b, err := os.ReadFile("testdata/bs4-fuzz/" + name + ".testcase")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	const found = "clusterfuzz-testcase-minimized-bs4_fuzzer-"

	// In these files the page comes after a byte for the parser and nine for a
	// selector. Like the original, this leaves out the first byte of the page.
	withCSS := func(t *testing.T, name string) {
		b := read(t, name)
		// The first and the last are parsers of lxml in the original.
		parser := []Parser{HTMLParser, HTML5Lib, HTMLParser, HTMLParser}[b[0]%4]
		rest := b[min(11, len(b)):]
		soup, err := ParseBytes(rest, Options{Parser: parser})
		if errors.Is(err, ErrRejected) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		linked(t, soup)
		soup.FindAll(true)
		selector := string([]rune(string(b[1:min(10, len(b))]))) // valid UTF-8
		if _, err := soup.Select(selector); err != nil {
			return // most of the selectors are nonsense
		}
		soup.Prettify()
	}
	withoutCSS := func(parser Parser) func(*testing.T, string) {
		return func(t *testing.T, name string) {
			soup := must(ParseBytes(read(t, name), Options{Parser: parser}))
			linked(t, soup)
			must(soup.Encode(PrintOptions{}))
		}
	}

	class(t, "TestFuzz", testCases{
		{"test_deeply_nested_document_without_css", func(t *testing.T) {
			variants(t, []string{
				found + "5984173902397440",
				found + "5167584867909632",
				found + "6124268085182464",
				found + "6450958476902400",
			}, withoutCSS(HTMLParser))
		}},
		{"test_deeply_nested_document", func(t *testing.T) {
			variants(t, []string{
				found + "5000587759190016",
				found + "5375146639360000",
				found + "5492400320282624",
			}, withCSS)
		}},
		{"test_soupsieve_errors", func(t *testing.T) {
			variants(t, []string{
				found + "4670634698080256",
				found + "5270998950477824",
			}, withCSS)
		}},
		{"test_html5lib_parse_errors_without_css", func(t *testing.T) {
			variants(t, []string{
				found + "4818336571064320",
				found + "4999465949331456",
				found + "5843991618256896",
				found + "6241471367348224",
				found + "6600557255327744",
				"crash-0d306a50c8ed8bcd0785b67000fcd5dea1d33f08",
			}, withoutCSS(HTML5Lib))
		}},
		{"test_html5lib_parse_errors", func(t *testing.T) {
			variants(t, []string{
				found + "6306874195312640",
			}, withCSS)
		}},
	})
}
