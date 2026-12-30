# soup

This finds things in web pages. You give it a page and say what you are looking
for, such as "every link in a headline", and it prints that. It also reads pages
whose HTML is broken, in the way browsers do.

It is a rewrite in Go of [Beautiful Soup](https://www.crummy.com/software/BeautifulSoup/),
the popular Python library for web scraping. The project has:

- a **command**, `soup`, that searches one page or follows the links of a website
  and can find the right search for a wish in plain English with a language model,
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
- It obeys each site's `robots.txt`. One known fault: a crawl with `--render`
  can still, rarely, send a request that `robots.txt` forbids, when the browser
  closes a page that is still loading something.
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

## Ask in plain English: soup ask

If you don't know CSS selectors, say what you want. `soup ask` takes the address of
a page and your wish in quotes. It loads the page, lets a language model find the
selector, and shows you the finished command with its first matches. Answer `y` if
they are right. Answer `n` to say what should be different, and it tries again.

It needs a model, in one of two ways:

- **With Claude Code:** install it, so that there is a command `claude`, and start
  that once to log in. If you have a login in the environment variable
  `CLAUDE_CODE_OAUTH_TOKEN`, that works too. If `claude` is there, it is always used.
- **With a key:** without `claude`, `soup` uses the key for the Anthropic API in the
  environment variable `ANTHROPIC_API_KEY`. The model is then `claude-opus-5-6`.

The environment variable `SOUP_MODEL` names another model, for both ways.

Good to know:

- Your wish, the address and a shortened copy of the page are sent to the model.
- Only public pages are possible: no addresses on your own computer or network, and
  none with a password in them.
- `soup` never prints or saves your token or key.
- **This part is an early version.** Asking, saving and `soup run` were tried by hand
  with Claude Code on live websites. The way with a key was only tested against a
  stand-in for the API.
- It loads the page again for every question, and sends up to 70,000 characters of it.
  One question about a large page (Yahoo) counted as $0.27 at list prices.
- It only sees the page you name. It does not open the links in it.
- Pages that JavaScript fills in cannot be asked about yet, because `soup ask` does
  not run scripts. Use `--render` with a selector of your own for them.

In the end, you can save the command under a name. `soup run NAME` then repeats it
without a model. If it finds nothing any more, because the page has changed, it
offers to ask the model again. The saved commands are in the file
`soup/saved.json` in your settings folder: `~/.config` on Linux (or
`XDG_CONFIG_HOME`, if that is set), `~/Library/Application Support` on a Mac and
`%AppData%` on Windows.

### Text and links side by side: --text

The commands that `soup ask` finds often have the option `--text`. You can use it
without a model too. It puts a space between parts of a page that stand apart, such
as the cells of a table: a row that is `Spade18.50yes` without it becomes
`Spade 18.50 yes`. Together with `--attr href`, it prints the text, a tab and the
link on one line.

### Five examples

These were written offline. In them, a small stand-in for `claude` gave
selectors that were written beforehand. A real model may choose other selectors.
Everything else is what `soup` really printed, for copies of the pages saved in
December 2026. So the numbers and names come from these copies, and you will see
others today. The copies came from a local server by `http://`, which was changed
to `https://` in the addresses here.

What you type stands behind each question. Where nothing stands there, only Enter
was pressed. The commands it shows start with `soup`: write `./soup` if the program
is only in this folder.

The partners of Y Combinator, each with a link:

```text
$ ./soup ask https://www.ycombinator.com/people "all the partners with links"
This command should do it:

  soup https://www.ycombinator.com/people 'div:has(> h2:-soup-contains-own("Partners")) > ul > a' --text --attr href

19 matches. The first 10:

  Gustaf Alströmer General Partner Gustaf Alströmer is a General Partner at YC. He spent 4.5 years at…	/people/gustaf-alstromer
  Harshita Arora General Partner Harshita Arora is a General Partner at YC. Previously, she co-founde…	/people/harshita-arora
  Grey Baker General Partner Grey Baker is a General Partner at YC. He was a co-founder of Pincites (…	/people/grey-baker
  Tom Blomfield General Partner Tom Blomfield is a General Partner at YC. He was co-founder of Monzo,…	/people/tom-blomfield
  Tyler Bosmeny General Partner Tyler Bosmeny is a General Partner at YC. He was the co-founder and C…	/people/tyler-bosmeny
  Nicolas Dessaigne General Partner Nicolas Dessaigne is a General Partner at YC. He was the co-found…	/people/nicolas-dessaigne
  Aaron Epstein General Partner Aaron Epstein is a General Partner at YC. He was co-founder of Creati…	/people/aaron-epstein
  Brad Flora General Partner Brad Flora is a General Partner at YC. He was co-founder and CEO of Perf…	/people/brad-flora
  Jared Friedman Managing Partner Jared Friedman is a Managing Partner at YC. He was cofounder of Scr…	/people/jared-friedman
  Chris Golda General Partner Chris Golda is a General Partner at YC. He was the co-founder and CEO o…	/people/christopher-golda

Is that right? [y/n] y
Save it under a name? (Enter for no)
```

The front page of Hacker News:

```text
$ ./soup ask https://news.ycombinator.com/ "all headlines with their links"
This command should do it:

  soup https://news.ycombinator.com/ '.titleline > a' --text --attr href

30 matches. The first 10:

  A 26-year-old glibc bug that gives you root without a password	https://wakefield.co/research/glibc-local-privilege-escalation
  Happy 17th Birthday to Krebsonsecurity.com	https://krebsonsecurity.com/2026/12/happy-17th-birthday-to-krebsonsecurity-com/
  Ask HN: Best short but information dense books?	item?id=51109767
  Unauthorized exfiltration from a testing environment	https://blog.google/innovation-and-ai/technology/safety-security/unauthorized-exfiltration-testing-environment/
  ChatGPT is not your friend	http://schwitzsplinters.blogspot.com/2026/05/chatgpt-is-not-your-friend-guest-post.html
  Europe's Electricity, Live	https://380kv.eu/
  Japan engineer behind QR code drew inspiration from Go board games with father	https://mainichi.jp/english/articles/20261228/p2a/00m/0na/011000c
  Why is everyone making the same game?	https://hkattelu.com/blog/why-is-everyone-making-the-same-game/
  Building a joyful and extensive font-testing machine	https://lucassifoni.info/blog/building-a-typographic-tester-station-with-elixir/
  The next wave of software innovation will come from removing layers	https://serce.me/posts/2026-12-29-the-next-wave-of-software-innovation-will-come-from-removing-layers

Is that right? [y/n] y
Save it under a name? (Enter for no)
```

A practice shop. This one saves the command and repeats it:

```text
$ ./soup ask https://books.toscrape.com/ "the full titles of all books with five stars"
This command should do it:

  soup https://books.toscrape.com/ 'article:has(.star-rating.Five) h3 a' --attr title

4 matches:

  Sapiens: A Brief History of Humankind
  Set Me Free
  Scott Pilgrim's Precious Little Life (Scott Pilgrim #1)
  Rip it Up and Start Again

Is that right? [y/n] y
Save it under a name? (Enter for no) five-stars
Saved. This repeats it without a model: soup run five-stars
$ ./soup run five-stars
Sapiens: A Brief History of Humankind
Set Me Free
Scott Pilgrim's Precious Little Life (Scott Pilgrim #1)
Rip it Up and Start Again
```

The projects that are popular on GitHub:

```text
$ ./soup ask https://github.com/trending "the links to the trending projects"
This command should do it:

  soup https://github.com/trending 'article.Box-row h2 a' --attr href

11 matches. The first 10:

  /0x0funky/agent-sprite-forge
  /BitterSecurity/Decepticon
  /Thysrael/Horizon
  /thisnick/agent-wechat
  /shinyobjectz/raea
  /infiniflow/ragflow
  /Panniantong/Agent-Reach
  /mattpocock/skills
  /pbakaus/impeccable
  /HeyPuter/everything

Is that right? [y/n] y
Save it under a name? (Enter for no)
```

The first answer is not always the right one. Then say `n`, and what is wrong:

```text
$ ./soup ask https://en.wikipedia.org/wiki/Web_scraping "all headings of the article"
This command should do it:

  soup https://en.wikipedia.org/wiki/Web_scraping h2 --text

7 matches:

  Contents
  History
  Techniques
  Legal issues
  Methods to prevent web scraping
  See also
  References

Is that right? [y/n] n
What should be different? (Enter to stop) leave out Contents, but add the smaller headings
This command should do it:

  soup https://en.wikipedia.org/wiki/Web_scraping '.mw-heading > :is(h2, h3)' --text

18 matches. The first 10:

  History
  Techniques
  Human copy-and-paste
  Text pattern matching
  HTTP programming
  HTML parsing
  DOM parsing
  Vertical aggregation
  Semantic annotation recognizing
  Computer vision web-page analysis

Is that right? [y/n] y
Save it under a name? (Enter for no)
```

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
