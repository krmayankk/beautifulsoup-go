package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// notPublic is the error for an address that is not a public web page.
type notPublic struct{ reason string }

func (e *notPublic) Error() string { return "only public web pages are possible: " + e.reason }

// newPublicClient returns a client that only loads pages everybody can see, and
// follows no redirect to others.
func newPublicClient() *client {
	c := *web
	c.http.Transport = newPublicTransport()
	return &c
}

// publicTransport checks the address of every request, also after a redirect.
type publicTransport struct {
	proxy func(*http.Request) (*url.URL, error)
	// Without a proxy, direct also checks each IP address it connects to, so
	// that a harmless name cannot stand for a private address. The address of a
	// proxy may be private, and only the proxy knows where it connects to.
	direct, proxied *http.Transport
}

func newPublicTransport() *publicTransport {
	t := &publicTransport{
		proxy:   http.ProxyFromEnvironment,
		direct:  http.DefaultTransport.(*http.Transport).Clone(),
		proxied: http.DefaultTransport.(*http.Transport).Clone(),
	}
	t.direct.Proxy = nil
	t.direct.DialContext = (&net.Dialer{Timeout: 30 * time.Second, Control: checkConnection}).DialContext
	t.proxied.Proxy = func(r *http.Request) (*url.URL, error) { return t.proxy(r) }
	return t
}

func (t *publicTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := checkPublic(r.URL); err != nil {
		if r.Response != nil {
			err.reason = "the page leads to another address, and " + err.reason
		}
		return nil, err
	}
	proxy, err := t.proxy(r)
	if err != nil {
		return nil, err
	}
	if proxy != nil {
		return t.proxied.RoundTrip(r)
	}
	return t.direct.RoundTrip(r)
}

func checkConnection(_, address string, _ syscall.RawConn) error {
	a, err := netip.ParseAddrPort(address)
	if err != nil || !isPublic(a.Addr()) {
		return &notPublic{fmt.Sprintf("the name stands for the address %s", address)}
	}
	return nil
}

// checkPublic checks an address as it is written.
func checkPublic(u *url.URL) *notPublic {
	if u.User != nil {
		return &notPublic{"the address contains a login"}
	}
	host, err := sentHost(u)
	if err != nil {
		return &notPublic{fmt.Sprintf("%q is not the name of a website", u.Hostname())}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !isPublic(ip) {
			return &notPublic{host + " is not a public address"}
		}
		return nil
	}
	name := strings.ToLower(strings.TrimRight(host, "."))
	labels := strings.Split(name, ".")
	if len(labels) < 2 {
		return &notPublic{fmt.Sprintf("%q is a name without a dot", host)}
	}
	for _, end := range []string{".local", ".localhost", ".internal", ".lan", ".home.arpa"} {
		if strings.HasSuffix("."+name, end) {
			return &notPublic{fmt.Sprintf("%q is a name in a private network", host)}
		}
	}
	// Some programs, maybe also a proxy, read 127.1 or 0x7f.0.0.1 as IP addresses.
	// No real name ends like that.
	if last := labels[len(labels)-1]; last[:min(1, len(last))] >= "0" && last[:min(1, len(last))] <= "9" {
		return &notPublic{fmt.Sprintf("%q is an unusual way to write an IP address", host)}
	}
	return nil
}

// sentHost returns the host as it goes into a request. That can be another one
// than is written: ｌocalhost with a wide l becomes localhost.
func sentHost(u *url.URL) (string, error) {
	var b bytes.Buffer
	r := &http.Request{Method: http.MethodGet, URL: &url.URL{Scheme: "http", Host: u.Host, Path: "/"}, Header: http.Header{}}
	if err := r.Write(&b); err != nil {
		return "", err
	}
	sent, err := http.ReadRequest(bufio.NewReader(&b))
	if err != nil {
		return "", err
	}
	host := (&url.URL{Host: sent.Host}).Hostname()
	if strings.Trim(host, ".") == "" || strings.ContainsFunc(host, func(r rune) bool { return r <= ' ' || r >= 0x7f || r == '%' }) {
		return "", errors.New("not a host")
	}
	// Go leaves out the zone of an IPv6 address here, but would connect to it.
	if strings.Contains(u.Hostname(), "%") {
		return "", errors.New("an address with a zone")
	}
	return host, nil
}

func prefixes(list string) (p []netip.Prefix) {
	for _, s := range strings.Fields(list) {
		p = append(p, netip.MustParsePrefix(s))
	}
	return p
}

var (
	// These are private, local, for tests, or for many receivers at once.
	closed4 = prefixes(`0.0.0.0/8 10.0.0.0/8 100.64.0.0/10 127.0.0.0/8 169.254.0.0/16 172.16.0.0/12
		192.0.0.0/24 192.168.0.0/16 198.18.0.0/15 224.0.0.0/4 240.0.0.0/4`)
	// All other public addresses of IPv6 are in 2000::/3.
	open6   = netip.MustParsePrefix("2000::/3")
	closed6 = prefixes("2001::/23 2001:db8::/32")
	// These contain an address of IPv4, from the given byte on.
	nat64  = netip.MustParsePrefix("64:ff9b::/96")
	sixTo4 = netip.MustParsePrefix("2002::/16")
)

// isPublic reports whether an IP address belongs to the public internet.
func isPublic(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	inside := func(list []netip.Prefix) bool {
		for _, p := range list {
			if p.Contains(ip) {
				return true
			}
		}
		return false
	}
	if ip.Is4() {
		return !inside(closed4)
	}
	b := ip.As16()
	switch {
	case !ip.IsValid():
		return false
	case nat64.Contains(ip):
		return isPublic(netip.AddrFrom4([4]byte(b[12:16])))
	case sixTo4.Contains(ip):
		return isPublic(netip.AddrFrom4([4]byte(b[2:6])))
	}
	return open6.Contains(ip) && !inside(closed6)
}
