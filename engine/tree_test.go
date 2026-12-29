package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// treeCases is the number of cases in html5lib-tests/tree-construction.
const treeCases = 1725

const treeDir = "../testdata/html5lib-tests/tree-construction"

// treeCase holds the sections of one "#data" block, such as "document".
type treeCase map[string]string

func readTreeCases(t *testing.T, file string) []treeCase {
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cases []treeCase
	var c treeCase
	key := ""
	for line := range strings.Lines(string(b)) {
		switch name := strings.TrimSpace(line); name {
		case "#data":
			c = treeCase{}
			cases = append(cases, c)
			fallthrough
		case "#errors", "#new-errors", "#document-fragment", "#script-on", "#script-off", "#document":
			key = name[1:]
			c[key] = ""
		default:
			c[key] += line
		}
	}
	for _, c := range cases {
		c["data"] = strings.TrimSuffix(c["data"], "\n")
		c["document"] = strings.TrimRight(c["document"], "\n")
	}
	return cases
}

func (c treeCase) run() string {
	_, scripting := c["script-on"]
	options := Options{Scripting: scripting}
	fragment, ok := c["document-fragment"]
	if !ok {
		return dump(Parse(c["data"], options))
	}
	return dump(ParseFragment(c["data"], contextElement(strings.TrimSpace(fragment)), options))
}

func dump(n *Node) string {
	var b strings.Builder
	n.Dump(&b) // a Builder never fails
	return b.String()
}

// contextElement makes the element that a name such as "svg path" stands for.
func contextElement(s string) *Node {
	if name, ok := strings.CutPrefix(s, "svg "); ok {
		return newElement(name, SVGNamespace, nil)
	}
	if name, ok := strings.CutPrefix(s, "math "); ok {
		return newElement(name, MathMLNamespace, nil)
	}
	return newElement(s, HTMLNamespace, nil)
}

// readKnownFailures reads known-failures.txt. Its keys are "file number".
func readKnownFailures(t *testing.T) map[string]string {
	b, err := os.ReadFile("known-failures.txt")
	if err != nil {
		t.Fatal(err)
	}
	known := make(map[string]string)
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		words := strings.SplitN(line, " ", 3)
		if len(words) < 3 || strings.TrimSpace(words[2]) == "" {
			t.Fatalf("known-failures.txt: no reason in %q", line)
		}
		known[words[0]+" "+words[1]] = words[2]
	}
	return known
}

func TestHTML5LibTree(t *testing.T) {
	known := readKnownFailures(t)
	count, found := 0, make(map[string]bool)
	err := filepath.WalkDir(treeDir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".dat" {
			return err
		}
		cases := readTreeCases(t, path)
		count += len(cases)
		name, err := filepath.Rel(treeDir, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		for i := range cases {
			found[fmt.Sprint(name, " ", i)] = true
		}
		t.Run(name, func(t *testing.T) {
			for i, c := range cases {
				t.Run(strconv.Itoa(i), func(t *testing.T) {
					key := fmt.Sprint(name, " ", i)
					reason, listed := known[key]
					got := strings.TrimRight(c.run(), "\n")
					switch passed := got == c["document"]; {
					case passed && listed:
						t.Errorf("passes, but known-failures.txt lists it: %s", reason)
					case !passed && listed:
						t.Logf("known failure: %s", reason)
					case !passed:
						t.Errorf("input %q\n got\n%s\nwant\n%s", c["data"], got, c["document"])
					}
				})
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != treeCases {
		t.Errorf("found %d cases, want %d", count, treeCases)
	}
	for key := range known {
		if !found[key] {
			t.Errorf("known-failures.txt lists %q, which is not a case", key)
		}
	}
}

// These are cases that html5lib-tests does not have.
func TestTree(t *testing.T) {
	const page = "| <html>\n|   <head>\n|   <body>\n"
	for _, c := range []struct{ in, fragment, want string }{
		{"a&amp;b\x00c", "", page + "|     \"a&bc\"\n"},
		{"<pre>\r\n\n</pre>", "div", "| <pre>\n|   \"\n\"\n"},
		{"<select><option>a<optgroup><hr>", "div", "| <select>\n|   <option>\n|     \"a\"\n|   <optgroup>\n|   <hr>\n"},
		{"<svg xmlns=a xlink:href=b xml:base=c viewbox=d>", "div",
			"| <svg svg>\n|   viewBox=\"d\"\n|   xlink href=\"b\"\n|   xml:base=\"c\"\n|   xmlns xmlns=\"a\"\n"},
		{"<a \U00010000=1 \uffff=2 \u00e9=3>", "div", "| <a>\n|   \u00e9=\"3\"\n|   \U00010000=\"1\"\n|   \uffff=\"2\"\n"},
		{"<div></div><td>b", "template", "| <div>\n| \"b\"\n"},
		{"<td>b", "template", "| <td>\n|   \"b\"\n"},
	} {
		tc := treeCase{"data": c.in}
		if c.fragment != "" {
			tc["document-fragment"] = c.fragment
		}
		if got := tc.run(); got != c.want {
			t.Errorf("%q\n got\n%s\nwant\n%s", c.in, got, c.want)
		}
	}
}

// Doctypes decide whether a table closes the paragraph in front of it.
func TestQuirks(t *testing.T) {
	for doctype, quirky := range map[string]bool{
		"":                 true,
		"<!DOCTYPE html>":  false,
		"<!DOCTYPE other>": true,
		`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 3.2 Final//EN">`:                                                       true,
		`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01 Transitional//EN">`:                                               true,
		`<!DOCTYPE html PUBLIC "-//W3C//DTD HTML 4.01 Transitional//EN" "http://www.w3.org/TR/html4/loose.dtd">`:        false,
		`<!DOCTYPE html SYSTEM "http://www.ibm.com/data/dtd/v11/ibmxhtml1-transitional.dtd">`:                           true,
		`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Strict//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-strict.dtd">`: false,
	} {
		inside := strings.Contains(dump(Parse(doctype+"<p><table>", Options{})), "\n|       <table>")
		if inside != quirky {
			t.Errorf("%s: table in paragraph: %t, want %t", doctype, inside, quirky)
		}
	}
}

// Parsing must neither crash nor take forever, however deep or long a page is.
func TestTreeLargePages(t *testing.T) {
	const n = 20000
	repeat := strings.Repeat
	for name, html := range map[string]string{
		"nested divs":      repeat("<div>", n) + "x",
		"closed divs":      repeat("<div>", n) + repeat("</div>", n),
		"wrong end tags":   repeat("<x>", n) + repeat("</y>", n),
		"formatting":       repeat("<b><i><p>", 300) + repeat("</b>", 300),
		"text in pieces":   repeat("&amp;", 50*n),
		"text in table":    "<table>" + repeat("a<tr>", n),
		"nested templates": repeat("<template>", n),
		"nested tables":    repeat("<table><td>", n),
		"nested svg":       repeat("<svg><desc>", n),
	} {
		start := time.Now()
		if Parse(html, Options{}).LastChild == nil {
			t.Errorf("%s: no tree", name)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%s took %v", name, d)
		} else {
			t.Logf("%s took %v", name, d)
		}
	}
}

// check looks at all links between the nodes below n.
func check(t *testing.T, n *Node) {
	var prev *Node
	for c := n.FirstChild; c != nil; prev, c = c, c.NextSibling {
		if c.Parent != n || c.PrevSibling != prev || c.open {
			t.Fatalf("<%s> has wrong links or is still open", c.Data)
		}
		if c.Type == TextNode && (c.Data == "" || prev != nil && prev.Type == TextNode) {
			t.Fatal("a text is empty or in two pieces")
		}
		if c.Content != nil {
			check(t, c.Content)
		}
		check(t, c)
	}
	if n.LastChild != prev {
		t.Fatalf("<%s> has a wrong last child", n.Data)
	}
}

func FuzzTree(f *testing.F) {
	files, err := filepath.Glob(treeDir + "/*.dat")
	if err != nil {
		f.Fatal(err)
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			f.Fatal(err)
		}
		for i, part := range strings.Split(string(b), "#data\n") {
			html, _, _ := strings.Cut(part, "\n#errors")
			f.Add(html, i)
		}
	}
	contexts := strings.Split(",div,select,table,tr,td,template,html,frameset,colgroup,svg path,svg desc,math mi", ",")
	f.Fuzz(func(t *testing.T, html string, i int) {
		context := contexts[uint(i)%uint(len(contexts))]
		if context == "" {
			check(t, Parse(html, Options{Scripting: i%2 == 0}))
			return
		}
		check(t, ParseFragment(html, contextElement(context), Options{}))
	})
}
