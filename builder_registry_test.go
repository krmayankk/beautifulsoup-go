package soup

import "testing"

func Test_builder_registry(t *testing.T) {
	// The original also tests parsers of the library lxml here if it is there.
	class(t, "TestBuiltInRegistry", testCases{
		{"test_combination", func(t *testing.T) {
			is(t, Builders.Lookup("strict", "html").Name(), "html.parser")
			is(t, Builders.Lookup("html5lib", "html").Name(), "html5lib")
		}},
		{"test_lookup_by_markup_type", func(t *testing.T) {
			is(t, Builders.Lookup("xml"), nil)
			is(t, Builders.Lookup("html").Name(), "html5lib")
		}},
		{"test_named_library", func(t *testing.T) {
			is(t, Builders.Lookup("html5lib").Name(), "html5lib")
			is(t, Builders.Lookup("html.parser").Name(), "html.parser")
		}},
		{"test_beautifulsoup_constructor_does_lookup", func(t *testing.T) {
			must(ParseWith("", Options{Parser: "html"}))
			must(ParseWith("", Options{Parser: "html fast"}))
			doc, err := ParseWith("", Options{Parser: "no-such-feature"})
			fails(t, doc, err)
		}},
	})

	// register adds a parser with some features to a registry.
	register := func(r *Registry, features ...string) TreeBuilder {
		b := &fakeBuilder{features: features}
		r.Register(b)
		return b
	}
	class(t, "TestRegistry", testCases{
		{"test_register_with_no_features", func(t *testing.T) {
			r := new(Registry)
			b := register(r)
			// A parser without features is not found by any feature, but it is
			// found if nobody asks for one.
			is(t, r.Lookup("foo"), nil)
			is(t, r.Lookup(), b)
		}},
		{"test_register_with_features_makes_lookup_succeed", func(t *testing.T) {
			r := new(Registry)
			b := register(r, "foo", "bar")
			is(t, r.Lookup("foo"), b)
			is(t, r.Lookup("bar"), b)
		}},
		{"test_lookup_fails_when_no_builder_implements_feature", func(t *testing.T) {
			is(t, new(Registry).Lookup("baz"), nil)
		}},
		{"test_lookup_gets_most_recent_registration_when_no_feature_specified", func(t *testing.T) {
			r := new(Registry)
			register(r, "foo")
			b := register(r, "bar")
			is(t, r.Lookup(), b)
		}},
		{"test_lookup_fails_when_no_tree_builders_registered", func(t *testing.T) {
			is(t, new(Registry).Lookup(), nil)
		}},
		{"test_lookup_gets_most_recent_builder_supporting_all_features", func(t *testing.T) {
			r := new(Registry)
			register(r, "foo")
			register(r, "bar")
			early := register(r, "foo", "bar", "baz")
			late := register(r, "foo", "bar", "quux")
			register(r, "bar")
			register(r, "foo")
			is(t, r.Lookup("foo", "bar"), late)
			is(t, r.Lookup("foo", "bar", "baz"), early)
		}},
		{"test_lookup_fails_when_cannot_reconcile_requested_features", func(t *testing.T) {
			r := new(Registry)
			register(r, "foo", "bar")
			register(r, "foo", "baz")
			is(t, r.Lookup("bar", "baz"), nil)
		}},
	})
}
