package main

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// userAgent is the name to which the rules in robots.txt are addressed.
const userAgent = "soup"

// robots holds the rules of a robots.txt for this program, as RFC 9309
// describes them, and Crawl-delay. Without rules everything is allowed.
type robots struct {
	rules []robotsRule
	delay time.Duration
}

type robotsRule struct {
	allow bool
	path  string // can contain * and end with $
}

var nothingAllowed = &robots{rules: []robotsRule{{false, "/"}}}

func parseRobots(text string) *robots {
	var ours, everyones robots
	var named bool // whether there are rules for this program by name
	var forUs, forAll, inRules bool
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r", "\n")
	for line := range strings.SplitSeq(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		var add func(*robots)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "user-agent":
			if inRules {
				forUs, forAll, inRules = false, false, false
			}
			name, _, _ := strings.Cut(value, "/")
			if strings.EqualFold(strings.TrimSpace(name), userAgent) {
				forUs, named = true, true
			}
			forAll = forAll || value == "*"
			continue
		case "allow", "disallow":
			allow := strings.EqualFold(strings.TrimSpace(key), "allow")
			add = func(r *robots) {
				if value != "" {
					r.rules = append(r.rules, robotsRule{allow, normalEscapes(value)})
				}
			}
		case "crawl-delay":
			add = func(r *robots) {
				if s, err := strconv.ParseFloat(value, 64); err == nil && s > 0 {
					r.delay = max(r.delay, seconds(s))
				}
			}
		default:
			continue
		}
		inRules = true
		if forUs {
			add(&ours)
		}
		if forAll {
			add(&everyones)
		}
	}
	if named {
		return &ours
	}
	return &everyones
}

// allows reports whether the page may be requested. The longest rule that fits
// decides, and of two equally long ones the one that allows.
func (r *robots) allows(u *url.URL) bool {
	path := u.EscapedPath()
	if u.RawQuery != "" || u.ForceQuery {
		path += "?" + u.RawQuery
	}
	allowed, longest := true, 0
	for _, rule := range r.rules {
		if n := len(rule.path); (n > longest || n == longest && rule.allow) && rule.fits(path) {
			allowed, longest = rule.allow, n
		}
	}
	return allowed
}

func (r robotsRule) fits(path string) bool {
	pattern, toEnd := strings.CutSuffix(r.path, "$")
	parts := strings.Split(pattern, "*")
	rest, ok := strings.CutPrefix(path, parts[0])
	if !ok {
		return false
	}
	for i, part := range parts[1:] {
		if toEnd && i == len(parts)-2 {
			return strings.HasSuffix(rest, part)
		}
		if _, rest, ok = strings.Cut(rest, part); !ok {
			return false
		}
	}
	return !toEnd || rest == ""
}

// seconds is safe for numbers that are too large for a time.Duration.
func seconds(s float64) time.Duration {
	const limit = 1e9 // more than 30 years
	return time.Duration(min(s, limit) * float64(time.Second))
}
