package soup

import (
	"slices"
	"testing"
)

func Test_formatter(t *testing.T) {
	named := func(name string) *Formatter {
		f, ok := FormatterByName(name)
		is(t, ok, true)
		return &f
	}
	class(t, "TestFormatter", testCases{
		{"test_default_attributes", func(t *testing.T) {
			var f Formatter
			tag := NewTag("tag", nil)
			is(t, len(f.attributes(tag)), 0)
			tag.SetAttr("b", "1")
			tag.SetAttr("a", "2")
			// They are sorted by name.
			var got []string
			for _, a := range f.attributes(tag) {
				got = append(got, a.Key, a.String())
			}
			same(t, got, []string{"a", "2", "b", "1"})
			is(t, f.indentation(), " ")
		}},
		{"test_sort_attributes", func(t *testing.T) {
			// Formatter.Attributes can leave out attributes and sort them.
			soup := page(`<p cval="1" aval="2" ignore="ignored"></p>`)
			var asked *Node
			got := soup.Format(Formatter{Attributes: func(n *Node) []Attribute {
				asked = n
				list := slices.Collect(n.Attrs.All())
				list = slices.DeleteFunc(list, func(a Attribute) bool { return a.Key == "ignore" })
				slices.Reverse(list)
				return list
			}})
			is(t, asked, soup.Find("p"))
			is(t, got, `<p aval="2" cval="1"></p>`)
		}},
		{"test_empty_attributes_are_booleans", func(t *testing.T) {
			for _, name := range []string{"html", "minimal", "none"} {
				is(t, named(name).ShortEmpty, false)
			}
			is(t, named("html5").ShortEmpty, true)
			for _, html := range []string{"<option selected></option>", `<option selected=""></option>`} {
				option := page(html).Find("option")
				for _, name := range []string{"html", "minimal", "none"} {
					is(t, option.Format(*named(name)), `<option selected=""></option>`)
				}
				is(t, option.Format(Formatter{XML: true}), `<option selected=""></option>`)
				is(t, option.Format(Formatter{ShortEmpty: true}), "<option selected></option>")
				is(t, option.Format(*named("html5")), "<option selected></option>")
			}
		}},
		{"test_indent", func(t *testing.T) {
			type indent struct {
				with any
				want string
			}
			variants(t, []indent{
				{nil, "<a>\n<b>\ntext\n</b>\n</a>\n"},
				{-1, "<a>\n<b>\ntext\n</b>\n</a>\n"},
				{0, "<a>\n<b>\ntext\n</b>\n</a>\n"},
				{"", "<a>\n<b>\ntext\n</b>\n</a>\n"},
				{1, "<a>\n <b>\n  text\n </b>\n</a>\n"},
				{2, "<a>\n  <b>\n    text\n  </b>\n</a>\n"},
				{"\t", "<a>\n\t<b>\n\t\ttext\n\t</b>\n</a>\n"},
				{"abc", "<a>\nabc<b>\nabcabctext\nabc</b>\n</a>\n"},
				// Other types make no sense, so it is as without WithIndent.
				{struct{}{}, "<a>\n <b>\n  text\n </b>\n</a>\n"},
				{[]byte("bytes"), "<a>\n <b>\n  text\n </b>\n</a>\n"},
			}, func(t *testing.T, c indent) {
				soup := page("<a><b>text</b></a>")
				f := Minimal.WithIndent(c.with)
				is(t, soup.Print(PrintOptions{Formatter: &f, Pretty: true}), c.want)
				is(t, soup.Format(f), "<a><b>text</b></a>")
			})
		}},
		{"test_default_indent_value", func(t *testing.T) {
			is(t, new(Formatter).indentation(), " ")
		}},
		{"test_indent_subclasses", func(t *testing.T) {
			type indent struct {
				f    Formatter
				want string
			}
			variants(t, []indent{
				{Formatter{}.WithIndent(1), "<p>\n a\n</p>\n"},
				{Formatter{}.WithIndent(2), "<p>\n  a\n</p>\n"},
				{Formatter{XML: true}.WithIndent(1), "<p>\n a\n</p>\n"},
				{Formatter{XML: true}.WithIndent("\t"), "<p>\n\ta\n</p>\n"},
			}, func(t *testing.T, c indent) {
				is(t, page("<p>a</p>").Find("p").Print(PrintOptions{Formatter: &c.f, Pretty: true}), c.want)
			})
		}},
		{"test_entity_substitution", func(t *testing.T) {
			variants(t, [][3]string{
				// HTML5 leaves most "&" alone.
				{"foo & bar", "foo &amp; bar", "foo & bar"},
				{"foo&", "foo&amp;", "foo&"},
				{"foo&&& bar", "foo&amp;&amp;&amp; bar", "foo&&& bar"},
				{"x=1&y=2", "x=1&amp;y=2", "x=1&y=2"},
				{"&123", "&amp;123", "&123"},
				{"&abc", "&amp;abc", "&abc"},
				{"foo &0 bar", "foo &amp;0 bar", "foo &0 bar"},
				{"foo &lolwat bar", "foo &amp;lolwat bar", "foo &lolwat bar"},
				// But not those that the standard calls ambiguous.
				{"&nosuchentity;", "&amp;nosuchentity;", "&amp;nosuchentity;"},
			}, func(t *testing.T, c [3]string) {
				is(t, named("html").Escape(c[0]), c[1])
				is(t, named("html5").Escape(c[0]), c[2])
				is(t, named("html5-4.12").Escape(c[0]), c[1])
			})
		}},
		{"test_entity_round_trip", func(t *testing.T) {
			p := page("<p>Some division signs: ÷ &divide; &#247; &#xf7;. These are made with: ÷ &amp;divide; &amp;#247;</p>").Find("p")
			is(t, p.OnlyString().Data, "Some division signs: ÷ ÷ ÷ ÷. These are made with: ÷ &divide; &#247;")
			p.SetString(p.OnlyString().Data + " &#xf7;")
			is(t, p.OnlyString().Data, "Some division signs: ÷ ÷ ÷ ÷. These are made with: ÷ &divide; &#247; &#xf7;")
			want := "<p>Some division signs: &divide; &divide; &divide; &divide;. These are made with: &divide; &amp;divide; &amp;#247; &amp;#xf7;</p>"
			is(t, p.Format(Named), want)
			is(t, p.Format(HTML5), want)

			p = page("<p>a & b</p>").Find("p")
			is(t, p.Format(Named), "<p>a &amp; b</p>")
			is(t, p.Format(HTML5), "<p>a & b</p>")
		}},
	})
}
