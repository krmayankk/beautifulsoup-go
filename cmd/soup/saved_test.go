package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	fruitLinks = `{"selector": "li > a", "show": "text and attribute", "attribute": "href"}`
	fruitNames = `{"selector": "li a", "show": "text"}`
)

// savedIn returns the path and content of the file with saved commands in home.
// There must be no other file.
func savedIn(t *testing.T, home string) (path, content string) {
	t.Helper()
	filepath.WalkDir(home, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if d.IsDir() {
			return nil
		}
		if path != "" || d.Name() != "saved.json" || filepath.Base(filepath.Dir(p)) != "soup" {
			t.Errorf("unexpected file %s", p)
		}
		path = p
		return nil
	})
	if path == "" {
		return "", ""
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("%s has the rights %v", path, info.Mode())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, string(data)
}

func TestSave(t *testing.T) {
	home := t.TempDir()
	const wish = "fruit, my key is sk-ant-api03-SECRET"
	for _, typed := range []string{"y\n", "y\n\n", "y\n../x\n\n", "y\n../x\n"} {
		a := soupWith(t, home, shopPages, typed, []string{fruitLinks}, "ask", shopAddress, wish)
		if path, _ := savedIn(t, home); a.code != 0 || path != "" {
			t.Errorf("%q: exit code %d, saved in %q", typed, a.code, path)
		}
	}

	a := soupWith(t, home, shopPages, "y\n-x\nfruit\n", []string{fruitLinks}, "ask", shopAddress, wish)
	const end = "Save it under a name? (Enter for no) " + nameRule + "\nSave it under a name? (Enter for no) Saved. This repeats it without a model: soup run fruit\n"
	if a.code != 0 || !strings.HasSuffix(a.out, end) || a.err != "" {
		t.Errorf("exit code %d, %q\n%s", a.code, a.err, a.out)
	}
	_, content := savedIn(t, home)
	const want = `{
  "commands": {
    "fruit": {
      "address": "http://shop.example.com/",
      "wish": "fruit, my key is [hidden]",
      "selector": "li > a",
      "show": "text and attribute",
      "attribute": "href"
    }
  }
}
`
	if content != want {
		t.Errorf("saved %s", content)
	}

	// A name that is taken.
	a = soupWith(t, home, shopPages, "y\nfruit\nn\n\n", []string{fruitNames}, "ask", shopAddress, "x")
	if _, now := savedIn(t, home); a.code != 0 || now != want || !strings.HasSuffix(a.out, "Replace the saved fruit? [y/n] Save it under a name? (Enter for no) ") {
		t.Errorf("exit code %d, saved %s\n%s", a.code, now, a.out)
	}
	a = soupWith(t, home, shopPages, "y\nfruit\n", []string{fruitNames}, "ask", shopAddress, "x")
	if _, now := savedIn(t, home); a.code != 0 || now != want {
		t.Errorf("exit code %d, saved %s", a.code, now)
	}
	a = soupWith(t, home, shopPages, "y\nfruit\ny\n", []string{fruitNames}, "ask", shopAddress, "x")
	if _, now := savedIn(t, home); a.code != 0 || strings.Contains(now, "href") || !strings.Contains(now, `"li a"`) {
		t.Errorf("exit code %d, saved %s", a.code, now)
	}
}

func TestRunSaved(t *testing.T) {
	home := t.TempDir()
	for name, reply := range map[string]string{
		"links": fruitLinks, "Käufe_2-x": fruitNames, "html": `{"selector": "li", "show": "html"}`,
		"json": `{"selector": "h1", "show": "json"}`, "hrefs": `{"selector": "a", "show": "attribute", "attribute": "href"}`,
	} {
		if a := soupWith(t, home, shopPages, "y\n"+name+"\n", []string{reply}, "ask", shopAddress, "x"); a.code != 0 {
			t.Fatalf("exit code %d, %q\n%s", a.code, a.err, a.out)
		}
		saved, err := parseAnswer(reply)
		if err != nil {
			t.Fatal(err)
		}
		// soupWith accepts no invisible characters, but the results may have them.
		pages := map[string]string{shopAddress: strings.NewReplacer("\x1b", "", "\u202e", "").Replace(shop)}
		want := soupWith(t, home, pages, "", nil, saved.command(shopAddress)...)
		got := soupWith(t, home, pages, "", nil, "run", name)
		if got.code != 0 || got.out == "" || got.out != want.out || got.err != "" || len(got.calls) > 0 || len(got.requests) != 1 {
			t.Errorf("%s: exit code %d, %q\n%q, wanted\n%q", name, got.code, got.err, got.out, want.out)
		}
	}

	a := soupWith(t, home, shopPages, "", nil, "run", "nobody")
	if a.code != 1 || a.out != "" || len(a.requests) > 0 || !strings.Contains(a.err, `"nobody", only: Käufe_2-x, hrefs, html, json, links`) {
		t.Errorf("exit code %d, %q", a.code, a.err)
	}
	for _, args := range [][]string{{"run"}, {"run", "links", "html"}, {"run", "--json"}} {
		if a := soupWith(t, home, shopPages, "", nil, args...); a.code != 2 || a.out != "" || a.err == "" || len(a.requests) > 0 {
			t.Errorf("%q: exit code %d, %q", args, a.code, a.err)
		}
	}
	if a := soupWith(t, t.TempDir(), nil, "", nil, "run", "x"); a.code != 1 || !strings.Contains(a.err, "no other") {
		t.Errorf("exit code %d, %q", a.code, a.err)
	}
	check(t, "", 0, usage, "run", "--help")
}

func TestRunAsksAgain(t *testing.T) {
	home := t.TempDir()
	if a := soupWith(t, home, shopPages, "y\nfruit\n", []string{fruitLinks}, "ask", shopAddress, "all the fruit"); a.code != 0 {
		t.Fatal(a.err)
	}
	_, old := savedIn(t, home)
	// A match without the attribute prints nothing, so it does not count.
	pages := map[string]string{shopAddress: `<ul><li><a>Plum</a></ul><p><a href=/new>Fig</a>`}
	const question = "fruit finds nothing any more on http://shop.example.com/\nAsk again? [y/n] "
	const reply = `{"selector": "p a", "show": "text"}`

	for _, typed := range []string{"", "n\n"} {
		a := soupWith(t, home, pages, typed, nil, "run", "fruit")
		if a.code != 1 || a.out != "" || a.err != question || len(a.calls) > 0 {
			t.Errorf("%q: exit code %d, %q, %q", typed, a.code, a.out, a.err)
		}
	}
	if a := soupWith(t, home, pages, "y\nn\n\n", []string{reply}, "run", "fruit"); a.code != 1 || a.out != "" {
		t.Errorf("exit code %d, %q", a.code, a.out)
	}
	for _, typed := range []string{"y\ny\n", "y\ny\nn\n"} {
		if a := soupWith(t, home, pages, typed, []string{reply}, "run", "fruit"); a.code != 0 || a.out != "" {
			t.Errorf("%q: exit code %d, %q", typed, a.code, a.out)
		}
	}
	if _, now := savedIn(t, home); now != old {
		t.Errorf("replaced without a yes: %s", now)
	}

	a := soupWith(t, home, pages, "y\ny\ny\n", []string{reply}, "run", "fruit")
	if a.code != 0 || a.out != "" || len(a.calls) != 1 || len(a.requests) != 1 || !strings.HasPrefix(a.err, question) ||
		!strings.Contains(a.err, "Is that right? [y/n] Replace the saved fruit? [y/n] Saved.") || strings.Contains(a.err, "under a name") {
		t.Fatalf("exit code %d, %d calls, requests %q, %q, %q", a.code, len(a.calls), a.requests, a.out, a.err)
	}
	for _, part := range []string{"all the fruit", `"li > a"`, "finds nothing any more", "Fig"} {
		if !strings.Contains(a.calls[0].Input, part) {
			t.Errorf("%q is missing in %q", part, a.calls[0].Input)
		}
	}
	if a := soupWith(t, home, pages, "", nil, "run", "fruit"); a.code != 0 || a.out != "Fig\n" {
		t.Errorf("exit code %d, %q, %q", a.code, a.out, a.err)
	}

	// A page that cannot be loaded has not changed.
	if a := soupWith(t, home, nil, "y\n", nil, "run", "fruit"); a.code != 1 || a.out != "" || !strings.Contains(a.err, "404") || strings.Contains(a.err, "Ask again") {
		t.Errorf("exit code %d, %q, %q", a.code, a.out, a.err)
	}
}

func TestBrokenSavedFile(t *testing.T) {
	home := t.TempDir()
	if a := soupWith(t, home, shopPages, "y\nfruit\n", []string{fruitLinks}, "ask", shopAddress, "x"); a.code != 0 {
		t.Fatal(a.err)
	}
	path, good := savedIn(t, home)
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, content := range []string{"", "{broken", "null", "[]", "{}", good + "{}", `{"commands": {"../x": {}}}`, strings.Replace(good, `"show"`, `"other"`, 1)} {
		write(content)
		run := soupWith(t, home, shopPages, "", nil, "run", "fruit")
		ask := soupWith(t, home, shopPages, "y\nnew\n", []string{fruitLinks}, "ask", shopAddress, "x")
		for _, a := range []asked{run, ask} {
			if a.code != 1 || !strings.Contains(a.err, path+" is broken") {
				t.Errorf("%q: exit code %d, %q", content, a.code, a.err)
			}
		}
		if _, now := savedIn(t, home); now != content {
			t.Errorf("%q was overwritten: %q", content, now)
		}
	}

	// A command that somebody changed has to pass the same checks as a new one.
	for from, to := range map[string]string{
		"li > a": "li >", `"href"`: `"--render"`, "text and attribute": "--render", "http://shop.example.com/": "page.html",
	} {
		write(strings.Replace(good, from, to, 1))
		if a := soupWith(t, home, shopPages, "", nil, "run", "fruit"); a.code != 1 || !strings.Contains(a.err, path+" cannot be used") || len(a.requests) > 0 {
			t.Errorf("%s: exit code %d, %q", to, a.code, a.err)
		}
	}
	write(strings.Replace(good, "shop.example.com", "10.0.0.5", 1))
	if a := soupWith(t, home, shopPages, "", nil, "run", "fruit"); a.code != 1 || !strings.Contains(a.err, "public") || len(a.requests) > 0 {
		t.Errorf("exit code %d, %q", a.code, a.err)
	}
}

func TestIsName(t *testing.T) {
	for _, name := range []string{"a", "7", "Käufe_2-x", "日本語", "हिन्दी", "٣", strings.Repeat("é", 64)} {
		if !isName(name) {
			t.Errorf("%q is refused", name)
		}
	}
	for _, name := range []string{"", "-a", "_a", "a b", "a/b", "a.b", "..", "a\u200bb", "a\x1b", "\u0301a", "a\xff", "$a", "sk-ant-api03-x", strings.Repeat("a", 65)} {
		if isName(name) {
			t.Errorf("%q is accepted", name)
		}
	}
}
