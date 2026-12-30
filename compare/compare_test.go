package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// `go test` runs in the folder of this file.
func TestCases(t *testing.T) {
	cases, err := readCases("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, q := range cases {
		ids[q.ID] = true
	}
	reasons, err := readTable("differences.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for id, why := range reasons {
		if !ids[id] || !goodReason(why) {
			t.Errorf("differences.tsv: %s is no question, or %q is no good reason", id, why)
		}
	}
}

func TestReadGoTest(t *testing.T) {
	r, err := readGoTest([]byte(`{"Action":"output","Test":"T/2","Output":"    x.go:1: known failure: needs JavaScript\n"}
{"Action":"pass","Test":"T/2"}
{"Action":"pass","Test":"Test_x/A/test_a/0"}
{"Action":"fail","Test":"Test_x/A/test_a/1"}
{"Action":"pass","Test":"Test_x/A/test_b"}
{"Action":"skip","Test":"Test_x/A/test_c"}
{"Action":"fail"}
FAIL
`))
	if err != nil {
		t.Fatal(err)
	}
	if r.passes("T/2") || r.known["T/2"] != "needs JavaScript" {
		t.Error("a known failure counts as passed")
	}
	for _, c := range []struct {
		name        string
		count, want int
	}{{"A::test_a", 3, 1}, {"A::test_b", 1, 1}, {"A::test_c", 1, 0}, {"A::test_d", 2, 0}} {
		if got := r.variants(libraryTest{File: "test_x.py", Name: c.name}, c.count); got != c.want {
			t.Errorf("%s: %d passed, want %d", c.name, got, c.want)
		}
	}
	if _, err := readGoTest([]byte(`{"Action":"build-output","Output":"x.go:1: oops"}`)); err == nil {
		t.Error("no error if the tests do not compile")
	}
}

func TestExcerpts(t *testing.T) {
	long := strings.Repeat("x", 100)
	a, b := excerpts(
		answer{Result: []wtf8.String{"<p>", wtf8.String(long + "1\n|")}},
		answer{Result: []wtf8.String{"<p>", wtf8.String(long + "2")}})
	if want := `2 found, number 2: <code>…` + long[:40] + `1&#92;n&#124;</code>`; a != want {
		t.Errorf("got %s, want %s", a, want)
	}
	if want := "2 found, number 2: `…" + long[:40] + "2`"; b != want {
		t.Errorf("got %s, want %s", b, want)
	}
	a, b = excerpts(answer{Error: "selector"}, answer{Result: []wtf8.String{}})
	if a != "refuses the selector" || b != "0 found" {
		t.Errorf("got %q and %q", a, b)
	}
}

func TestShort(t *testing.T) {
	for ms, want := range map[float64]string{1234.5: "1234", 99.96: "100.0", 1.234: "1.23", 0.01234: "0.0123", 0.00001: "0.000010"} {
		if got := short(ms); got != want {
			t.Errorf("%v: got %s, want %s", ms, got, want)
		}
	}
}

func TestWriteFile(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "in")
	if err := writeFile(folder, "a/b", strings.NewReader("x")); err != nil {
		t.Error(err)
	}
	if b, err := os.ReadFile(filepath.Join(folder, "a", "b")); string(b) != "x" {
		t.Errorf("got %q, %v", b, err)
	}
	for _, name := range []string{"../b", "a/../../b", "/b"} {
		if writeFile(folder, name, strings.NewReader("x")) == nil {
			t.Errorf("%s was written", name)
		}
	}
}
