// Command soup prints what a CSS selector finds in a web page.
//
//	soup page.html 'h2 a' --attr href
//
// With crawl, it also follows the links of the page.
//
//	soup crawl https://example.com h1 --depth 2 --max-pages 50
//
// With --render, the installed Chrome or Chromium runs the scripts of each page
// before it is searched.
//
//	soup https://example.com li --render --wait li
//
// With ask, a model finds the selector: through the installed claude command, or
// with the key in ANTHROPIC_API_KEY.
//
//	soup ask https://example.com 'all headings'
//
// With run, a command that was saved then is repeated without a model.
//
//	soup run headings
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	soup "github.com/krmayankk/beautifulsoup-go"
)

const usage = `Usage: soup [SOURCE] SELECTOR [[--text] [--attr NAME] | --html | --json]
       soup crawl ADDRESS SELECTOR [--depth N] [--max-pages N]
                  [--delay SECONDS] [--any-site]
                  [[--text] [--attr NAME] | --html | --json]
       soup ask ADDRESS WISH
       soup run NAME
The first two with: [--render [--wait SELECTOR [--wait-timeout SECONDS]] [--no-sandbox]]

Prints every part of a web page that matches a CSS selector.

SOURCE is a file, a web address that starts with http:// or https://, or - for
piped input. Without it, piped input is read.

By default, the text of every match is printed on a line of its own.
  --attr NAME  print the value of this attribute, if the match has it
  --text       print the text with a space wherever a block such as a paragraph,
               a table cell or a new line begins or ends, so that words of
               different blocks stay apart; with --attr, print this text, a tab
               and the attribute
  --html       print the HTML
  --json       print a list with the tag, attributes, text and HTML

soup crawl also follows the links of the page and prints every match behind the
address of its page and a tab. With --json, the matches have a "url". It obeys
the robots.txt of each site and requests no address twice.
  --depth N        how many links to follow one after the other (default 2)
  --max-pages N    how many pages to visit at most, with failed ones (default 50)
  --delay SECONDS  the wait between two requests to a site (default 1, at least
                   0.1); robots.txt can make it longer
  --any-site       also visit other sites than that of the start page

For pages that are built by JavaScript, --render opens each page in the installed
Chrome or Chromium, without a window, and searches what its scripts made of it.
Links that were added by scripts are followed too.
  --wait SELECTOR  wait until something in the page matches this selector
  --wait-timeout SECONDS
                   how long to wait for that at most (default 10); then a single
                   page fails, and a crawl searches the page as it is
  --no-sandbox     start the browser without its sandbox, which some containers
                   need; only for pages that you trust
The environment variable SOUP_BROWSER names the browser if it is not found.

soup ask turns a WISH in plain English into a soup command for the page. It shows
the command with its first matches, asks if that is right, and tries again if you
say what should be different. It only opens public web pages. The wish and a
shortened copy of the page go to a model, in one of two ways:
  claude             the installed command of Claude Code, after its login; if it
                     is there, it is always used
  ANTHROPIC_API_KEY  without claude, the key in this environment variable is used
The environment variable SOUP_MODEL names another model than the usual one.
In the end, the command can be saved under a name.

soup run repeats the command that was saved under NAME and prints the same as the
command itself. It needs no model. If it finds nothing any more, it offers to ask
the model again.

Options can be anywhere. After -- nothing is an option.

  soup page.html 'h2 a' --attr href
  soup page.html 'h2 a' --text --attr href
  soup https://example.com h1
  cat page.html | soup 'table td' --json
  soup crawl https://example.com h1 --depth 1
  soup https://example.com li --render --wait li
  soup ask https://example.com 'all headings with their links'
  soup run headings
`

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

// run does everything and returns the exit code: 2 for a wrong command line, 1
// for other errors.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "ask" {
		return ask(args[1:], stdin, stdout, stderr)
	}
	if len(args) > 0 && args[0] == "run" {
		return runSaved(args[1:], stdin, stdout, stderr)
	}
	c, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "soup: %v\nsoup --help shows how to use it.\n", err)
		return 2
	}
	if err := c.run(stdin, stdout, stderr); err != nil {
		fmt.Fprintln(stderr, "soup:", err)
		return 1
	}
	return 0
}

// command is what the command line asks for.
type command struct {
	source   string // "-" for piped input
	selector *soup.Selector
	format   format     // nil for JSON
	limits   *limits    // nil if only one page is wanted
	render   *rendering // nil to do without a browser
}

func parseArgs(args []string) (*command, error) {
	if len(args) == 0 {
		return nil, errors.New("a selector is missing")
	}
	crawl := args[0] == "crawl"
	if crawl {
		args = args[1:]
	}
	var attr string
	var text, html, asJSON bool
	flags := flag.NewFlagSet("soup", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&attr, "attr", "", "")
	flags.BoolVar(&text, "text", false, "")
	flags.BoolVar(&html, "html", false, "")
	flags.BoolVar(&asJSON, "json", false, "")

	var render bool
	var r rendering
	var waitTimeout float64
	flags.BoolVar(&render, "render", false, "")
	flags.StringVar(&r.waitText, "wait", "", "")
	flags.Float64Var(&waitTimeout, "wait-timeout", 10, "")
	flags.BoolVar(&r.noSandbox, "no-sandbox", false, "")

	var l limits
	var delay float64
	if crawl {
		flags.IntVar(&l.depth, "depth", 2, "")
		flags.IntVar(&l.maxPages, "max-pages", 50, "")
		flags.Float64Var(&delay, "delay", 1, "")
		flags.BoolVar(&l.anySite, "any-site", false, "")
	}

	// The package flag stops at the first word that is no option, so it has to
	// start again behind each of them.
	var rest []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, rest = args[:i], args[i+1:]
	}
	var words []string
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			if name, ok := strings.CutPrefix(err.Error(), "flag provided but not defined: -"); ok {
				err = fmt.Errorf("unknown option --%s", name)
			}
			return nil, err
		}
		if args = flags.Args(); len(args) > 0 {
			words = append(words, args[0])
			args = args[1:]
		}
	}
	words = append(words, rest...)

	c := &command{source: "-", format: formatText}
	formats := 0
	given := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) {
		given[f.Name] = true
		if f.Name == "attr" || (f.Name == "html" || f.Name == "json") && f.Value.String() == "true" {
			formats++
		}
		if f.Name == "attr" {
			c.format = formatAttr(attr)
		}
	})
	switch {
	case formats > 1:
		return nil, errors.New("only one of --attr, --html and --json is possible")
	case text && (html || asJSON):
		return nil, errors.New("--text is not possible with --html or --json")
	case html:
		c.format = formatHTML
	case asJSON:
		c.format = nil
	case formats == 1 && (attr == "" || attr[0] == '-'):
		return nil, errors.New("--attr needs the name of an attribute")
	case text && formats == 1:
		c.format = formatTextAndAttr(attr)
	case text:
		c.format = formatBlockText
	}

	switch len(words) {
	case 0:
		return nil, errors.New("a selector is missing")
	case 1:
	case 2:
		c.source = words[0]
	default:
		return nil, fmt.Errorf("too many words: %q (a selector with spaces needs quotes)", words)
	}
	if crawl {
		switch {
		case len(words) < 2:
			return nil, errors.New("crawl needs an address and a selector")
		case !isAddress(c.source):
			return nil, fmt.Errorf("crawl needs a web address that starts with http:// or https://, not %q", c.source)
		case l.depth < 0:
			return nil, errors.New("--depth cannot be below 0")
		case l.maxPages < 1:
			return nil, errors.New("--max-pages cannot be below 1")
		case !(delay >= 0.1): // also refuses NaN
			return nil, errors.New("--delay cannot be below 0.1")
		}
		l.delay = seconds(delay)
		c.limits = &l
	}
	switch {
	case !render && (given["wait"] || given["wait-timeout"] || r.noSandbox):
		return nil, errors.New("--wait, --wait-timeout and --no-sandbox are only possible with --render")
	case given["wait-timeout"] && !given["wait"]:
		return nil, errors.New("--wait-timeout is only possible with --wait")
	case !(waitTimeout > 0): // also refuses NaN
		return nil, errors.New("--wait-timeout has to be above 0")
	case render && c.source == "-":
		return nil, errors.New("--render needs a file or a web address")
	}
	var err error
	if given["wait"] {
		if r.wait, err = soup.CompileSelector(r.waitText, soup.SelectorOptions{}); err != nil {
			return nil, fmt.Errorf("--wait: %w", err)
		}
		r.timeout = seconds(waitTimeout)
	}
	if render {
		c.render = &r
	}
	c.selector, err = soup.CompileSelector(words[len(words)-1], soup.SelectorOptions{})
	return c, err
}

func (c *command) run(stdin io.Reader, stdout, stderr io.Writer) error {
	if c.limits != nil {
		return c.crawl(stdout, stderr)
	}
	if c.source == "-" && isTerminal(stdin) {
		fmt.Fprintln(stderr, "soup: no file or address was given, so type the page here and end it with Ctrl-D")
	}
	p, err := c.load(stdin, stderr)
	if err != nil {
		return err
	}
	doc, err := p.parse()
	if err != nil {
		return err
	}
	return c.print(stdout, c.selector.Select(doc, 0))
}

// print writes the matches of a single page.
func (c *command) print(stdout io.Writer, matches []*soup.Node) error {
	if c.format != nil {
		return printLines(stdout, c.format, "", matches)
	}
	list := make([]match, len(matches))
	for i, n := range matches {
		list[i] = newMatch(n)
	}
	return printJSON(stdout, list)
}

// load gets the only page.
func (c *command) load(stdin io.Reader, stderr io.Writer) (p *page, err error) {
	if c.render == nil {
		return load(c.source, stdin)
	}
	file := !isAddress(c.source)
	if file {
		if p, err = load(c.source, nil); err != nil {
			return nil, err
		}
	}
	r, err := startRenderer(*c.render, notes(stderr))
	if err != nil {
		return nil, err
	}
	defer r.close()
	if file {
		return r.openFile(c.source, p)
	}
	return r.openAddress(c.source)
}

// notes returns a function that writes messages which do not end the program.
func notes(stderr io.Writer) func(format string, args ...any) {
	return func(format string, args ...any) { fmt.Fprintf(stderr, "soup: "+format+"\n", args...) }
}

func (c *command) crawl(stdout, stderr io.Writer) error {
	note := notes(stderr)
	var r *renderer
	if c.render != nil {
		var err error
		if r, err = startRenderer(*c.render, note); err != nil {
			return err
		}
		defer r.close()
	}
	list := []pageMatch{}
	err := crawl(c.source, *c.limits, r, note, func(address string, doc *soup.Node) error {
		matches := c.selector.Select(doc, 0)
		if c.format != nil {
			return printLines(stdout, c.format, address+"\t", matches)
		}
		for _, n := range matches {
			list = append(list, pageMatch{address, newMatch(n)})
		}
		return nil
	})
	if err != nil || c.format != nil {
		return err
	}
	return printJSON(stdout, list)
}

// isTerminal reports whether r waits for somebody who types.
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}
