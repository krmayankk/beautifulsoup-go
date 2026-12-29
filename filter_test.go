package soup

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// allowTag and allowString are filters with a method of their own.
type allowTag struct{ ElementFilter }

func (allowTag) AllowTag(prefix, name string, attrs *Attributes) bool {
	return prefix == "allow" || name == "allow" || attrs.Get("allow") != nil
}

type allowString struct{ ElementFilter }

func (allowString) AllowString(s string) bool { return s == "allow" }

func isRule(t *testing.T, got, want MatchRule) {
	t.Helper()
	text := func(s *string) any {
		if s == nil {
			return nil
		}
		return *s
	}
	pattern := func(p *regexp.Regexp) any {
		if p == nil {
			return nil
		}
		return p.String()
	}
	present := func(b *bool) any {
		if b == nil {
			return nil
		}
		return *b
	}
	// Go cannot compare functions, but it can compare where their code is.
	code := func(f any) uintptr { return reflect.ValueOf(f).Pointer() }
	is(t, text(got.text), text(want.text))
	is(t, pattern(got.pattern), pattern(want.pattern))
	is(t, present(got.present), present(want.present))
	is(t, code(got.tagFunc), code(want.tagFunc))
	is(t, code(got.stringFunc), code(want.stringFunc))
	is(t, got.nothing, want.nothing)
}

func isRules(t *testing.T, got []MatchRule, want ...MatchRule) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d rules, want %d", len(got), len(want))
	}
	for i := range got {
		isRule(t, got[i], want[i])
	}
}

func Test_filter(t *testing.T) {
	re := regexp.MustCompile
	textRule := func(s string) MatchRule { return MatchRule{text: &s} }
	presentRule := func(b bool) MatchRule { return MatchRule{present: &b} }
	tagFunction := func(*Node) bool { return false }
	stringFunction := func(string) bool { return false }

	class(t, "TestElementFilter", testCases{
		{"test_default_behavior", func(t *testing.T) {
			filter := ElementFilter{}
			is(t, filter.ExcludesEverything(), false)
			is(t, filter.IncludesEverything(), true)
			soup := page("<a>text</a>")
			tag := soup.Find("a")
			is(t, filter.Match(soup), true)
			is(t, filter.Match(tag), true)
			is(t, filter.Match(tag.OnlyString()), true)
			is(t, soup.Find(filter), tag)
			is(t, filter.AllowTag("", "tag", nil), true)
			is(t, filter.AllowString("some string"), true)
		}},
		{"test_setup_with_match_function", func(t *testing.T) {
			is(t, ElementFilter{MatchFunc: tagFunction}.IncludesEverything(), false)
		}},
		{"test_match", func(t *testing.T) {
			filter := ElementFilter{MatchFunc: func(n *Node) bool {
				s := n.OnlyString()
				return s != nil && s.Data == "allow" || n.Name == "allow"
			}}
			soup := page("<allow>deny</allow>allow<deny>deny</deny>")
			is(t, filter.Match(soup.Find("allow")), true)
			is(t, filter.Match(soup.Find(nil, Text("allow"))), true)
			is(t, filter.Match(soup.Find("deny")), false)
			is(t, filter.Match(soup.Find(nil, Text("deny"))), false)

			// The function has no effect on what the parser adds.
			soup = pageOnly("<a>text</a>", filter)
			is(t, soup.Find("a").OnlyString().Data, "text")
		}},
		{"test_allow_tag_creation", func(t *testing.T) {
			attrs := func(key, value string) *Attributes {
				var as Attributes
				as.Set(key, value)
				return &as
			}
			none := &Attributes{}
			var f Filter = ElementFilter{}
			is(t, f.AllowTag("allow", "ignore", none), true)
			is(t, f.AllowTag("ignore", "allow", none), true)
			is(t, f.AllowTag("", "ignore", attrs("allow", "1")), true)
			is(t, f.AllowTag("no", "no", attrs("no", "nope")), true)

			f = allowTag{}
			is(t, f.AllowTag("allow", "ignore", none), true)
			is(t, f.AllowTag("ignore", "allow", none), true)
			is(t, f.AllowTag("", "ignore", attrs("allow", "1")), true)
			is(t, f.AllowTag("no", "no", attrs("no", "nope")), false)

			// The strings are not affected.
			soup := pageOnly("<deny>deny</deny> <allow>deny</allow> allow", f)
			is(t, soup.String(), "deny <allow>deny</allow> allow")
			// Match is still the one that matches everything.
			is(t, soup.Find(f).Data, "deny")
		}},
		{"test_allow_string_creation", func(t *testing.T) {
			var f Filter = ElementFilter{}
			is(t, f.AllowString("allow"), true)
			is(t, f.AllowString("deny"), true)
			is(t, f.AllowString("please allow"), true)

			f = allowString{}
			is(t, f.AllowString("allow"), true)
			is(t, f.AllowString("deny"), false)
			is(t, f.AllowString("please allow"), false)

			// The tags, and the strings in them, are not affected.
			soup := pageOnly("<deny>deny</deny> <allow>deny</allow> allow", f)
			is(t, soup.String(), "<deny>deny</deny><allow>deny</allow>")
			is(t, soup.Find(f).Name, "deny")
		}},
	})

	class(t, "TestMatchRule", testCases{
		{"test_constructor", func(t *testing.T) {
			// Go has no keyword arguments, so the kind of a condition decides
			// what it means. A pattern is always compiled.
			for i, c := range []struct {
				conditions []any
				want       MatchRule
			}{
				{[]any{"a"}, textRule("a")},
				{[]any{[]byte("☃")}, textRule("☃")},
				{[]any{re("a")}, MatchRule{pattern: re("a")}},
				{[]any{re("b")}, MatchRule{pattern: re("b")}},
				{[]any{re(string([]byte("c")))}, MatchRule{pattern: re("c")}},
				{[]any{tagFunction}, MatchRule{tagFunc: tagFunction}},
				{[]any{stringFunction}, MatchRule{stringFunc: stringFunction}},
				{[]any{true}, presentRule(true)},
				{[]any{"a", nil, nil, nil}, textRule("a")},
				{[]any{nil, re("b"), nil, nil}, MatchRule{pattern: re("b")}},
				{[]any{nil, nil, tagFunction, nil}, MatchRule{tagFunc: tagFunction}},
				{[]any{nil, nil, nil, true}, presentRule(true)},
			} {
				t.Run(strconv.Itoa(i), func(t *testing.T) { isRule(t, must(NewMatchRule(c.conditions...)), c.want) })
			}
		}},
		{"test_empty_match_not_allowed", func(t *testing.T) {
			_, err := NewMatchRule()
			fails(t, 0, err)
			_, err = NewMatchRule(nil)
			fails(t, 0, err)
		}},
		{"test_full_match_not_allowed", func(t *testing.T) {
			_, err := NewMatchRule("a", re("b"), tagFunction, true)
			fails(t, 0, err)
		}},
		{"test_matches_string", func(t *testing.T) {
			upper := func(s string) bool { return strings.ToUpper(s) == s }
			lower := func(s string) bool { return strings.ToLower(s) == s }
			for i, c := range []struct {
				condition, against any
				want               bool
			}{
				{"a", "a", true},
				{"a", "ab", false},
				{re("a"), "a", true},
				{re("a"), "ab", true},
				{re("^a$"), "a", true},
				{re("^a$"), "ab", false},
				{true, "any random value", true},
				{true, nil, false},
				{false, "any random value", false},
				{false, nil, true},
				{upper, "UPPERCASE", true},
				{upper, "lowercase", false},
				{lower, "UPPERCASE", false},
				{lower, "lowercase", true},
			} {
				t.Run(strconv.Itoa(i), func(t *testing.T) {
					var against *string
					if s, ok := c.against.(string); ok {
						against = &s
					}
					is(t, must(NewMatchRule(c.condition)).matchesString(against), c.want)
				})
			}
		}},
	})

	class(t, "TestTagNameMatchRule", testCases{
		{"test_matches_tag", func(t *testing.T) {
			nameIsAttr := func(n *Node) bool { return n.HasAttr(n.Name) }
			for i, c := range []struct {
				condition any
				tag       *Node
				want      bool
			}{
				{"a", NewTag("a", nil), true},
				{"a", NewTag("ab", nil), false},
				{re("a"), NewTag("a", nil), true},
				{re("a"), NewTag("ab", nil), true},
				{re("^a$"), NewTag("a", nil), true},
				{re("^a$"), NewTag("ab", nil), false},
				{true, NewTag("any random value", nil), true},
				{false, NewTag("any random value", nil), false},
				{nameIsAttr, NewTag("id", map[string]any{"id": "a"}), true},
				{nameIsAttr, NewTag("id", map[string]any{"class": "a"}), false},
			} {
				t.Run(strconv.Itoa(i), func(t *testing.T) {
					is(t, must(NewMatchRule(c.condition)).matchesTag(c.tag), c.want)
				})
			}
		}},
		{"test_matches_tag_only_passes_tag_to_function", func(t *testing.T) {
			tag := NewTag("tagname", nil)
			var got *Node
			rule := must(NewMatchRule(func(n *Node) bool { got = n; return true }))
			is(t, rule.matchesTag(tag), true)
			is(t, got, tag)
		}},
	})

	// matches reports whether a strainer accepts a tag, both in a search and
	// while parsing.
	matches := func(s *Strainer, tag *Node) bool {
		return s.Match(tag) && s.AllowTag(tag.Prefix, tag.Name, &tag.Attrs)
	}
	attrs := func(kv ...any) map[string]any {
		m := make(map[string]any)
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	aString := func(t *testing.T, text string) *Node {
		tag := NewTag("b", attrs("id", "1"))
		if err := tag.SetString(text); err != nil {
			t.Fatal(err)
		}
		return tag
	}
	class(t, "TestSoupStrainer", testCases{
		{"test_constructor_default", func(t *testing.T) {
			s := NewStrainer(nil)
			isRules(t, s.names, presentRule(true))
			is(t, len(s.attrs), 0)
			is(t, len(s.strings), 0)
		}},
		{"test_constructor", func(t *testing.T) {
			s := NewStrainer("tagname", Attr("attr1", "value"), Text(stringFunction), Attr("attr2", []any{"value1", false}))
			isRules(t, s.names, textRule("tagname"))
			isRules(t, s.attrs["attr1"], textRule("value"))
			isRules(t, s.attrs["attr2"], textRule("value1"), presentRule(false))
			is(t, len(s.attrs), 2)
			isRules(t, s.strings, MatchRule{stringFunc: stringFunction})
		}},
		{"test_scalar_attrs_becomes_class_restriction", func(t *testing.T) {
			// In Go there is Class for it.
			s := NewStrainer(nil, Class("mainbody"))
			is(t, len(s.names), 0)
			is(t, len(s.strings), 0)
			is(t, len(s.attrs), 1)
			isRules(t, s.attrs["class"], textRule("mainbody"))
		}},
		{"test_constructor_class_attribute", func(t *testing.T) {
			s := NewStrainer(nil, Attr("class", "mainbody"))
			is(t, len(s.names), 0)
			is(t, len(s.strings), 0)
			is(t, len(s.attrs), 1)
			isRules(t, s.attrs["class"], textRule("mainbody"))

			s = NewStrainer(nil, Attr("class_", "mainbody"))
			is(t, len(s.names), 0)
			is(t, len(s.strings), 0)
			is(t, len(s.attrs), 1)
			isRules(t, s.attrs["class_"], textRule("mainbody"))
		}},
		{"test_constructor_with_overlapping_attributes", func(t *testing.T) {
			s := NewStrainer(nil, Attr("class", "class1"), Class("class2"))
			isRules(t, s.attrs["class"], textRule("class1"), textRule("class2"))
			s = NewStrainer(nil, Attr("id", "id1"), ID("id2"))
			isRules(t, s.attrs["id"], textRule("id1"), textRule("id2"))
		}},
		{"test__make_match_rules", func(t *testing.T) {
			for i, c := range []struct {
				condition any
				want      []MatchRule
			}{
				{"a", []MatchRule{textRule("a")}},
				{[]byte("a"), []MatchRule{textRule("a")}},
				{true, []MatchRule{presentRule(true)}},
				{false, []MatchRule{presentRule(false)}},
				{re("a"), []MatchRule{{pattern: re("a")}}},
				{stringFunction, []MatchRule{{stringFunc: stringFunction}}},
				{[]any{"a", []byte("b")}, []MatchRule{textRule("a"), textRule("b")}},
				{[]any{re("a"), stringFunction}, []MatchRule{{pattern: re("a")}, {stringFunc: stringFunction}}},
				{100, []MatchRule{textRule("100")}},
			} {
				t.Run(strconv.Itoa(i), func(t *testing.T) { isRules(t, matchRules(c.condition), c.want...) })
			}
		}},
		{"test__make_match_rules_different_classes", func(t *testing.T) {
			// The original has a class for attributes and one for strings, which
			// do the same. In Go both use MatchRule.
			for i, s := range []*Strainer{NewStrainer(nil, ID("a")), NewStrainer(nil, Text("a"))} {
				t.Run(strconv.Itoa(i), func(t *testing.T) { isRules(t, append(s.attrs["id"], s.strings...), textRule("a")) })
			}
		}},
		{"test__make_match_rules_nested_list", func(t *testing.T) {
			// The original also warns. Go has no warnings.
			selfref := make([]any, 1)
			selfref[0] = selfref
			isRules(t, matchRules([]any{"a", selfref, "b"}), textRule("a"), MatchRule{nothing: true}, textRule("b"))
		}},
		{"test_matches_tag_with_only_string", func(t *testing.T) {
			s := NewStrainer(nil, Text([]any{"a string", re("string")}))
			tag := aString(t, "a string")
			is(t, s.Match(tag), false)
			s.names = append(s.names, textRule("b"))
			is(t, s.Match(tag), true)
			s.names = nil
			s.attrs["id"] = []MatchRule{textRule("1")}
			is(t, s.Match(tag), true)
		}},
		{"test_matches_tag_with_prefix", func(t *testing.T) {
			tag := NewTag("a", nil)
			tag.Prefix = "ns"
			is(t, matches(NewStrainer("a"), tag), true)
			is(t, matches(NewStrainer("ns:a"), tag), true)
			is(t, matches(NewStrainer("ns2:a"), tag), false)
		}},
		{"test_one_name_rule_must_match", func(t *testing.T) {
			tag := NewTag("b", nil)
			is(t, matches(NewStrainer("b"), tag), true)
			is(t, matches(NewStrainer("c"), tag), false)
			is(t, matches(NewStrainer([]string{"c", "d", "d", "b"}), tag), true)
			is(t, matches(NewStrainer([]*regexp.Regexp{re("c-f"), re("[ab]$")}), tag), true)
		}},
		{"test_one_attribute_rule_must_match_for_each_attribute", func(t *testing.T) {
			tag := NewTag("b", attrs("class", "main", "id", "1"))
			is(t, matches(NewStrainer(nil, Class([]string{"other", "main"}), ID([]any{"20", "a", re("^[0-9]")})), tag), true)
			is(t, matches(NewStrainer(nil, Class(true), ID(true), Attr("data", false)), tag), true)
			is(t, matches(NewStrainer(nil, Class([]string{"other"}), ID([]string{"2"})), tag), false)
			is(t, matches(NewStrainer(nil, Class([]string{"main"}), ID([]string{"2"})), tag), false)
			is(t, matches(NewStrainer(nil, Class([]string{"main"}), ID([]string{"1"}), Attr("data", true)), tag), false)
		}},
		{"test_match_against_multi_valued_attribute", func(t *testing.T) {
			tag := NewTag("b", attrs("class", []string{"main", "big"}))
			is(t, matches(NewStrainer(nil, Class("main")), tag), true)
			is(t, matches(NewStrainer(nil, Class("big")), tag), true)
			is(t, matches(NewStrainer(nil, Class([]string{"main", "big"})), tag), true)
			is(t, matches(NewStrainer(nil, Class([]string{"big", "small"})), tag), true)
			is(t, matches(NewStrainer(nil, Class([]string{"small", "smaller"})), tag), false)
		}},
		{"test_match_against_multi_valued_attribute_as_string", func(t *testing.T) {
			tag := NewTag("b", attrs("class", []string{"main", "big"}))
			is(t, matches(NewStrainer(nil, Class("main big")), tag), true)
			is(t, matches(NewStrainer(nil, Class([]string{"big main"})), tag), false)
		}},
		{"test_match_against_empty_multi_valued_attribute", func(t *testing.T) {
			empty := NewStrainer(nil, Class(""))
			is(t, matches(empty, NewTag("b", attrs("class", []string{}))), true)
			tag := NewTag("b", attrs("class", ""))
			is(t, matches(empty, tag), true)
			is(t, matches(NewStrainer(nil, Class(nil)), tag), false)
			is(t, matches(empty, NewTag("b", attrs("class", "a"))), false)
		}},
		{"test_one_string_rule_must_match", func(t *testing.T) {
			tag := aString(t, "A string")
			is(t, NewStrainer("b", Text("A string")).Match(tag), true)
			is(t, NewStrainer("a", Text("A string")).Match(tag), false)
			is(t, NewStrainer("a", Text("Wrong string")).Match(tag), false)
			is(t, NewStrainer(nil, ID("1"), Text("A string")).Match(tag), true)
			is(t, NewStrainer(nil, ID("2"), Text("A string")).Match(tag), false)
			is(t, NewStrainer(nil, ID("1"), Text("Wrong string")).Match(tag), false)
			is(t, NewStrainer("b", ID("1"), Text("A string")).Match(tag), true)
			is(t, NewStrainer("b", ID("1"), Text([]any{"Wrong string", "Also wrong", re("string")})).Match(tag), true)
		}},
		{"test_allowing_tag_implies_allowing_its_contents", func(t *testing.T) {
			is(t, pageOnly("<a><b>one string<div>another string</div></b></a>", NewStrainer("b")).String(),
				"<b>one string<div>another string</div></b>")
		}},
		{"test_parse_only_combining_tag_and_string", func(t *testing.T) {
			// The original also warns. In Go you can ask ExcludesEverything.
			for i, s := range []*Strainer{
				NewStrainer("b", Text("one string")),
				NewStrainer("div", Text("another string")),
			} {
				t.Run(strconv.Itoa(i), func(t *testing.T) {
					is(t, s.ExcludesEverything(), true)
					is(t, pageOnly("<a><b>one string<div>another string</div></b></a>", s).String(), "")
					is(t, NewStrainer(nil).ExcludesEverything(), false)
				})
			}
		}},
		{"test_documentation_examples", func(t *testing.T) {
			const doc = `<html><head><title>The Dormouse's story</title></head>
<body>
<p class="title"><b>The Dormouse's story</b></p>

<p class="story">Once upon a time there were three little sisters; and their names were
<a href="http://example.com/elsie" class="sister" id="link1">Elsie</a>,
<a href="http://example.com/lacie" class="sister" id="link2">Lacie</a> and
<a href="http://example.com/tillie" class="sister" id="link3">Tillie</a>;
and they lived at the bottom of a well.</p>

<p class="story">...</p>
`
			lacie := `<a class="sister" href="http://example.com/lacie" id="link2">Lacie</a>`
			is(t, pageOnly(doc, NewStrainer("a")).String(),
				`<a class="sister" href="http://example.com/elsie" id="link1">Elsie</a>`+lacie+
					`<a class="sister" href="http://example.com/tillie" id="link3">Tillie</a>`)
			is(t, pageOnly(doc, NewStrainer(nil, ID("link2"))).String(), lacie)
			short := func(s string) bool { return len(s) < 10 }
			is(t, pageOnly(doc, NewStrainer(nil, Text(short))).String(), "\n\n\nElsie,\nLacie and\nTillie\n...\n")
		}},
	})
}
