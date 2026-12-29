# Credits

This project is a rewrite in Go of other people's work. The ideas, the
behaviour and most of the tests are theirs. The full text of every licence
named here is in the folder [licenses](licenses).

| What | Who | Licence | How it is used here |
| --- | --- | --- | --- |
| [Beautiful Soup](https://www.crummy.com/software/BeautifulSoup/) 4.15.0 | Copyright (c) Leonard Richardson | [MIT](licenses/beautifulsoup4.txt) | The library that is being rewritten |
| [html5lib](https://github.com/html5lib/html5lib-python) | Copyright (c) 2006-2013 James Graham and other contributors | [MIT](licenses/html5lib.txt) | The model for the package `engine` and for `webstream.go`, and the source of the table of named characters |
| [soupsieve](https://github.com/facelessuser/soupsieve) 4.1.6 | Copyright (c) 2018 - 2026 Isaac Muse | [MIT](licenses/soupsieve.txt) | The model for the package `css`, and the source of the table in `css/bidi.go` |
| [html5lib-tests](https://github.com/html5lib/html5lib-tests), commit 9b4a29c | Copyright (c) 2006-2013 James Graham, Geoffrey Sneddon, and other contributors | [MIT](licenses/html5lib-tests.txt) | Test data, copied unchanged into `testdata/html5lib-tests` |
| [Python](https://www.python.org/) 3.13 | Copyright (c) 2001-2023 Python Software Foundation | [PSF License Version 2](licenses/python.txt) | Python runs the originals for the comparison. The file `htmlparser.go` is a rewrite in Go of its modules `html.parser`, `html` and `_markupbase`, see below. The tables in `internal/charset/tables.go` were made with its codecs |
| [typing_extensions](https://github.com/python/typing_extensions) 4.16.0 | Copyright (c) 2001-2023 Python Software Foundation | [PSF License Version 2](licenses/python.txt) | Beautiful Soup needs it |
| [webencodings](https://github.com/CourtBouillon/webencodings) 0.6.1 | Copyright (c) 2012, Simon Sapin | [BSD 3-Clause](licenses/webencodings.txt) | html5lib needs it. The names of encodings in `internal/charset/tables.go` come from it |
| [six](https://github.com/benjaminp/six) 1.17.0 | Copyright (c) 2010-2024 Benjamin Peterson | [MIT](licenses/six.txt) | html5lib needs it |

The folder `originals` holds the unchanged archives of the seven downloads.
They are only used to compare this project with the originals. The Go code
never calls them.

What was changed in the rewrite of Python's `html.parser`: it is in Go and has
no regular expressions, it always reads a whole page at once, it keeps only the
mode `convert_charrefs=False`, and it hands what it finds directly to the part
that builds Beautiful Soup's tree. What it finds in a page is meant to be the
same.

The script `tools/encodings.py` writes `internal/charset/tables.go`. It asks
Python's codecs what every byte and character means, and takes the names that
encodings have on the web from the archive of webencodings in `originals`.

The script `tools/bidi.py` writes `css/bidi.go`, the table of characters that
are written from left to right or from right to left. It takes the table from
the archive of soupsieve in `originals`.

The tests in `tree_test.go`, `filter_test.go`, `element_test.go`,
`navigablestring_test.go`, `tag_test.go`, `dammit_test.go`,
`formatter_test.go`, `pageelement_test.go`, `builder_test.go`,
`builder_registry_test.go`, `htmlparser_test.go`, `html5lib_test.go`,
`smoke_test.go`, `css_test.go` and `fuzz_test.go`, and those in the function `Test_soup` of `soup_test.go`, are
translated from Beautiful Soup's own tests. The folder `leftout` lists those that
make no sense in Go. The pages in `testdata/bs4-fuzz` are copied unchanged from
Beautiful Soup's folder `bs4/tests/fuzz`.

The file `testdata/python-answers.jsonl` holds pages from Beautiful Soup's tests, and what Beautiful Soup answers.
The script `tools/match.py` writes it.

The way the engine reads HTML follows the
[HTML standard](https://html.spec.whatwg.org/multipage/parsing.html) of the
WHATWG.
