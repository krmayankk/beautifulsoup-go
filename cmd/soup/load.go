package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	soup "github.com/krmayankk/beautifulsoup-go"
)

// page is a page as it was loaded.
type page struct {
	body []byte
	// charset is the encoding that the server names, or empty.
	charset string

	// These are only for pages from a browser.
	scripted bool
	address  string // which scripts can change without loading another page

	doc *soup.Node // as soon as the page was parsed
}

// load gets a page from a file, a web address, or piped input for "-".
func load(source string, stdin io.Reader) (*page, error) {
	if isAddress(source) {
		return web.get(source)
	}
	var body []byte
	var err error
	if source == "-" {
		body, err = io.ReadAll(stdin)
	} else {
		body, err = os.ReadFile(source)
		if errors.Is(err, os.ErrNotExist) {
			err = fmt.Errorf("there is no file %q (a web address starts with http:// or https://)", source)
		}
	}
	if err != nil {
		return nil, err
	}
	return &page{body: body}, nil
}

func isAddress(source string) bool {
	scheme, _, ok := strings.Cut(source, "://")
	return ok && (strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https"))
}

// parse reads the page as a browser does. There is one difference: a page that
// does not name its encoding, but is correct UTF-8, is read as UTF-8 and not as
// Windows-1252. Otherwise most small files and piped texts would come out wrong.
func (p *page) parse() (*soup.Node, error) {
	var err error
	if p.doc == nil {
		p.doc, err = soup.ParseBytes(p.body, soup.Options{Parser: soup.HTML5Lib, Encoding: p.encoding(), Scripting: p.scripted})
	}
	return p.doc, err
}

// encoding returns the encoding of the page, or nothing if the page itself has
// to tell.
func (p *page) encoding() string {
	if p.charset == "" && utf8.Valid(p.body) && soup.FindDeclaredEncoding(p.body, true, true) == "" {
		return "utf-8"
	}
	return p.charset
}

// client loads pages from the web.
type client struct {
	http    http.Client // its Timeout is for the whole request with all redirects
	maxSize int64       // in bytes, after unpacking
}

var web = &client{http: http.Client{Timeout: 30 * time.Second}, maxSize: 50 << 20}

func (c *client) get(address string) (*page, error) {
	response, err := send(&c.http, address)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return c.read(response)
}

// send requests an address with the name of this program.
func send(c *http.Client, address string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", userAgent+"/1.0 (command line tool)")
	request.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
	return c.Do(request)
}

// read returns the page in a response that is no error.
func (c *client) read(response *http.Response) (*page, error) {
	address := response.Request.URL.Redacted()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, fmt.Errorf("%s: the server answered %s", address, response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, c.maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", address, err)
	}
	if int64(len(body)) > c.maxSize {
		return nil, fmt.Errorf("%s: the page is larger than the limit of %d bytes", address, c.maxSize)
	}
	return &page{body: body, charset: headerCharset(response.Header.Get("Content-Type"))}, nil
}

// Servers send many headers that mime.ParseMediaType does not accept.
var charsetParameter = regexp.MustCompile(`(?i);\s*charset\s*=\s*["']?([^\s;"']+)`)

func headerCharset(contentType string) string {
	if m := charsetParameter.FindStringSubmatch(contentType); m != nil {
		return m[1]
	}
	return ""
}
