package main

import (
	"bytes"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMain lets a test start this program as a process of its own.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "claude" {
		standIn()
	}
	if os.Getenv("SOUP_TEST_COMMAND") != "" {
		main()
	}
	os.Exit(m.Run())
}

// needBrowser skips the test without a browser. Otherwise it checks at the end
// that no file and no process of the browser is left.
func needBrowser(t *testing.T) (temp string) {
	t.Helper()
	if _, err := findBrowser(); err != nil {
		t.Skip(err)
	}
	return cleanTemp(t)
}

func cleanTemp(t *testing.T) string {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp)
	t.Cleanup(func() {
		if left, err := os.ReadDir(temp); err != nil || len(left) > 0 {
			t.Errorf("files left behind: %v %v", left, err)
		}
		processes, _ := filepath.Glob("/proc/[0-9]*/cmdline")
		for _, name := range processes {
			if line, _ := os.ReadFile(name); bytes.Contains(line, []byte(temp)) {
				t.Errorf("process left behind: %q", line)
			}
		}
	})
	return temp
}

// The tests only open their own pages, and many containers have no sandbox.
func rendered(args ...string) []string { return append(args, "--render", "--no-sandbox") }

const lateList = `<h1>List</h1><ul id=l></ul><script>
	setTimeout(() => { l.innerHTML = '<li><a href=/a>a</a><li><a href=/no/x>b</a>' }, 700)</script>`

func TestRenderPage(t *testing.T) {
	needBrowser(t)
	s := newSite(t, map[string]string{
		"/":        lateList,
		"/basic":   `<noscript><h1>no</h1></noscript><h1>x</h1><script>document.querySelector("h1").textContent = "sum " + (1 + 1)</script>`,
		"/move":    ">/basic",
		"/script":  `<h1>old</h1><script>location = "/basic"</script>`,
		"/dialog":  `<h1>x</h1><script>alert(1); document.querySelector("h1").textContent = confirm("?")</script>`,
		"/missing": "!404",
	})
	check(t, "", 0, "", rendered(s.URL+"/", "li")...)
	check(t, "", 0, "a\nb\n", rendered(s.URL+"/", "li", "--wait", "li a")...)
	check(t, "", 1, `".never" after 500ms`, rendered(s.URL+"/", "h1", "--wait", ".never", "--wait-timeout", "0.5")...)
	check(t, "", 0, "sum 2\n", rendered(s.URL+"/basic", "h1")...)
	check(t, "", 0, "sum 2\n", rendered(s.URL+"/move", "h1")...)
	check(t, "", 0, "sum 2\n", rendered(s.URL+"/script", "h1")...)
	check(t, "", 0, "true\n", rendered(s.URL+"/dialog", "h1")...)
	check(t, "", 1, "404", rendered(s.URL+"/missing", "h1")...)
	s.Close()
	check(t, "", 1, "could not open", rendered(s.URL+"/", "h1")...)
}

func TestRenderFile(t *testing.T) {
	needBrowser(t)
	name := filepath.Join(t.TempDir(), "a #1%?.html")
	for page, want := range map[string]string{
		"<p id=p>old</p><script>p.textContent = 'caf\u00e9'</script>":                "caf\u00e9\n",
		"<meta charset=shift_jis><p id=p>\x93\xfa</p><script>p.append('!')</script>": "\u65e5!\n",
	} {
		if err := os.WriteFile(name, []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}
		check(t, "", 0, want, rendered(name, "p")...)
	}
	check(t, "", 1, "there is no file", rendered(name+"x", "p")...)
}

func TestRenderLogin(t *testing.T) {
	needBrowser(t)
	other := newSite(t, map[string]string{"/x.js": ""})
	s := newSite(t, map[string]string{"/": `<h1>x</h1><script src="` + other.URL + `/x.js"></script>`})
	address := strings.Replace(s.URL, "://", "://me:secret@", 1)
	check(t, "", 0, "x\n", rendered(address, "h1")...)
	if !slices.Equal(s.users, []string{"me"}) || !slices.Equal(other.users, []string{""}) {
		t.Errorf("logins sent: %q, to the other site: %q", s.users, other.users)
	}
}

func TestRenderCrawl(t *testing.T) {
	needBrowser(t)
	other := newSite(t, map[string]string{"/": "<h1>Other</h1>"})
	s := newSite(t, map[string]string{
		"/robots.txt": "User-agent: *\nDisallow: /no",
		"/":           lateList,
		// None of these ways may lead around the rules.
		"/a": `<h1>A</h1><a href=/>back</a><a href=/move>m</a><a href=/script>s</a><a href=/b>b</a><a href=/out>o</a>
			<link rel=prefetch href=/no/prefetch><iframe src=/no/frame></iframe>
			<a id=n href=/no/click target=_blank></a><form id=f action=/no/form target=_blank></form>
			<script type=speculationrules>{"prerender":[{"urls":["/no/prerender"]}],"prefetch":[{"urls":["/no/speculation"]}]}</script>
			<script>open("/no/popup"); n.click(); f.submit(); open("` + other.URL + `/")</script>`,
		"/move":   ">/b",
		"/script": `<h1>Script</h1><script>location = "/no/script"</script>`,
		"/b":      `<h1>B</h1><a href=/a>a</a><script>location.reload()</script>`,
		"/out":    `<h1>Out</h1><meta http-equiv=refresh content="0;url=` + other.URL + `/">`,
	})
	out, notes := runCrawl(t, 0, s, rendered(s.URL+"/", "h1", "--depth", "5", "--wait", "a")...)
	if want := "{}/\tList\n{}/a\tA\n{}/b\tB\n"; out != want {
		t.Errorf("got  %q\nwant %q", out, want)
	}
	if !strings.Contains(notes, "another site") {
		t.Errorf("notes: %s", notes)
	}
	s.expect(t, "/robots.txt", "/", "/a", "/move", "/b", "/script", "/out")
	other.expect(t)

	out, notes = runCrawl(t, 0, s, rendered(s.URL+"/", "h1", "--depth", "0", "--wait", ".never", "--wait-timeout", "0.3")...)
	if out != "{}/\tList\n" || !strings.Contains(notes, ".never") {
		t.Errorf("got %q and %q", out, notes)
	}
}

func TestRenderSlowPage(t *testing.T) {
	needBrowser(t)
	old := web
	defer func() { web = old }()
	web = &client{http: http.Client{Timeout: 3 * time.Second}, maxSize: 1 << 20}
	name := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(name, []byte("<p>x<script>setTimeout(() => { for (;;); }, 150)</script>"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(t, "", 1, "does not react", rendered(name, "p", "--wait", "b")...)
}

// A signal ends the browser too and removes its files.
func TestRenderInterrupted(t *testing.T) {
	temp := needBrowser(t)
	if runtime.GOOS == "windows" {
		t.Skip("programs cannot send this signal on Windows")
	}
	s := newSite(t, map[string]string{"/": "<h1>x</h1>"})
	c := exec.Command(os.Args[0], rendered(s.URL+"/", "h1", "--wait", ".never", "--wait-timeout", "60")...)
	c.Env = append(os.Environ(), "SOUP_TEST_COMMAND=1")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	for start := time.Now(); time.Since(start) < 30*time.Second; time.Sleep(50 * time.Millisecond) {
		s.mu.Lock()
		open := len(s.asked) > 0
		s.mu.Unlock()
		if open {
			break
		}
	}
	if files, _ := os.ReadDir(temp); len(files) != 1 {
		t.Errorf("the browser does not use one temporary folder: %v", files)
	}
	c.Process.Signal(os.Interrupt)
	if c.Wait(); c.ProcessState.ExitCode() != 130 {
		t.Errorf("ended with %v", c.ProcessState)
	}
}

func TestRenderWrongUse(t *testing.T) {
	check(t, "", 2, "only possible with --render", "x.html", "a", "--wait", "b")
	check(t, "", 2, "only possible with --render", "x.html", "a", "--no-sandbox")
	check(t, "", 2, "only possible with --wait", "x.html", "a", "--render", "--wait-timeout", "3")
	check(t, "", 2, "above 0", "x.html", "a", "--render", "--wait", "b", "--wait-timeout", "0")
	check(t, "", 2, "--wait:", "x.html", "a", "--render", "--wait", "b >")
	check(t, "", 2, "needs a file or a web address", "a", "--render")
}

func TestFindBrowser(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("elsewhere a browser can be in other places than PATH")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("SOUP_BROWSER", "")
	s := newSite(t, map[string]string{"/": "<h1>x</h1>"})
	check(t, "", 1, "Google Chrome or Chromium", s.URL, "h1", "--render")
	check(t, "", 1, "Google Chrome or Chromium", "crawl", s.URL, "h1", "--render")
	s.expect(t)
	for _, name := range []string{"chromium-browser", "chromium", "google-chrome-stable", "google-chrome", "mine"} {
		want := filepath.Join(dir, name)
		if err := os.WriteFile(want, nil, 0o700); err != nil {
			t.Fatal(err)
		}
		if name == "mine" {
			t.Setenv("SOUP_BROWSER", want)
		}
		if got, err := findBrowser(); got != want {
			t.Errorf("found %q (%v), wanted %q", got, err, want)
		}
	}
	t.Setenv("SOUP_BROWSER", filepath.Join(dir, "gone"))
	check(t, "", 1, "SOUP_BROWSER", s.URL, "h1", "--render")
}

func TestUsualPlaces(t *testing.T) {
	env := func(name string) string { return "<" + name + ">" }
	for system, want := range map[string]string{
		"darwin":  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"windows": `<ProgramFiles>\Google\Chrome\Application\chrome.exe`,
	} {
		if got := usualPlaces(system, env); !slices.Contains(got, want) {
			t.Errorf("%s: %q is not in %q", system, want, got)
		}
	}
	if got := usualPlaces("linux", env); len(got) > 0 {
		t.Errorf("linux: %q", got)
	}
}

// A browser that cannot start says why, and its sandbox is only off if wanted.
func TestBrowserFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	cleanTemp(t)
	dir := t.TempDir()
	fake := filepath.Join(dir, "fake")
	script := "#!/bin/sh\necho \"$@\" >'" + dir + "/args'\necho 'No usable sandbox!' >&2\nexit 3\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOUP_BROWSER", fake)
	const address = "http://127.0.0.1:1"
	for _, off := range []bool{false, true} {
		args := []string{address, "h1", "--render"}
		if off {
			args = append(args, "--no-sandbox")
		}
		check(t, "", 1, "exit status 3", args...)
		check(t, "", 1, "No usable sandbox!", args...)
		if !off {
			check(t, "", 1, "--no-sandbox", args...)
		}
		got, err := os.ReadFile(filepath.Join(dir, "args"))
		if err != nil {
			t.Fatal(err)
		}
		words := strings.Fields(string(got))
		if !slices.Contains(words, "--headless") || slices.Contains(words, "--no-sandbox") != off {
			t.Errorf("started with %q", words)
		}
	}
}
