package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const (
	defaultModel = "claude-opus-5-6" // for the API; claude has its own
	defaultAPI   = "https://api.anthropic.com"
	maxTokens    = 4000 // of one answer
	askTimeout   = 3 * time.Minute
)

// errNoModel says how to set up a model, with one way on each line.
var errNoModel = errors.New(`soup ask needs a model. Either install Claude Code and start its command claude once to log in,
or set the environment variable ANTHROPIC_API_KEY to a key for the Anthropic API.`)

// model answers one prompt.
type model interface {
	answer(ctx context.Context, prompt string) (string, error)
	String() string
}

// findModel returns the installed claude, or only without it the API if there is a
// key. So the key never stands in for a claude that fails.
func findModel() (model, error) {
	name := strings.TrimSpace(os.Getenv("SOUP_MODEL"))
	path, err := exec.LookPath("claude")
	if err == nil {
		return &claudeCommand{path, name}, nil
	}
	if errors.Is(err, exec.ErrDot) {
		return nil, errors.New("the command claude is in a folder that the PATH does not name in full, so it is not started")
	}
	key := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY"))
	if key == "" {
		return nil, errNoModel
	}
	if name == "" {
		name = defaultModel
	}
	return newAPI(strings.TrimSpace(os.Getenv("ANTHROPIC_BASE_URL")), key, name)
}

// callModel asks once.
func callModel(m model, prompt string) (string, error) {
	// If the user or the system ends this program, claude has to end and its
	// folder has to go too.
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	stopped, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()
	ctx, cancel := context.WithTimeout(stopped, askTimeout)
	defer cancel()

	reply, err := m.answer(ctx, prompt)
	switch {
	case err == nil:
		return reply, nil
	case stopped.Err() != nil:
		return "", errors.New("stopped")
	case ctx.Err() != nil:
		return "", fmt.Errorf("%v did not answer within %v minutes", m, askTimeout.Minutes())
	}
	return "", err
}

// claudeCommand is the installed command claude.
type claudeCommand struct {
	path string
	name string // of the model, or "" for that of claude
}

func (*claudeCommand) String() string { return "claude" }

// answer runs claude once, without any tools and in an empty folder.
func (m *claudeCommand) answer(ctx context.Context, prompt string) (string, error) {
	dir, err := os.MkdirTemp("", "soup-ask-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	args := []string{"-p", "--tools", "", "--strict-mcp-config", "--no-session-persistence",
		"--output-format", "text", "--system-prompt", systemPrompt}
	if m.name != "" {
		args = append(args, "--model="+m.name) // one word, so that it cannot be another option
	}
	c := exec.CommandContext(ctx, m.path, args...)
	// The environment stays as it is, because the login can be there. Go only
	// changes PWD to the new folder.
	c.Dir = dir
	c.WaitDelay = 2 * time.Second
	c.Stdin = strings.NewReader(prompt)
	var out, problems limitedBuffer
	c.Stdout, c.Stderr = &out, &problems
	if err := c.Run(); err != nil {
		message := safe(problems.String())
		if more := safe(out.String()); more != message {
			message = strings.TrimSpace(message + " " + more)
		}
		if message == "" {
			return "", fmt.Errorf("claude failed: %w", err)
		}
		return "", fmt.Errorf("claude failed (%w): %s", err, cut(message, 1000))
	}
	return out.String(), nil
}

// limitedBuffer keeps the start of what is written to it. That is more than any
// correct answer needs.
type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	const limit = 1 << 20
	b.Buffer.Write(p[:min(len(p), max(0, limit-b.Len()))])
	return len(p), nil
}

// api is the Messages API of Anthropic.
type api struct {
	address, key, name string
	http               *http.Client
}

func (*api) String() string { return "the Anthropic API" }

// newAPI checks the base address, or takes the usual one if it is empty. The key
// may only travel encrypted, or stay on this computer.
func newAPI(base, key, name string) (*api, error) {
	if base == "" {
		base = defaultAPI
	}
	u, err := url.Parse(base)
	// The address itself is not in the message, because it could contain a login.
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Scheme != "https" && !(u.Scheme == "http" && isThisComputer(u.Hostname())) {
		return nil, errors.New("ANTHROPIC_BASE_URL has to be an address with https:// and without a login, ? or #; http:// is only possible for localhost")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if u.Scheme == "http" {
		// Neither a proxy nor a strange meaning of localhost may lead elsewhere.
		transport.Proxy = nil
		transport.DialContext = (&net.Dialer{Timeout: 30 * time.Second, Control: checkLoopback}).DialContext
	}
	return &api{u.JoinPath("v1/messages").String(), key, name, &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func isThisComputer(host string) bool {
	ip, err := netip.ParseAddr(host)
	return strings.ToLower(host) == "localhost" || err == nil && ip.Unmap().IsLoopback()
}

func checkLoopback(_, address string, _ syscall.RawConn) error {
	if a, err := netip.ParseAddrPort(address); err != nil || !a.Addr().Unmap().IsLoopback() {
		return errors.New("without https://, the key may not leave this computer")
	}
	return nil
}

// answer sends one request.
func (m *api) answer(ctx context.Context, prompt string) (string, error) {
	type message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	body, err := json.Marshal(struct {
		Model     string    `json:"model"`
		MaxTokens int       `json:"max_tokens"`
		System    string    `json:"system"`
		Messages  []message `json:"messages"`
	}{m.name, maxTokens, systemPrompt, []message{{"user", prompt}}})
	if err != nil {
		return "", err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, m.address, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	r.Header.Set("x-api-key", m.key)
	r.Header.Set("anthropic-version", "2023-06-01")
	r.Header.Set("content-type", "application/json")
	response, err := m.http.Do(r)
	if err != nil {
		if e := (*url.Error)(nil); errors.As(err, &e) {
			err = e.Err // without the address
		}
		return "", fmt.Errorf("%v cannot be reached: %w", m, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("the answer of %v broke off: %w", m, err)
	}

	if response.StatusCode != http.StatusOK {
		var problem struct {
			Error struct{ Message string }
		}
		text := string(data)
		if json.Unmarshal(data, &problem) == nil && problem.Error.Message != "" {
			text = problem.Error.Message
		}
		status := strings.TrimSpace(fmt.Sprint(response.StatusCode, " ", http.StatusText(response.StatusCode)))
		// The key has to be hidden before the text is cut, or a part could stay.
		if text = cut(safe(text), 1000); text != "" {
			status += ": " + text
		}
		return "", fmt.Errorf("%v refused with status %s", m, status)
	}
	var reply struct {
		Content []struct{ Type, Text string }
	}
	if err := json.Unmarshal(data, &reply); err != nil || reply.Content == nil {
		return "", fmt.Errorf("%v sent something that is not an answer in JSON", m)
	}
	var text strings.Builder
	for _, part := range reply.Content {
		if part.Type == "text" {
			text.WriteString(part.Text)
		}
	}
	return text.String(), nil
}
