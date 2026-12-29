package wtf8

import (
	"encoding/json"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	for _, c := range []struct{ in, value, out string }{
		{`"a\"\\\/\b\f\n\r\t"`, "a\"\\/\b\f\n\r\t", `"a\"\\/\u0008\u000c\u000a\u000d\u0009"`},
		{`"é\u00e9"`, "éé", `"\u00e9\u00e9"`},
		{`"\ud83d\ude00"`, "😀", `"\ud83d\ude00"`},
		{`"😀"`, "😀", `"\ud83d\ude00"`},
		{`"\ud800"`, "\xed\xa0\x80", `"\ud800"`},
		{`"\uDFFFx"`, "\xed\xbf\xbfx", `"\udfffx"`},
		{`"\ud800\ud83d\ude00"`, "\xed\xa0\x80😀", `"\ud800\ud83d\ude00"`},
		{`"\ude00\ud83d"`, "\xed\xb8\x80\xed\xa0\xbd", `"\ude00\ud83d"`},
		{`"\\ud800"`, `\ud800`, `"\\ud800"`},
	} {
		var s String
		if err := json.Unmarshal([]byte(c.in), &s); err != nil {
			t.Errorf("%s: %v", c.in, err)
			continue
		}
		if string(s) != c.value {
			t.Errorf("%s: read %q, want %q", c.in, s, c.value)
		}
		if out, err := json.Marshal(s); err != nil || string(out) != c.out {
			t.Errorf("%s: wrote %s (%v), want %s", c.in, out, err, c.out)
		}
	}
	if got := string(AppendQuoted(nil, "a\xffb")); got != `"a\ufffdb"` {
		t.Errorf("a broken byte became %s", got)
	}
}
