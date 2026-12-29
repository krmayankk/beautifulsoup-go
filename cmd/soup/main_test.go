package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const example = `<h2>News <a href=/one class="a  b">First
   story</a></h2><a>no&nbsp; link</a><a href="?x=1&amp;y=2">S<b>&lt;</b></a><meta charset=latin1>`

// check runs the command. If code is not 0, there has to be a message that
// contains want, and no output.
func check(t *testing.T, stdin string, code int, want string, args ...string) {
	t.Helper()
	var stdout, stderr strings.Builder
	got := run(args, strings.NewReader(stdin), &stdout, &stderr)
	out, silent := stdout.String(), stderr.String()
	ok := out == want
	if code != 0 {
		out, silent = silent, out
		ok = strings.Contains(out, want)
	}
	if got != code || !ok || silent != "" {
		t.Errorf("%q: exit code %d, wanted %d\n got  %q and %q\n want %q", args, got, code, out, silent, want)
	}
}

func TestOutput(t *testing.T) {
	const hrefs = "/one\n?x=1&y=2\n"
	check(t, example, 0, "First story\nno link\nS<\n", "a")
	check(t, example, 0, "First story\nno link\nS<\n", "-", "a")
	check(t, example, 0, hrefs, "a", "--attr", "href")
	check(t, example, 0, hrefs, "--attr=href", "-", "a")
	check(t, example, 0, hrefs, "-", "--attr", "href", "a")
	check(t, example, 0, hrefs, "--attr", "href", "--", "-", "a")
	check(t, example, 0, "a b\n", "a", "--attr", "class")
	check(t, example, 0, "latin1\n", "meta", "--attr", "charset")
	check(t, example, 0, `<a href="?x=1&amp;y=2">S<b>&lt;</b></a>`+"\n", "h2 ~ a:last-of-type", "--html")
	check(t, example, 0, `[
  {
    "tag": "a",
    "attrs": {
      "class": "a b",
      "href": "/one"
    },
    "text": "First story",
    "html": "<a class=\"a b\" href=\"/one\">First\n   story</a>"
  }
]
`, "h2 a", "--json")
	check(t, example, 0, "", "h5")
	check(t, example, 0, "", "h5", "--html")
	check(t, example, 0, "[]\n", "h5", "--json")
	check(t, "", 0, usage, "--help")
}

func TestWrongUse(t *testing.T) {
	check(t, example, 2, "selector is missing")
	check(t, example, 2, "selector is missing", "--json")
	check(t, example, 2, "too many words", "-", "h2", "a")
	check(t, example, 2, "unknown option --bogus", "a", "--bogus")
	check(t, example, 2, "needs an argument", "a", "--attr")
	check(t, example, 2, "needs the name", "a", "--attr", "")
	check(t, example, 2, "needs the name", "a", "--attr", "--json")
	check(t, example, 2, "only one of", "a", "--html", "--json")
	check(t, example, 2, "only one of", "a", "--attr", "href", "--json")
	check(t, example, 2, "", "-", "h2 >")
}

func TestFiles(t *testing.T) {
	name := filepath.Join(t.TempDir(), "page.html")
	for page, want := range map[string]string{
		"<h1>caf\u00e9</h1>":                        "caf\u00e9\n", // UTF-8 that nobody declared
		"<h1>caf\xe9</h1>":                          "caf\u00e9\n",
		"<meta charset=latin1><h1>caf\u00e9</h1>":   "caf\u00c3\u00a9\n",
		"<meta charset=shift_jis><h1>\x93\xfa</h1>": "\u65e5\n",
	} {
		if err := os.WriteFile(name, []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}
		check(t, "", 0, want, name, "h1")
	}
	check(t, "", 1, "there is no file", name+"x", "h1")
	check(t, "", 1, "directory", filepath.Dir(name), "h1")
}

func TestWeb(t *testing.T) {
	old := web
	defer func() { web = old }()
	web = &client{http: http.Client{Timeout: 300 * time.Millisecond}, maxSize: 1000}

	mux := http.NewServeMux()
	serve := func(path, contentType, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			io.WriteString(w, body)
		})
	}
	// The header counts more than the page.
	serve("/header", `text/html; Charset="iso-8859-5"`, "<meta charset=utf-8><h1>\xb0</h1>")
	serve("/broken", "text/html; x; charset=iso-8859-5;", "<h1>\xb0</h1>")
	serve("/meta", "text/html", "<meta charset=iso-8859-5><h1>\xb0</h1>")
	serve("/unknown", "text/html; charset=nonsense", "<meta charset=iso-8859-5><h1>\xb0</h1>")
	serve("/full", "text/html", "<h1>x</h1>"+strings.Repeat(" ", 990))
	serve("/large", "text/html", "<h1>x</h1>"+strings.Repeat(" ", 991))
	mux.Handle("/move", http.RedirectHandler("/header", http.StatusFound))
	mux.Handle("/circle", http.RedirectHandler("/circle", http.StatusFound))
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<h1>x</h1>")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	mux.HandleFunc("/error", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, "<h1>x</h1>")
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	for _, path := range []string{"/header", "/broken", "/meta", "/unknown", "/move"} {
		check(t, "", 0, "\u0410\n", server.URL+path, "h1")
	}
	check(t, "", 0, "x\n", strings.Replace(server.URL, "http", "HTTP", 1)+"/full", "h1")
	check(t, "", 1, "limit of 1000 bytes", server.URL+"/large", "h1")
	check(t, "", 1, "10 redirects", server.URL+"/circle", "h1")
	check(t, "", 1, "Timeout", server.URL+"/slow", "h1")
	check(t, "", 1, "500", server.URL+"/error", "h1")
	check(t, "", 1, "404", server.URL+"/gone", "h1")
	server.Close()
	check(t, "", 1, "refused", server.URL, "h1")
}
