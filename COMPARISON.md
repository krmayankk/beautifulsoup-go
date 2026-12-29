# Beautiful Soup and the rewrite in Go

`go run ./compare` ran both and wrote this file. Do not change it by hand.

- Original: Beautiful Soup 4.15.0, html5lib 1.2-dev and soupsieve 4.1.6 on Python 3.13.5
- Ours: this project on Go 1.24.4
- Computer: linux/amd64 with 8 processors

## Tests passed

The engine is tested with the cases of html5lib-tests. The original is judged by
html5lib's own test code, with its full etree tree builder. The library is tested
with Beautiful Soup's own tests, which were translated to Go for ours. A test with
several variants counts once for each.

| Tests | Original | Ours |
| --- | --- | --- |
| Engine: tokenizer | 6789 of 6804 | 6804 of 6804 |
| Engine: tree construction | 1558 of 1725 | 1721 of 1725 |
| Beautiful Soup: test_builder.py | 5 passed, 0 skipped | 5 passed, 0 left out |
| Beautiful Soup: test_builder_registry.py | 11 passed, 0 skipped | 11 passed, 0 left out |
| Beautiful Soup: test_css.py | 60 passed, 0 skipped | 60 passed, 0 left out |
| Beautiful Soup: test_dammit.py | 78 passed, 0 skipped | 77 passed, 1 left out |
| Beautiful Soup: test_element.py | 14 passed, 0 skipped | 13 passed, 1 left out |
| Beautiful Soup: test_filter.py | 76 passed, 0 skipped | 73 passed, 3 left out |
| Beautiful Soup: test_formatter.py | 28 passed, 0 skipped | 28 passed, 0 left out |
| Beautiful Soup: test_fuzz.py | 0 passed, 16 skipped | 16 passed, 0 left out |
| Beautiful Soup: test_html5lib.py | 93 passed, 0 skipped | 89 passed, 4 left out |
| Beautiful Soup: test_htmlparser.py | 84 passed, 0 skipped | 79 passed, 5 left out |
| Beautiful Soup: test_lxml.py | 0 passed, 115 skipped | 0 passed, 115 left out |
| Beautiful Soup: test_navigablestring.py | 9 passed, 0 skipped | 7 passed, 2 left out |
| Beautiful Soup: test_pageelement.py | 40 passed, 0 skipped | 36 passed, 4 left out |
| Beautiful Soup: test_soup.py | 82 passed, 1 skipped | 73 passed, 10 left out |
| Beautiful Soup: test_tag.py | 24 passed, 0 skipped | 22 passed, 2 left out |
| Beautiful Soup: test_tree.py | 169 passed, 0 skipped | 142 passed, 27 left out |
| Beautiful Soup: total | 773 passed, 132 skipped | 731 passed, 174 left out |

Why the original skips tests here:

- 16: Prerequisites for fuzz tests are not installed.
- 1: Skipping doctype test for old version of lxml to avoid segfault.
- 1: libxml version doesn't issue REPLACEMENT CHARACTER
- 1: lxml not installed, cannot parse XML document
- 35: lxml seems not to be present, not testing its XML tree builder.
- 78: lxml seems not to be present, not testing its tree builder.

## Engine cases ours fails

### Tokenizer

None.

Cases that the original passes and ours fails: 0. The other way round: 15.

### Tree construction

- `scripted/adoption01.dat`, case 0: needs JavaScript: the script changes the id of an element while the page is read. The original fails it too.
- `scripted/ark.dat`, case 0: needs JavaScript: the script changes the size of an element while the page is read. The original fails it too.
- `scripted/webkit01.dat`, case 0: needs JavaScript: the script adds text with document.write. The original fails it too.
- `scripted/webkit01.dat`, case 1: needs JavaScript: the script adds more scripts with document.write. The original fails it too.

Cases that the original passes and ours fails: 0. The other way round: 163.

## Library tests that fail

With the original:

None.

With ours, and how many of the variants pass:

None.

## Tests left out

These tests of Beautiful Soup were not translated, because they make no sense in Go.

### test_dammit.py

- `TestEncodingDetector::test_deprecated_override_encodings`: Tests a warning about the old keyword argument "override_encodings". Go has no keyword arguments, and this library has no old version to stay compatible with, only DecodeOptions.Known.

### test_element.py

- `TestResultSet::test_getattr_exception`: Tests the message for asking a list of results for an attribute such as "name". In Go that is a slice, and the compiler refuses it.

### test_filter.py

- `TestSoupStrainer::test_constructor_string_deprecated_text_argument`: Tests a warning about the old keyword argument "text" and the old property "text". Go has no keyword arguments, and this library has no old version to stay compatible with.
- `TestSoupStrainer::test_search_deprecated`: Tests a warning about the old name search. This library has no old version to stay compatible with, only the new method Match.
- `TestSoupStrainer::test_search_tag_deprecated`: Tests a warning about the old name search_tag. This library has no old version to stay compatible with, only the new method AllowTag.

### test_html5lib.py

- `TestHTML5LibBuilder::test_custom_attribute_dict_class`: Replaces the class that holds the attributes of a tag by one that ignores what it is given. Go has no classes to replace: Attributes is one fixed type.
- `TestHTML5LibBuilder::test_custom_attribute_value_list_class`: Replaces the class that holds the words of an attribute such as class by one that adds a word. Go has no classes to replace: the words are a plain []string.
- `TestHTML5LibBuilder::test_pickle_and_unpickle_bad_markup`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again.
- `TestHTML5LibBuilder::test_pickle_and_unpickle_identity`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again.

### test_htmlparser.py

- `TestHTMLParserTreeBuilder::test_builder_is_pickled`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again.
- `TestHTMLParserTreeBuilder::test_custom_attribute_dict_class`: Replaces the class that holds the attributes of a tag by one that ignores what it is given. Go has no classes to replace: Attributes is one fixed type.
- `TestHTMLParserTreeBuilder::test_custom_attribute_value_list_class`: Replaces the class that holds the words of an attribute such as class by one that adds a word. Go has no classes to replace: the words are a plain []string.
- `TestHTMLParserTreeBuilder::test_pickle_and_unpickle_bad_markup`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again.
- `TestHTMLParserTreeBuilder::test_pickle_and_unpickle_identity`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again.

### test_lxml.py

- `TestLXMLTreeBuilder::test_ampersand_in_attribute_value_gets_escaped`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_angle_brackets_in_attribute_values_are_escaped`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_apos_entity`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_attribute_multi_valued`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_attribute_not_multi_valued`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_attribute_values_with_double_nested_quotes_get_quoted`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_attribute_values_with_nested_quotes_are_left_alone`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_basic_namespaces`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_beautifulstonesoup_is_xml_parser`: Tests a warning about the old class BeautifulStoneSoup, and that it uses the XML parser of lxml. This library has no old version to stay compatible with and reads only HTML.
- `TestLXMLTreeBuilder::test_br_is_always_empty_element_tag`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_can_parse_unicode_document`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_closing_tag_with_no_opening_tag`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_comment`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_correctly_nested_tables`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_custom_attribute_dict_class`: Replaces the class that holds the attributes of a tag by one that ignores what it is given. Go has no classes to replace: Attributes is one fixed type. It also needs lxml.
- `TestLXMLTreeBuilder::test_custom_attribute_value_list_class`: Replaces the class that holds the words of an attribute such as class by one that adds a word. Go has no classes to replace: the words are a plain []string. It also needs lxml.
- `TestLXMLTreeBuilder::test_deepcopy`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_deeply_nested_multivalued_attribute`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_detect_xml_parsed_as_html`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_doctype_filtered`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_double_head`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_empty_doctype`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_empty_element_tags`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_entities_converted_on_the_way_out`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_entities_in_attributes_converted_to_unicode`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_entities_in_foreign_document_encoding`: Has no content in the original, because lxml cannot do this. The two parsers here can, and are tested.
- `TestLXMLTreeBuilder::test_entities_in_strings_converted_during_parsing`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_entities_in_text_converted_to_unicode`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_escaped_ampersand_in_attribute_value_is_left_alone`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_head_tag_between_head_and_body`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_html5_style_meta_tag_reflects_current_encoding`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_invalid_doctype`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_invalid_html_entity`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_meta_tag_reflects_current_encoding`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_mixed_case_doctype`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_multipart_strings`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_multiple_copies_of_a_tag`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_multivalued_attribute_on_html`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_multivalued_attribute_value_becomes_list`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_multivalued_attribute_with_whitespace`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_namespaced_html`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_namespaced_public_doctype`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_namespaced_system_doctype`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_nested_block_level_elements`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_nested_formatting_elements`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_nested_inline_elements`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_non_breaking_spaces_converted_on_the_way_in`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_normal_doctypes`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_not_really_a_namespace`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_out_of_range_entity`: Tests that lxml drops or replaces references to numbers that are no character. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. test_htmlparser and test_html5lib test it for the two parsers here.
- `TestLXMLTreeBuilder::test_p_tag_is_never_empty_element`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_pickle_and_unpickle_bad_markup`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again. It also needs lxml.
- `TestLXMLTreeBuilder::test_pickle_and_unpickle_identity`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again. It also needs lxml.
- `TestLXMLTreeBuilder::test_preserved_whitespace_in_pre_and_textarea`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_processing_instruction`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_public_doctype_with_url`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_python_specific_encodings_not_used_in_charset`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_quot_entity_converted_to_quotation_mark`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_real_hebrew_document`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_real_iso_8859_document`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_real_shift_jis_document`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_real_xhtml_document`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_self_closing_tags_of_both_types`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_single_quote_attribute_values_become_double_quotes`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_smart_quotes_converted_on_the_way_in`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_soupstrainer`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_special_string_containers`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_strings_resembling_character_entity_references`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_surrogate_in_character_reference`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_system_doctype`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_tag_with_no_attributes_can_have_attributes_added`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_tracking_line_numbers`: Tests that lxml cannot tell the line of a tag. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The two parsers here can tell it, and are tested.
- `TestLXMLTreeBuilder::test_unclosed_tags_get_closed`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLTreeBuilder::test_worst_case`: Tests how lxml reads HTML. lxml is a wrapper around libxml2, which is written in C. Go's standard library has no such parser for HTML, and this library has none. The same test is there for the two parsers that it has, see test_htmlparser and test_html5lib.
- `TestLXMLXMLTreeBuilder::test_attribute_multi_valued`: Tests the XML parser of lxml. This library reads only HTML. The same test for HTML is there.
- `TestLXMLXMLTreeBuilder::test_attribute_not_multi_valued`: Tests the XML parser of lxml. This library reads only HTML. The same test for HTML is there.
- `TestLXMLXMLTreeBuilder::test_can_parse_unicode_document`: Tests the XML parser of lxml. This library reads only HTML. The same test for HTML is there.
- `TestLXMLXMLTreeBuilder::test_can_parse_unicode_document_begining_with_bom`: Tests the XML parser of lxml. This library reads only HTML. It is about a byte order mark in front of an XML declaration.
- `TestLXMLXMLTreeBuilder::test_closing_namespaced_tag`: Tests the XML parser of lxml. This library reads only HTML. It is about the end tags of prefixed tags in XML, such as </dc:date>.
- `TestLXMLXMLTreeBuilder::test_copy_tag_preserves_namespace`: Tests the XML parser of lxml. This library reads only HTML. It is about copying a tag whose prefix was split off by an XML parser. HTML does not split such names.
- `TestLXMLXMLTreeBuilder::test_custom_attribute_dict_class`: Tests the XML parser of lxml. This library reads only HTML. It also replaces the class for attributes, and Go has no classes to replace.
- `TestLXMLXMLTreeBuilder::test_custom_attribute_value_list_class`: Tests the XML parser of lxml. This library reads only HTML. It also replaces the class for lists of words, and Go has no classes to replace.
- `TestLXMLXMLTreeBuilder::test_docstring_generated`: Tests the XML parser of lxml. This library reads only HTML. It is about the XML declaration that lxml's documents start with. Printing one is tested by test_decode_xml_declaration in test_soup.
- `TestLXMLXMLTreeBuilder::test_docstring_includes_correct_encoding`: Tests the XML parser of lxml. This library reads only HTML. It is about the encoding in the XML declaration, which test_decode_xml_declaration in test_soup tests too.
- `TestLXMLXMLTreeBuilder::test_doctype_filtered`: Tests the XML parser of lxml. This library reads only HTML. The same test for HTML is there.
- `TestLXMLXMLTreeBuilder::test_find_by_prefixed_name`: Tests the XML parser of lxml. This library reads only HTML. It is about finding ns1:tag by the name tag too. HTML does not split such names.
- `TestLXMLXMLTreeBuilder::test_formatter_processes_script_tag_for_xml_documents`: Tests the XML parser of lxml. This library reads only HTML. It is about <script> in XML, where it is a tag like any other.
- `TestLXMLXMLTreeBuilder::test_huge_tree`: Tests the XML parser of lxml. This library reads only HTML. It is about the option huge_tree, which turns off a limit of libxml2. The parsers here have no such limit.
- `TestLXMLXMLTreeBuilder::test_invalid_doctype`: Tests the XML parser of lxml. This library reads only HTML. The same test for HTML is there.
- `TestLXMLXMLTreeBuilder::test_large_xml_document`: Tests the XML parser of lxml. This library reads only HTML. It is about a long text in XML. TestDeepPage tests a big page of HTML.
- `TestLXMLXMLTreeBuilder::test_namespace_indexing`: Tests the XML parser of lxml. This library reads only HTML. It is about the list of namespaces that lxml found in a page.
- `TestLXMLXMLTreeBuilder::test_namespace_interaction_with_select_and_find`: Tests the XML parser of lxml. This library reads only HTML. It is about CSS selectors with the prefixes that an XML page declares.
- `TestLXMLXMLTreeBuilder::test_namespaced_attributes`: Tests the XML parser of lxml. This library reads only HTML. It is about attributes in a namespace that the page declares, which exists only in XML.
- `TestLXMLXMLTreeBuilder::test_namespaced_attributes_xml_namespace`: Tests the XML parser of lxml. This library reads only HTML. It is about xml:lang, which is in a namespace on every tag only in XML.
- `TestLXMLXMLTreeBuilder::test_namespaces_are_preserved`: Tests the XML parser of lxml. This library reads only HTML. It is about the declarations of prefixes in XML. test_basic_namespaces tests that HTML keeps them as attributes.
- `TestLXMLXMLTreeBuilder::test_nested_namespaces`: Tests the XML parser of lxml. This library reads only HTML. It is about xmlns, which changes the namespace of a tag only in XML.
- `TestLXMLXMLTreeBuilder::test_pickle_and_unpickle_identity`: Tests the XML parser of lxml. This library reads only HTML. It is also about pickle, a way of Python to store any object in a file, and Go has nothing like it.
- `TestLXMLXMLTreeBuilder::test_pickle_restores_builder`: Tests the XML parser of lxml. This library reads only HTML. It is also about pickle, a way of Python to store any object in a file, and Go has nothing like it.
- `TestLXMLXMLTreeBuilder::test_popping_namespaced_tag`: Tests the XML parser of lxml. This library reads only HTML. It is about the end tags of prefixed tags in XML, such as </dc:date>.
- `TestLXMLXMLTreeBuilder::test_processing_instruction`: Tests the XML parser of lxml. This library reads only HTML. It is about an instruction behind an XML declaration. The same test for HTML is there.
- `TestLXMLXMLTreeBuilder::test_python_specific_encodings_not_used_in_xml_declaration`: Tests the XML parser of lxml. This library reads only HTML. That the declaration does not name such encodings is tested by test_decode_xml_declaration_with_missing_or_python_internal_eventual_encoding in test_soup.
- `TestLXMLXMLTreeBuilder::test_real_xhtml_document`: Tests the XML parser of lxml. This library reads only HTML. It wants XHTML back exactly as it was, which only an XML parser does. The same test for HTML is there.
- `TestLXMLXMLTreeBuilder::test_tags_are_empty_element_if_and_only_if_they_are_empty`: Tests the XML parser of lxml. This library reads only HTML. It wants <p/> for an empty <p>. That is so only in XML, and in HTML it has to be <p></p>.
- `TestLXMLXMLTreeBuilder::test_worst_case`: Tests the XML parser of lxml. This library reads only HTML. The same test for HTML is there.
- `TestLXMLXMLTreeBuilder::test_xml_declaration`: Tests the XML parser of lxml. This library reads only HTML. It is about keeping the XML declaration of a page. HTML has none, and a browser reads it as a comment.

### test_navigablestring.py

- `TestNavigableString::test_string_detects_attribute_access_attempt`: Tests the message for using a string like a dictionary, as in string["attr"], and that string[2] is a character. In Go a Node cannot be indexed at all.
- `TestNavigableString::test_string_has_immutable_name_property`: Tests that setting the name of a string raises an exception. In Go strings and tags are the same type with a plain field Name, and setting a field cannot fail.

### test_pageelement.py

- `TestEncoding::test_deprecated_renderContents`: Tests a warning about the old name renderContents. This library has no old version to stay compatible with, only PrintOptions.Inner.
- `TestEquality::test_hash`: Tests that tags that look the same have the same hash, as Python needs it for its dictionaries. In Go a type cannot choose its hash. A map of nodes tells apart different nodes that look the same.
- `TestPersistence::test_pickle_and_unpickle_identity`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again.
- `TestPersistence::test_unicode_pickle`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again.

### test_soup.py

- `TestConstructor::test_invalid_markup_type`: Gives the constructor a number or a function instead of a page and wants an exception. In Go the compiler refuses that.
- `TestConstructor::test_replacement_classes`: Replaces the classes for tags, texts and comments by subclasses. Go has no classes to replace: all nodes have the type Node. Options.StringTypes gives texts a type of their own and is tested.
- `TestNewTag::test_xml_tag_inherits_self_closing_rules_from_builder`: Needs the XML parser of lxml, and the original skips it without lxml. This library reads only HTML. The same test for HTML is there.
- `TestPickle::test_normal_pickle`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again.
- `TestPickle::test_pickle_with_no_builder`: Tests pickle, a way of Python to store any object in a file. Go has nothing like it. A page is stored by printing it and reading that again.
- `TestWarnings::test_fromEncoding_renamed_to_from_encoding`: Tests a warning about the old keyword argument "fromEncoding". Go has no keyword arguments, and this library has no old version to stay compatible with.
- `TestWarnings::test_parseOnlyThese_renamed_to_parse_only`: Tests a warning about the old keyword argument "parseOnlyThese". Go has no keyword arguments, and this library has no old version to stay compatible with.
- `TestWarnings::test_unrecognized_keyword_argument`: Uses a keyword argument that does not exist and wants an exception. In Go an unknown field of Options does not compile.

### test_tag.py

- `TestTag::test_deprecated_member_access`: Tests a warning about the old way to write soup.bTag. Go cannot look up a field by a name that is only known when the program runs.
- `TestTag::test_member_access_invokes_find`: Tests that soup.b means soup.find("b"). Go cannot look up a field by a name that is only known when the program runs. Find does the same.

### test_tree.py

- `TestDeprecatedArguments::test_find_type_method_string`: Tests a warning about the old keyword argument "text". Go has no keyword arguments, and this library has no old version to stay compatible with.
- `TestFindAll::test_calling_a_tag_is_calling_findall`: Calls a tag like a function, as in soup("a"). In Go only functions can be called. FindAll does the same and is tested.
- `TestWarnings::test_suspicious_syntax_warning`: Warns if "class_" is misspelled as the keyword "_class". Go has no keyword arguments: there is the option Class, and a misspelled one does not compile.

## Answers

Both got the same questions, those in [compare/cases.json](compare/cases.json), about the same pages. An answer
is a list of tags and texts, printed as HTML, or that a selector is refused. Two
answers are the same if every character is.

Answers compared: 400. Same: 388. Different: 12.

| page | questions | original finds something | same answer |
| --- | --- | --- | --- |
| research/news-ycombinator-com.html | 68 | 64 | 68 |
| research/en-wikipedia-org-wiki-web-scraping.html | 70 | 63 | 70 |
| compare/pages/recipe.html | 52 | 49 | 52 |
| compare/pages/shop.html | 52 | 49 | 52 |
| compare/pages/blog.html | 54 | 53 | 48 |
| compare/pages/modern.html | 48 | 46 | 42 |
| compare/pages/nested.html | 44 | 43 | 44 |
| compare/pages/cutoff.html | 12 | 8 | 12 |

## Differences in answers

The two answers are cut to the place where they start to differ.

| id | question | original | ours | why |
| --- | --- | --- | --- | --- |
| blog-find-21 | blog.html, html.parser: `find_all(string={"re": "^\\D*\\d+ and"})` | 1 found, number 1: `١٢٣ and 123, naïve café, straße ſ\n` | 0 found | Regular expressions are Go's own. In Go \d only means 0 to 9, in Python also the digits of other scripts, such as the Arabic ones on this page. In Go \p{Nd} means all of them. |
| blog-find-22 | blog.html, html5lib: `find_all(string={"re": "^\\D*\\d+ and"})` | 1 found, number 1: `١٢٣ and 123, naïve café, straße ſ\n\n` | 0 found | Regular expressions are Go's own. In Go \d only means 0 to 9, in Python also the digits of other scripts, such as the Arabic ones on this page. In Go \p{Nd} means all of them. |
| blog-find-23 | blog.html, html.parser: `find_all(string={"re": "\\bcaf\\w\\b"})` | 1 found, number 1: `١٢٣ and 123, naïve café, straße ſ\n` | 0 found | Regular expressions are Go's own. In Go \w and \b only know the letters a to z without accents, in Python the é of café is a letter too. In Go \p{L} means any letter. |
| blog-find-24 | blog.html, html5lib: `find_all(string={"re": "\\bcaf\\w\\b"})` | 1 found, number 1: `١٢٣ and 123, naïve café, straße ſ\n\n` | 0 found | Regular expressions are Go's own. In Go \w and \b only know the letters a to z without accents, in Python the é of café is a letter too. In Go \p{L} means any letter. |
| blog-find-25 | blog.html, html.parser: `find_all(string={"re": "and (?!123)"})` | 1 found, number 1: `and on.\n` | error: <code>error parsing regexp: invalid or unsupported Perl syntax: &#96;(?!&#96;</code> | Regular expressions are Go's own. They have no (?!...), because Go promises that a search never takes extremely long. So Go refuses this one, before the page is searched. |
| blog-find-26 | blog.html, html5lib: `find_all(string={"re": "and (?!123)"})` | 1 found, number 1: `and on` | error: <code>error parsing regexp: invalid or unsupported Perl syntax: &#96;(?!&#96;</code> | Regular expressions are Go's own. They have no (?!...), because Go promises that a search never takes extremely long. So Go refuses this one, before the page is searched. |
| modern-select-2 | modern.html, html5lib: `select(selector="template p, template")` | 2 found, number 2: `<template id="row">cell</template>` | 2 found, number 2: `<template id="row"><tr class="row"><td class="cell">cell</td></tr></template>` | html5lib is older than the tag template and treats it like an unknown one, so it drops the tr and td in it. Ours keeps them, as browsers and the HTML standard do. |
| modern-select-16 | modern.html, html5lib: `select(selector="option:last-child, select > hr")` | 1 found, number 1: `<option class="last">three</option>` | 2 found, number 1: `<hr/>` | html5lib drops an hr inside of select. The HTML standard has allowed it there since 2023, as a line between options, so ours keeps it. |
| modern-find-2 | modern.html, html5lib: `find_all(name="template")` | 2 found, number 2: `<template id="row">cell</template>` | 2 found, number 2: `<template id="row"><tr class="row"><td class="cell">cell</td></tr></template>` | html5lib is older than the tag template and treats it like an unknown one, so it drops the tr and td in it. Ours keeps them, as browsers and the HTML standard do. |
| modern-find-12 | modern.html, html5lib: `find(name="ruby")` | 1 found, number 1: `<ruby>base<rb>b<rtc>c<rt>t</rt></rtc></rb></ruby>` | 1 found, number 1: `<ruby>base<rb>b</rb><rtc>c<rt>t</rt></rtc></ruby>` | html5lib does not know the tag rtc and puts it into the rb before it. In the HTML standard the start of rtc closes the rb, and ours does that. |
| modern-find-14 | modern.html, html5lib: `find_parents(at="title", name=true, limit=2)` | 2 found, number 1: `<head><title>Widgets</title></head>` | 2 found, number 1: `<head><title>Widgets</title><template id="in-head"><p class="card">hidden</p></template></head>` | html5lib does not know the tag template and lets it end the head, so it moves to the body. In the HTML standard a template can be in the head, and ours leaves it there. |
| modern-find-16 | modern.html, html5lib: `find_all(name="td")` | 0 found | 1 found, number 1: `<td class="cell">cell</td>` | html5lib is older than the tag template and treats it like an unknown one, so it drops the tr and td in it. Ours keeps them, as browsers and the HTML standard do. |

## Speed

Both do the same work on the same page, one after the other and with nothing else
running. Each number is the median of at least 3 times and 100 ms, inside a program
that is already running. So the start of Python and Go is not in it.

| page | original | ours | how many times faster ours is | work |
| --- | --- | --- | --- | --- |
| en-wikipedia-org-wiki-web-scraping.html | 113 ms | 4.85 ms | 23.2 | read with html5lib |
| en-wikipedia-org-wiki-web-scraping.html | 66.3 ms | 4.28 ms | 15.5 | read with html.parser |
| en-wikipedia-org-wiki-web-scraping.html | 4.36 ms | 0.172 ms | 25.3 | select `li:has(> a.external) a[href^=http]` |
| en-wikipedia-org-wiki-web-scraping.html | 20.4 ms | 2.35 ms | 8.7 | print |
| news-ycombinator-com.html | 34.5 ms | 1.06 ms | 32.6 | read with html5lib |
| news-ycombinator-com.html | 16.5 ms | 0.956 ms | 17.2 | read with html.parser |
| news-ycombinator-com.html | 1.13 ms | 0.0524 ms | 21.5 | select `tr.athing .titleline > a` |
| news-ycombinator-com.html | 5.48 ms | 0.334 ms | 16.4 | print |
| shop.html | 2.50 ms | 0.0534 ms | 46.8 | read with html5lib |
| shop.html | 0.837 ms | 0.0491 ms | 17.0 | read with html.parser |
| shop.html | 0.0694 ms | 0.00392 ms | 17.7 | select `table td.price` |
| shop.html | 0.311 ms | 0.0169 ms | 18.4 | print |
| blog.html | 2.10 ms | 0.0514 ms | 40.9 | read with html5lib |
| blog.html | 0.966 ms | 0.0435 ms | 22.2 | read with html.parser |
| blog.html | 0.0955 ms | 0.00543 ms | 17.6 | select `article.post > h2 a[href]` |
| blog.html | 0.310 ms | 0.0138 ms | 22.5 | print |
