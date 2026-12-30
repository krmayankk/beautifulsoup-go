# soup

This finds things in web pages. You give it a page and say what you are looking
for, such as "every link in a headline", and it prints that. It also reads pages
whose HTML is broken, in the way browsers do.

It is a rewrite in Go of [Beautiful Soup](https://www.crummy.com/software/BeautifulSoup/),
the popular Python library for web scraping. The project has:

- a **command**, `soup`, that searches one page or follows the links of a website,
- a **library** for Go programs, to find, move through, change and print a page,
- the two parts below it, also rewritten: the HTML parser of html5lib (in
  `engine`) and the CSS selectors of soupsieve (in `css`).

It needs nothing but Go's standard library.

## Does it match the original?

| | Python | This project |
| --- | --- | --- |
| Beautiful Soup's tests that pass in Python here | 773 | 715 converted and pass, 0 fail, 58 left out |
| Official HTML files: cutting into pieces | 6,789 of 6,804 | **6,804** |
| Official HTML files: building the tree | 1,558 of 1,725 | **1,721** |
| Same question to both, on 25 real websites | | 1,300 of 1,300 the same |

[WHAT-MATCHES.md](WHAT-MATCHES.md) says why 58 were left out, how we know that the converted tests are fair, and what
differs. [COMPARISON.md](COMPARISON.md) has every detail, and the speed of both.

## Build it

You need [Go](https://go.dev/dl/) 1.24 or newer. To install the command `soup`:

```sh
go install github.com/krmayankk/beautifulsoup-go/cmd/soup@latest
```

Or build it yourself, in the folder of this project:

```sh
go build -o soup ./cmd/soup
```

That makes the program `soup`. `./soup --help` lists all options.

## Eight commands to try

They use the small pages in the folder [examples](examples), so they need neither
the internet nor a browser. The first line after `$` is what you paste. Below it is
what comes back.

The text of every headline:

```console
$ ./soup examples/news.html h2
The old bridge is open again
Bakery wins a prize for its café
More rain this week
```

Where the links in the headlines lead:

```console
$ ./soup examples/news.html 'h2 a' --attr href
/bridge.html
/bakery.html
https://example.com/rain
```

Only the headlines of articles written by Ana:

```console
$ ./soup examples/news.html 'article:has(b:-soup-contains("Ana")) h2'
The old bridge is open again
More rain this week
```

The top article as JSON, for other programs:

```console
$ ./soup examples/news.html 'article.top a' --json
[
  {
    "tag": "a",
    "attrs": {
      "href": "/bakery.html"
    },
    "text": "Bakery wins a prize for its café",
    "html": "<a href=\"/bakery.html\">Bakery wins a prize for its café</a>"
  }
]
```

What the shop has in stock:

```console
$ ./soup examples/shop.html 'tr:not(.sold-out) > td:first-child'
Spade
Bucket
```

The prices, sorted by another program:

```console
$ ./soup examples/shop.html .price | sort -n
6.25
12.00
18.50
```

A page piped in. Most of its tags are never closed, and `--html` shows how they
were repaired:

```console
$ cat examples/broken.html | ./soup li --html
<li>One</li>
<li>Two <b>bold <i>both</i></b><i> italic</i></li>
<li>Three
</li>
```

HTML typed on the spot:

```console
$ echo '<p>One<p class=x>Two' | ./soup p.x
Two
```

## Follow links: soup crawl

`soup crawl` starts at a web address, follows the links and prints every match
behind the address of its page:

```sh
./soup crawl https://example.com h1 --depth 2 --max-pages 50
```

It is made to be polite, and always comes to an end:

- It stays on the site it started on, unless you add `--any-site`.
- It visits no page twice, even if links go in a circle.
- It obeys each site's `robots.txt`.
- It waits 1 second between two requests to a site. `--delay` changes that, but not
  below 0.1. If `robots.txt` asks for a longer wait, that counts.
- It follows links at most 2 deep and visits at most 50 pages. `--depth` and
  `--max-pages` change these limits, but cannot turn them off.

## Pages built by JavaScript: --render

Some pages are nearly empty until their scripts have run. With `--render`, `soup`
opens the page in the Chrome or Chromium on your computer, without a window, lets
the scripts run, and searches the result. This works for one page and for a crawl.
`--wait` waits until something you name has appeared, for 10 seconds at most
unless `--wait-timeout` says otherwise.

[examples/late.html](examples/late.html) fills its list after one second. With a
browser installed, this prints the three fruits in it. Without `--render`, it
prints nothing:

```sh
./soup examples/late.html li --render --wait li
```

If there is no browser, `soup` says so. Everything else works without one. If yours
is in an unusual place, put its path into the environment variable `SOUP_BROWSER`.

**--no-sandbox:** browsers lock the pages they open into a sandbox, so that a
harmful page cannot get at your computer. `soup` leaves this protection on unless
you ask otherwise. In some containers the browser cannot start with it, and then
`soup` tells you. Add `--no-sandbox` only there, and only for pages that you trust.

## Use it from Go

In the folder of your own module:

```sh
go get github.com/krmayankk/beautifulsoup-go@latest
```

Then:

```go
package main

import (
	"fmt"
	"log"

	soup "github.com/krmayankk/beautifulsoup-go"
)

func main() {
	doc := soup.Parse(`<h1>Fruit</h1><ul><li class="new">Apple<li>Pear</ul>`)

	// Search as with find() and find_all().
	fmt.Println(doc.Find("li", soup.Class("new")).Text())
	for _, li := range doc.FindAll("li") {
		fmt.Println(li.Text())
	}

	// Search with a CSS selector, as with select().
	items, err := doc.Select("h1 + ul > li")
	if err != nil {
		log.Fatal(err)
	}

	// Move around, change and print.
	pear := items[1]
	fmt.Println(pear.PreviousSibling().Text())
	pear.SetAttr("class", "ripe")
	pear.Append(" and plum")
	fmt.Println(doc.Find("ul"))
}
```

It prints:

```text
Apple
Apple
Pear
Apple
<ul><li class="new">Apple</li><li class="ripe">Pear and plum</li></ul>
```

`soup.Parse` reads pages as browsers do. `soup.ParseBytes` and `soup.ParseReader`
also find out the encoding, and their options can choose the simpler parser that
works like the one that comes with Python. `go doc -all .` in this folder shows
everything.

## Compare it with the original

```sh
go run ./compare
```

This runs the original and this rewrite and writes [COMPARISON.md](COMPARISON.md)
again. It needs Python 3 with pytest, but no internet: the originals are in the
folder `originals`. Only the comparison uses them, never the program.

The report in this project also used saved copies of two real web pages, which
belong to others and are not published here. Without them, `go run ./compare`
leaves out the questions about these two pages, so it counts fewer.

`go test ./...` runs only the tests of the rewrite and needs no Python.

## Real websites (not run by me)

These three were written offline, so nobody has run them yet and there is no output
to show. Websites change, so a selector may need an update.

The links on the front page of Hacker News:

```sh
./soup https://news.ycombinator.com/ '.titleline > a' --attr href
```

The headings of a Wikipedia article and of a few pages it links to:

```sh
./soup crawl https://en.wikipedia.org/wiki/Web_scraping h1 --depth 1 --max-pages 5
```

A practice website whose quotes are filled in by JavaScript. This needs Chrome or
Chromium:

```sh
./soup https://quotes.toscrape.com/js/ .quote --render --wait .quote
```

## Credits and licence

The ideas, the behaviour and most of the tests are the work of the people behind
Beautiful Soup, html5lib and soupsieve. [CREDITS.md](CREDITS.md) names them and
their licences. This project has the [MIT licence](LICENSE).

## How it was built

By AI agents, in checked steps. [HOW-IT-WAS-BUILT.md](HOW-IT-WAS-BUILT.md) has the time, the cost, what went wrong and what is uncertain.

[![The whole run: five rows of boxes joined by arrows, from "Goal set" to "Achieved"](docs/how-it-was-built.png)](docs/how-it-was-built.png)

Every lane is one agent or the person, and time runs to the right, over five rows. Red arrows are what went wrong.
