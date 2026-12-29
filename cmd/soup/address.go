package main

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// parseAddress reads the address of a page as it is written in a link. base is
// the page with the link. Two spellings of one address give the same result,
// and a #part is left out.
func parseAddress(base *url.URL, link string) (*url.URL, error) {
	link, _, _ = strings.Cut(link, "#")
	link = strings.Trim(link, "\x00\t\n\f\r ")
	link = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(link)
	u, err := url.Parse(normalEscapes(link))
	if err != nil {
		return nil, err
	}
	u = base.ResolveReference(u)
	if u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" {
		return nil, fmt.Errorf("%q is not a web address", link)
	}
	u.Host = strings.TrimSuffix(strings.ToLower(u.Host), ":"+defaultPort(u))
	u.Host = strings.TrimSuffix(u.Host, ":")
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

func defaultPort(u *url.URL) string {
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// siteOf returns the host and port, which make a site.
func siteOf(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = defaultPort(u)
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// normalEscapes writes every character of an address in the one way it should
// be written: with a %-escape only where it needs one.
func normalEscapes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			c = unhex(s[i+1])<<4 | unhex(s[i+2])
			i += 2
			if isUnreserved(c) {
				b.WriteByte(c)
			} else {
				fmt.Fprintf(&b, "%%%02X", c)
			}
		case c <= ' ' || c >= 0x7f || strings.IndexByte("%\"<>\\^`{|}", c) >= 0:
			fmt.Fprintf(&b, "%%%02X", c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func unhex(c byte) byte {
	if c <= '9' {
		return c - '0'
	}
	return c&^0x20 - 'A' + 10
}
