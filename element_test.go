package soup

import (
	"slices"
	"testing"
)

func Test_element(t *testing.T) {
	class(t, "TestNamedspacedAttribute", testCases{
		{"test_name_may_be_none_or_missing", func(t *testing.T) {
			// None, an empty name and a missing name are all the same in Go.
			is(t, AttrName{Prefix: "xmlns"}.String(), "xmlns")
			is(t, AttrName{"xmlns", "", ""}.String(), "xmlns")
		}},
		{"test_namespace_may_be_none_or_missing", func(t *testing.T) {
			is(t, AttrName{Local: "tag"}.String(), "tag")
			is(t, AttrName{"", "tag", ""}.String(), "tag")
		}},
		{"test_attribute_is_equivalent_to_colon_separated_string", func(t *testing.T) {
			is(t, AttrName{Prefix: "a", Local: "b"}.String(), "a:b")
		}},
		{"test_attributes_are_equivalent_if_prefix_and_name_identical", func(t *testing.T) {
			// Attributes are looked up by the text of their name. So names with
			// the same text are the same attribute.
			var as Attributes
			as.SetName(AttrName{"a", "b", "c"}, "1")
			as.SetName(AttrName{"a", "b", "c"}, "2")
			is(t, as.Len(), 1)
			as.SetName(AttrName{"a", "b", ""}, "3")
			is(t, as.Len(), 1)
			is(t, as.Get("a:b").String(), "3")
			as.SetName(AttrName{"a", "z", "c"}, "4")
			is(t, as.Len(), 2)
			as.SetName(AttrName{"z", "b", "c"}, "5")
			is(t, as.Len(), 3)
		}},
	})
	class(t, "TestAttributeValueWithCharsetSubstitution", testCases{
		{"test_charset_meta_attribute_value", func(t *testing.T) {
			v := page(`<meta charset="euc-jp">`).Find("meta").Attrs.Get("charset")
			is(t, v.String(), "euc-jp")
			value := v.Value.(encodingValue)
			is(t, value.substitute("utf8"), "utf8")
			is(t, value.substitute("ascii"), "ascii")
			is(t, value.substitute("palmos"), "")
		}},
		{"test_content_meta_attribute_value", func(t *testing.T) {
			v := page(`<meta http-equiv="Content-Type" content="text/html; charset=euc-jp">`).Find("meta").Attrs.Get("content")
			is(t, v.String(), "text/html; charset=euc-jp")
			value := v.Value.(encodingValue)
			is(t, value.substitute("utf8"), "text/html; charset=utf8")
			is(t, value.substitute("ascii"), "text/html; charset=ascii")
			is(t, value.substitute("palmos"), "text/html")
		}},
	})
	class(t, "TestAttributeDicts", testCases{
		{"test_xml_attribute_value_handling", func(t *testing.T) {
			d := Attributes{rules: xmlValues}
			for _, c := range []struct{ set, want any }{
				{100, "100"}, {100.123, "100.123"}, {false, false}, {true, true}, {nil, ""},
			} {
				d.Set("v", c.set)
				is(t, d.Get("v").Value, c.want)
			}
		}},
		{"test_html_attribute_value_handling", func(t *testing.T) {
			d := Attributes{rules: htmlValues}
			d.Set("v", 100)
			is(t, d.Get("v").Value, any("100"))
			d.Set("v", 100.123)
			is(t, d.Get("v").Value, any("100.123"))
			d.Set("v", false)
			is(t, d.Get("v"), nil)
			d.Set("v", nil)
			is(t, d.Get("v"), nil)
			d.Set("v", true)
			is(t, d.Get("v").Value, any("v"))

			d.SetName(AttrName{"prefix", "name", "namespace"}, true)
			is(t, d.Get("prefix:name").Value, any("name"))
		}},
	})
	// The results of a search are a plain slice in Go. These tests show that it
	// can do what they ask for.
	nodes := func(names ...string) []*Node {
		var list []*Node
		for _, name := range names {
			list = append(list, NewTag(name, nil))
		}
		return list
	}
	abc := page("<a></a><b></b><c></c>")
	a, b, c := abc.Find("a"), abc.Find("b"), abc.Find("c")
	class(t, "TestResultSet", testCases{
		{"test_len", func(t *testing.T) { is(t, len(abc.FindAll(nil)), 3) }},
		{"test_getitem", func(t *testing.T) { is(t, abc.FindAll(nil)[1], b) }},
		{"test_equality", func(t *testing.T) {
			rs := abc.FindAll(nil)
			is(t, slices.Equal(rs, []*Node{a, b, c}), true)
			is(t, slices.Equal(rs, abc.FindAll(nil, Limit(2))), false)
			// It does not matter how they were found.
			is(t, slices.Equal(rs, abc.FindAll(ElementFilter{})), true)
		}},
		{"test_mutability", func(t *testing.T) {
			rs := abc.FindAll(nil)
			d := NewTag("d", nil)
			rs[1] = d
			same(t, rs, []*Node{a, d, c})
			same(t, abc.FindAll(nil), []*Node{a, b, c})
		}},
		{"test_add_resultsets_together", func(t *testing.T) {
			more := nodes("d", "e", "f")
			same(t, append(abc.FindAll(nil), more...), []*Node{a, b, c, more[0], more[1], more[2]})
		}},
	})
}
