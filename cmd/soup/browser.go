package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// browserNames are the programs to look for in PATH.
var browserNames = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"}

// findBrowser returns the path of the installed Chrome or Chromium.
func findBrowser() (string, error) {
	if name := os.Getenv("SOUP_BROWSER"); name != "" {
		path, err := exec.LookPath(name)
		if err != nil {
			return "", fmt.Errorf("the browser in SOUP_BROWSER, which should be Chrome or Chromium, cannot be used: %w", err)
		}
		return path, nil
	}
	for _, name := range browserNames {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	for _, path := range usualPlaces(runtime.GOOS, os.Getenv) {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", errors.New("--render needs Google Chrome or Chromium, but neither was found; install one of them, or name its program in the environment variable SOUP_BROWSER")
}

// usualPlaces returns where the browsers are on systems that do not put them
// into PATH.
func usualPlaces(system string, env func(string) string) []string {
	var list []string
	switch system {
	case "darwin":
		for _, dir := range []string{"", env("HOME")} {
			list = append(list,
				dir+"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
				dir+"/Applications/Chromium.app/Contents/MacOS/Chromium")
		}
	case "windows":
		for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			if dir := env(name); dir != "" {
				list = append(list,
					dir+`\Google\Chrome\Application\chrome.exe`,
					dir+`\Chromium\Application\chrome.exe`)
			}
		}
	}
	return list
}

// browser is a running Chrome or Chromium without a window. It is controlled
// with the Chrome DevTools Protocol: messages in JSON, each with a zero byte
// behind it, through two pipes. Only one goroutine may use it, except for close.
type browser struct {
	dir       string // holds the profile and everything else that it writes
	noSandbox bool
	userAgent string

	command  *exec.Cmd
	exited   chan struct{} // closed when the program has ended
	stderr   tail
	allGone  chan struct{} // closed when no process has the stderr any more
	in       *os.File
	out      *os.File
	messages chan message // closed when nothing more can come
	lastID   int

	closing   chan struct{}
	closeOnce sync.Once
	signaled  atomic.Bool // whether a signal is ending the program
}

// message is an answer, which has an ID, or an event, which has a method.
type message struct {
	ID        int             `json:"id"`
	SessionID string          `json:"sessionId"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	Result    json.RawMessage `json:"result"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error"`
}

var (
	errBrowserGone = errors.New("the browser has stopped")
	errNoAnswer    = errors.New("the browser does not answer")
)

// preferences keep the browser from loading pages that nobody opened yet.
const preferences = `{"net":{"network_prediction_options":2}}`

// startBrowser starts the browser with a new, empty profile. Whoever calls it
// has to call close, but a signal that ends this program does so too.
func startBrowser(noSandbox bool) (_ *browser, err error) {
	path, err := findBrowser()
	if err != nil {
		return nil, err
	}
	b := &browser{
		noSandbox: noSandbox,
		exited:    make(chan struct{}),
		allGone:   make(chan struct{}),
		messages:  make(chan message),
		closing:   make(chan struct{}),
	}
	// From here on, nothing may end the program without a call of close.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	if !signal.Ignored(syscall.SIGHUP) {
		signal.Notify(signals, syscall.SIGHUP)
	}
	// Otherwise a closed output, as in "soup ... | head -1", would end it.
	brokenPipe := make(chan os.Signal, 1)
	signal.Notify(brokenPipe, syscall.SIGPIPE)
	stopSignals := func() { signal.Stop(signals); signal.Stop(brokenPipe) }

	if b.dir, err = os.MkdirTemp("", "soup-"); err != nil {
		stopSignals()
		return nil, err
	}
	if err := b.start(path); err != nil {
		os.RemoveAll(b.dir)
		stopSignals()
		return nil, fmt.Errorf("the browser %s could not be started: %w", path, err)
	}
	go func() {
		select {
		case <-signals:
			b.signaled.Store(true)
			b.end()
			os.Exit(130)
		case <-b.closing:
			stopSignals()
		}
	}()

	var version struct{ UserAgent string }
	if err := b.hello(&version); err != nil {
		b.close()
		return nil, fmt.Errorf("the browser %s could not be started: %w", path, err)
	}
	b.userAgent = version.UserAgent + " " + userAgent + "/1.0 (command line tool)"
	return b, nil
}

func (b *browser) start(path string) error {
	profile := filepath.Join(b.dir, "p")
	if err := os.MkdirAll(filepath.Join(profile, "Default"), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(profile, "Default", "Preferences"), []byte(preferences), 0o600); err != nil {
		return err
	}
	// The browser starts helpers that are out of the reach of killAll and end by
	// themselves a little later. They all inherit this pipe.
	stderr, theirStderr, err := os.Pipe()
	if err != nil {
		return err
	}
	defer theirStderr.Close()
	go func() {
		io.Copy(&b.stderr, stderr)
		stderr.Close()
		close(b.allGone)
	}()
	theirIn, ourOut, err := os.Pipe()
	if err != nil {
		return err
	}
	defer theirIn.Close()
	ourIn, theirOut, err := os.Pipe()
	if err != nil {
		ourOut.Close()
		return err
	}
	defer theirOut.Close()

	args := []string{
		"--headless", "--remote-debugging-pipe", "--user-data-dir=" + profile,
		"--no-first-run", "--no-default-browser-check", "--disable-default-apps",
		"--disable-extensions", "--disable-sync", "--disable-component-update",
		"--disable-background-networking", "--disable-breakpad", "--mute-audio",
		"--password-store=basic", "--use-mock-keychain",
		"--disable-dev-shm-usage", // too small in many containers
		"--disable-features=HttpsUpgrades", "--window-size=1280,1024",
	}
	if b.noSandbox {
		args = append(args, "--no-sandbox")
	}
	b.command = exec.Command(path, args...)
	b.command.Stderr = theirStderr
	b.command.Env = append(os.Environ(),
		"TMPDIR="+b.dir, "TMP="+b.dir, "TEMP="+b.dir, "BREAKPAD_DUMP_LOCATION="+b.dir)
	passPipes(b.command, theirIn, theirOut)
	b.command.Args = append(b.command.Args, "about:blank")
	if err := b.command.Start(); err != nil {
		ourOut.Close()
		ourIn.Close()
		return err
	}
	b.in, b.out = ourIn, ourOut
	go func() {
		b.command.Wait()
		close(b.exited)
	}()
	go b.read()
	return nil
}

// hello waits until the browser answers for the first time.
func (b *browser) hello(version any) error {
	id, err := b.send("", "Browser.getVersion", nil)
	deadline := time.Now().Add(30 * time.Second)
	for err == nil {
		var m message
		if m, err = b.next(deadline); err == nil && m.ID == id {
			return json.Unmarshal(m.Result, version)
		}
	}
	if errors.Is(err, errBrowserGone) {
		select {
		case <-b.exited:
			err = fmt.Errorf("it ended at once (%v)", b.command.ProcessState)
		case <-time.After(time.Second):
		}
		select { // for all that it wrote
		case <-b.allGone:
		case <-time.After(time.Second):
		}
	}
	why := b.complaints()
	if why != "" {
		err = fmt.Errorf("%w and wrote:\n%s", err, why)
	}
	if !b.noSandbox && strings.Contains(strings.ToLower(why), "sandbox") {
		err = fmt.Errorf("%w\nThe option --no-sandbox starts it without its sandbox, which protects this computer from harmful pages. Use it only for pages that you trust.", err)
	}
	return err
}

// tail keeps the end of what is written to it.
type tail struct {
	mu   sync.Mutex
	text []byte
}

func (t *tail) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.text = append(t.text, data...)
	const limit = 32 << 10
	if len(t.text) > 2*limit {
		t.text = bytes.Clone(t.text[len(t.text)-limit:])
	}
	return len(data), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.text)
}

var logPrefix = regexp.MustCompile(`^\[[^\]]*\] *`)

// complaints returns the last lines that the browser wrote to stderr, without
// those that never matter.
func (b *browser) complaints() string {
	var lines []string
	for line := range strings.Lines(b.stderr.String()) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || strings.Contains(line, "dbus") {
			continue
		}
		line = logPrefix.ReplaceAllString(line, "")
		if len(line) > 600 {
			line = line[:600] + "..."
		}
		lines = append(lines, "  "+line)
	}
	return strings.Join(lines[max(0, len(lines)-5):], "\n")
}

// read passes on what the browser sends.
func (b *browser) read() {
	defer close(b.messages)
	r := bufio.NewReader(b.in)
	for {
		data, err := r.ReadBytes(0)
		if err != nil {
			return
		}
		var m message
		if json.Unmarshal(bytes.TrimSuffix(data, []byte{0}), &m) != nil {
			continue
		}
		select {
		case b.messages <- m:
		case <-b.closing: // read on, or the browser could not end
		}
	}
}

// send sends a command and returns its number, which the answer will have. The
// session is that of a tab, or empty for the whole browser.
func (b *browser) send(session, method string, params any) (int, error) {
	b.lastID++
	command := map[string]any{"id": b.lastID, "method": method}
	if session != "" {
		command["sessionId"] = session
	}
	if params != nil {
		command["params"] = params
	}
	data, err := json.Marshal(command)
	if err != nil {
		return 0, err
	}
	b.out.SetWriteDeadline(time.Now().Add(30 * time.Second)) // fails on Windows, which does not matter
	if _, err := b.out.Write(append(data, 0)); err != nil {
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return 0, errNoAnswer
		}
		return 0, errBrowserGone
	}
	return b.lastID, nil
}

// next returns the next message. The error is errNoAnswer if there is none until
// the deadline.
func (b *browser) next(deadline time.Time) (message, error) {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case m, ok := <-b.messages:
		if !ok {
			return m, errBrowserGone
		}
		return m, nil
	case <-timer.C:
		return message{}, errNoAnswer
	}
}

// close ends the browser and removes all of its files. If a signal is ending the
// program, close does not return, or a message about the browser that is
// suddenly gone and another exit code could come first.
func (b *browser) close() {
	b.end()
	if b.signaled.Load() {
		select {}
	}
}

func (b *browser) end() {
	b.closeOnce.Do(func() {
		close(b.closing)
		b.out.SetWriteDeadline(time.Now().Add(time.Second))
		io.WriteString(b.out, `{"id":0,"method":"Browser.close"}`+"\x00")
		select {
		case <-b.exited:
		case <-time.After(5 * time.Second):
		}
		killAll(b.command)
		b.out.Close()
		select {
		case <-b.allGone:
		case <-time.After(5 * time.Second):
		}
		// A process that was just killed can still hold a file for a moment.
		for range 50 {
			if os.RemoveAll(b.dir) == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		b.in.Close()
	})
}
