package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// site is a small website that remembers what it was asked for.
type site struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
	times []time.Time
	users []string
}

// newSite serves pages by path and query. A page that starts with > is a
// redirect, and one that starts with ! is an error with that status.
func newSite(t *testing.T, pages map[string]string) *site {
	s := &site{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, _ := r.BasicAuth()
		s.mu.Lock()
		s.asked = append(s.asked, r.RequestURI)
		s.times = append(s.times, time.Now())
		s.users = append(s.users, user)
		s.mu.Unlock()
		body, ok := pages[r.RequestURI]
		if to, move := strings.CutPrefix(body, ">"); move {
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusFound)
			return
		}
		status := http.StatusOK
		if !ok {
			status = http.StatusNotFound
		} else if strings.HasPrefix(body, "!") {
			fmt.Sscan(body[1:], &status)
		}
		w.Header().Set("Content-Type", "text/html")
		if strings.HasSuffix(r.URL.Path, ".png") {
			w.Header().Set("Content-Type", "image/png")
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(s.Close)
	return s
}

// expect checks what was requested since the last call.
func (s *site) expect(t *testing.T, want ...string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Equal(s.asked, want) {
		t.Errorf("requested %q\n   wanted %q", s.asked, want)
	}
	s.asked, s.times, s.users = nil, nil, nil
}

// runCrawl returns the output with {} for the address of s, and the messages.
func runCrawl(t *testing.T, code int, s *site, args ...string) (string, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	args = append([]string{"crawl", "--delay", "0.1"}, args...)
	if got := run(args, strings.NewReader(""), &stdout, &stderr); got != code {
		t.Errorf("%q: exit code %d, wanted %d: %s", args, got, code, stderr.String())
	}
	if code != 0 && (stdout.String() != "" || stderr.String() == "") {
		t.Errorf("%q: output %q and message %q", args, stdout.String(), stderr.String())
	}
	return strings.ReplaceAll(stdout.String(), s.URL, "{}"), strings.ReplaceAll(stderr.String(), s.URL, "{}")
}

func same(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func contains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("%q does not contain %q", got, want)
	}
}

func TestCrawlText(t *testing.T) {
	s := newSite(t, map[string]string{
		"/":  `<a href=/b><b>B</b>ob<p>Cook</p></a><a>none</a>`,
		"/b": `<a href="/"><div>Go</div><div>home</div></a>`,
	})
	out, _ := runCrawl(t, 0, s, s.URL, "a", "--text", "--attr", "href")
	same(t, out, "{}/\tBob Cook\t/b\n{}/b\tGo home\t/\n")
	out, _ = runCrawl(t, 0, s, s.URL, "a", "--text", "--depth", "0")
	same(t, out, "{}/\tBob Cook\n{}/\tnone\n")
	runCrawl(t, 2, s, s.URL, "a", "--text", "--json")
}

func TestCrawlCircle(t *testing.T) {
	s := newSite(t, map[string]string{
		"/":  `<h1 id=x>One</h1><a href="/b#part">b</a><a href=c>c</a><a href="mailto:a@b.c">m</a>`,
		"/b": `<h1>Two</h1><h1>Two  b</h1><a href="/">home</a><a href="#x">self</a><a href=d>d</a>`,
		"/c": `<h1>Three</h1><a href=/b>b</a><a href=d>d</a>`,
		"/d": `<h1>Four</h1><a href=/e>e</a><a href=/>home</a>`,
		"/e": `<h1>Five</h1><a href=/>home</a>`,
	})
	const one, two = "{}/\tOne\n", "{}/b\tTwo\n{}/b\tTwo b\n{}/c\tThree\n"
	out, _ := runCrawl(t, 0, s, s.URL, "h1")
	same(t, out, one+two+"{}/d\tFour\n")
	s.expect(t, "/robots.txt", "/", "/b", "/c", "/d")

	out, _ = runCrawl(t, 0, s, s.URL+"/#top", "h1", "--depth", "9")
	same(t, out, one+two+"{}/d\tFour\n{}/e\tFive\n")
	s.expect(t, "/robots.txt", "/", "/b", "/c", "/d", "/e")

	out, _ = runCrawl(t, 0, s, s.URL, "h1", "--depth", "0")
	same(t, out, one)
	s.expect(t, "/robots.txt", "/")

	out, notes := runCrawl(t, 0, s, s.URL, "h1", "--max-pages", "2")
	same(t, out, one+"{}/b\tTwo\n{}/b\tTwo b\n")
	contains(t, notes, "limit of 2 pages, with 2 more")
	s.expect(t, "/robots.txt", "/", "/b")

	out, _ = runCrawl(t, 0, s, s.URL, "h1", "--attr", "id")
	same(t, out, "{}/\tx\n")
	out, _ = runCrawl(t, 0, s, s.URL, "h1", "--html", "--depth", "0")
	same(t, out, "{}/\t<h1 id=\"x\">One</h1>\n")
	out, _ = runCrawl(t, 0, s, s.URL, "h1", "--json", "--depth", "1")
	var list []map[string]any
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list) != 4 {
		t.Fatal(err, out)
	}
	same(t, fmt.Sprint(list[0]), `map[attrs:map[id:x] html:<h1 id="x">One</h1> tag:h1 text:One url:{}/]`)
	same(t, fmt.Sprint(list[3]["url"]), "{}/c")
	out, _ = runCrawl(t, 0, s, s.URL, "h5", "--json", "--depth", "0")
	same(t, out, "[]\n")
}

func TestCrawlSites(t *testing.T) {
	other := newSite(t, map[string]string{"/": "<h1>Other</h1><a href=in>in</a>", "/in": "<h1>In</h1>"})
	s := newSite(t, map[string]string{
		"/":     `<a href="` + other.URL + `">o</a><a href=/hop>h</a><a href=/loop>l</a><a href=/old>o</a><a href=/new>n</a>`,
		"/hop":  ">" + other.URL + "/in",
		"/loop": ">/loop2", "/loop2": ">/loop",
		"/old": ">new#x", "/new": "<h1>New</h1>",
		"/away": ">" + other.URL,
	})
	out, notes := runCrawl(t, 0, s, s.URL, "h1")
	same(t, out, "{}/new\tNew\n")
	contains(t, notes, "{}/hop: redirects to another site")
	contains(t, notes, "{}/loop: redirects in a circle")
	s.expect(t, "/robots.txt", "/", "/hop", "/loop", "/loop2", "/old", "/new")
	other.expect(t)

	out, _ = runCrawl(t, 0, s, s.URL, "h1", "--any-site")
	same(t, strings.ReplaceAll(out, other.URL, "<>"), "<>/\tOther\n<>/in\tIn\n{}/new\tNew\n")
	s.expect(t, "/robots.txt", "/", "/hop", "/loop", "/loop2", "/old", "/new")
	other.expect(t, "/robots.txt", "/", "/in")

	// The start page moves the crawl to the other site, but the login stays.
	out, _ = runCrawl(t, 0, other, strings.Replace(s.URL, "//", "//me:secret@", 1)+"/away", "h1")
	same(t, out, "{}/\tOther\n{}/in\tIn\n")
	if !slices.Equal(s.users, []string{"me", "me"}) || !slices.Equal(other.users, []string{"", "", ""}) {
		t.Errorf("logins: %q and %q", s.users, other.users)
	}
	s.expect(t, "/robots.txt", "/away")
	other.expect(t, "/robots.txt", "/", "/in")
}

func TestCrawlFailures(t *testing.T) {
	s := newSite(t, map[string]string{
		"/":         `<base href="/x/"><a href=gone>g</a><a href=broken>b</a><a href=i.png>i</a><a href="http://[">w</a><a href=ok>k</a>`,
		"/x/broken": "!500", "/x/i.png": "<h1>image</h1>", "/x/ok": "<h1>Good</h1>", "/circle": ">/circle",
	})
	out, notes := runCrawl(t, 0, s, s.URL, "h1")
	same(t, out, "{}/x/ok\tGood\n")
	contains(t, notes, "{}/x/gone: the server answered 404")
	contains(t, notes, "{}/x/broken: the server answered 500")
	contains(t, notes, "{}/x/i.png: is not a web page")
	// Failed pages count too.
	out, _ = runCrawl(t, 0, s, s.URL, "h1", "--max-pages", "4")
	same(t, out, "")

	for _, format := range []string{"--html", "--json"} {
		_, notes = runCrawl(t, 1, s, s.URL+"/gone", "h1", format)
		contains(t, notes, "404")
	}
	_, notes = runCrawl(t, 1, s, s.URL+"/circle", "h1")
	contains(t, notes, "circle")
	s.Close()
	_, notes = runCrawl(t, 1, s, s.URL, "h1")
	contains(t, notes, "refused")
}

func TestCrawlRobots(t *testing.T) {
	s := newSite(t, map[string]string{
		"/robots.txt": "User-agent: *\nDisallow: /\n\nUser-agent: Soup\nCrawl-delay: 0.3\nDisallow: /no\n",
		"/":           `<a href=/no/1>1</a><a href=/%6eo>2</a><a href=/hop>3</a><a href=/yes>4</a>`,
		"/hop":        ">/no", "/yes": "<h1>Yes</h1>",
	})
	out, notes := runCrawl(t, 0, s, s.URL, "h1")
	same(t, out, "{}/yes\tYes\n")
	contains(t, notes, "robots.txt: 3")
	for i := 1; i < len(s.times); i++ {
		if wait := s.times[i].Sub(s.times[i-1]); wait < 290*time.Millisecond {
			t.Errorf("only %v before request %d", wait, i)
		}
	}
	s.expect(t, "/robots.txt", "/", "/hop", "/yes")
	_, notes = runCrawl(t, 1, s, s.URL+"/no", "h1")
	contains(t, notes, "does not allow")
	s.expect(t, "/robots.txt")

	// A server that does not work has not given permission.
	s = newSite(t, map[string]string{"/robots.txt": "!503", "/": "<h1>x</h1>"})
	_, notes = runCrawl(t, 1, s, s.URL, "h1")
	contains(t, notes, "503")
	s.expect(t, "/robots.txt")

	// Neither the file nor the page is read twice if both redirect.
	other := newSite(t, map[string]string{"/robots.txt": "User-agent: *\nDisallow: /no", "/": "<h1>x</h1><a href=/no>n</a>"})
	s = newSite(t, map[string]string{"/robots.txt": ">" + other.URL + "/robots.txt", "/": ">" + other.URL})
	out, _ = runCrawl(t, 0, other, s.URL, "h1")
	same(t, out, "{}/\tx\n")
	s.expect(t, "/robots.txt", "/")
	other.expect(t, "/robots.txt", "/")

	s = newSite(t, map[string]string{"/robots.txt": ">/", "/": "<h1>x</h1>"})
	out, _ = runCrawl(t, 0, s, s.URL, "h1")
	same(t, out, "{}/\tx\n")
	s.expect(t, "/robots.txt", "/")
}

func TestRobotsRules(t *testing.T) {
	for _, test := range []struct{ rules, allowed, forbidden string }{
		{"", "/", ""},
		{"Disallow: /", "/", ""}, // for nobody
		{"User-agent: *\nDisallow:", "/", ""},
		{"\ufeffuser-agent : * # all\r\n DISALLOW : /a # x\r\n", "/ /b /A", "/a /ab /a/b"},
		{"User-agent: *\rDisallow: /a\rAllow: /a/b", "/a/b /a/bc", "/a /a/c"},
		{"User-agent: *\nDisallow: /a\nAllow: /a", "/a", ""},
		{"User-agent: *\nDisallow: /*.php$\nDisallow: /x*y*z", "/a.php?q /a.phpx /xzy", "/a.php /b/a.php.php /xyz /x1y2z3"},
		{"User-agent: *\nDisallow: /a$\nDisallow: /*?s=", "/ab /a/ /?t=1", "/a /b?s=1"},
		{"User-agent: *\nDisallow: /%7euser/\u00e9\nDisallow: /a%2fb", "/a/b", "/~user/%c3%a9 /a%2Fb"},
		{"User-agent: soup\nUser-agent: other\n\nDisallow: /a\nUser-agent: *\nDisallow: /b", "/b", "/a"},
		{"User-agent: soup\nDisallow: /a\nUser-agent: x\nDisallow: /b\nUser-agent: soup/2.0\nDisallow: /c", "/b", "/a /c"},
		{"User-agent: soupy\nDisallow: /a\nUser-agent: x\nCrawl-delay: 1\nUser-agent: *\nSitemap: /x\nDisallow: /b", "/a", "/b"},
	} {
		r := parseRobots(test.rules)
		for want, paths := range map[bool]string{true: test.allowed, false: test.forbidden} {
			for _, path := range strings.Fields(paths) {
				u, err := parseAddress(&url.URL{}, "http://h"+path)
				if err != nil {
					t.Fatal(err)
				}
				if r.allows(u) != want {
					t.Errorf("%q: allows %s: %v", test.rules, path, !want)
				}
			}
		}
	}
	for text, want := range map[string]time.Duration{"2.5": 2500 * time.Millisecond, "-1": 0, "x": 0, "NaN": 0, "Inf": 1e18} {
		if got := parseRobots("User-agent: *\nCrawl-delay: " + text).delay; got != want {
			t.Errorf("Crawl-delay %s: %v", text, got)
		}
	}
}

func TestParseAddress(t *testing.T) {
	base, _ := parseAddress(&url.URL{}, "HTTP://Example.com:80/dir/page?q#part")
	for link, want := range map[string]string{
		"":                       "http://example.com/dir/page?q",
		" a\nb ":                 "http://example.com/dir/ab",
		"../../x":                "http://example.com/x",
		"?a=1 2&b=\u00e9":        "http://example.com/dir/page?a=1%202&b=%C3%A9",
		"/100%/%7e%2f|%c3%a9":    "http://example.com/100%25/~%2F%7C%C3%A9",
		"//other.org":            "http://other.org/",
		"https://[::1]:443/":     "https://[::1]/",
		"http://example.com:81?": "http://example.com:81/?",
		"javascript:void(0)":     "",
		"http://":                "",
	} {
		got := ""
		if u, err := parseAddress(base, link); err == nil {
			got = u.String()
		}
		if got != want {
			t.Errorf("%q: got %q, wanted %q", link, got, want)
		}
	}
}

func TestCrawlWrongUse(t *testing.T) {
	const address = "http://127.0.0.1:1"
	check(t, "", 2, "needs an address and a selector", "crawl", "h1")
	check(t, "", 2, "needs a web address", "crawl", "page.html", "h1")
	check(t, "", 2, "--depth", "crawl", address, "h1", "--depth", "-1")
	check(t, "", 2, "--max-pages", "crawl", address, "h1", "--max-pages", "0")
	check(t, "", 2, "--delay", "crawl", address, "h1", "--delay", "0.09")
	check(t, "", 2, "--delay", "crawl", address, "h1", "--delay", "NaN")
	check(t, "", 2, "invalid value", "crawl", address, "h1", "--depth", "x")
	check(t, "", 2, "unknown option --depth", address, "h1", "--depth", "1")
	check(t, "", 2, "only one of", "crawl", address, "h1", "--html", "--json")
}
