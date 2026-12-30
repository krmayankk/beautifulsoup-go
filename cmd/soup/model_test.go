package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testKey = "test-SECRET-key" // does not look like a real one

type apiCall struct {
	method, path string
	header       http.Header
	body         string
}

// apiServer is a stand-in for the API that always answers the same. Without
// claude in the PATH, soup uses it.
func apiServer(t *testing.T, status int, header map[string]string, body string) *[]apiCall {
	t.Helper()
	calls := &[]apiCall{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		*calls = append(*calls, apiCall{r.Method, r.URL.Path, r.Header, string(data)})
		for name, value := range header {
			w.Header().Set(name, value)
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(s.Close)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", testKey)
	t.Setenv("ANTHROPIC_BASE_URL", s.URL+"/")
	t.Setenv("SOUP_MODEL", "")
	return calls
}

func askAPI(t *testing.T) (string, error) {
	t.Helper()
	m, err := findModel()
	if err != nil {
		t.Fatal(err)
	}
	return callModel(m, "PROMPT <é>")
}

func TestAPI(t *testing.T) {
	calls := apiServer(t, 200, nil, `{"type": "message", "content": [{"type": "thinking", "thinking": "hm", "text": "no"}, {"type": "text", "text": "{\"a\":"}, {"type": "text", "text": "1}"}]}`)
	for _, name := range []string{"", "my-model"} {
		t.Setenv("SOUP_MODEL", name)
		*calls = nil
		if reply, err := askAPI(t); err != nil || reply != `{"a":1}` {
			t.Errorf("%q, %v", reply, err)
		}
		if len(*calls) != 1 {
			t.Fatalf("%d requests", len(*calls))
		}
		c := (*calls)[0]
		if c.method != "POST" || c.path != "/v1/messages" || c.header.Get("x-api-key") != testKey ||
			c.header.Get("anthropic-version") != "2023-06-01" || c.header.Get("content-type") != "application/json" {
			t.Errorf("wrong request: %+v", c)
		}
		if name == "" {
			name = "claude-opus-5-6"
		}
		var body map[string]any
		if err := json.Unmarshal([]byte(c.body), &body); err != nil {
			t.Fatal(err)
		}
		message, _ := json.Marshal(body["messages"])
		if len(body) != 4 || body["model"] != name || body["max_tokens"] != 4000.0 || body["system"] != systemPrompt ||
			string(message) != `[{"content":"PROMPT \u003cé\u003e","role":"user"}]` {
			t.Errorf("wrong body: %s", c.body)
		}
		if strings.Contains(c.body, "SECRET") {
			t.Error("the key is in the body")
		}
	}
}

func TestAPIErrors(t *testing.T) {
	elsewhere := 0
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere++ }))
	defer other.Close()
	for _, test := range []struct {
		status     int
		body, want string
	}{
		{401, `{"error": {"message": "bad key ` + testKey + ` \u001b[2J"}}`, "status 401 Unauthorized: bad key [hidden] [2J"},
		{529, "", "status 529"},
		{500, strings.Repeat("x", 990) + " " + testKey + strings.Repeat("y", 5000), "xx [hidden]"},
		{307, "", "status 307"},
		{200, "<html>", "not an answer in JSON"},
		{200, "{}", "not an answer in JSON"},
	} {
		calls := apiServer(t, test.status, map[string]string{"Location": other.URL}, test.body)
		reply, err := askAPI(t)
		if err == nil || reply != "" || len(*calls) != 1 {
			t.Errorf("%d: %q, %v, %d requests", test.status, reply, err, len(*calls))
			continue
		}
		if m := err.Error(); !strings.Contains(m, test.want) || strings.Contains(m, "SECRET") || strings.ContainsFunc(m, isInvisible) || len(m) > 1200 {
			t.Errorf("%d: %q", test.status, m)
		}
	}
	if elsewhere > 0 {
		t.Error("a redirect was followed")
	}
}

func TestAPIAddress(t *testing.T) {
	for base, want := range map[string]string{
		"":                           "https://api.anthropic.com/v1/messages",
		"https://proxy.example/a/":   "https://proxy.example/a/v1/messages",
		"http://localhost:8080":      "http://localhost:8080/v1/messages",
		"http://127.0.0.2":           "http://127.0.0.2/v1/messages",
		"http://[::1]:80":            "http://[::1]:80/v1/messages",
		"HTTP://LOCALHOST":           "http://LOCALHOST/v1/messages",
		"http://evil.example":        "",
		"http://localhost.evil.test": "",
		"http://10.0.0.1":            "",
		"http://0.0.0.0":             "",
		"http://localhost@evil.test": "",
		"https://me:pw@a.example":    "",
		"https://a.example?x=1":      "",
		"https://":                   "",
		"ftp://localhost":            "",
		"localhost:8080":             "",
		"api.anthropic.com":          "",
	} {
		m, err := newAPI(base, testKey, "m")
		if want == "" {
			if err == nil || !strings.Contains(err.Error(), "https") {
				t.Errorf("%q: %v", base, err)
			}
		} else if err != nil || m.address != want {
			t.Errorf("%q: %+v, %v", base, m, err)
		}
	}
	if checkLoopback("", "10.0.0.1:80", nil) == nil || checkLoopback("", "127.0.0.1:80", nil) != nil || checkLoopback("", "[::1]:80", nil) != nil {
		t.Error("wrong check of connections")
	}
}

// All problems with the setup show before the page is requested.
func TestAskSetup(t *testing.T) {
	requests := 0
	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer proxy.Close()
	calls := apiServer(t, 200, nil, "{}")
	t.Setenv("http_proxy", proxy.URL)
	t.Setenv("HTTP_PROXY", proxy.URL)

	start := func(want string) {
		t.Helper()
		var out, problems strings.Builder
		code := run([]string{"ask", shopAddress, "x"}, strings.NewReader("y\n"), &out, &problems)
		if code != 1 || out.String() != "" || problems.String() != want {
			t.Errorf("exit code %d, %q, %q", code, out.String(), problems.String())
		}
	}
	t.Setenv("ANTHROPIC_BASE_URL", "http://evil.example.com")
	_, err := newAPI("http://evil.example.com", testKey, "m")
	start("soup: " + err.Error() + "\n")

	t.Setenv("ANTHROPIC_API_KEY", " ")
	start(errNoModel.Error() + "\n")
	lines := strings.Split(errNoModel.Error(), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "claude") || !strings.Contains(lines[0], "log in") || !strings.Contains(lines[1], "ANTHROPIC_API_KEY") {
		t.Errorf("%q", lines)
	}
	check(t, "", 0, usage, "ask", "--help")
	if requests+len(*calls) > 0 {
		t.Errorf("%d pages and %d answers were requested", requests, len(*calls))
	}
}

// With claude in the PATH the key is never used, even if claude fails.
func TestClaudeComesFirst(t *testing.T) {
	calls := apiServer(t, 200, nil, `{"content": [{"type": "text", "text": "from the API"}]}`)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := os.Symlink(self, filepath.Join(folder, "claude")); err != nil {
		t.Skip("the stand-in for claude needs a link")
	}
	if err := os.WriteFile(filepath.Join(folder, "answer-000"), []byte("from claude"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder)
	t.Setenv("SOUP_TEST_COMMAND", "1")
	t.Setenv("SOUP_TEST_CLAUDE", folder)
	t.Setenv("SOUP_MODEL", "my-model")
	if reply, err := askAPI(t); err != nil || reply != "from claude" {
		t.Errorf("%q, %v", reply, err)
	}
	if _, err := askAPI(t); err == nil { // there is no second answer
		t.Error("the failure of claude is hidden")
	}
	if len(*calls) > 0 {
		t.Error("the key was used")
	}
	var call modelCall
	data, _ := os.ReadFile(filepath.Join(folder, "call-000"))
	if json.Unmarshal(data, &call); len(call.Args) == 0 || call.Args[len(call.Args)-1] != "--model=my-model" {
		t.Errorf("claude got %q", call.Args)
	}
	if strings.Contains(string(data), "SECRET") {
		t.Error("claude got the key as an argument or input")
	}
}
