# robots-txt-check

Go command line tool and library. Give it a robots.txt file, a user-agent name and one or more paths. It says ALLOWED or BLOCKED for each path and prints the rule line that decided it, then the Crawl-delay of the chosen group and the Sitemap lines. Matching follows RFC 9309 for one file: consecutive User-agent lines share the rules under them, the group whose agent token is the longest case-insensitive match inside the agent name is used and * is the fallback, Allow and Disallow support the * wildcard and a final $ end anchor, the longest matching rule wins and Allow wins a tie, an empty Disallow allows everything, and no matching group means allowed.

Part of the [OneGTMLab](https://www.onegtmlab.dev) free GTM tools. Background on the idea: [web scraping](https://www.onegtmlab.dev/glossary/web-scraping).

## Install

```
go install github.com/jaizendra-netizen/robots-txt-check/cmd/robots-txt-check@latest

docker run --rm -v $PWD:/data quay.io/onegtmlab/robots-txt-check:1.0.0 -robots /data/sample-robots.txt -agent ExampleBot /public/page.html
```

## Use

Usage: robots-txt-check -robots FILE -agent NAME PATH [PATH...]. Each PATH starts with / and may carry a query string, which is part of the match. Paths are matched as written: percent-encoding is not normalised and matching is case-sensitive. Groups that name the same agent token are merged. Comments and unknown lines are ignored, and rules written before the first User-agent line are ignored. Exit code 0 when the check ran, 1 on a usage error or an unreadable file. In the sample, the ExampleBot group applies because the token examplebot sits inside the agent name; /tmp is blocked by Disallow: /tmp while /tmp/a is allowed by the longer Allow: /tmp/.

```
$ go run ./cmd/robots-txt-check -robots sample-robots.txt -agent ExampleBot/2.1 /public/page.html /private/x.html /private/open/report.html /files/doc.pdf /files/doc.pdf?x=1 /tmp /tmp/a
agent ExampleBot/2.1: group "examplebot", 5 rules
ALLOWED /public/page.html  (no rule matched)
BLOCKED /private/x.html  (Disallow: /private/)
ALLOWED /private/open/report.html  (Allow: /private/open/)
BLOCKED /files/doc.pdf  (Disallow: /*.pdf$)
ALLOWED /files/doc.pdf?x=1  (no rule matched)
BLOCKED /tmp  (Disallow: /tmp)
ALLOWED /tmp/a  (Allow: /tmp/)
Crawl-delay: 2
Sitemap: https://example.com/sitemap.xml
```

## Test

```
go test ./...
go vet ./...
```

Offline, no network calls, no dependencies beyond the language runtime. MIT licensed.
