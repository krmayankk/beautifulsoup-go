package soup

import (
	"iter"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

func Test_tree(t *testing.T) {
	re := regexp.MustCompile

	class(t, "TestFind", testCases{
		{"test_find_tag", func(t *testing.T) {
			is(t, page("<a>1</a><b>2</b><a>3</a><b>4</b>").Find("b").OnlyString().Data, "2")
		}},
		{"test_unicode_text_find", func(t *testing.T) {
			is(t, page("<h1>Räksmörgås</h1>").Find(nil, Text("Räksmörgås")).Data, "Räksmörgås")
		}},
		{"test_unicode_attribute_find", func(t *testing.T) {
			is(t, page(`<h1 id="Räksmörgås">here it is</h1>`).Find(nil, ID("Räksmörgås")).Text(), "here it is")
		}},
		{"test_find_everything", func(t *testing.T) {
			is(t, len(page("<a>foo</a><b>bar</b>").FindAll(nil)), 2)
		}},
		{"test_find_everything_with_name", func(t *testing.T) {
			is(t, len(page("<a>foo</a><b>bar</b><a>baz</a>").FindAll("a")), 2)
		}},
		{"test_find_with_no_arguments", func(t *testing.T) {
			soup := page("<div></div><p></p>")
			is(t, soup.Find(nil).Name, "div")
			is(t, soup.Find("p").FindPreviousSibling(nil).Name, "div")
			is(t, soup.Find("div").FindNextSibling(nil).Name, "p")
		}},
		{"test_find_with_no_arguments_only_finds_tags", func(t *testing.T) {
			soup := page("text<div>text</div>text<p>text</p>")
			is(t, soup.Find(nil).Name, "div")
			is(t, soup.Find("p").FindPreviousSibling(nil).Name, "div")
			is(t, soup.Find("div").FindNextSibling(nil).Name, "p")
		}},
		{"test_find_with_function_can_only_find_tags", func(t *testing.T) {
			soup := page("text<div>text</div>text<p>text</p>")
			is(t, soup.Find(func(n *Node) bool { return n.Name == "p" }).Name, "p")
			is(t, soup.Find(func(n *Node) bool { return n.IsString() }), nil)
		}},
	})

	class(t, "TestFindAll", testCases{
		{"test_find_all_with_no_arguments_only_finds_tags", func(t *testing.T) {
			soup := page("<body>text<div>text</div>text<p>text</p></body>")
			is(t, len(soup.Find("body").FindAll(nil)), 2)
			is(t, len(soup.Find("p").FindPreviousSiblings(nil)), 1)
			is(t, len(soup.Find("div").FindNextSiblings(nil)), 1)
		}},
		{"test_find_all_text_nodes", func(t *testing.T) {
			soup := page("<html>Foo<b>bar</b>\u00bb</html>")
			selects(t, soup.FindAll(nil, Text("bar")), "bar")
			selects(t, soup.FindAll(nil, Text([]string{"Foo", "bar"})), "Foo", "bar")
			selects(t, soup.FindAll(nil, Text(re(".*"))), "Foo", "bar", "\u00bb")
			selects(t, soup.FindAll(nil, Text(true)), "Foo", "bar", "\u00bb")
		}},
		{"test_find_all_limit", func(t *testing.T) {
			soup := page("<a>1</a><a>2</a><a>3</a><a>4</a><a>5</a>")
			selects(t, soup.FindAll("a", Limit(3)), "1", "2", "3")
			selects(t, soup.FindAll("a", Limit(1)), "1")
			selects(t, soup.FindAll("a", Limit(10)), "1", "2", "3", "4", "5")
			selects(t, soup.FindAll("a", Limit(0)), "1", "2", "3", "4", "5")
		}},
		{"test_find_all_with_self_referential_data_structure_does_not_cause_infinite_recursion", func(t *testing.T) {
			// The original also warns. Go has no warnings.
			selfref := make([]any, 1)
			selfref[0] = selfref
			is(t, len(page("<a></a>").FindAll(selfref)), 0)
		}},
		{"test_find_all_resultset", func(t *testing.T) {
			// The original looks for the attribute "source" of a ResultSet. In
			// Go every search returns a plain slice, which has no such thing.
			soup := page("<a></a>")
			a := soup.Find("a")
			for _, c := range []struct{ got, want []*Node }{
				{soup.FindAll("a"), []*Node{a}},
				{soup.FindAll(true), []*Node{a}},
				{soup.FindAll(nil, Text("foo")), nil},
			} {
				same(t, c.got, c.want)
			}
		}},
	})

	class(t, "TestFindAllBasicNamespaces", testCases{
		{"test_find_by_namespaced_name", func(t *testing.T) {
			soup := page(`<mathml:msqrt>4</mathml:msqrt><a svg:fill="red">`)
			is(t, soup.Find("mathml:msqrt").OnlyString().Data, "4")
			is(t, soup.Find(nil, Attr("svg:fill", "red")).Name, "a")
		}},
	})

	byName := page(`<a>First tag.</a>
                                  <b>Second tag.</b>
                                  <c>Third <a>Nested tag.</a> tag.</c>`)
	class(t, "TestFindAllByName", testCases{
		{"test_find_all_by_tag_name", func(t *testing.T) {
			selects(t, byName.FindAll("a"), "First tag.", "Nested tag.")
		}},
		{"test_find_all_by_name_and_text", func(t *testing.T) {
			selects(t, byName.FindAll("a", Text("First tag.")), "First tag.")
			selects(t, byName.FindAll("a", Text(true)), "First tag.", "Nested tag.")
			selects(t, byName.FindAll("a", Text(re("tag"))), "First tag.", "Nested tag.")
		}},
		{"test_find_all_on_non_root_element", func(t *testing.T) {
			selects(t, byName.Find("c").FindAll("a"), "Nested tag.")
		}},
		{"test_calling_element_invokes_find_all", func(t *testing.T) {
			// A Go value cannot be called, so there is only FindAll itself.
			selects(t, byName.FindAll("a"), "First tag.", "Nested tag.")
		}},
		{"test_find_all_by_tag_strainer", func(t *testing.T) {
			selects(t, byName.FindAll(NewStrainer("a")), "First tag.", "Nested tag.")
		}},
		{"test_find_all_by_tag_names", func(t *testing.T) {
			selects(t, byName.FindAll([]string{"a", "b"}), "First tag.", "Second tag.", "Nested tag.")
		}},
		{"test_find_all_by_tag_dict", func(t *testing.T) {
			names := map[string]bool{"a": true, "b": true}
			selects(t, byName.FindAll(func(name string) bool { return names[name] }),
				"First tag.", "Second tag.", "Nested tag.")
		}},
		{"test_find_all_by_tag_re", func(t *testing.T) {
			selects(t, byName.FindAll(re("^[ab]$")), "First tag.", "Second tag.", "Nested tag.")
		}},
		{"test_find_all_with_tags_matching_method", func(t *testing.T) {
			tree := page(`<a id="a">Match 1.</a>
                            <a id="1">Does not match.</a>
                            <b id="b">Match 2.</a>`)
			selects(t, tree.FindAll(func(n *Node) bool { return n.Name == id(n) }), "Match 1.", "Match 2.")
		}},
		{"test_find_with_multi_valued_attribute", func(t *testing.T) {
			soup := page("<div class='a b'>1</div><div class='a c'>2</div><div class='a d'>3</div>")
			is(t, soup.Find("div", Class("a d")).OnlyString().Data, "3")
			is(t, soup.Find("div", Class(re(`a d`))).OnlyString().Data, "3")
			selects(t, soup.FindAll("div", Class([]string{"a b", "a d"})), "1", "3")
		}},
	})

	class(t, "TestFindAllByAttribute", testCases{
		{"test_find_all_by_attribute_name", func(t *testing.T) {
			tree := page(`
                         <a id="first">Matching a.</a>
                         <a id="second">
                          Non-matching <b id="first">Matching b.</b>a.
                         </a>`)
			selects(t, tree.FindAll(nil, ID("first")), "Matching a.", "Matching b.")
		}},
		{"test_find_all_by_utf8_attribute_value", func(t *testing.T) {
			peace := []byte("םולש")
			soup := page(string([]byte(`<a title="םולש"></a>`)))
			a := soup.Find("a")
			same(t, soup.FindAll(nil, Attr("title", peace)), []*Node{a})
			same(t, soup.FindAll(nil, Attr("title", string(peace))), []*Node{a})
			same(t, soup.FindAll(nil, Attr("title", []any{peace, "something else"})), []*Node{a})
		}},
		{"test_find_all_by_attribute_dict", func(t *testing.T) {
			tree := page(`
                         <a name="name1" class="class1">Name match.</a>
                         <a name="name2" class="class2">Class match.</a>
                         <a name="name3" class="class3">Non-match.</a>
                         <name1>A tag called 'name1'.</name1>
                         `)
			selects(t, tree.FindAll("name1"), "A tag called 'name1'.")
			selects(t, tree.FindAll(nil, Attr("name", "name1")), "Name match.")
			selects(t, tree.FindAll(nil, Attr("class", "class2")), "Class match.")
		}},
		{"test_find_all_by_class", func(t *testing.T) {
			tree := page(`
                         <a class="1">Class 1.</a>
                         <a class="2">Class 2.</a>
                         <b class="1">Class 1.</b>
                         <c class="3 4">Class 3 and 4.</c>
                         `)
			// The original has two ways to ask for a class. Go has Class.
			selects(t, tree.FindAll("a", Class("1")), "Class 1.")
			selects(t, tree.FindAll("c", Class("3")), "Class 3 and 4.")
			selects(t, tree.FindAll("c", Class("4")), "Class 3 and 4.")
			selects(t, tree.FindAll(nil, Class("1")), "Class 1.", "Class 1.")
		}},
		{"test_find_by_class_when_multiple_classes_present", func(t *testing.T) {
			tree := page("<gar class='foo bar'>Found it</gar>")
			selects(t, tree.FindAll("gar", Class(re("o"))), "Found it")
			selects(t, tree.FindAll("gar", Class(re("a"))), "Found it")
			selects(t, tree.FindAll("gar", Class(re("o b"))), "Found it")
		}},
		{"test_find_all_with_non_dictionary_for_attrs_finds_by_class", func(t *testing.T) {
			soup := page("<a class='bar'>Found it</a>")
			selects(t, soup.FindAll("a", Class(re("ba"))), "Found it")
			selects(t, soup.FindAll("a", Class(func(s string) bool { return len(s) > 3 })))
			selects(t, soup.FindAll("a", Class(func(s string) bool { return len(s) <= 3 })), "Found it")
		}},
		{"test_find_all_with_string_for_attrs_finds_multiple_classes", func(t *testing.T) {
			soup := page(`<a class="foo bar"></a><a class="foo"></a>`)
			all := soup.FindAll("a")
			same(t, soup.FindAll("a", Class("foo")), all)
			same(t, soup.FindAll("a", Class("bar")), all[:1])
			same(t, soup.FindAll("a", Class("foo bar")), all[:1])
			same(t, soup.FindAll("a", Class("bar foo")), nil)
		}},
		{"test_find_all_by_attribute_soupstrainer", func(t *testing.T) {
			tree := page(`
                         <a id="first">Match.</a>
                         <a id="second">Non-match.</a>`)
			selects(t, tree.FindAll(NewStrainer(nil, Attr("id", "first"))), "Match.")
		}},
		{"test_find_all_with_missing_attribute", func(t *testing.T) {
			tree := page(`<a id="1">ID present.</a>
                            <a>No ID present.</a>
                            <a id="">ID is empty.</a>`)
			selects(t, tree.FindAll("a", ID(nil)), "No ID present.")
		}},
		{"test_find_all_with_defined_attribute", func(t *testing.T) {
			tree := page(`<a id="1">ID present.</a>
                            <a>No ID present.</a>
                            <a id="">ID is empty.</a>`)
			selects(t, tree.FindAll(nil, ID(true)), "ID present.", "ID is empty.")
		}},
		{"test_find_all_with_numeric_attribute", func(t *testing.T) {
			tree := page(`<a id=1>Unquoted attribute.</a>
                            <a id="1">Quoted attribute.</a>`)
			selects(t, tree.FindAll(nil, ID(1)), "Unquoted attribute.", "Quoted attribute.")
			selects(t, tree.FindAll(nil, ID("1")), "Unquoted attribute.", "Quoted attribute.")
		}},
		{"test_find_all_with_list_attribute_values", func(t *testing.T) {
			tree := page(`<a id="1">1</a>
                            <a id="2">2</a>
                            <a id="3">3</a>
                            <a>No ID.</a>`)
			selects(t, tree.FindAll(nil, ID([]string{"1", "3", "4"})), "1", "3")
			selects(t, tree.FindAll(nil, ID([]string{})))
		}},
		{"test_find_all_with_regular_expression_attribute_value", func(t *testing.T) {
			tree := page(`<a id="a">One a.</a>
                            <a id="aa">Two as.</a>
                            <a id="ab">Mixed as and bs.</a>
                            <a id="b">One b.</a>
                            <a>No ID.</a>`)
			selects(t, tree.FindAll(nil, ID(re("^a+$"))), "One a.", "Two as.")
		}},
		{"test_find_by_name_and_containing_string", func(t *testing.T) {
			soup := page("<b>foo</b><b>bar</b><a>foo</a>")
			same(t, soup.FindAll("a", Text("foo")), []*Node{soup.Find("a")})
			same(t, soup.FindAll("a", Text("bar")), nil)
		}},
		{"test_find_by_name_and_containing_string_when_string_is_buried", func(t *testing.T) {
			soup := page("<a>foo</a><a><b><c>foo</c></b></a>")
			is(t, len(soup.FindAll("a")), 2)
			same(t, soup.FindAll("a", Text("foo")), soup.FindAll("a"))
		}},
		{"test_find_by_attribute_and_containing_string", func(t *testing.T) {
			soup := page(`<b id="1">foo</b><a id="2">foo</a>`)
			same(t, soup.FindAll(nil, ID(2), Text("foo")), []*Node{soup.Find("a")})
			same(t, soup.FindAll(nil, ID(1), Text("bar")), nil)
		}},
	})

	class(t, "TestSmooth", testCases{
		{"test_smooth", func(t *testing.T) {
			div := page("<div>a</div>").Find("div")
			span := NewTag("span", nil)
			must(span.Append("1", "2"))
			must(div.Append("b", "c", NewString(CommentNode, "Comment 1"), NewString(CommentNode, "Comment 2"), "d", span))
			is(t, div.Find("span").OnlyString(), nil)
			is(t, div.Len(), 7)

			div.Smooth()
			is(t, div.Len(), 5)
			is(t, div.Contents()[0].Data, "abc")
			// It works on what is deeper down too.
			is(t, div.Find("span").OnlyString().Data, "12")
			// Comments are not joined.
			is(t, div.Contents()[1].Data, "Comment 1")
			is(t, div.Contents()[2].Data, "Comment 2")
		}},
	})

	class(t, "TestIndex", testCases{
		{"test_index", func(t *testing.T) {
			tree := page(`<div>
                            <a>Identical</a>
                            <b>Not identical</b>
                            <a>Identical</a>

                            <c><d>Identical with child</d></c>
                            <b>Also not identical</b>
                            <c><d>Identical with child</d></c>
                            </div>`)
			div := tree.Find("div")
			for i, n := range div.Contents() {
				is(t, div.Index(n), i)
			}
			is(t, tree.Index(NewString(TextNode, "1")), -1)
		}},
	})

	parents := page(`<ul id="empty"></ul>
                                 <ul id="top">
                                  <ul id="middle">
                                   <ul id="bottom">
                                    <b id="start">Start here</b>
                                   </ul>
                                  </ul>`)
	inner := parents.Find("b")
	class(t, "TestParentOperations", testCases{
		{"test_parent", func(t *testing.T) {
			is(t, id(inner.Parent()), "bottom")
			is(t, id(inner.Parent().Parent()), "middle")
			is(t, id(inner.Parent().Parent().Parent()), "top")
		}},
		{"test_parent_of_top_tag_is_soup_object", func(t *testing.T) {
			is(t, parents.Contents()[0].Parent(), parents)
		}},
		{"test_soup_object_has_no_parent", func(t *testing.T) { is(t, parents.Parent(), nil) }},
		{"test_find_parents", func(t *testing.T) {
			selectsIDs(t, inner.FindParents("ul"), "bottom", "middle", "top")
			selectsIDs(t, inner.FindParents("ul", ID("middle")), "middle")
			selectsIDs(t, inner.FindParents(nil, ID("start")))
		}},
		{"test_find_parent", func(t *testing.T) {
			is(t, id(inner.FindParent("ul")), "bottom")
			is(t, id(inner.FindParent("ul", ID("top"))), "top")
			is(t, inner.FindParent(nil, ID("start")), nil)
		}},
		{"test_parent_of_text_element", func(t *testing.T) {
			is(t, parents.Find(nil, Text("Start here")).Parent().Name, "b")
		}},
		{"test_text_element_find_parent", func(t *testing.T) {
			is(t, id(parents.Find(nil, Text("Start here")).FindParent("ul")), "bottom")
		}},
		{"test_parent_generator", func(t *testing.T) {
			same(t, ids(inner.Parents()), []string{"bottom", "middle", "top"})
		}},
		{"test_self_and_parent_generator", func(t *testing.T) {
			same(t, ids(inner.SelfAnd(inner.Parents())), []string{"start", "bottom", "middle", "top"})
		}},
	})

	near := page(`<html id="start"><head id="headtag"></head><body id="bodytag"><b id="1">One</b><b id="2">Two</b><b id="3">Three</b></body></html>`)
	one := near.Find("b")
	text := func(s string) *Node { return near.Find(nil, Text(s)) }
	class(t, "TestNextOperations", testCases{
		{"test_next", func(t *testing.T) {
			is(t, one.NextElement().Data, "One")
			is(t, id(one.NextElement().NextElement()), "2")
		}},
		{"test_next_of_last_item_is_none", func(t *testing.T) { is(t, text("Three").NextElement(), nil) }},
		{"test_next_of_root_is_none", func(t *testing.T) { is(t, near.NextElement(), nil) }},
		{"test_find_all_next", func(t *testing.T) {
			selects(t, one.FindAllNext("b"), "Two", "Three")
			selects(t, one.FindAllNext(nil, ID(3)), "Three")
		}},
		{"test_find_next", func(t *testing.T) {
			is(t, id(one.FindNext("b")), "2")
			is(t, one.FindNext(nil, Text("Three")).Data, "Three")
		}},
		{"test_find_next_for_text_element", func(t *testing.T) {
			is(t, text("One").FindNext("b").OnlyString().Data, "Two")
			selects(t, text("One").FindAllNext("b"), "Two", "Three")
		}},
		{"test_next_generators", func(t *testing.T) {
			start := text("Two")
			successors := slices.Collect(start.NextElements())
			is(t, len(successors), 2)
			is(t, id(successors[0]), "3")
			is(t, successors[1].Data, "Three")
			same(t, slices.Collect(start.SelfAnd(start.NextElements())), append([]*Node{start}, successors...))
		}},
	})
	three := text("Three")
	class(t, "TestPreviousOperations", testCases{
		{"test_previous", func(t *testing.T) {
			is(t, id(three.PreviousElement()), "3")
			is(t, three.PreviousElement().PreviousElement().Data, "Two")
		}},
		{"test_previous_of_first_item_is_none", func(t *testing.T) {
			is(t, near.Find("html").PreviousElement(), nil)
		}},
		{"test_previous_of_root_is_none", func(t *testing.T) { is(t, near.PreviousElement(), nil) }},
		{"test_find_all_previous", func(t *testing.T) {
			selects(t, three.FindAllPrevious("b"), "Three", "Two", "One")
			selects(t, three.FindAllPrevious(nil, ID(1)), "One")
		}},
		{"test_find_previous", func(t *testing.T) {
			is(t, id(three.FindPrevious("b")), "3")
			is(t, three.FindPrevious(nil, Text("One")).Data, "One")
		}},
		{"test_find_previous_for_text_element", func(t *testing.T) {
			is(t, three.FindPrevious("b").OnlyString().Data, "Three")
			selects(t, three.FindAllPrevious("b"), "Three", "Two", "One")
		}},
		{"test_previous_generators", func(t *testing.T) {
			start := near.Find("b", Text("One"))
			selectsIDs(t, slices.Collect(start.PreviousElements()), "bodytag", "headtag", "start")
			selectsIDs(t, slices.Collect(start.SelfAnd(start.PreviousElements())), "1", "bodytag", "headtag", "start")
		}},
	})

	siblings := page(re(`\n\s*`).ReplaceAllString(`<html>
                    <span id="1">
                     <span id="1.1"></span>
                    </span>
                    <span id="2">
                     <span id="2.1"></span>
                    </span>
                    <span id="3">
                     <span id="3.1"></span>
                    </span>
                    <span id="4"></span>
                    </html>`, ""))
	span := func(name string) *Node { return siblings.Find(nil, ID(name)) }
	start, end := span("1"), span("4")
	class(t, "TestNextSibling", testCases{
		{"test_next_sibling_of_root_is_none", func(t *testing.T) { is(t, siblings.NextSibling(), nil) }},
		{"test_next_sibling", func(t *testing.T) {
			is(t, id(start.NextSibling()), "2")
			is(t, id(start.NextSibling().NextSibling()), "3")
			is(t, id(start.NextElement()), "1.1")
		}},
		{"test_next_sibling_may_not_exist", func(t *testing.T) {
			is(t, siblings.Find("html").NextSibling(), nil)
			is(t, span("1.1").NextSibling(), nil)
			is(t, span("4").NextSibling(), nil)
		}},
		{"test_find_next_sibling", func(t *testing.T) { is(t, id(start.FindNextSibling("span")), "2") }},
		{"test_next_siblings", func(t *testing.T) {
			selectsIDs(t, start.FindNextSiblings("span"), "2", "3", "4")
			selectsIDs(t, start.FindNextSiblings(nil, ID("3")), "3")
		}},
		{"test_next_siblings_generators", func(t *testing.T) {
			selectsIDs(t, slices.Collect(start.NextSiblings()), "2", "3", "4")
			selectsIDs(t, slices.Collect(start.SelfAnd(start.NextSiblings())), "1", "2", "3", "4")
		}},
		{"test_next_sibling_for_text_element", func(t *testing.T) {
			start := page("Foo<b>bar</b>baz").Find(nil, Text("Foo"))
			is(t, start.NextSibling().Name, "b")
			is(t, start.NextSibling().NextSibling().Data, "baz")
			selects(t, start.FindNextSiblings("b"), "bar")
			is(t, start.FindNextSibling(nil, Text("baz")).Data, "baz")
			is(t, start.FindNextSibling(nil, Text("nonesuch")), nil)
		}},
	})
	class(t, "TestPreviousSibling", testCases{
		{"test_previous_sibling_of_root_is_none", func(t *testing.T) { is(t, siblings.PreviousSibling(), nil) }},
		{"test_previous_sibling", func(t *testing.T) {
			is(t, id(end.PreviousSibling()), "3")
			is(t, id(end.PreviousSibling().PreviousSibling()), "2")
			is(t, id(end.PreviousElement()), "3.1")
		}},
		{"test_previous_sibling_may_not_exist", func(t *testing.T) {
			is(t, siblings.Find("html").PreviousSibling(), nil)
			is(t, span("1.1").PreviousSibling(), nil)
			is(t, span("1").PreviousSibling(), nil)
		}},
		{"test_find_previous_sibling", func(t *testing.T) { is(t, id(end.FindPreviousSibling("span")), "3") }},
		{"test_previous_siblings", func(t *testing.T) {
			selectsIDs(t, end.FindPreviousSiblings("span"), "3", "2", "1")
			selectsIDs(t, end.FindPreviousSiblings(nil, ID("1")), "1")
		}},
		{"test_previous_siblings_generators", func(t *testing.T) {
			selectsIDs(t, slices.Collect(end.PreviousSiblings()), "3", "2", "1")
			selectsIDs(t, slices.Collect(end.SelfAnd(end.PreviousSiblings())), "4", "3", "2", "1")
		}},
		{"test_previous_sibling_for_text_element", func(t *testing.T) {
			start := page("Foo<b>bar</b>baz").Find(nil, Text("baz"))
			is(t, start.PreviousSibling().Name, "b")
			is(t, start.PreviousSibling().PreviousSibling().Data, "Foo")
			selects(t, start.FindPreviousSiblings("b"), "bar")
			is(t, start.FindPreviousSibling(nil, Text("Foo")).Data, "Foo")
			is(t, start.FindPreviousSibling(nil, Text("nonesuch")), nil)
		}},
	})

	class(t, "TestTreeModification", modificationTests)
}

var modificationTests = testCases{
	{"test_attribute_modification", func(t *testing.T) {
		soup := page(`<a id="1"></a>`)
		a := soup.Find("a")
		a.SetAttr("id", 2)
		is(t, soup.String(), `<a id="2"></a>`)
		a.DelAttr("id")
		is(t, soup.String(), "<a></a>")
		a.SetAttr("id2", "foo")
		is(t, soup.String(), `<a id2="foo"></a>`)
	}},
	{"test_new_tag_creation", func(t *testing.T) {
		soup := page("<body></body>")
		a, ol := soup.NewTag("a", nil), soup.NewTag("ol", nil)
		a.SetAttr("href", "http://foo.com/")
		body := soup.Find("body")
		must(body.Insert(0, a))
		must(body.Insert(1, ol))
		is(t, body.String(), `<body><a href="http://foo.com/"></a><ol></ol></body>`)
	}},
	{"test_append_to_contents_moves_tag", func(t *testing.T) {
		soup := page("<p id=\"1\">Don't leave me <b>here</b>.</p>\n                <p id=\"2\">Don't leave!</p>")
		second, bold := soup.Find(nil, ID("2")), soup.Find("b")
		must(second.Append(bold))
		is(t, bold.Parent(), second)
		is(t, soup.String(), "<p id=\"1\">Don't leave me .</p>\n<p id=\"2\">Don't leave!<b>here</b></p>")
	}},
	{"test_insertion_returns_inserted_things", func(t *testing.T) {
		soup := page("<html></html>")
		head := must(soup.Find("html").Append(soup.NewTag("head", nil)))
		is(t, len(head), 1)
		is(t, head[0].Name, "head")
		title := must(head[0].Insert(0, soup.NewTag("title", nil)))
		is(t, len(title), 1)
		is(t, title[0].Name, "title")
		five := must(title[0].Append("5"))
		selects(t, five, "5")
		selects(t, must(five[0].InsertBefore("3", "4")), "3", "4")
		selects(t, must(five[0].InsertAfter("6", "7")), "6", "7")
		selects(t, must(title[0].Append([]string{"8", "9"})), "8", "9")
		is(t, title[0].Text(), "3456789")
	}},
	{"test_replace_with_returns_thing_that_was_replaced", func(t *testing.T) {
		soup := page("<a></a><b><c></c></b>")
		a := soup.Find("a")
		is(t, must(a.ReplaceWith(soup.Find("c"))), a)
	}},
	{"test_unwrap_returns_thing_that_was_replaced", func(t *testing.T) {
		a := page("<a><b></b><c></c></a>").Find("a")
		is(t, must(a.Unwrap()), a)
	}},
	{"test_replace_with_and_unwrap_give_useful_exception_when_tag_has_no_parent", func(t *testing.T) {
		soup := page("<a><b>Foo</b></a><c>Bar</c>")
		a := soup.Find("a")
		a.Extract()
		is(t, a.Parent(), nil)
		_, err := a.Unwrap()
		is(t, err, ErrNoParent)
		_, err = a.ReplaceWith(soup.Find("c"))
		is(t, err, ErrNoParent)
	}},
	{"test_replace_tag_with_itself", func(t *testing.T) {
		html := "<a><b></b><c>Foo<d></d></c></a><a><e></e></a>"
		soup := page(html)
		c := soup.Find("c")
		is(t, must(c.ReplaceWith(c)), c)
		is(t, soup.String(), html)
	}},
	{"test_replace_tag_with_its_parent_raises_exception", func(t *testing.T) {
		soup := page("<a><b></b></a>")
		got, err := soup.Find("b").ReplaceWith(soup.Find("a"))
		fails(t, got, err)
	}},
	{"test_insert_tag_into_itself_raises_exception", func(t *testing.T) {
		a := page("<a><b></b></a>").Find("a")
		got, err := a.Insert(0, a)
		fails(t, got, err)
	}},
	{"test_insert_multiple_elements", func(t *testing.T) {
		soup := page("<p>And now, a word:</p><p>And we're back.</p>")
		p2, p3 := soup.NewTag("p", nil), soup.NewTag("p", nil)
		p2.SetString("p2")
		p3.SetString("p3")
		same(t, must(soup.Insert(1, p2, p3)), []*Node{p2, p3})
		selects(t, soup.Contents(), "And now, a word:", "p2", "p3", "And we're back.")
	}},
	{"test_insert_beautifulsoup_object_inserts_children", func(t *testing.T) {
		soup := page("<p>And now, a word:</p><p>And we're back.</p>")
		selects(t, must(soup.Insert(1, page("<p>p2</p><p>p3</p>"))), "p2", "p3")
		for n := range soup.Descendants() {
			is(t, n.Type != DocumentNode, true)
		}
		selects(t, soup.Contents(), "And now, a word:", "p2", "p3", "And we're back.")
	}},
	{"test_replace_with_maintains_next_element_throughout", func(t *testing.T) {
		soup := page("<p><a>one</a><b>three</b></p>")
		a := soup.Find("a")
		must(a.Insert(1, "two"))
		for _, n := range a.Contents() {
			must(n.ReplaceWith(""))
		}
		is(t, soup.Find("b").OnlyString().Data, "three")
	}},
	{"test_replace_final_node", func(t *testing.T) {
		soup := page("<b>Argh!</b>")
		must(soup.Find(nil, Text("Argh!")).ReplaceWith("Hooray!"))
		text, b := soup.Find(nil, Text("Hooray!")), soup.Find("b")
		is(t, text.PreviousElement(), b)
		is(t, text.Parent(), b)
		is(t, text.PreviousElement().NextElement(), text)
		is(t, text.NextElement(), nil)
	}},
	{"test_consecutive_text_nodes", func(t *testing.T) {
		soup := page("<a><b>Argh!</b><c></c></a>")
		must(soup.Find("b").Insert(1, "Hooray!"))
		is(t, soup.String(), "<a><b>Argh!Hooray!</b><c></c></a>")
		text := soup.Find(nil, Text("Hooray!"))
		is(t, text.PreviousElement().Data, "Argh!")
		is(t, text.PreviousElement().NextElement(), text)
		is(t, text.PreviousSibling().Data, "Argh!")
		is(t, text.PreviousSibling().NextSibling(), text)
		is(t, text.NextSibling(), nil)
		is(t, text.NextElement(), soup.Find("c"))
	}},
	{"test_insert_string", func(t *testing.T) {
		a := page("<a></a>").Find("a")
		must(a.Insert(0, "bar"))
		must(a.Insert(0, "foo"))
		selects(t, a.Contents(), "foo", "bar")
		is(t, a.Contents()[0].NextElement().Data, "bar")
	}},
	{"test_append", func(t *testing.T) {
		b := page("<b>1</b>").Find("b")
		selects(t, must(b.Append("2")), "2")
		is(t, b.String(), "<b>12</b>")
	}},
	{"test_append_another_beautifulsoup_object", func(t *testing.T) {
		b := page("<b>1</b>").Find("b")
		is(t, len(must(b.Append(page("")))), 0)
		is(t, b.String(), "<b>1</b>")
		more := page("<i>2</i><i>3</i>")
		tags := more.FindAll("i")
		same(t, must(b.Append(more)), tags)
		is(t, b.String(), "<b>1<i>2</i><i>3</i></b>")
	}},
	{"test_insert_tag", func(t *testing.T) {
		soup := page("<a><b>Find</b><c>lady!</c><d></d></a>")
		magic := soup.NewTag("magictag", nil)
		must(magic.Insert(0, "the"))
		must(soup.Find("a").Insert(1, magic))
		is(t, soup.String(), "<a><b>Find</b><magictag>the</magictag><c>lady!</c><d></d></a>")

		b, c := soup.Find("b"), soup.Find("c")
		is(t, b.NextSibling(), magic)
		is(t, magic.PreviousSibling(), b)
		find := b.Find(nil, Text("Find"))
		is(t, find.NextElement(), magic)
		is(t, magic.PreviousElement(), find)
		is(t, magic.NextSibling(), c)
		is(t, c.PreviousSibling(), magic)
		the := magic.Find(nil, Text("the"))
		is(t, the.Parent(), magic)
		is(t, the.NextElement(), c)
		is(t, c.PreviousElement(), the)
	}},
	{"test_insert_into_the_current_location", func(t *testing.T) {
		soup := page("<a>b<c></c>d</a>")
		must(soup.Find("a").Insert(1, soup.Find("c")))
		is(t, soup.String(), "<a>b<c></c>d</a>")
	}},
	{"test_append_child_thats_already_at_the_end", func(t *testing.T) {
		soup := page("<a><b></b></a>")
		must(soup.Find("a").Append(soup.Find("b")))
		is(t, soup.String(), "<a><b></b></a>")
	}},
	{"test_extend_with_a_list_of_elements", func(t *testing.T) {
		soup := page("<a><b><c><d><e><f><g></g></f></e></d></c></b></a>")
		var nodes []*Node
		for _, name := range []string{"g", "f", "e", "d", "c", "b"} {
			nodes = append(nodes, soup.Find(name))
		}
		same(t, must(soup.Find("a").Append(nodes)), nodes)
		is(t, soup.String(), "<a><g></g><f></f><e></e><d></d><c></c><b></b></a>")
	}},
	{"test_extend_with_other_beautifulsoup_objects", func(t *testing.T) {
		soup1, soup2 := page("<y></y>"), page("<z></z>")
		y, z := soup1.Find("y"), soup2.Find("z")
		soup := page("<a><b><c><d><e><f><g></g></f></e></d></c></b></a>")
		same(t, must(soup.Find("a").Append([]*Node{soup1, soup2})), []*Node{y, z})
		is(t, soup.String(), "<a><b><c><d><e><f><g></g></f></e></d></c></b><y></y><z></z></a>")
	}},
	{"test_extend_with_a_list_of_strings", func(t *testing.T) {
		soup := page("<a></a>")
		must(soup.Find("a").Append("b", "c", NewString(TextNode, "d"), "e"))
		is(t, soup.String(), "<a>bcde</a>")
	}},
	{"test_extend_with_another_tags_contents", func(t *testing.T) {
		for i, move := range []func(to, from *Node) ([]*Node, error){
			func(to, from *Node) ([]*Node, error) { return to.Extend(from) },
			func(to, from *Node) ([]*Node, error) { return to.Append(from.Contents()) },
		} {
			t.Run(strconv.Itoa(i), func(t *testing.T) {
				soup := page(`<body><div id="d1"><a>1</a><a>2</a><a>3</a><a>4</a></div><div id="d2"></div></body>`)
				d1, d2 := soup.Find("div", ID("d1")), soup.Find("div", ID("d2"))
				must(move(d2, d1))
				is(t, d1.String(), `<div id="d1"></div>`)
				is(t, d2.String(), `<div id="d2"><a>1</a><a>2</a><a>3</a><a>4</a></div>`)
			})
		}
	}},
	{"test_extend_with_a_single_non_tag_element", func(t *testing.T) {
		// The original also warns. Go has no warnings.
		for i, c := range []struct {
			source func(soup *Node) *Node
			want   string
		}{
			{func(soup *Node) *Node { return soup.Find("a").OnlyString() }, "<a></a><b>1</b>"},
			{func(*Node) *Node { return NewString(TextNode, "abcde") }, "<a>1</a><b>abcde</b>"},
		} {
			t.Run(strconv.Itoa(i), func(t *testing.T) {
				soup := page("<div><a>1</a><b></b></div>")
				must(soup.Find("b").Extend(c.source(soup)))
				is(t, soup.Find("div").InnerHTML(), c.want)
			})
		}
	}},
	{"test_move_tag_to_beginning_of_parent", func(t *testing.T) {
		soup := page("<a><b></b><c></c><d></d></a>")
		must(soup.Find("a").Insert(0, soup.Find("d")))
		is(t, soup.String(), "<a><d></d><b></b><c></c></a>")
	}},
	{"test_insert_works_on_empty_element_tag", func(t *testing.T) {
		br := page("<br/>").Find("br")
		must(br.Insert(1, "Contents"))
		is(t, br.String(), "<br>Contents</br>")
	}},
	{"test_insert_before", func(t *testing.T) {
		soup := page("<a>foo</a><b>bar</b>")
		a, b := soup.Find("a"), soup.Find("b")
		must(b.InsertBefore("BAZ"))
		must(a.InsertBefore("QUUX"))
		is(t, soup.String(), "QUUX<a>foo</a>BAZ<b>bar</b>")
		must(a.InsertBefore(b))
		is(t, soup.String(), "QUUX<b>bar</b><a>foo</a>BAZ")

		got, err := b.InsertBefore(b)
		fails(t, got, err)
		b.Extract()
		got, err = b.InsertBefore("nope")
		fails(t, got, err)

		soup = page("<a>")
		must(soup.Find("a").InsertBefore(soup.NewTag("a", nil)))
	}},
	{"test_insert_multiple_before", func(t *testing.T) {
		soup := page("<a>foo</a><b>bar</b>")
		a, b := soup.Find("a"), soup.Find("b")
		must(b.InsertBefore("BAZ", " ", "QUUX"))
		must(a.InsertBefore("QUUX", " ", "BAZ"))
		is(t, soup.String(), "QUUX BAZ<a>foo</a>BAZ QUUX<b>bar</b>")
		must(a.InsertBefore(b, "FOO"))
		is(t, soup.String(), "QUUX BAZ<b>bar</b>FOO<a>foo</a>BAZ QUUX")
	}},
	{"test_insert_after", func(t *testing.T) {
		soup := page("<a>foo</a><b>bar</b>")
		a, b := soup.Find("a"), soup.Find("b")
		must(b.InsertAfter("BAZ"))
		must(a.InsertAfter("QUUX"))
		is(t, soup.String(), "<a>foo</a>QUUX<b>bar</b>BAZ")
		must(b.InsertAfter(a))
		is(t, soup.String(), "QUUX<b>bar</b><a>foo</a>BAZ")

		got, err := b.InsertAfter(b)
		fails(t, got, err)
		b.Extract()
		got, err = b.InsertAfter("nope")
		fails(t, got, err)

		soup = page("<a>")
		must(soup.Find("a").InsertBefore(soup.NewTag("a", nil)))
	}},
	{"test_insert_multiple_after", func(t *testing.T) {
		soup := page("<a>foo</a><b>bar</b>")
		a, b := soup.Find("a"), soup.Find("b")
		must(b.InsertAfter("BAZ", " ", "QUUX"))
		must(a.InsertAfter("QUUX", " ", "BAZ"))
		is(t, soup.String(), "<a>foo</a>QUUX BAZ<b>bar</b>BAZ QUUX")
		must(b.InsertAfter(a, "FOO "))
		is(t, soup.String(), "QUUX BAZ<b>bar</b><a>foo</a>FOO BAZ QUUX")
	}},
	{"test_insert_after_raises_exception_if_after_has_no_meaning", func(t *testing.T) {
		soup := page("")
		tag := soup.NewTag("a", nil)
		for _, n := range []*Node{NewString(TextNode, ""), soup, tag} {
			_, err := n.InsertAfter(tag)
			is(t, err, ErrNoParent)
		}
	}},
	{"test_insert_before_raises_notimplementederror_if_before_has_no_meaning", func(t *testing.T) {
		soup := page("")
		tag := soup.NewTag("a", nil)
		for _, n := range []*Node{NewString(TextNode, ""), soup, tag} {
			_, err := n.InsertBefore(tag)
			is(t, err, ErrNoParent)
		}
	}},
	{"test_replace_with", func(t *testing.T) {
		soup := page("<p>There's <b>no</b> business like <b>show</b> business</p>")
		bs := soup.FindAll("b")
		no, show := bs[0], bs[1]
		must(show.ReplaceWith(no))
		is(t, soup.String(), "<p>There's  business like <b>no</b> business</p>")
		is(t, show.Parent(), nil)
		is(t, no.Parent(), soup.Find("p"))
		is(t, no.NextElement().Data, "no")
		is(t, no.NextSibling().Data, " business")
	}},
	{"test_replace_with_errors", func(t *testing.T) {
		_, err := NewTag("a", nil).ReplaceWith("won't work")
		is(t, err, ErrNoParent)
		a := page("<a><b></b></a>").Find("a")
		got, err := a.Find("b").ReplaceWith(a)
		fails(t, got, err)
		got, err = a.Find("b").ReplaceWith("string1", a, "string2")
		fails(t, got, err)
		is(t, a.String(), "<a><b></b></a>")
	}},
	{"test_replace_with_multiple", func(t *testing.T) {
		soup := page("<a><b></b><c></c></a>")
		d, e, f := soup.NewTag("d", nil), soup.NewTag("e", nil), soup.NewTag("f", nil)
		d.SetString("Text In D Tag")
		must(soup.Find("c").ReplaceWith(d, e, "Random Text", f))
		is(t, soup.String(), "<a><b></b><d>Text In D Tag</d><e></e>Random Text<f></f></a>")
		is(t, soup.Find("b").NextElement(), d)
		is(t, d.OnlyString().NextElement(), e)
		is(t, e.NextElement().Data, "Random Text")
		is(t, e.NextElement().NextElement(), f)
	}},
	{"test_replace_first_child", func(t *testing.T) {
		soup := page("<a><b></b><c></c></a>")
		must(soup.Find("b").ReplaceWith(soup.Find("c")))
		is(t, soup.String(), "<a><c></c></a>")
	}},
	{"test_replace_last_child", func(t *testing.T) {
		soup := page("<a><b></b><c></c></a>")
		must(soup.Find("c").ReplaceWith(soup.Find("b")))
		is(t, soup.String(), "<a><b></b></a>")
	}},
	{"test_nested_tag_replace_with", func(t *testing.T) {
		soup := page("<a>We<b>reserve<c>the</c><d>right</d></b></a><e>to<f>refuse</f><g>service</g></e>")
		remove, move := soup.Find("b"), soup.Find("f")
		must(remove.ReplaceWith(move))
		is(t, soup.String(), "<a>We<f>refuse</f></a><e>to<g>service</g></e>")

		// The <b> tag is an orphan.
		is(t, remove.Parent(), nil)
		is(t, remove.Find(nil, Text("right")).NextElement(), nil)
		is(t, remove.PreviousElement(), nil)
		is(t, remove.NextSibling(), nil)
		is(t, remove.PreviousSibling(), nil)
		// The <f> tag is in the <a> tag.
		is(t, move.Parent(), soup.Find("a"))
		is(t, move.PreviousElement().Data, "We")
		is(t, move.NextElement().NextElement(), soup.Find("e"))
		is(t, move.NextSibling(), nil)
		// The gap where it was is closed.
		to, g := soup.Find(nil, Text("to")), soup.Find("g")
		is(t, to.NextElement(), g)
		is(t, to.NextSibling(), g)
		is(t, g.PreviousElement(), to)
		is(t, g.PreviousSibling(), to)
	}},
	{"test_unwrap", func(t *testing.T) {
		tree := page(`
            <p>Unneeded <em>formatting</em> is unneeded</p>
            `)
		must(tree.Find("em").Unwrap())
		is(t, tree.Find("em"), nil)
		is(t, tree.Find("p").Text(), "Unneeded formatting is unneeded")
	}},
	{"test_wrap", func(t *testing.T) {
		soup := page("I wish I was bold.")
		is(t, must(soup.OnlyString().Wrap(soup.NewTag("b", nil))).String(), "<b>I wish I was bold.</b>")
		is(t, soup.String(), "<b>I wish I was bold.</b>")
	}},
	{"test_wrap_extracts_tag_from_elsewhere", func(t *testing.T) {
		soup := page("<b></b>I wish I was bold.")
		b := soup.Find("b")
		must(b.NextSibling().Wrap(b))
		is(t, soup.String(), "<b>I wish I was bold.</b>")
	}},
	{"test_wrap_puts_new_contents_at_the_end", func(t *testing.T) {
		soup := page("<b>I like being bold.</b>I wish I was bold.")
		b := soup.Find("b")
		must(b.NextSibling().Wrap(b))
		is(t, b.Len(), 2)
		is(t, soup.String(), "<b>I like being bold.I wish I was bold.</b>")
	}},
	{"test_extract", func(t *testing.T) {
		soup := page(`<html><body>Some content. <div id="nav">Nav crap</div> More content.</body></html>`)
		body := soup.Find("body")
		is(t, body.Len(), 3)
		extracted := soup.Find(nil, ID("nav")).Extract()
		is(t, soup.String(), "<html><body>Some content.  More content.</body></html>")
		is(t, extracted.String(), `<div id="nav">Nav crap</div>`)
		is(t, body.Len(), 2)
		is(t, extracted.Parent(), nil)
		is(t, extracted.PreviousElement(), nil)
		is(t, extracted.NextElement().NextElement(), nil)
		first, second := soup.Find(nil, Text("Some content. ")), soup.Find(nil, Text(" More content."))
		is(t, first.NextElement(), second)
		is(t, first.NextSibling(), second)
		is(t, second.PreviousElement(), first)
		is(t, second.PreviousSibling(), first)
	}},
	{"test_extract_distinguishes_between_identical_strings", func(t *testing.T) {
		soup := page("<a>foo</a><b>bar</b>")
		a, b := soup.Find("a"), soup.Find("b")
		foo1, bar1 := a.OnlyString(), b.OnlyString()
		foo2, bar2 := NewString(TextNode, "foo"), NewString(TextNode, "bar")
		must(a.Append(foo2))
		must(b.Append(bar2))
		foo1.Extract()
		bar2.Extract()
		is(t, a.OnlyString(), foo2)
		is(t, b.OnlyString(), bar1)
	}},
	{"test_extract_multiples_of_same_tag", func(t *testing.T) {
		soup := page(`
<html>
<head>
<script>foo</script>
</head>
<body>
 <script>bar</script>
 <a></a>
</body>
<script>baz</script>
</html>`)
		for range soup.FindAll("script") {
			soup.Find("script").Extract()
		}
		is(t, soup.Find("body").String(), "<body>\n\n<a></a>\n</body>")
	}},
	{"test_extract_works_when_element_is_surrounded_by_identical_strings", func(t *testing.T) {
		soup := page("<html>\n<body>hi</body>\n</html>")
		soup.Find("body").Extract()
		is(t, soup.Find("body"), nil)
		is(t, soup.String(), "<html>\n\n</html>")
	}},
	{"test_clear", func(t *testing.T) {
		soup := page("<p><a>String <em>Italicized</em></a> and another</p>")
		a := soup.Find("a")
		soup.Find("p").Clear()
		is(t, soup.Find("p").Len(), 0)
		is(t, a.Len(), 2)
		em := a.Find("em")
		a.DecomposeContents()
		is(t, a.Len(), 0)
		is(t, em.Len(), 0)
		is(t, em.Decomposed(), true)
	}},
	{"test_extract_during_iteration", func(t *testing.T) {
		for i, c := range []struct {
			method func(*Node) iter.Seq[*Node]
			want   string
		}{
			{(*Node).Descendants, `<div><em>child1</em><p id="start"></p><p>child3</p></div>`},
			{(*Node).NextSiblings, `<div><em>child1</em><p id="start"><a>Second <em>child</em></a></p></div>`},
			// The last <p> stays, because the loop ends with what is in the
			// first. It was taken out of the page together with its <a>.
			{(*Node).NextElements, `<div><em>child1</em><p id="start"></p><p>child3</p></div>`},
			{(*Node).Children, `<div><em>child1</em><p id="start"></p><p>child3</p></div>`},
			{(*Node).PreviousElements, ""},
			{(*Node).PreviousSiblings, `<div><p id="start"><a>Second <em>child</em></a></p><p>child3</p></div>`},
			{(*Node).Parents, ""},
		} {
			t.Run(strconv.Itoa(i), func(t *testing.T) {
				soup := page("<div><em>child1</em><p id='start'><a>Second <em>child</em></a></p><p>child3</p></div>")
				for n := range c.method(soup.Find("p")) {
					n.Extract()
				}
				is(t, soup.String(), c.want)
			})
		}
	}},
	{"test_decompose", func(t *testing.T) {
		soup := page("<p><a>String <em>Italicized</em></a></p><p>Another para</p>")
		ps := soup.FindAll("p")
		p1, p2 := ps[0], ps[1]
		a, text := p1.Find("a"), p1.Find("em").OnlyString()
		for _, n := range []*Node{p1, p2, a, text} {
			is(t, n.Decomposed(), false)
		}
		p1.Decompose()
		for _, n := range []*Node{p1, a, text} {
			is(t, n.Decomposed(), true)
		}
		is(t, p2.Decomposed(), false)
		is(t, p1.String(), "<></>")
	}},
	{"test_decompose_string", func(t *testing.T) {
		div := page("<div><p>String 1</p><p>String 2</p></p>").Find("div")
		text := div.Find("p").OnlyString()
		is(t, text.Decomposed(), false)
		text.Decompose()
		is(t, text.Decomposed(), true)
		is(t, div.String(), "<div><p></p><p>String 2</p></div>")
		is(t, text.String(), "String 1")
	}},
	{"test_string_set", func(t *testing.T) {
		soup := page("<a></a> <b><c></c></b>")
		a, b := soup.Find("a"), soup.Find("b")
		a.SetString("foo")
		selects(t, a.Contents(), "foo")
		b.SetString("bar")
		selects(t, b.Contents(), "bar")
	}},
	{"test_string_set_does_not_affect_original_string", func(t *testing.T) {
		soup := page("<a><b>foo</b><c>bar</c>")
		soup.Find("b").SetStringNode(soup.Find("c").OnlyString())
		is(t, soup.Find("a").String(), "<a><b>bar</b><c>bar</c></a>")
	}},
	{"test_set_string_preserves_class_of_string", func(t *testing.T) {
		a := page("<a></a>").Find("a")
		a.SetStringNode(NewString(CDataNode, "foo"))
		is(t, a.OnlyString().Type, CDataNode)
	}},
}
