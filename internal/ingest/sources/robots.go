package sources

import (
	"strconv"
	"strings"
	"time"
)

// robotsRules is the part of a robots.txt that applies to this crawler: the Allow/Disallow
// path prefixes of the most specific matching user-agent group, and its Crawl-delay.
// A company's own site is crawled only where its robots.txt leaves the path open, which is
// the line between "publicly readable" and "permitted" that DECISIONS.md draws for job portals.
type robotsRules struct {
	rules []robotsRule
	delay time.Duration
	// sitemaps are the file's Sitemap: lines. They belong to no user-agent group, so every
	// reader gets them whichever group applies.
	sitemaps []string
}

type robotsRule struct {
	allow bool
	path  string
}

// parseRobots reads a robots.txt body for the given product token (lowercase, e.g. "chakri").
// A group naming the token wins over the "*" group; absent both, everything is allowed.
// An empty or unreadable body therefore allows everything, which is the convention.
func parseRobots(body, token string) robotsRules {
	type group struct {
		agents []string
		rules  []robotsRule
		delay  time.Duration
	}
	var groups []*group
	var cur *group
	var sitemaps []string
	inAgents := false
	for _, line := range strings.Split(body, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k == "sitemap" {
			// A Sitemap line is global and does not end a user-agent group's agent list.
			if v != "" {
				sitemaps = append(sitemaps, v)
			}
			continue
		}
		switch k {
		case "user-agent":
			if !inAgents || cur == nil {
				cur = &group{}
				groups = append(groups, cur)
			}
			cur.agents = append(cur.agents, strings.ToLower(v))
			inAgents = true
		case "allow", "disallow":
			inAgents = false
			if cur == nil {
				continue
			}
			// "Disallow:" with no value allows everything; it adds no rule.
			if v != "" {
				cur.rules = append(cur.rules, robotsRule{allow: k == "allow", path: v})
			}
		case "crawl-delay":
			inAgents = false
			if cur != nil {
				if secs, err := strconv.ParseFloat(v, 64); err == nil && secs > 0 {
					cur.delay = time.Duration(secs * float64(time.Second))
				}
			}
		default:
			inAgents = false
		}
	}
	var star, named *group
	for _, g := range groups {
		for _, a := range g.agents {
			switch {
			case a == "*":
				if star == nil {
					star = g
				}
			case a != "" && strings.Contains(token, a):
				named = g
			}
		}
	}
	use := named
	if use == nil {
		use = star
	}
	if use == nil {
		return robotsRules{sitemaps: sitemaps}
	}
	return robotsRules{rules: use.rules, delay: use.delay, sitemaps: sitemaps}
}

// allowed applies the longest-match rule: the most specific path prefix decides, and on a
// tie Allow beats Disallow. "*" wildcards and a trailing "$" are honoured.
func (r robotsRules) allowed(path string) bool {
	if path == "" {
		path = "/"
	}
	best := -1
	allow := true
	for _, rule := range r.rules {
		if !robotsMatch(rule.path, path) {
			continue
		}
		n := len(rule.path)
		if n > best || (n == best && rule.allow) {
			best, allow = n, rule.allow
		}
	}
	return allow
}

func robotsMatch(pattern, path string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	pattern = strings.TrimSuffix(pattern, "$")
	parts := strings.Split(pattern, "*")
	pos := 0
	for i, part := range parts {
		if i == 0 {
			if !strings.HasPrefix(path, part) {
				return false
			}
			pos = len(part)
			continue
		}
		idx := strings.Index(path[pos:], part)
		if idx < 0 {
			return false
		}
		pos += idx + len(part)
	}
	if anchored {
		return pos == len(path) || (len(parts) > 1 && parts[len(parts)-1] == "")
	}
	return true
}
