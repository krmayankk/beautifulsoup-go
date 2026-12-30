package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	soup "github.com/krmayankk/beautifulsoup-go"
)

// rendering says how to open pages in a browser.
type rendering struct {
	wait      *soup.Selector // has to match before a page is searched, or nil
	waitText  string         // the selector as it was written
	timeout   time.Duration  // for wait
	noSandbox bool
}

// renderer opens pages in a browser, one after the other, and lets their
// scripts run.
type renderer struct {
	rendering
	*browser
	note func(format string, args ...any)
}

func startRenderer(r rendering, note func(string, ...any)) (*renderer, error) {
	b, err := startBrowser(r.noSandbox)
	if err != nil {
		return nil, err
	}
	return &renderer{r, b, note}, nil
}

// waitError tells that the selector to wait for did not match in time.
type waitError struct {
	address, selector string
	timeout           time.Duration
}

func (e *waitError) Error() string {
	return fmt.Sprintf("%s: nothing matches the --wait selector %q after %v (--wait-timeout changes the limit)", e.address, e.selector, e.timeout)
}

// openFile opens a file that load has read.
func (r *renderer) openFile(name string, p *page) (*page, error) {
	path, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // C:/...
	}
	return r.result(r.open(&tab{address: &url.URL{Scheme: "file", Path: path}, file: p}))
}

// openAddress opens a web address and follows all redirects.
func (r *renderer) openAddress(address string) (*page, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	login := u.User
	u.User = nil
	return r.result(r.open(&tab{address: u, login: login}))
}

// result turns a late match into an error.
func (r *renderer) result(p *page, late *waitError, err error) (*page, error) {
	if err == nil && late != nil {
		err = late
	}
	return p, err
}

// visit opens a page for a crawl. If the page leads to another one, by a
// redirect or with a script, visit does not go there but returns the address.
// Frames in the page are not opened. check gets the Content-Type.
func (r *renderer) visit(u *url.URL, login *url.Userinfo, check func(kind string) error) (p *page, redirect string, err error) {
	t := &tab{address: u, login: login, only: true, check: check}
	p, late, err := r.open(t)
	if err != nil && t.redirect != "" {
		return nil, t.redirect, nil
	}
	if err == nil && late != nil {
		r.note("%v; it is searched as it stands", late)
	}
	return p, "", err
}

// tab is a page in the browser.
type tab struct {
	address *url.URL
	login   *url.Userinfo // for the site of address
	file    *page         // what is at address, if it is not on the web
	only    bool          // whether no other page may be opened, as in a crawl
	check   func(kind string) error

	*browser
	session string
	frame   string // the main one
	asked   string // the address of the first request
	site    string // of the page that is open
	arrived bool   // whether there is a page
	loaded  bool
	closing bool // whether no request may be sent any more

	// These two end the visit.
	redirect string // where the page leads, if only is set
	err      error
}

// ended returns an error if there is nothing more to wait for.
func (t *tab) ended() error {
	if t.redirect != "" {
		return errors.New("the page leads to another one")
	}
	return t.err
}

// open opens a page, waits until it is ready and returns it as it is then. If
// the selector to wait for does not match in time, late is set.
func (r *renderer) open(t *tab) (p *page, late *waitError, err error) {
	t.browser = r.browser
	limit := web.http.Timeout
	deadline := time.Now().Add(limit)
	name := t.address.String()
	fail := func(err error) (*page, *waitError, error) {
		if e := t.ended(); e != nil {
			err = e // the reason for the other one
		}
		return nil, nil, fmt.Errorf("%s: %w", name, err)
	}

	var target struct{ TargetID, SessionID string }
	if err := t.call("Target.createTarget", params{"url": "about:blank"}, &target, deadline); err != nil {
		return fail(err)
	}
	t.frame = target.TargetID
	defer func() {
		if t.session != "" {
			// The browser sends all requests that still wait for a decision when
			// a tab is closed. So they are refused first, and the page is stopped
			// from making new ones.
			t.closing = true
			soon := time.Now().Add(2 * time.Second)
			t.call("Emulation.setScriptExecutionDisabled", params{"value": true}, nil, soon)
			t.call("Page.stopLoading", nil, nil, soon)
		}
		t.session = ""
		t.call("Target.closeTarget", params{"targetId": t.frame}, nil, time.Now().Add(5*time.Second))
	}()
	if err := t.call("Target.attachToTarget", params{"targetId": t.frame, "flatten": true}, &target, deadline); err != nil {
		return fail(err)
	}
	t.session = target.SessionID
	patterns := []params{
		{"urlPattern": "*", "requestStage": "Request"},
		{"resourceType": "Document", "requestStage": "Response"},
	}
	for _, c := range []struct {
		method string
		params params
	}{
		{"Page.enable", nil},
		{"Inspector.enable", nil},
		{"Network.setBypassServiceWorker", params{"bypass": true}},
		{"Emulation.setUserAgentOverride", params{"userAgent": r.userAgent}},
		{"Fetch.enable", params{"patterns": patterns}},
	} {
		if err := t.call(c.method, c.params, nil, deadline); err != nil {
			return fail(err)
		}
	}

	var navigation struct{ ErrorText string }
	err = t.call("Page.navigate", params{"url": name}, &navigation, deadline)
	switch {
	case errors.Is(err, errNoAnswer):
		return fail(fmt.Errorf("Timeout: the page did not come within %v", limit))
	case err != nil:
		return fail(err)
	case navigation.ErrorText != "":
		return fail(fmt.Errorf("the browser could not open the page (%s)", navigation.ErrorText))
	}
	for settled := false; !settled; {
		for !t.loaded {
			if err := t.watch(deadline); errors.Is(err, errNoAnswer) {
				r.note("%s: still not completely loaded after %v, but searched as it is", name, limit)
				break
			} else if err != nil {
				return fail(err)
			}
		}
		if time.Now().After(deadline) {
			break
		}
		// Some pages lead to another one as soon as they are loaded.
		if err := t.pause(100 * time.Millisecond); err != nil {
			return fail(err)
		}
		settled = t.loaded
	}

	if p, err = t.snapshot(); err != nil {
		return fail(err)
	}
	if r.wait == nil {
		return p, nil, nil
	}
	for end := time.Now().Add(r.timeout); ; {
		doc, err := p.parse()
		if err != nil {
			return fail(err)
		}
		if len(r.wait.Select(doc, 1)) > 0 {
			return p, nil, nil
		}
		for old := p.body; bytes.Equal(old, p.body); {
			left := time.Until(end)
			if left <= 0 {
				return p, &waitError{name, r.waitText, r.timeout}, nil
			}
			if err := t.pause(min(left, 200*time.Millisecond)); err != nil {
				return fail(err)
			}
			if p, err = t.snapshot(); err != nil {
				return fail(err)
			}
		}
	}
}

type params map[string]any

// call sends a command and waits for the answer. Events are handled meanwhile.
func (t *tab) call(method string, p params, result any, deadline time.Time) error {
	id, err := t.send(t.session, method, p)
	if err != nil {
		return err
	}
	for {
		m, err := t.next(deadline)
		switch {
		case err != nil:
			return err
		case m.ID != id:
			if err := t.handle(m); err != nil {
				return err
			}
		case m.Error != nil:
			return fmt.Errorf("the browser refused %s: %s", method, m.Error.Message)
		case result != nil:
			return json.Unmarshal(m.Result, result)
		default:
			return nil
		}
	}
}

// watch handles the next event.
func (t *tab) watch(deadline time.Time) error {
	m, err := t.next(deadline)
	if err == nil {
		err = t.handle(m)
	}
	if err == nil {
		err = t.ended()
	}
	return err
}

// pause handles events for some time.
func (t *tab) pause(d time.Duration) error {
	for deadline := time.Now().Add(d); ; {
		if err := t.watch(deadline); errors.Is(err, errNoAnswer) {
			return nil
		} else if err != nil {
			return err
		}
	}
}

// snapshot returns the page as it is now.
func (t *tab) snapshot() (*page, error) {
	deadline := time.Now().Add(min(10*time.Second, web.http.Timeout))
	for {
		var document struct {
			Root struct {
				NodeID      int
				DocumentURL string
			}
		}
		var html struct{ OuterHTML string }
		err := t.call("DOM.getDocument", params{"depth": 0}, &document, deadline)
		if err == nil {
			err = t.call("DOM.getOuterHTML", params{"nodeId": document.Root.NodeID}, &html, deadline)
		}
		if e := t.ended(); e != nil {
			return nil, e
		}
		switch {
		case err == nil:
			if int64(len(html.OuterHTML)) > web.maxSize {
				return nil, fmt.Errorf("the page is larger than the limit of %d bytes", web.maxSize)
			}
			return &page{body: []byte(html.OuterHTML), charset: "utf-8", scripted: true, address: document.Root.DocumentURL}, nil
		case errors.Is(err, errNoAnswer):
			return nil, errors.New("the page does not react, perhaps because a script in it never ends")
		case errors.Is(err, errBrowserGone) || time.Now().After(deadline):
			return nil, err
		}
		// The page has changed between the two calls.
		if err := t.pause(50 * time.Millisecond); err != nil {
			return nil, err
		}
	}
}

// handle reacts to an event.
func (t *tab) handle(m message) error {
	if m.SessionID != t.session || m.Method == "" {
		return nil
	}
	var event struct {
		FrameID string // of Page.frameStoppedLoading
		Frame   struct{ ID, URL string }
	}
	switch m.Method {
	case "Fetch.requestPaused":
		return t.handleRequest(m.Params)
	case "Page.javascriptDialogOpening":
		_, err := t.send(t.session, "Page.handleJavaScriptDialog", params{"accept": true})
		return err
	case "Inspector.targetCrashed":
		t.err = errors.New("the page crashed in the browser")
	case "Page.frameNavigated":
		if err := json.Unmarshal(m.Params, &event); err != nil {
			return err
		}
		if event.Frame.ID == t.frame && t.asked != "" {
			t.arrived, t.loaded, t.site = true, false, ""
			if u, err := url.Parse(event.Frame.URL); err == nil {
				t.site = siteOf(u)
			}
		}
	case "Page.loadEventFired":
		t.loaded = t.arrived
	case "Page.frameStoppedLoading": // also if the way to another page failed
		if err := json.Unmarshal(m.Params, &event); err != nil {
			return err
		}
		if event.FrameID == t.frame {
			t.loaded = t.arrived
		}
	}
	return nil
}

// pausedRequest is a request that waits for a decision, before it is sent or,
// with a status, when the answer is there.
type pausedRequest struct {
	RequestID    string
	FrameID      string
	ResourceType string
	Request      struct {
		URL, Method string
		Headers     map[string]string
	}
	ResponseErrorReason string
	ResponseStatusCode  int
	ResponseHeaders     []struct{ Name, Value string }
}

func (q *pausedRequest) header(name string) string {
	for _, h := range q.ResponseHeaders {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

func (t *tab) handleRequest(data json.RawMessage) error {
	var q pausedRequest
	if err := json.Unmarshal(data, &q); err != nil {
		return err
	}
	answer := params{"requestId": q.RequestID}
	reply := func(method string) error {
		_, err := t.send(t.session, method, answer)
		return err
	}
	stop := func() error {
		answer["errorReason"] = "Aborted" // which leaves the old page open
		return reply("Fetch.failRequest")
	}
	isAnswer := q.ResponseStatusCode != 0 || q.ResponseErrorReason != ""
	isPage := q.ResourceType == "Document" && q.FrameID == t.frame

	switch {
	case t.closing:
		return stop()
	case q.ResourceType == "Document" && !isPage && t.only:
		// What is in a frame is not searched, and it would be one more page.
		return stop()
	case !isPage && (t.only && q.isPrefetch() || q.isIcon()):
		return stop()
	case !isPage:
	case isAnswer:
		status := q.ResponseStatusCode
		if q.ResponseErrorReason != "" {
			break
		}
		if location := q.header("Location"); location != "" && isRedirect(status) {
			if t.only {
				t.redirect = location
				return stop()
			}
			break
		}
		if status < 200 || status > 299 {
			t.err = fmt.Errorf("the server answered %d %s", status, http.StatusText(status))
			return stop()
		}
		if t.check != nil {
			if t.err = t.check(q.header("Content-Type")); t.err != nil {
				return stop()
			}
		}
	case t.asked == "" || t.file != nil && q.Request.URL == t.asked:
		t.asked = q.Request.URL
		if t.file != nil {
			kind := "text/html"
			if encoding := t.file.encoding(); encoding != "" {
				kind += "; charset=" + encoding
			}
			answer["responseCode"] = http.StatusOK
			answer["responseHeaders"] = []params{{"name": "Content-Type", "value": kind}}
			answer["body"] = base64.StdEncoding.EncodeToString(t.file.body)
			return reply("Fetch.fulfillRequest")
		}
	case t.only:
		// The page wants to go to another one, or to load itself again.
		u, err := parseAddress(t.address, q.Request.URL)
		if err == nil && q.Request.Method == http.MethodGet && u.String() != t.address.String() {
			t.redirect = u.String()
		}
		return stop()
	default:
		t.loaded = false
	}

	if t.login != nil && !isAnswer {
		answer["headers"] = t.withLogin(&q, isPage)
	}
	return reply("Fetch.continueRequest")
}

// isPrefetch reports whether the browser only loads something, such as another
// page, because it could be needed later.
func (q *pausedRequest) isPrefetch() bool {
	for name, value := range q.Request.Headers {
		if (strings.EqualFold(name, "Purpose") || strings.EqualFold(name, "Sec-Purpose")) && strings.Contains(value, "prefetch") {
			return true
		}
	}
	return false
}

// isIcon reports whether the browser wants the icon of the site, which nobody
// would see. Images in the page have another type.
func (q *pausedRequest) isIcon() bool {
	for name, value := range q.Request.Headers {
		if strings.EqualFold(name, "Accept") && strings.Contains(value, "image/") {
			return q.ResourceType == "Other"
		}
	}
	return false
}

// withLogin returns the headers of a request. The login is only for the site to
// which it belongs and only sent by its own pages.
func (t *tab) withLogin(q *pausedRequest, isPage bool) []params {
	list := []params{}
	for name, value := range q.Request.Headers {
		// Behind a redirect, the login of the first request is still there.
		if !strings.EqualFold(name, "Authorization") || value != t.authorization() {
			list = append(list, params{"name": name, "value": value})
		}
	}
	site := siteOf(t.address)
	if u, err := url.Parse(q.Request.URL); err == nil && siteOf(u) == site && (isPage || t.site == site) {
		list = append(list, params{"name": "Authorization", "value": t.authorization()})
	}
	return list
}

func (t *tab) authorization() string {
	password, _ := t.login.Password()
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(t.login.Username()+":"+password))
}
