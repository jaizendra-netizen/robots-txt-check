package robotstxt

import (
	"os"
	"strings"
	"testing"
)

func mustParse(t *testing.T, s string) *Robots {
	t.Helper()
	r, err := Parse(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMatchWildcardAndAnchor(t *testing.T) {
	cases := []struct {
		pat, path string
		want      bool
	}{
		{"/private/", "/private/a", true},
		{"/private/", "/private", false},
		{"/*.pdf", "/a/b.pdf", true},
		{"/*.pdf", "/a/b.pdf?x=1", true},
		{"/*.pdf$", "/a/b.pdf", true},
		{"/*.pdf$", "/a/b.pdf?x=1", false},
		{"/a*b*c", "/aXXbYYc/z", true},
		{"/a*b*c", "/aXXcYYb", false},
		{"/$", "/", true},
		{"/$", "/x", false},
		{"/fish*", "/Fish", false}, // paths are case-sensitive
		{"", "/x", false},
	}
	for _, c := range cases {
		if got := Match(c.pat, c.path); got != c.want {
			t.Errorf("Match(%q,%q)=%v want %v", c.pat, c.path, got, c.want)
		}
	}
}

func TestLongestMatchWins(t *testing.T) {
	r := mustParse(t, "User-agent: *\nDisallow: /a/\nAllow: /a/b/\nDisallow: /a/b/c\n")
	cases := []struct {
		path    string
		allowed bool
		rule    string
	}{
		{"/a/x", false, "Disallow: /a/"},
		{"/a/b/x", true, "Allow: /a/b/"},
		{"/a/b/c/d", false, "Disallow: /a/b/c"},
	}
	for _, c := range cases {
		d := r.Check("anybot", c.path)
		if d.Allowed != c.allowed || d.Rule.Line() != c.rule {
			t.Errorf("%s: allowed=%v rule=%q, want %v %q", c.path, d.Allowed, d.Rule.Line(), c.allowed, c.rule)
		}
	}
}

func TestAllowBeatsDisallowOnTie(t *testing.T) {
	// Same pattern length, Disallow written first: Allow still wins.
	r := mustParse(t, "User-agent: *\nDisallow: /page\nAllow: /page\n")
	d := r.Check("x", "/page.html")
	if !d.Allowed || d.Rule.Line() != "Allow: /page" {
		t.Fatalf("tie: %+v", d)
	}
	// Equal length reached through wildcards.
	r = mustParse(t, "User-agent: *\nAllow: /a*\nDisallow: /*b\n")
	if d := r.Check("x", "/ab"); !d.Allowed {
		t.Fatalf("wildcard tie: %+v", d)
	}
}

func TestGroupSelection(t *testing.T) {
	r := mustParse(t, `User-agent: *
Disallow: /star/

User-agent: ExampleBot
Disallow: /example/

User-agent: ExampleBot-News
Disallow: /news/
`)
	if g, tok := r.GroupFor("ExampleBot/2.1"); tok != "examplebot" || g.Rules[0].Pattern != "/example/" {
		t.Errorf("exact token: %q %+v", tok, g)
	}
	// The longer token wins.
	if _, tok := r.GroupFor("Mozilla ExampleBot-News 1.0"); tok != "examplebot-news" {
		t.Errorf("longest token: %q", tok)
	}
	// Fallback to *.
	if g, tok := r.GroupFor("SomethingElse"); tok != "*" || g.Rules[0].Pattern != "/star/" {
		t.Errorf("fallback: %q %+v", tok, g)
	}
	// The matched group replaces *, rules are not combined.
	if d := r.Check("ExampleBot", "/star/x"); !d.Allowed {
		t.Errorf("rules from * must not apply to a named group: %+v", d)
	}
	// No * group and no match: allowed.
	r2 := mustParse(t, "User-agent: OnlyBot\nDisallow: /\n")
	if d := r2.Check("Other", "/x"); !d.Allowed || d.Matched {
		t.Errorf("no group: %+v", d)
	}
	if _, tok := r2.GroupFor("Other"); tok != "" {
		t.Errorf("token for no group: %q", tok)
	}
}

func TestConsecutiveUserAgentsShareRules(t *testing.T) {
	r := mustParse(t, "User-agent: AAA\nUser-agent: BBB\nDisallow: /x\n\nUser-agent: CCC\nDisallow: /y\n")
	if len(r.Groups) != 2 {
		t.Fatalf("groups=%d", len(r.Groups))
	}
	if d := r.Check("bbb", "/x"); d.Allowed {
		t.Error("BBB should share the rule of AAA")
	}
	if d := r.Check("ccc", "/x"); !d.Allowed {
		t.Error("CCC has its own group")
	}
}

func TestEmptyDisallowAllowsEverything(t *testing.T) {
	r := mustParse(t, "User-agent: OpenBot\nDisallow:\n\nUser-agent: *\nDisallow: /\n")
	d := r.Check("OpenBot", "/anything")
	if !d.Allowed || d.Matched {
		t.Fatalf("empty Disallow: %+v", d)
	}
	if d := r.Check("Other", "/anything"); d.Allowed {
		t.Fatal("* group blocks all")
	}
}

func TestCommentsAndUnknownLinesIgnored(t *testing.T) {
	r := mustParse(t, "\xef\xbb\xbf# top\nDisallow: /before-any-group\nUser-agent: * # everyone\nHost: example.com\nnot a directive\nDISALLOW: /a # note\nCrawl-delay: 3\nSitemap: https://example.com/s.xml\n")
	g, _ := r.GroupFor("x")
	if len(g.Rules) != 1 || g.Rules[0].Pattern != "/a" {
		t.Fatalf("rules: %+v", g.Rules)
	}
	if g.CrawlDelay != "3" {
		t.Errorf("crawl delay %q", g.CrawlDelay)
	}
	if len(r.Sitemaps) != 1 || r.Sitemaps[0] != "https://example.com/s.xml" {
		t.Errorf("sitemaps %v", r.Sitemaps)
	}
}

func TestSampleFile(t *testing.T) {
	f, err := os.Open("sample-robots.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		agent, path string
		allowed     bool
		why         string
	}{
		{"ExampleBot", "/public/page.html", true, "no rule matched"},
		{"ExampleBot", "/private/x.html", false, "Disallow: /private/"},
		{"ExampleBot", "/private/open/report.html", true, "Allow: /private/open/"},
		{"ExampleBot", "/files/doc.pdf", false, "Disallow: /*.pdf$"},
		{"ExampleBot", "/files/doc.pdf?x=1", true, "no rule matched"},
		{"ExampleBot", "/tmp", false, "Disallow: /tmp"},
		{"ExampleBot", "/tmp/a", true, "Allow: /tmp/"},
		{"OtherBot", "/files/doc.pdf", false, "Disallow: /*.pdf$"},
		{"BlockedBot", "/", false, "Disallow: /"},
		{"OpenBot", "/private/", true, "no rule matched"},
		{"Unknown", "/search?q=1", false, "Disallow: /search"},
	}
	for _, c := range cases {
		d := r.Check(c.agent, c.path)
		why := "no rule matched"
		if d.Matched {
			why = d.Rule.Line()
		}
		if d.Allowed != c.allowed || why != c.why {
			t.Errorf("%s %s: allowed=%v (%s), want %v (%s)", c.agent, c.path, d.Allowed, why, c.allowed, c.why)
		}
	}
	if g, _ := r.GroupFor("ExampleBot"); g.CrawlDelay != "2" {
		t.Errorf("crawl delay %q", g.CrawlDelay)
	}
	if g, _ := r.GroupFor("Unknown"); g.CrawlDelay != "10" {
		t.Errorf("crawl delay %q", g.CrawlDelay)
	}
}

func TestReport(t *testing.T) {
	r := mustParse(t, "User-agent: *\nDisallow: /a\nCrawl-delay: 5\nSitemap: https://example.com/s.xml\n")
	got := Report(r, "Bot", []string{"/a/b", "/c"})
	want := "agent Bot: group \"*\", 1 rules\n" +
		"BLOCKED /a/b  (Disallow: /a)\n" +
		"ALLOWED /c  (no rule matched)\n" +
		"Crawl-delay: 5\n" +
		"Sitemap: https://example.com/s.xml\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
