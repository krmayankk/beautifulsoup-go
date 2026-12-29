# What matches Beautiful Soup, and what does not

**In short:** wherever we compared, this gives the same answers as Beautiful Soup, except for the differences listed
below. It is not a drop-in copy: it is a Go library, without lxml.

## Beautiful Soup's own tests

Beautiful Soup 4.15.0 has 905 tests. 773 of them pass in Python here. Of those 773:

| | Tests |
| --- | --- |
| Converted to Go, and pass | **715** |
| Converted to Go, and fail | **0** |
| Left out | **58** |

Why the 58 were left out. The planner set the list of what may be left out before any code was written, and a worker

| Tests | What they are about |
| --- | --- |
| 35 | Python's keyword arguments, old names and the warnings about them. Go has neither |
| 9 | `pickle`, Python's way to store objects |
| 5 | Replacing Python classes by your own |
| 9 | Mistakes and habits that Go's compiler or types rule out, such as `soup("a")` |

The other 132 tests are skipped by Python here. 115 of them need lxml, which this project does not have. 16 fuzz tests
were converted too, and pass. One was left out. Every test left out is in [COMPARISON.md](COMPARISON.md) with its reason.

## The official HTML test files

These files are used unchanged, so nothing was converted.

| [html5lib-tests](https://github.com/html5lib/html5lib-tests) | Python's html5lib | This project |
| --- | --- | --- |
| Cutting HTML into pieces | 6,789 of 6,804 | **6,804 of 6,804** |
| Building the page tree | 1,558 of 1,725 | **1,721 of 1,725** |

Every case that Python passes, this passes too. The last 4 need JavaScript.

## But could the converted tests be wrong?

They could: AI agents converted them. So these checks do not use them. Both versions get the same question, and the
answers are compared:

| Question | Same answer |
| --- | --- |
| Pages and searches that Beautiful Soup's unchanged tests use, if they could be replayed, and rare CSS selectors | **1,887 of 1,887** |
| 25 real websites, on 29 December 2026 | **1,300 of 1,300** |
| The questions in COMPARISON.md | 388 of 400, and 12 with a known reason |

The first kind is part of `go test`. You can repeat the others:

```sh
go run ./compare
python3 -I tools/match.py live https://www.python.org https://en.wikipedia.org/wiki/HTML
```

## Known differences

- **Newer HTML:** Python's html5lib does not know some newer rules, for example for `<template>`. This follows the standard.
- **Text patterns** are Go's: no lookahead, and `\w` and `\d` only know plain letters and digits.
- **No lxml,** so no XML.
- More are listed in COMPARISON.md.

## What is not certain

- Nobody has used this in earnest yet.
- `--render` was only tried with Chrome's own protection switched off, and only on Linux.
