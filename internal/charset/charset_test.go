package charset

import "testing"

// The expected results in this file are what Python answers.

func TestRoundTrip(t *testing.T) {
	for _, c := range []struct{ encoding, text, bytes string }{
		{"utf-8", "é☃😀", "\xc3\xa9\xe2\x98\x83\xf0\x9f\x98\x80"},
		{"utf-8-sig", "é", "\xef\xbb\xbf\xc3\xa9"},
		{"utf-16", "é😀", "\xff\xfe\xe9\x00=\xd8\x00\xde"},
		{"utf-16be", "é😀", "\x00\xe9\xd8=\xde\x00"},
		{"utf-32le", "😀", "\x00\xf6\x01\x00"},
		{"latin1", "é", "\xe9"},
		{"cp1252", "“é€", "\x93\xe9\x80"},
		{"iso-8859-8", "שלום", "\xf9\xec\xe5\xed"},
		{"koi8-r", "Привет", "\xf0\xd2\xc9\xd7\xc5\xd4"},
		{"cp037", "<b>é", "L\x82nQ"},
		{"shift_jis", "日本語ｱ", "\x93\xfa\x96{\x8c\xea\xb1"},
		{"euc_jp", "日本語ｱ", "\xc6\xfc\xcb\xdc\xb8\xec\x8e\xb1"},
		{"cp932", "①日", "\x87@\x93\xfa"},
		{"iso2022_jp", "a日本b語", "a\x1b$BF|K\x5c\x1b(Bb\x1b$B8l\x1b(B"},
		{"gb2312", "中文", "\xd6\xd0\xce\xc4"},
		{"gbk", "中文", "\xd6\xd0\xce\xc4"},
		{"gb18030", "中文😀é", "\xd6\xd0\xce\xc4\x949\xfc6\xa8\xa6"},
		{"big5", "中文", "\xa4\xa4\xa4\xe5"},
		{"big5hkscs", "中嘅", "\xa4\xa4\x9d\xef"},
		{"euc_kr", "한국똠", "\xc7\xd1\xb1\xb9\xa4\xd4\xa4\xa8\xa4\xc7\xa4\xb1"},
		{"cp949", "한국똠", "\xc7\xd1\xb1\xb9\x8cc"},
		{"punycode", "bücher", "bcher-kva"},
		{"unicode_escape", "é☃😀\u000a", "\x5cxe9\x5cu2603\x5cU0001f600\x5cn"},
	} {
		e, err := Lookup(c.encoding)
		if err != nil {
			t.Error(err)
			continue
		}
		if got, err := e.Encode(c.text, true); err != nil || string(got) != c.bytes {
			t.Errorf("%s: wrote %q (%v), want %q", c.encoding, got, err, c.bytes)
		}
		if e.reader == nil {
			continue // these can only be written
		}
		if got, ok := e.Decode([]byte(c.bytes), Strict); !ok || got != c.text {
			t.Errorf("%s: read %q (%v), want %q", c.encoding, got, ok, c.text)
		}
	}
}

func TestBrokenText(t *testing.T) {
	for _, c := range []struct{ encoding, bytes, text string }{
		{"utf-8", "a\xe2\x98<\xf0\x9f\x98", "a�<�"},
		{"utf-8", "\xed\xa0\x80\xff", "����"},
		{"utf-16le", "a\x00\x00\xdcb\x00c", "a�b�"},
		{"ascii", "a\xe9b", "a�b"},
		{"cp1252", "\x81", "�"},
		{"shift_jis", "\x82<\x82", "�<�"},
		{"euc_jp", "\x8f\xa2<", "��<"},
		{"gb18030", "\x810<", "�"},
		{"big5", "\xa4<b", "�<b"},
		{"euc_kr", "\xa1<", "�<"},
	} {
		e, err := Lookup(c.encoding)
		if err != nil {
			t.Error(err)
			continue
		}
		if got, _ := e.Decode([]byte(c.bytes), Replace); got != c.text {
			t.Errorf("%s: read %q as %q, want %q", c.encoding, c.bytes, got, c.text)
		}
		if got, ok := e.Decode([]byte(c.bytes), Strict); ok {
			t.Errorf("%s: read %q as %q, want an error", c.encoding, c.bytes, got)
		}
	}
	// A stream of UTF-8 or UTF-16 loses what was cut off at its end.
	for _, c := range [][3]string{
		{"utf-8", "a\xe2\x98", "a"},
		{"utf-8", "a\xed\xae", "a"},
		{"utf-8", "a\xff", "a\ufffd"},
		{"utf-16le", "a\x00b", "a"},
	} {
		e, _ := Lookup(c[0])
		if got, _ := e.Decode([]byte(c[1]), Stream); got != c[2] {
			t.Errorf("%s: read %q as %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestMissingCharacters(t *testing.T) {
	e, _ := Lookup("koi8-r")
	if got, err := e.Encode("П☃", false); err != nil || string(got) != "\xf0&#9731;" {
		t.Errorf("wrote %q (%v)", got, err)
	}
	if got, err := e.Encode("П☃", true); err == nil {
		t.Errorf("wrote %q without an error", got)
	}
}

func TestLookup(t *testing.T) {
	for _, name := range []string{"Shift-JIS", "shift jis", "sjis", "s_jis", "csShiftJIS"} {
		if e, err := Lookup(name); err != nil || e.name != "shift_jis" {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "klingon", ".utf8"} {
		if _, err := Lookup(name); err == nil {
			t.Errorf("found %q", name)
		}
	}
	// The names on the web can mean other encodings than in Python.
	for label, want := range map[string]string{" Latin1 ": "windows-1252", "x-sjis": "shift_jis", "gb2312": "gbk"} {
		if got, _, err := LookupWeb(label); err != nil || got != want {
			t.Errorf("%q: got %q (%v), want %q", label, got, err, want)
		}
	}
}
