package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	robotstxt "github.com/jaizendra-netizen/robots-txt-check"
)

func main() {
	fs := flag.NewFlagSet("robots-txt-check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	robots := fs.String("robots", "", "path of the robots.txt file")
	agent := fs.String("agent", "", "user-agent name to check, for example ExampleBot")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: robots-txt-check -robots FILE -agent NAME PATH [PATH...]\nEach PATH starts with / and may include a query string. More: https://www.onegtmlab.dev/glossary/web-scraping")
		fs.PrintDefaults()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(1)
	}
	paths := fs.Args()
	if *robots == "" || strings.TrimSpace(*agent) == "" || len(paths) == 0 {
		fs.Usage()
		os.Exit(1)
	}
	for _, p := range paths {
		if !strings.HasPrefix(p, "/") {
			fmt.Fprintf(os.Stderr, "error: path %q must start with /\n", p)
			os.Exit(1)
		}
	}
	f, err := os.Open(*robots)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	defer f.Close()
	r, err := robotstxt.Parse(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Print(robotstxt.Report(r, *agent, paths))
}
