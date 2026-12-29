package soup

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func Test_dammit(t *testing.T) {
	const swedish = "Räksmörgås"
	class(t, "TestUnicodeDammit", testCases{
		{"test_unicode_input", func(t *testing.T) {
			// DecodePage takes only bytes. A text is given to ParseWith, which
			// leaves it as it is.
			soup := page("I'm already Unicode! ☃")
			is(t, soup.Text(), "I'm already Unicode! ☃")
			is(t, soup.Info().Encoding, "")
		}},
		{"test_empty_input", func(t *testing.T) {
			soup := page("")
			is(t, soup.String(), "")
			is(t, soup.Info().Encoding, "")
			d := DecodePage([]byte{}, DecodeOptions{})
			is(t, d.Text, "")
			is(t, d.Encoding, "utf-8")
		}},
		{"test_smart_quotes_to", func(t *testing.T) {
			type quotes struct {
				as   SmartQuotes
				want string
			}
			variants(t, []quotes{
				{QuotesAsText, "\u2018\u2019\u201c\u201d"},
				{QuotesAsXML, "&#x2018;&#x2019;&#x201C;&#x201D;"},
				{QuotesAsHTML, "&lsquo;&rsquo;&ldquo;&rdquo;"},
				{QuotesAsASCII, `''""`},
			}, func(t *testing.T, c quotes) {
				d := DecodePage([]byte("<foo>\x91\x92\x93\x94</foo>"), DecodeOptions{Known: []string{"windows-1252"}, SmartQuotes: c.as})
				is(t, d.Text, "<foo>"+c.want+"</foo>")
			})
		}},
		{"test_detect_utf8", func(t *testing.T) {
			d := DecodePage([]byte("Sacr\xc3\xa9 bleu! \xe2\x98\x83"), DecodeOptions{})
			is(t, d.Encoding, "utf-8")
			is(t, d.Text, "Sacr\u00e9 bleu! \u2603")
		}},
		{"test_convert_hebrew", func(t *testing.T) {
			d := DecodePage([]byte("\xed\xe5\xec\xf9"), DecodeOptions{Known: []string{"iso-8859-8"}})
			is(t, d.Encoding, "iso-8859-8")
			is(t, d.Text, "\u05dd\u05d5\u05dc\u05e9")
		}},
		{"test_dont_see_smart_quotes_where_there_are_none", func(t *testing.T) {
			const text = "\343\202\261\343\203\274\343\202\277\343\202\244 Watch"
			d := DecodePage([]byte(text), DecodeOptions{})
			is(t, d.Encoding, "utf-8")
			is(t, d.Text, text)
		}},
		{"test_ignore_inappropriate_codecs", func(t *testing.T) {
			is(t, DecodePage([]byte(swedish), DecodeOptions{Known: []string{"iso-8859-8"}}).Encoding, "utf-8")
		}},
		{"test_ignore_invalid_codecs", func(t *testing.T) {
			for _, bad := range []string{".utf8", "...", "utF---16.!"} {
				is(t, DecodePage([]byte(swedish), DecodeOptions{Known: []string{bad}}).Encoding, "utf-8")
			}
		}},
		{"test_exclude_encodings", func(t *testing.T) {
			d := DecodePage([]byte(swedish), DecodeOptions{Exclude: []string{"utf-8"}})
			is(t, d.Encoding, "windows-1252")
			d = DecodePage([]byte(swedish), DecodeOptions{Exclude: []string{"utf-8", "windows-1252"}})
			is(t, d.Encoding, "")
		}},
	})

	class(t, "TestEncodingDetector", testCases{
		{"test_encoding_detector_replaces_junk_in_encoding_name_with_replacement_character", func(t *testing.T) {
			declared := FindDeclaredEncoding([]byte("<?xml version=\"1.0\" encoding=\"UTF-\xdb\" ?>"), false, false)
			is(t, declared, "utf-\uFFFD")
			is(t, slices.Contains(new(DecodeOptions).candidates("", declared), "utf-\uFFFD"), true)
		}},
		{"test_detect_html5_style_meta_tag", func(t *testing.T) {
			for _, html := range []string{
				`<html><meta charset="euc-jp" /></html>`,
				`<html><meta charset='euc-jp' /></html>`,
				`<html><meta charset=euc-jp /></html>`,
				`<html><meta charset=euc-jp/></html>`,
			} {
				is(t, DecodePage([]byte(html), DecodeOptions{HTML: true}).Encoding, "euc-jp")
			}
		}},
		{"test_last_ditch_entity_replacement", func(t *testing.T) {
			// No encoding fits all of this page. So it is read as UTF-8, and
			// U+FFFD stands for what is wrong.
			html := []byte("\357\273\277<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
				"<html><b>\330\250\330\252\330\261</b>\n" +
				"<i>\310\322\321\220\312\321\355\344</i></html>")
			d := DecodePage(html, DecodeOptions{})
			is(t, d.Replaced, true)
			is(t, strings.Contains(d.Text, "\uFFFD"), true)
			is(t, must(ParseBytes(html, Options{Parser: HTMLParser})).Info().Replaced, true)
		}},
		{"test_byte_order_mark_removed", func(t *testing.T) {
			d := DecodePage([]byte("\xff\xfe<\x00a\x00>\x00\xe1\x00\xe9\x00<\x00/\x00a\x00>\x00"), DecodeOptions{})
			is(t, d.Text, "<a>áé</a>")
			is(t, d.Encoding, "utf-16le")
		}},
		{"test_known_definite_versus_user_encodings", func(t *testing.T) {
			// The Known encodings come before the byte order mark, the User
			// encodings behind it.
			utf16 := []byte("\xff\xfe<\x00a\x00>\x00\xe1\x00\xe9\x00<\x00/\x00a\x00>\x00")
			is(t, DecodePage(utf16, DecodeOptions{Known: []string{"utf-16"}}).Encoding, "utf-16")
			d := DecodePage(utf16, DecodeOptions{User: []string{"utf-8"}})
			is(t, d.Encoding, "utf-16le")
			same(t, d.Tried, []string{"utf-16le"})

			d = DecodePage([]byte("\xed\xe5\xec\xf9"), DecodeOptions{Known: []string{"utf-8"}, User: []string{"iso-8859-8"}})
			is(t, d.Encoding, "iso-8859-8")
			same(t, d.Tried, []string{"utf-8", "iso-8859-8"})
		}},
		{"test_detwingle", func(t *testing.T) {
			// This is UTF-8 with some Windows-1252 in the middle.
			mixed := []byte("☃☃☃\x93Hi, I like Windows!\x94☃☃☃")
			is(t, utf8.Valid(mixed), false)
			is(t, string(Detwingle(mixed)), "☃☃☃“Hi, I like Windows!”☃☃☃")
		}},
		{"test_detwingle_ignores_multibyte_characters", func(t *testing.T) {
			// They all end in 0x93, which is a curly quote in Windows-1252.
			for _, s := range []string{"\u0153", "\u2093", "\U00010413", "\u00f0\u0090\u0090\u0093"} {
				is(t, strings.HasSuffix(s, "\x93"), true)
				is(t, string(Detwingle([]byte(s))), s)
			}
		}},
		{"test_find_declared_encoding", func(t *testing.T) {
			const html = `<html><head><meta charset="utf-8"></head></html>`
			const xml = `<?xml version="1.0" encoding="ISO-8859-1" ?>`
			find := func(page string, html, all bool) string { return FindDeclaredEncoding([]byte(page), html, all) }
			is(t, find(html, false, false), "")
			is(t, find(html, true, false), "utf-8")
			is(t, find(xml, false, false), "iso-8859-1")

			// Normally only the start of a page counts.
			spacer := strings.Repeat(" ", 5000)
			is(t, find(spacer+html, false, false), "")
			is(t, find(spacer+html, true, false), "")
			is(t, find(spacer+xml, false, false), "")
			is(t, find(spacer+html, true, true), "utf-8")

			// Nothing but white space can be in front of an XML declaration.
			is(t, find(xml, false, true), "iso-8859-1")
			is(t, find(" "+xml, false, true), "iso-8859-1")
			is(t, find("a"+xml, false, true), "")
		}},
	})

	class(t, "TestEntitySubstitution", testCases{
		{"test_substitute_html", func(t *testing.T) {
			variants(t, [][2]string{
				{"foo\u2200\u2603\u00f5bar", "foo&forall;\u2603&otilde;bar"},
				{"‘’foo“”", "&lsquo;&rsquo;foo&ldquo;&rdquo;"},
			}, func(t *testing.T, c [2]string) { is(t, EscapeHTML(c[0]), c[1]) })
		}},
		{"test_html5_entity", func(t *testing.T) {
			for _, c := range [][2]string{
				{"&models;", "\u22a7"},
				{"&Nfr;", "\U0001d511"},
				{"&ngeqq;", "\u2267\u0338"},
				{"&not;", "\u00ac"},
				{"&Not;", "\u2aec"},
				// These have names too, but they are ASCII characters.
				{"|", "|"},
				{"fj", "fj"},
				{"&gt;", ">"},
				{"&lt;", "<"},
			} {
				is(t, EscapeHTML("3 "+c[1]+" 4"), "3 "+c[0]+" 4")
			}
		}},
		{"test_html5_entity_with_variation_selector", func(t *testing.T) {
			is(t, EscapeHTML("fjords \u2294 penguins"), "fjords &sqcup; penguins")
			is(t, EscapeHTML("fjords \u2294\ufe00 penguins"), "fjords &sqcups; penguins")
		}},
		{"test_xml_converstion_includes_no_quotes_if_make_quoted_attribute_is_false", func(t *testing.T) {
			is(t, EscapeXML(`Welcome to "my bar"`), `Welcome to "my bar"`)
		}},
		{"test_xml_attribute_quoting_normally_uses_double_quotes", func(t *testing.T) {
			is(t, QuoteAttr(EscapeXML("Welcome")), `"Welcome"`)
			is(t, QuoteAttr(EscapeXML("Bob's Bar")), `"Bob's Bar"`)
		}},
		{"test_xml_attribute_quoting_uses_single_quotes_when_value_contains_double_quotes", func(t *testing.T) {
			is(t, QuoteAttr(EscapeXML(`Welcome to "my bar"`)), `'Welcome to "my bar"'`)
		}},
		{"test_xml_attribute_quoting_escapes_single_quotes_when_value_contains_both_single_and_double_quotes", func(t *testing.T) {
			is(t, QuoteAttr(EscapeXML(`Welcome to "Bob's Bar"`)), `"Welcome to &quot;Bob's Bar&quot;"`)
		}},
		{"test_xml_quotes_arent_escaped_when_value_is_not_being_quoted", func(t *testing.T) {
			is(t, EscapeXML(`Welcome to "Bob's Bar"`), `Welcome to "Bob's Bar"`)
		}},
		{"test_xml_quoting_handles_angle_brackets", func(t *testing.T) {
			is(t, EscapeXML("foo<bar>"), "foo&lt;bar&gt;")
		}},
		{"test_xml_quoting_handles_ampersands", func(t *testing.T) {
			is(t, EscapeXML("AT&T"), "AT&amp;T")
		}},
		{"test_xml_quoting_including_ampersands_when_they_are_part_of_an_entity", func(t *testing.T) {
			is(t, EscapeXML("&Aacute;T&T"), "&amp;Aacute;T&amp;T")
		}},
		{"test_xml_quoting_ignoring_ampersands_when_they_are_part_of_an_entity", func(t *testing.T) {
			is(t, EscapeXMLKeepReferences("&Aacute;T&T"), "&Aacute;T&amp;T")
		}},
		{"test_quotes_not_html_substituted", func(t *testing.T) {
			is(t, EscapeHTML(`Bob's "bar"`), `Bob's "bar"`)
		}},
		{"test_unambiguous_ampersands_not_escaped", func(t *testing.T) {
			variants(t, [][2]string{
				{"foo & bar", "foo &amp; bar"},
				{"foo&", "foo&amp;"},
				{"foo&&& bar", "foo&amp;&amp;&amp; bar"},
				{"x=1&y=2", "x=1&amp;y=2"},
				{"&123", "&amp;123"},
				{"&abc", "&amp;abc"},
				{"foo &0 bar", "foo &amp;0 bar"},
				{"foo &lolwat bar", "foo &amp;lolwat bar"},
			}, func(t *testing.T, c [2]string) {
				is(t, EscapeHTML(c[0]), c[1])
				is(t, EscapeHTML5Keep(c[0]), c[0])
			})
		}},
		{"test_when_entity_ampersands_are_escaped", func(t *testing.T) {
			// A parser has already replaced all references. So what still looks
			// like one was text, and only EscapeHTML5Keep leaves it alone, if
			// the name is known.
			variants(t, [][4]string{
				{"&divide;", "&amp;divide;", "&amp;divide;", "&divide;"},
				{"&nonesuch;", "&amp;nonesuch;", "&amp;nonesuch;", "&amp;nonesuch;"},
				{"&#247;", "&amp;#247;", "&amp;#247;", "&amp;#247;"},
				{"&#xa1;", "&amp;#xa1;", "&amp;#xa1;", "&amp;#xa1;"},
			}, func(t *testing.T, c [4]string) {
				is(t, EscapeHTML(c[0]), c[1])
				is(t, EscapeHTML5(c[0]), c[2])
				is(t, EscapeHTML5Keep(c[0]), c[3])
			})
		}},
		{"test_ambiguous_ampersands_escaped", func(t *testing.T) {
			is(t, EscapeHTML("&nosuchentity;"), "&amp;nosuchentity;")
			is(t, EscapeHTML5Keep("&nosuchentity;"), "&amp;nosuchentity;")
		}},
	})

	type reference struct {
		number int
		want   string
	}
	isReference := func(t *testing.T, c reference) {
		text, replaced := CharacterReference(c.number)
		is(t, text, c.want)
		is(t, replaced, false)
	}
	class(t, "TestNumericCharacterReference", testCases{
		{"test_bad_numeric_entities", func(t *testing.T) {
			variants(t, []int{0, 0x11ffff, -0x11, 0xd800, 0xda12, 0xdfff}, func(t *testing.T, number int) {
				text, replaced := CharacterReference(number)
				is(t, text, "\uFFFD")
				is(t, replaced, true)
			})
		}},
		{"test_windows_1252_numeric_entities", func(t *testing.T) {
			variants(t, []reference{
				{0x80, "€"}, {0x8C, "Œ"}, {0x91, "‘"}, {0x92, "’"}, {0x93, "“"}, {0x94, "”"}, {0x97, "—"}, {0x9F, "Ÿ"},
			}, isReference)
		}},
		{"test_normal_numeric_entities", func(t *testing.T) {
			variants(t, []reference{
				// These are no characters, but allowed.
				{0xfdd0, "\ufdd0"}, {0xfdd9, "\ufdd9"}, {0xfdef, "\ufdef"},
				{0x2fffe, "\U0002fffe"}, {0xaffff, "\U000affff"}, {0x10ffff, "\U0010ffff"},
				// These are the same in Windows-1252 and Unicode.
				{0xFE, "þ"}, {0xFF, "ÿ"},
				{0x09, "\t"}, {0x0a, "\n"}, {0x0c, "\f"}, {0x0d, "\r"}, {0x20, " "},
				// Here U+FFFD does not stand for something else.
				{0xfffd, "\uFFFD"},
				{0x61, "a"}, {0x2603, "☃"},
			}, isReference)
		}},
	})
}
