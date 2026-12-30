package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// tokenizerCases is the number of cases in html5lib-tests/tokenizer. The file
// xmlViolation.test has none: it is about turning HTML into XML, and the
// original does not run it either.
const tokenizerCases = 6804

type tokenizerCase struct {
	Description   string
	Input         wtf8.String
	Output        [][]json.RawMessage
	InitialStates []string
	LastStartTag  wtf8.String
	DoubleEscaped bool
}

func TestHTML5LibTokenizer(t *testing.T) {
	files, err := filepath.Glob("../testdata/html5lib-tests/tokenizer/*.test")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var content struct{ Tests []tokenizerCase }
		if err := json.Unmarshal(b, &content); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		count += len(content.Tests)
		t.Run(filepath.Base(file), func(t *testing.T) {
			for i, c := range content.Tests {
				t.Run(fmt.Sprint(i), func(t *testing.T) { c.run(t) })
			}
		})
	}
	if count != tokenizerCases {
		t.Errorf("found %d cases, want %d", count, tokenizerCases)
	}
}

func (c tokenizerCase) run(t *testing.T) {
	unescape := func(s wtf8.String) string { return string(s) }
	if c.DoubleEscaped {
		unescape = func(s wtf8.String) string { return unescapeAgain(t, string(s)) }
	}
	want := c.expected(t, unescape)
	states := c.InitialStates
	if states == nil {
		states = []string{"Data state"}
	}
	for _, name := range states {
		state, ok := StateByName(name)
		if !ok {
			t.Fatalf("unknown state %q", name)
		}
		z := NewTokenizer(unescape(c.Input))
		z.State = state
		z.LastStartTag = string(c.LastStartTag)
		if got := readAll(z); !slices.Equal(got, want) {
			t.Errorf("%s, %s\ninput %q\n got %s\nwant %s", c.Description, name, unescape(c.Input), got, want)
		}
	}
}

// expected writes the expected tokens in the way that readAll does.
func (c tokenizerCase) expected(t *testing.T, unescape func(wtf8.String) string) []string {
	var out []string
	for _, token := range c.Output {
		str := func(i int) *string {
			var s *wtf8.String
			if err := json.Unmarshal(token[i], &s); err != nil {
				t.Fatal(err)
			}
			if s == nil {
				return nil
			}
			u := unescape(*s)
			return &u
		}
		switch kind := *str(0); kind {
		case "StartTag":
			var attrs map[string]wtf8.String
			if err := json.Unmarshal(token[2], &attrs); err != nil {
				t.Fatal(err)
			}
			var list []Attr
			for name, value := range attrs {
				list = append(list, Attr{Name: unescape(wtf8.String(name)), Value: unescape(value)})
			}
			out = append(out, showStartTag(*str(1), list, len(token) == 4))
		case "DOCTYPE":
			out = append(out, showDoctype(str(1), str(2), str(3), string(token[4]) == "true"))
		default:
			out = append(out, fmt.Sprintf("%s %q", kind, *str(1)))
		}
	}
	return out
}

func readAll(z *Tokenizer) []string {
	var out []string
	text := ""
	for {
		t := z.Next()
		if t.Type == TextToken {
			text += t.Data
			continue
		}
		if text != "" {
			out = append(out, fmt.Sprintf("Character %q", text))
			text = ""
		}
		switch t.Type {
		case EOFToken:
			return out
		case StartTagToken:
			out = append(out, showStartTag(t.Data, t.Attrs, t.SelfClosing))
		case EndTagToken:
			out = append(out, fmt.Sprintf("EndTag %q", t.Data))
		case CommentToken:
			out = append(out, fmt.Sprintf("Comment %q", t.Data))
		case DoctypeToken:
			name := &t.Data
			if t.NoName {
				name = nil
			}
			out = append(out, showDoctype(name, t.PublicID, t.SystemID, !t.ForceQuirks))
		}
	}
}

func showStartTag(name string, attrs []Attr, selfClosing bool) string {
	attrs = slices.Clone(attrs)
	slices.SortFunc(attrs, func(a, b Attr) int { return strings.Compare(a.Name, b.Name) })
	return fmt.Sprintf("StartTag %q %q %t", name, attrs, selfClosing)
}

func showDoctype(name, public, system *string, correct bool) string {
	show := func(s *string) string {
		if s == nil {
			return "null"
		}
		return fmt.Sprintf("%q", *s)
	}
	return fmt.Sprintf("DOCTYPE %s %s %s %t", show(name), show(public), show(system), correct)
}

var unicodeEscapes = regexp.MustCompile(`(\\u[0-9A-Fa-f]{4})+`)

// unescapeAgain decodes the \uXXXX escapes that are left in the strings of
// cases marked as doubleEscaped.
func unescapeAgain(t *testing.T, s string) string {
	return unicodeEscapes.ReplaceAllStringFunc(s, func(m string) string {
		var u wtf8.String
		if err := json.Unmarshal([]byte(`"`+m+`"`), &u); err != nil {
			t.Fatal(err)
		}
		return string(u)
	})
}

// These are cases that html5lib-tests does not have.
func TestTokenizer(t *testing.T) {
	many := "<a"
	var attrs []Attr
	for i := range 40 {
		many += fmt.Sprintf(" a%d=1 A%d=2", i, i/2)
		attrs = append(attrs, Attr{Name: fmt.Sprintf("a%d", i), Value: "1"})
	}
	for _, c := range []struct {
		state State
		last  string
		cdata bool
		in    string
		want  []string
	}{
		{Data, "", false, many + ">", []string{showStartTag("a", attrs, false)}},
		{Data, "", false, "<![CDATA[a]]>", []string{`Comment "[CDATA[a]]"`}},
		{Data, "", true, "<![CDATA[<a>]]]>b&amp;", []string{`Character "<a>]b&"`}},
		{Data, "", false, "<!--a--!-->b<!-- --!", []string{`Comment "a--!"`, `Character "b"`, `Comment " "`}},
		{Data, "", false, "&#99999999999999999999999;&#13;&#x80", []string{`Character "�\r€"`}},
		{RCDATA, "h1", false, "</h1>", []string{`Character "</h1>"`}},
		{RCDATA, "title", false, "&lt;</titles></title/x>&lt;", []string{`Character "<</titles>"`, `EndTag "title"`, `Character "<"`}},
		{ScriptData, "script", false, "<!--<script></script></script>", []string{`Character "<!--<script></script>"`, `EndTag "script"`}},
		{ScriptData, "script", false, "<!--<script>--></script>", []string{`Character "<!--<script>-->"`, `EndTag "script"`}},
		{ScriptData, "script", false, "<!--><script></script>", []string{`Character "<!--><script>"`, `EndTag "script"`}},
		{PLAINTEXT, "plaintext", false, "&lt;</plaintext>\x00", []string{`Character "&lt;</plaintext>�"`}},
	} {
		z := NewTokenizer(c.in)
		z.State, z.LastStartTag, z.AllowCDATA = c.state, c.last, c.cdata
		if got := readAll(z); !slices.Equal(got, c.want) {
			t.Errorf("%v %q\n got %s\nwant %s", c.state, c.in, got, c.want)
		}
	}
}

// Whoever builds the tree changes the state after a tag, so the tokenizer must
// not have read any further by then.
func TestTokenizerChangeState(t *testing.T) {
	z := NewTokenizer("a\r\n<title><b></title><b>")
	var got []string
	for {
		tok := z.Next()
		if tok.Type == EOFToken {
			break
		}
		if tok.Type == StartTagToken && tok.Data == "title" {
			z.State = RCDATA
		}
		got = append(got, fmt.Sprintf("%d %s %d", tok.Type, tok.Data, tok.End))
	}
	want := []string{"1 a\n 2", "2 title 9", "1 <b> 12", "3 title 20", "2 b 23"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func FuzzTokenizer(f *testing.F) {
	f.Add("<!--<script></script>&#x;<a b='c' b=&amp", 3)
	f.Fuzz(func(t *testing.T, html string, state int) {
		z := NewTokenizer(html)
		z.State, z.LastStartTag, z.AllowCDATA = State(uint(state)%6), "script", true
		end := 0
		for tok := z.Next(); tok.Type != EOFToken; tok = z.Next() {
			if tok.End <= end || tok.End > len(z.Input()) {
				t.Fatalf("a token ends at %d, the one before it at %d", tok.End, end)
			}
			end = tok.End
		}
	})
}
