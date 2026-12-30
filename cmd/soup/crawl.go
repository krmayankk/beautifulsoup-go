package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	soup "github.com/krmayankk/beautifulsoup-go"
)

// limits says how far a crawl goes.
type limits struct {
	depth    int // of links from the start page
	maxPages int
	delay    time.Duration // between two requests to a site
	anySite  bool
}

// crawler visits pages one after the other.
type crawler struct {
	limits
	client http.Client // follows no redirects
	// browser opens the pages if it is not nil. It never gets a robots.txt.
	browser *renderer
	note    func(format string, args ...any)

	site      string        // the only one to visit, or empty until the start page is there
	login     *url.Userinfo // from the start address, and only for loginSite
	loginSite string
	requested map[string]bool // every address, also of robots.txt
	sites     map[string]*siteState
	robots    map[string]*robots // by the address of the robots.txt
}

type siteState struct {
	robots *robots // nil until it is read
	delay  time.Duration
	last   time.Time // when the last request ended
}

var (
	errVisited   = errors.New("this address was already requested")
	errForbidden = errors.New("the robots.txt of the site does not allow to visit this page")
)

// crawl visits pages, starting with the address start, and calls found with
// each of them. If browser is not nil, it opens the pages. The crawl stops if
// the start page fails, if the browser ends or if found returns an error. Other
// failures are only noted.
func crawl(start string, l limits, browser *renderer, note func(string, ...any), found func(address string, doc *soup.Node) error) error {
	first, err := parseAddress(&url.URL{}, start)
	if err != nil {
		return err
	}
	c := &crawler{
		limits: l, client: web.http, browser: browser, note: note,
		login: first.User, loginSite: siteOf(first),
		requested: make(map[string]bool), sites: make(map[string]*siteState), robots: make(map[string]*robots),
	}
	c.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	first.User = nil

	type link struct {
		address *url.URL
		depth   int
	}
	queue := []link{{first, 0}}
	known := map[string]bool{first.String(): true}
	forbidden := 0
	for pages := 0; len(queue) > 0 && pages < l.maxPages; {
		next := queue[0]
		queue = queue[1:]
		requests := len(c.requested)
		p, address, err := c.load(next.address)
		if len(c.requested) > requests {
			pages++ // also if it failed, so that there is always an end
		}
		var doc *soup.Node
		if err == nil {
			doc, err = p.parse()
		}
		switch {
		case err == nil:
		case c.site == "" || errors.Is(err, errBrowserGone):
			return err
		case errors.Is(err, errVisited):
			continue
		case errors.Is(err, errForbidden):
			forbidden++
			continue
		default:
			note("%v", err)
			continue
		}
		if c.site == "" {
			c.site = siteOf(address)
		}
		if err := found(address.String(), doc); err != nil {
			return err
		}
		if next.depth == l.depth {
			continue
		}
		for _, u := range links(p.addressOr(address), doc) {
			if key := u.String(); !known[key] && c.inReach(u) {
				known[key] = true
				queue = append(queue, link{u, next.depth + 1})
			}
		}
	}

	if forbidden > 0 {
		note("addresses left out because of robots.txt: %d", forbidden)
	}
	left := 0
	for _, l := range queue {
		if !c.requested[l.address.String()] {
			left++
		}
	}
	if left > 0 {
		note("stopped at the limit of %d pages, with %d more addresses to visit (--max-pages changes the limit)", l.maxPages, left)
	}
	return nil
}

var (
	linkSelector = mustCompile("a[href], area[href]")
	baseSelector = mustCompile("base[href]")
)

func mustCompile(selector string) *soup.Selector {
	s, err := soup.CompileSelector(selector, soup.SelectorOptions{})
	if err != nil {
		panic(err)
	}
	return s
}

// links returns the web addresses to which a page links, in their order.
func links(address *url.URL, doc *soup.Node) []*url.URL {
	base := address
	for _, n := range baseSelector.Select(doc, 1) {
		href, _ := n.Attr("href")
		if u, err := parseAddress(address, href); err == nil {
			base = u
		}
	}
	var list []*url.URL
	for _, n := range linkSelector.Select(doc, 0) {
		href, _ := n.Attr("href")
		if u, err := parseAddress(base, href); err == nil {
			u.User = nil
			list = append(list, u)
		}
	}
	return list
}

// addressOr returns the address that relative links in the page start from, or
// the one at which it was requested if it has no other.
func (p *page) addressOr(requested *url.URL) *url.URL {
	if u, err := parseAddress(requested, p.address); err == nil {
		return u
	}
	return requested
}

// inReach reports whether the address is on a site that may be visited.
func (c *crawler) inReach(u *url.URL) bool {
	return c.anySite || c.site == "" || siteOf(u) == c.site
}

// load gets the page at u, or where u redirects to, and returns its address.
func (c *crawler) load(u *url.URL) (*page, *url.URL, error) {
	var way []string
	for range 11 {
		if !c.inReach(u) {
			return nil, nil, fmt.Errorf("%s: redirects to another site, %s (--any-site allows that)", way[0], u)
		}
		rules, err := c.rules(u)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: robots.txt has to be read first: %w", u, err)
		}
		key := u.String()
		if slices.Contains(way, key) {
			return nil, nil, fmt.Errorf("%s: redirects in a circle", way[0])
		}
		if c.requested[key] {
			return nil, nil, fmt.Errorf("%s: %w", u, errVisited)
		}
		if !rules.allows(u) {
			return nil, nil, fmt.Errorf("%s: %w", u, errForbidden)
		}
		way = append(way, key)
		p, next, err := c.page(u)
		if err != nil || next == nil {
			return p, u, err
		}
		u = next
	}
	return nil, nil, fmt.Errorf("%s: stopped after 10 redirects", way[0])
}

// page requests the page at u and returns it or, if it leads to another one, the
// address of that.
func (c *crawler) page(u *url.URL) (p *page, redirect *url.URL, err error) {
	check := func(kind string) error {
		kind = strings.ToLower(kind)
		if c.site != "" && kind != "" && !strings.Contains(kind, "html") && !strings.Contains(kind, "xml") {
			return fmt.Errorf("is not a web page but %s", kind)
		}
		return nil
	}
	if c.browser != nil {
		redirect, err = c.polite(u, func(login *url.Userinfo) (location string, err error) {
			p, location, err = c.browser.visit(u, login, check)
			return location, err
		})
		return p, redirect, err
	}
	redirect, err = c.request(u, func(r *http.Response) (err error) {
		if r.StatusCode == http.StatusOK {
			if err := check(r.Header.Get("Content-Type")); err != nil {
				return fmt.Errorf("%s: %w", u, err)
			}
		}
		p, err = web.read(r)
		return err
	})
	return p, redirect, err
}

// request requests u without a browser. If the answer is a redirect, it returns
// the new address, and otherwise it calls read.
func (c *crawler) request(u *url.URL, read func(*http.Response) error) (redirect *url.URL, err error) {
	return c.polite(u, func(login *url.Userinfo) (location string, err error) {
		withLogin := *u
		withLogin.User = login
		response, err := send(&c.client, withLogin.String())
		if err != nil {
			return "", err
		}
		defer response.Body.Close()
		if location := response.Header.Get("Location"); location != "" && isRedirect(response.StatusCode) {
			return location, nil
		}
		return "", read(response)
	})
}

func isRedirect(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// polite waits until the site may be asked again and calls get to request u. The
// location that get returns is where u redirects to.
func (c *crawler) polite(u *url.URL, get func(login *url.Userinfo) (location string, err error)) (redirect *url.URL, err error) {
	s := c.state(u)
	if !s.last.IsZero() {
		time.Sleep(time.Until(s.last.Add(s.delay)))
	}
	defer func() { s.last = time.Now() }()
	c.requested[u.String()] = true

	var login *url.Userinfo
	if siteOf(u) == c.loginSite {
		login = c.login
	}
	location, err := get(login)
	if err != nil || location == "" {
		return nil, err
	}
	next, err := parseAddress(u, location)
	if err != nil {
		return nil, fmt.Errorf("%s: wrong redirect: %w", u, err)
	}
	next.User = nil
	return next, nil
}

func (c *crawler) state(u *url.URL) *siteState {
	site := siteOf(u)
	if c.sites[site] == nil {
		c.sites[site] = &siteState{delay: c.delay}
	}
	return c.sites[site]
}

// rules returns the rules of the site of u. If they cannot be read, nothing on
// the site is allowed, and the first call returns the error.
func (c *crawler) rules(u *url.URL) (*robots, error) {
	s := c.state(u)
	if s.robots != nil {
		return s.robots, nil
	}
	var err error
	s.robots, err = c.readRobots(u)
	if s.robots.delay > s.delay {
		s.delay = s.robots.delay
		c.note("%s: robots.txt asks to wait %v between requests", siteOf(u), s.delay)
	}
	return s.robots, err
}

// readRobots reads the robots.txt of the site of u. As RFC 9309 asks, it
// follows redirects, even to other sites, and takes a missing file as
// permission, but not a server that does not work.
func (c *crawler) readRobots(u *url.URL) (rules *robots, err error) {
	const maxSize = 500 << 10
	var way []string
	defer func() {
		for _, key := range way {
			c.robots[key] = rules
		}
	}()
	rules = &robots{}
	address := u.ResolveReference(&url.URL{Path: "/robots.txt"})
	for range 6 {
		key := address.String()
		if c.robots[key] != nil {
			return c.robots[key], nil
		}
		if c.requested[key] {
			break
		}
		way = append(way, key)
		next, err := c.request(address, func(r *http.Response) error {
			switch {
			case r.StatusCode >= 200 && r.StatusCode <= 299:
				text, err := io.ReadAll(io.LimitReader(r.Body, maxSize))
				if err != nil {
					return fmt.Errorf("%s: %w", address, err)
				}
				rules = parseRobots(string(text))
			case r.StatusCode < 400 || r.StatusCode > 499 || r.StatusCode == http.StatusTooManyRequests:
				return fmt.Errorf("%s: the server answered %s", address, r.Status)
			}
			return nil
		})
		if err != nil {
			return nothingAllowed, err
		}
		// Some sites redirect everything that is missing to their front page.
		if next == nil || path.Base(next.Path) != "robots.txt" {
			break
		}
		address = next
	}
	return rules, nil
}
