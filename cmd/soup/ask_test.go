package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	soup "github.com/krmayankk/beautifulsoup-go"
)

// standIn is what this program does if it is started as "claude": it gives the
// next of the prepared answers and writes down what it was asked.
func standIn() {
	folder := os.Getenv("SOUP_TEST_CLAUDE")
	calls, _ := filepath.Glob(filepath.Join(folder, "call-*"))
	input, _ := io.ReadAll(os.Stdin)
	files, _ := os.ReadDir(".")
	wd, _ := os.Getwd()
	call, _ := json.Marshal(modelCall{os.Args[1:], string(input), wd, len(files)})
	os.WriteFile(filepath.Join(folder, fmt.Sprintf("call-%03d", len(calls))), call, 0o600)
	answer, err := os.ReadFile(filepath.Join(folder, fmt.Sprintf("answer-%03d", len(calls))))
	if message, ok := strings.CutPrefix(string(answer), "FAIL "); ok || err != nil {
		fmt.Fprint(os.Stderr, message)
		os.Exit(1)
	}
	os.Stdout.Write(answer)
	os.Exit(0)
}

type modelCall struct {
	Args   []string
	Input  string
	Folder string
	Files  int
}

// asked is what came out of soup ask.
type asked struct {
	code        int
	out, err    string
	calls       []modelCall
	requests    []string
	commandLine string // the last one
}

// askWith runs soup ask where nothing was saved before.
func askWith(t *testing.T, pages map[string]string, typed string, answers []string, args ...string) asked {
	t.Helper()
	return soupWith(t, t.TempDir(), pages, typed, answers, append([]string{"ask"}, args...)...)
}

// soupWith runs soup as a process of its own, with home as the home folder. The pages are served by a proxy
// under their real addresses, as the web would do.
func soupWith(t *testing.T, home string, pages map[string]string, typed string, answers []string, args ...string) asked {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for claude needs a link")
	}
	var a asked
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.requests = append(a.requests, r.RequestURI)
		page, ok := pages[r.RequestURI]
		if to, found := strings.CutPrefix(page, "GO TO "); found {
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusFound)
			return
		}
		if !ok {
			w.WriteHeader(http.StatusNotFound)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, page)
	}))
	defer proxy.Close()

	folder, temp := t.TempDir(), t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(folder, "claude")); err != nil {
		t.Fatal(err)
	}
	for i, text := range answers {
		if err := os.WriteFile(filepath.Join(folder, fmt.Sprintf("answer-%03d", i)), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := exec.Command(self, args...)
	c.Env = append(os.Environ(), "SOUP_TEST_COMMAND=1", "SOUP_TEST_CLAUDE="+folder, "PATH="+folder, "TMPDIR="+temp,
		"http_proxy="+proxy.URL, "HTTP_PROXY="+proxy.URL, "no_proxy=", "NO_PROXY=", "ANTHROPIC_API_KEY=key-SECRET",
		"ANTHROPIC_BASE_URL=", "SOUP_MODEL=", "HOME="+home, "XDG_CONFIG_HOME="+home)
	var stdout, stderr strings.Builder
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(typed), &stdout, &stderr
	if err := c.Run(); err != nil && c.ProcessState == nil {
		t.Fatal(err)
	}
	a.code, a.out, a.err = c.ProcessState.ExitCode(), stdout.String(), stderr.String()
	calls, _ := filepath.Glob(filepath.Join(folder, "call-*"))
	for _, name := range calls {
		var call modelCall
		data, _ := os.ReadFile(name)
		if err := json.Unmarshal(data, &call); err != nil {
			t.Fatal(err)
		}
		a.calls = append(a.calls, call)
	}
	if left, _ := os.ReadDir(temp); len(left) > 0 {
		t.Errorf("files left behind: %v", left)
	}
	if strings.Contains(a.out+a.err, "SECRET") {
		t.Errorf("a login was printed: %q %q", a.out, a.err)
	}
	if strings.ContainsFunc(strings.NewReplacer("\n", "", "\t", "").Replace(a.out+a.err), isInvisible) {
		t.Errorf("control characters were printed: %q %q", a.out, a.err)
	}
	if m := regexp.MustCompile(`(?m)^  (soup .*)$`).FindAllString(a.out, -1); m != nil {
		a.commandLine = strings.TrimSpace(m[len(m)-1])
	}
	return a
}

const (
	shopAddress = "http://shop.example.com/"
	shop        = `<title>Shop</title><h1>Fruit</h1><ul><li><a href=/a>Apple</a><li><a href=/p>Pear` + "\x1b[2J\u202e" + `</a><li><a>Plum</a></ul><img src=/spy>`
)

var shopPages = map[string]string{shopAddress: shop}

func TestAsk(t *testing.T) {
	a := askWith(t, shopPages, "what?\nNo\nwith links\nYES\n", []string{
		`{"selector": "li a", "show": "text"}`,
		"```json\n{\"selector\": \"li a\", \"show\": \"text and attribute\", \"attribute\": \"href\"}\n```\n",
	}, shopAddress, "all fruit")
	const want = `This command should do it:

  soup http://shop.example.com/ 'li a' --text

3 matches:

  Apple
  Pear[2J
  Plum

Is that right? [y/n] Is that right? [y/n] What should be different? (Enter to stop) This command should do it:

  soup http://shop.example.com/ 'li a' --text --attr href

2 matches:

  Apple	/a
  Pear[2J	/p

Is that right? [y/n] Save it under a name? (Enter for no) `
	if a.code != 0 || a.out != want || a.err != "" {
		t.Errorf("exit code %d, %q\n%s", a.code, a.err, a.out)
	}
	if !slices.Equal(a.requests, []string{shopAddress}) || len(a.calls) != 2 {
		t.Fatalf("requests %q, calls %d", a.requests, len(a.calls))
	}
	call := a.calls[1]
	arguments := []string{"-p", "--tools", "", "--strict-mcp-config", "--no-session-persistence", "--output-format", "text", "--system-prompt", systemPrompt}
	if !slices.Equal(call.Args, arguments) || call.Files != 0 {
		t.Errorf("claude got %q and %d files", call.Args, call.Files)
	}
	if _, err := os.Stat(call.Folder); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder %s is still there", call.Folder)
	}
	for _, part := range []string{"all fruit", `{"selector": "li a", "show": "text"}`, "with links", "<title>Shop", `<a href="/a">Apple`} {
		if !strings.Contains(call.Input, part) {
			t.Errorf("%q is missing in %q", part, call.Input)
		}
	}
}

func TestAskEnds(t *testing.T) {
	h1 := `{"selector": "h1", "show": "text"}`
	for _, test := range []struct {
		typed, answer string
		code          int
		out, err      string
	}{
		{"y", h1, 0, "\n1 match:\n\n  Fruit\n\nIs that right? [y/n] Save it under a name? (Enter for no) ", ""},
		{"", h1, 1, "Is that right? [y/n] ", ""},
		{"n\n\n", h1, 1, "(Enter to stop) ", ""},
		{"", `{"selector": "h6", "show": "html"}`, 1, "h6 --html\n\n0 matches.\n\nWhat should be different? (Enter to stop) ", ""},
		{"", `{"selector": "h1", "show": "attribute", "attribute": "id"}`, 1, "0 matches.", ""},
		{"", `{"selector": "--render", "show": "text"}`, 1, "/ --text -- --render\n", ""},
		{"y\n", `{"selector": "img", "show": "html"}`, 0, "  <img src=\"/spy\"/>\n", ""},
		{"", `{"selector": ""}`, 1, "does not seem to have that", ""},
		{"", `nonsense`, 1, "cannot be used: it is not one JSON object.\n", ""},
		{"", "FAIL Not logged\x1b[2J in: key-SECRET, sk-ant-api03-SECRET", 1, "", "Not logged[2J in: [hidden], [hidden]"},
	} {
		a := askWith(t, shopPages, test.typed, []string{test.answer}, shopAddress, "x")
		if a.code != test.code || !strings.Contains(a.out, test.out) || !strings.Contains(a.err, test.err) || (a.err == "") != (test.err == "") || len(a.calls) != 1 {
			t.Errorf("%q: exit code %d, %d calls, %q\n%s", test.answer, a.code, len(a.calls), a.err, a.out)
		}
	}
}

func TestAskRefusesUse(t *testing.T) {
	for _, args := range [][]string{{}, {shopAddress}, {"page.html", "x"}, {shopAddress, "x", "y"}, {shopAddress, " "}, {shopAddress, "--text"}, {"http://", "x"}, {shopAddress + "\u202e", "x"}} {
		if a := askWith(t, shopPages, "", nil, args...); a.code != 2 || a.err == "" || len(a.requests)+len(a.calls) > 0 {
			t.Errorf("%q: exit code %d, %q, requests %q", args, a.code, a.err, a.requests)
		}
	}
	check(t, "", 0, usage, "ask", "--help")
}

func TestAskOnlyPublic(t *testing.T) {
	pages := map[string]string{
		shopAddress + "gone":  "GO TO http://10.0.0.5/",
		shopAddress + "login": "GO TO http://me:pw-SECRET@shop.example.com/",
		shopAddress + "home":  "GO TO /",
		shopAddress:           shop,
	}
	h1 := []string{`{"selector": "h1", "show": "text"}`}
	for _, path := range []string{"gone", "login"} {
		a := askWith(t, pages, "", h1, shopAddress+path, "x")
		if a.code != 1 || len(a.calls) > 0 || len(a.requests) != 1 || !strings.Contains(a.err, "public") {
			t.Errorf("%s: exit code %d, %q, requests %q", path, a.code, a.err, a.requests)
		}
	}
	if a := askWith(t, pages, "y\n", h1, shopAddress+"home", "x"); a.code != 0 || len(a.requests) != 2 {
		t.Errorf("exit code %d, %q, requests %q", a.code, a.err, a.requests)
	}
}

func TestCheckPublic(t *testing.T) {
	for _, address := range strings.Fields(`http://example.com http://example.com.:8080 https://bücher.example
		http://8.8.8.8 http://[2606:4700::1111] http://[64:ff9b::808:808] http://local.example`) {
		if u, err := url.Parse(address); err != nil {
			t.Error(err)
		} else if err := checkPublic(u); err != nil {
			t.Errorf("%s: %v", address, err)
		}
	}
	for _, address := range strings.Fields(`http://localhost http://LOCALHOST. http://a.localhost http://router http://router. http://ｌocalhost
		http://a.local http://a.LOCAL. http://a.internal http://a.lan http://a.home.arpa http://home.arpa
		http://127.0.0.1 http://127。0。0。1 http://１２７.0.0.1 http://127.0.0.1. http://127.1 http://0x7f.0.0.1 http://0177.0.0.1 http://0x7f.1 http://2130706433 http://0x7f000001
		http://10.1.2.3 http://172.31.0.1 http://192.168.0.1 http://169.254.169.254 http://100.127.0.1 http://0.0.0.0 http://224.0.0.1 http://255.255.255.255
		http://[::] http://[::1] http://[fe80::1] http://[fe80::1%25eth0] http://[2606:4700::1111%25eth0] http://[fc00::1] http://[ff02::1]
		http://[::ffff:10.0.0.1] http://[::127.0.0.1] http://[64:ff9b::7f00:1] http://[2002:7f00:1::] http://me@example.com http://me:pw@example.com`) {
		if u, err := url.Parse(address); err != nil {
			t.Error(err)
		} else if checkPublic(u) == nil {
			t.Errorf("%s counts as public", address)
		}
	}
	if isPublic(netip.Addr{}) {
		t.Error("no address counts as public")
	}
}

// A name can stand for a private address. That only shows when connecting.
func TestPublicConnection(t *testing.T) {
	s := httptest.NewServer(http.NotFoundHandler())
	defer s.Close()
	transport := newPublicTransport()
	for _, host := range []string{"127.0.0.1", "localhost"} {
		c, err := transport.direct.DialContext(t.Context(), "tcp", host+s.URL[strings.LastIndex(s.URL, ":"):])
		if private := (*notPublic)(nil); !errors.As(err, &private) {
			t.Errorf("%s: %v", host, err)
		}
		if c != nil {
			c.Close()
		}
	}
	if transport.direct.Proxy != nil {
		t.Error("the direct transport uses a proxy")
	}
}

func TestParseAnswer(t *testing.T) {
	for reply, want := range map[string]answer{
		`{"selector": "a", "show": "text"}`:                                                   {"a", "text", ""},
		`{"selector": "a", "show": "json", "attribute": ""}`:                                  {"a", "json", ""},
		"```\n{\"selector\": \"a\", \"show\": \"attribute\", \"attribute\": \"xml:id\"}\n```": {"a", "attribute", "xml:id"},
		" {\"selector\": \"\"}\n":                                                             {},
		`{"selector": "` + strings.Repeat("é", 1000) + `","show":"html"}`:                     {strings.Repeat("é", 1000), "html", ""},
	} {
		if a, err := parseAnswer(reply); err != nil || *a != want {
			t.Errorf("%q: %v, %v", reply, a, err)
		}
	}
	for _, reply := range []string{
		``, `null`, `[]`, `"a"`, `{}`, `{"show": "text"}`, `{"selector": "a"}`, `{"selector": null}`, `{"selector": "a", "show": ["text"]}`,
		`{"selector": "a", "show": "Text"}`, `{"Selector": "a", "show": "text"}`, `{"selector": "a", "selector": "b", "show": "text"}`,
		`{"selector": "a", "show": "text"} {}`, `Here: {"selector": "a", "show": "text"}`, `{"selector": "a", "show": "text", "attribute": "--render"}`,
		`{"selector": "a", "show": "text", "attribute": null}`, `{"selector": "a", "show": "attribute", "attribute": "href\n"}`, `{"selector": "a\u200b", "show": "text"}`,
		`{"selector": "[x=sk-ant-1]", "show": "text"}`, `{"selector": "` + strings.Repeat("a", 1001) + `", "show": "text"}`,
	} {
		if a, err := parseAnswer(reply); err == nil {
			t.Errorf("%q is accepted: %v", reply, a)
		}
	}
}

func TestShellQuote(t *testing.T) {
	for word, want := range map[string]string{
		"h1": "h1", "http://a.example/x_y-z,1": "http://a.example/x_y-z,1", "": "''", "=a": "'=a'", "a b": "'a b'", "~": "'~'", "é": "'é'",
		"it's $(x)`y`!": `'it'\''s $(x)` + "`y`!'",
	} {
		if got := shellQuote(word); got != want {
			t.Errorf("%q: %s, wanted %s", word, got, want)
		}
	}
}

func TestOutline(t *testing.T) {
	const page = `<head><title>T</title><meta name=x content=secret0></head><body><!--secret1--><script>secret2</script><style>secret3</style>
<svg><path d=secret4></svg><h1 id=top onclick=secret5 style=secret6>A  <b>"b"</b> c</h1><input type=hidden name=n value=secret7>
<div data-short='say "x"' data-long="secret8` + "" + `{"><div><div><div><div>deep</div></div></div></div></div><p class="a b"><a href="/x">` + "li\u200bnk</a>"
	const want = `<html><title>T
 <body>
  <h1 id="top">A
   <b>"b"
   | c
  <input type="hidden" name="n" value="…">
  <div data-short="say \"x\"" data-long="…"><div>{×4}deep
  <p class="a b"><a href="/x">link`
	got := newOutline(soup.Parse(page)).text(10000)
	if got = strings.Replace(got, "<html>\n ", "<html>", 1); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestOutlineFits(t *testing.T) {
	repeat := func(n int, text func(i int) string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(text(i))
		}
		return b.String()
	}
	long := strings.Repeat("x", 600)
	const limit = 20000
	for name, test := range map[string]struct{ page, want string }{
		"rows": {"<h1>Top</h1><ul>" + repeat(9000, func(i int) string {
			extra := ""
			if i == 5000 {
				extra = "<b class=special>Special</b>"
			}
			return fmt.Sprintf("<li class=row>Row %d %s%s", i, long, extra)
		}) + "</ul><p>" + long + "</p><h2>End</h2>", `Top|Row 0 |Special|Row 8999|x…|more: <li class="row">|<p>` + long[:499] + "…|End"},
		"numbered": {repeat(9000, func(i int) string { return fmt.Sprintf("<div class='post p-%d'>text %d</div>", i, i) }) + "<footer>Foot", "text 0|more: <div|Foot"},
		"sections": {repeat(100, func(i int) string {
			return fmt.Sprintf("<section><h2>Head %d.</h2>%s</section>", i, repeat(20, func(int) string { return "<p>" + long }))
		}), "Head 0.|Head 50.|Head 99."},
		"headings": {repeat(9000, func(i int) string { return fmt.Sprintf("<div><h2>Head %d.</h2>text</div>", i) }) + "<h1>Last</h1>", "Head 0.|Head 1.|Last"},
		"unique": {repeat(5000, func(i int) string {
			return fmt.Sprintf("<x-%c%c%c%c>t</x-%[1]c%[2]c%[3]c%[4]c>", 'a'+i%26, 'a'+i/26%26, 'a'+i/676, 'z')
		}) + "<h2>Head</h2>", "<x-aaaz>|Head|…"},
		"deep":       {strings.Repeat("<div>", 50000) + "deep", "{×50000}deep"},
		"deep texts": {strings.Repeat("<div>x", 20000), "<div>x|…"},
		"tag":        {"<p " + repeat(5000, func(i int) string { return fmt.Sprintf("a%d=%s ", i, long) }) + ">end", "end|…"},
		"name":       {"<" + strings.Repeat("n", 90000) + ">end", "end"},
	} {
		got := newOutline(soup.Parse(test.page)).text(limit)
		if n := utf8.RuneCountInString(got); n > limit {
			t.Errorf("%s: %d characters", name, n)
		}
		for _, w := range strings.Split(test.want, "|") {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %.40q is missing in\n%.1500s", name, w, got)
			}
		}
	}
}

// Even after many long answers and complaints there is space for the page.
func TestPromptLimit(t *testing.T) {
	c := &conversation{address: shopAddress, wish: strings.Repeat("wish ", 9000)}
	u, _ := url.Parse(shopAddress)
	page := newOutline(soup.Parse(strings.Repeat("<p><b>é</b>"+strings.Repeat("é", 400), 2000)))
	for i := range 400 {
		c.tries = append(c.tries, try{strings.Repeat("é", 5000), "problem", fmt.Sprintf("complaint %d. %s", i, strings.Repeat("ü", 5000))})
		if i > 20 && i%50 != 0 {
			continue
		}
		p := c.prompt(u, page)
		if n := utf8.RuneCountInString(p); n > maxPrompt || n < maxPrompt*3/4 {
			t.Errorf("%d characters after %d tries", n, i+1)
		}
		if !strings.Contains(p, fmt.Sprintf("complaint %d. ", i)) || !strings.Contains(p, "<p>") || i < 20 && !strings.Contains(p, "complaint 0. ") {
			t.Errorf("something is missing after %d tries", i+1)
		}
	}
}

// Real pages are only there while this program is developed.
func TestOutlineOfRealPages(t *testing.T) {
	for name, words := range map[string]string{
		"www-ycombinator-com-people":              "General Partner|Policy|/people/gustaf-alstromer",
		"more-news-ycombinator-com":               "titleline|morelink",
		"more-en-wikipedia-org-wiki-web-scraping": "firstHeading|Techniques|References",
	} {
		page, err := os.ReadFile("../../research/" + name + ".html")
		if err != nil {
			t.Skip("the folder research is not there")
		}
		got := newOutline(soup.Parse(string(page))).text(maxPrompt)
		for _, w := range strings.Split(words, "|") {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q is missing", name, w)
			}
		}
	}
}
