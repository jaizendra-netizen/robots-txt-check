// Package robotstxt matches paths against one robots.txt file using the
// rules of RFC 9309: user-agent groups, Allow and Disallow with the * wildcard
// and the $ end anchor, longest match wins, Allow wins a tie.
package robotstxt

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Rule is one Allow or Disallow line with a non-empty path pattern.
type Rule struct {
	Allow   bool
	Pattern string
}

// Line returns the rule as it is printed, for example "Disallow: /private/".
func (r Rule) Line() string {
	if r.Allow {
		return "Allow: " + r.Pattern
	}
	return "Disallow: " + r.Pattern
}

// Group is a set of consecutive User-agent lines and the rules that follow.
type Group struct {
	Agents     []string // lower-case agent tokens
	Rules      []Rule
	CrawlDelay string // as written in the file, empty when absent
}

// Robots is a parsed robots.txt file.
type Robots struct {
	Groups   []Group
	Sitemaps []string
}

// Decision is the outcome of checking one path.
type Decision struct {
	Path    string
	Allowed bool
	Matched bool // false when no rule decided the path
	Rule    Rule // the deciding rule when Matched is true
}

// Parse reads a robots.txt file. Comments (# ...) and unknown lines are
// ignored. Rules that appear before the first User-agent line are ignored.
func Parse(r io.Reader) (*Robots, error) {
	rb := &Robots{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	cur := -1         // index of the current group, -1 when none
	inAgents := false // true while the last group line was a User-agent line
	first := true
	for sc.Scan() {
		line := sc.Text()
		if first {
			line = strings.TrimPrefix(line, "\xef\xbb\xbf")
			first = false
		}
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		i := strings.IndexByte(line, ':')
		if i < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:i]))
		val := strings.TrimSpace(line[i+1:])
		switch key {
		case "user-agent":
			tok := strings.ToLower(val)
			if !inAgents || cur < 0 {
				rb.Groups = append(rb.Groups, Group{})
				cur = len(rb.Groups) - 1
			}
			inAgents = true
			if tok != "" {
				rb.Groups[cur].Agents = append(rb.Groups[cur].Agents, tok)
			}
		case "allow", "disallow":
			if cur < 0 {
				continue
			}
			inAgents = false
			if val == "" {
				continue // empty Allow or Disallow matches nothing
			}
			rb.Groups[cur].Rules = append(rb.Groups[cur].Rules, Rule{Allow: key == "allow", Pattern: val})
		case "crawl-delay":
			if cur < 0 {
				continue
			}
			inAgents = false
			if rb.Groups[cur].CrawlDelay == "" {
				rb.Groups[cur].CrawlDelay = val
			}
		case "sitemap":
			if val != "" {
				rb.Sitemaps = append(rb.Sitemaps, val)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return rb, nil
}

// GroupFor returns the rules that apply to agent. The group whose agent token
// is the longest case-insensitive substring of agent wins, "*" is the
// fallback. Groups that share the winning token are merged. The second
// return value is the token that was chosen, or "" when no group applies.
func (r *Robots) GroupFor(agent string) (Group, string) {
	a := strings.ToLower(strings.TrimSpace(agent))
	best := 0
	for _, g := range r.Groups {
		for _, t := range g.Agents {
			if t != "*" && strings.Contains(a, t) && len(t) > best {
				best = len(t)
			}
		}
	}
	var want string
	if best > 0 {
		for _, g := range r.Groups {
			for _, t := range g.Agents {
				if t != "*" && len(t) == best && strings.Contains(a, t) {
					want = t
				}
			}
		}
	} else {
		want = "*"
	}
	var merged Group
	found := false
	for _, g := range r.Groups {
		hit := false
		for _, t := range g.Agents {
			if t == want {
				hit = true
			}
		}
		if !hit {
			continue
		}
		found = true
		merged.Agents = append(merged.Agents, g.Agents...)
		merged.Rules = append(merged.Rules, g.Rules...)
		if merged.CrawlDelay == "" {
			merged.CrawlDelay = g.CrawlDelay
		}
	}
	if !found {
		return Group{}, ""
	}
	return merged, want
}

// Check decides whether agent may fetch path. The path must start with "/"
// and includes the query string when there is one. A path with no matching
// group or no matching rule is allowed.
func (r *Robots) Check(agent, path string) Decision {
	g, _ := r.GroupFor(agent)
	return g.Check(path)
}

// Check applies the group's rules to path.
func (g Group) Check(path string) Decision {
	d := Decision{Path: path, Allowed: true}
	for _, rule := range g.Rules {
		if !Match(rule.Pattern, path) {
			continue
		}
		if !d.Matched || len(rule.Pattern) > len(d.Rule.Pattern) ||
			(len(rule.Pattern) == len(d.Rule.Pattern) && rule.Allow && !d.Rule.Allow) {
			d.Matched = true
			d.Rule = rule
			d.Allowed = rule.Allow
		}
	}
	return d
}

// Match reports whether a robots.txt path pattern matches path. The pattern
// matches from the start of the path; "*" matches any run of characters and a
// final "$" anchors the pattern to the end of the path.
func Match(pattern, path string) bool {
	if pattern == "" {
		return false
	}
	return match(pattern, path)
}

func match(p, s string) bool {
	for len(p) > 0 {
		switch p[0] {
		case '*':
			for len(p) > 1 && p[1] == '*' {
				p = p[1:]
			}
			for i := 0; i <= len(s); i++ {
				if match(p[1:], s[i:]) {
					return true
				}
			}
			return false
		case '$':
			if len(p) == 1 {
				return len(s) == 0
			}
		}
		if len(s) == 0 || s[0] != p[0] {
			return false
		}
		p, s = p[1:], s[1:]
	}
	return true
}

// Report renders one line per path, then the group, Crawl-delay and Sitemap lines.
func Report(r *Robots, agent string, paths []string) string {
	g, tok := r.GroupFor(agent)
	var b strings.Builder
	if tok == "" {
		fmt.Fprintf(&b, "agent %s: no matching group, everything is allowed\n", agent)
	} else {
		fmt.Fprintf(&b, "agent %s: group %q, %d rules\n", agent, tok, len(g.Rules))
	}
	for _, p := range paths {
		d := g.Check(p)
		verdict := "ALLOWED"
		if !d.Allowed {
			verdict = "BLOCKED"
		}
		why := "no rule matched"
		if d.Matched {
			why = d.Rule.Line()
		}
		fmt.Fprintf(&b, "%s %s  (%s)\n", verdict, p, why)
	}
	if g.CrawlDelay != "" {
		fmt.Fprintf(&b, "Crawl-delay: %s\n", g.CrawlDelay)
	}
	for _, s := range r.Sitemaps {
		fmt.Fprintf(&b, "Sitemap: %s\n", s)
	}
	return b.String()
}
