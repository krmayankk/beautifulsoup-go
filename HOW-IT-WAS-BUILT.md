# How this was built

AI agents built this with [perpetual](https://github.com/krmayankk/perpetual). A person set the goal and answered when an agent asked. One agent planned the steps and wrote a check for each. Others did the work. Plain code, not an agent, ran every check on a fresh copy and decided what passed.

All numbers here are counted from the record of the run. Texts marked as quoted were written by an agent.

## What it is

> A program and a Go library that pull the parts you want out of web pages, even badly written ones. It comes with a report that shows how close it is to Beautiful Soup, the Python original.
>
> Today, people who want this need Python and several add-on packages, and pages filled in by scripts need yet another tool. Go programmers cannot use Beautiful Soup at all. Soup is one file you can run, and Go programmers can build it into their own work.

Quoted from the plan.

More about the result itself: [COMPARISON.md](COMPARISON.md), [CREDITS.md](CREDITS.md), [README.md](README.md).

## In numbers

| | |
| --- | --- |
| Steps that passed their checks | 10 of 10 |
| Of those, by the first worker that tried | 6 |
| Time with at least one agent at work | 3 h 3 min |
| Time from start to finish | 6 h 34 min |
| Agent runs, with planning and checking | 31 |
| Times a person had to answer | 3 |
| Cost at the provider's list prices | $46.71 |
| Model | claude-opus-5-6 |
| Model calls | 243 |
| Tokens written by the model | 958,940 |
| Tokens read, new | 2,697,980 |
| Tokens read again from the cache | 29,803,813 |

## Why it was built this way

> You chose Go and its standard library only, so nothing needs installing to build it, and the result is one program file.
> 
> I ran the originals here. Your numbers are right: 6,789 of 6,804 tokenizer cases, 1,558 of 1,725 tree cases, and 773 passed with 132 skipped for Beautiful Soup.
> 
> Five things to know:
> - **A second parser is needed.** Most of Beautiful Soup's own tests use the simple parser that comes with Python, not html5lib. We rewrite that one too, or those tests could not pass. The html5lib rewrite stays the one you use by default.
> - **Tests left out.** At most 176 of the 905 tests may be left out: 115 for lxml, and 61 for things like pickle or old Python argument names. The checks hold that list, so a worker cannot add to it. If any other test cannot pass, the worker must stop and ask you.
> - **Tree cases.** The Go version must pass every case html5lib passes, and at least 1,700 in total. Four cases need JavaScript to run during parsing, so I expect those four to fail. Every case that fails will be listed.
> - **Browser safety.** Chrome's protective sandbox does not work on this machine. The program keeps the sandbox on. You can turn it off with --no-sandbox, and our tests here do.
> - **The originals are included.** The comparison needs them, so the project keeps copies of the seven downloaded packages with their credits. The two web pages are not copied.
> 
> I tried most of the checks against stand-ins built on the original. The checks for the comparison, the README and the final tidy-up have not had a full run, because they need the finished work.

Quoted from the plan.

## Steps

Work time adds up building and checking, also when they ran side by side.

| | Step | Workers it took | Work time | Cost | |
| --- | --- | --- | --- | --- | --- |
| 1 | Set up the Go project (module soup) with the originals, test data and credits, and rewrite html5lib's tokenizer in engine/ | 1 | 6 min | $1.50 | passed |
| 2 | Rewrite html5lib's tree building in engine/, so any HTML becomes the same tree a browser would build | 2 | 19 min | $4.59 | passed |
| 3 | Build the Go library's page tree: Python's simple html.parser, finding, moving around and changing (package soup) | 1 | 27 min | $6.14 | passed |
| 4 | Finish the library: printing, text encodings, warnings and parser options | 1 | 29 min | $10.15 | passed |
| 5 | Rewrite soupsieve in css/, so pages can be searched with CSS selectors | 2 | 41 min | $9.19 | passed |
| 6 | Build the soup command for one page (cmd/soup): file, web address or piped input; text, attribute, HTML or JSON | 1 | 8 min | $0.86 | passed |
| 7 | Add soup crawl: follow links politely and print every match with the page it came from | 1 | 13 min | $1.13 | passed |
| 8 | Add --render and --wait: let the installed Chrome or Chromium run a page's scripts before searching | 4 | 35 min | $4.17 | passed |
| 9 | Build go run ./compare: run the original and ours for real and write COMPARISON.md | 4 | 34 min | $4.13 | passed |
| 10 | Write the README with eight commands to paste, and tidy the project for publishing | 1 | 8 min | $0.85 | passed |

## What went wrong on the way

- Step 2 was started again: the agent went quiet and lost its lease
- Step 5 stopped to ask the owner: The selector work is finished and in the folder, but the second check, "The translated selector tests pass and nothing broke", cannot pass honestly. It requires zero skipped or failed tests anywhere in the project. There are 4 skips, and th…
- Step 9 was started again: The report is made fresh and its numbers match a separate count: It took longer than 2m0s.
- Step 9 was started again: the budget was used up
- Step 9 stopped to ask the owner: the budget was used up
- Step 8 was started again: the budget was used up
- Step 8 stopped to ask the owner: the budget was used up

## What was checked

Each check is a command that had to succeed on a fresh copy. The checks of earlier steps ran again after every later step.

- Step 1: All 6,804 tokenizer cases pass, with the original run alongside
- Step 1: Project builds, its own tests pass, originals and credits are in place
- Step 2: No tree case lost against the original, and at least 1,700 pass
- Step 2: All tests written so far still pass
- Step 3: Same answers as Beautiful Soup for finding, moving and changing
- Step 3: Every original test in these five files passes or is allowed to be left out
- Step 4: Same printed output and encodings as Beautiful Soup
- Step 4: Every original test in these nine files passes or is allowed to be left out
- Step 5: Same matches and same refusals as soupsieve
- Step 5: The translated selector tests pass and nothing broke
- Step 6: Files, pipes, web addresses, all outputs and all errors
- Step 6: All tests written so far still pass
- Step 7: Crawls small local websites correctly, with links in a circle and robots.txt
- Step 7: All tests written so far still pass
- Step 8: Finds a list filled in late by JavaScript, alone and in a crawl, and explains when it cannot
- Step 8: All tests written so far still pass
- Step 9: The report is made fresh and its numbers match a separate count
- Step 9: The numbers change when the tests change, and it works without the research folder
- Step 9: Every one of the 905 original tests passes or is allowed to be left out
- Step 10: All eight README commands print exactly what the README shows
- Step 10: Clean, credited, standard library only, and independent of the original

## What is not certain

What the worker of each step said it did not check, or was unsure about, when it handed over. Quoted. Later steps may have changed some of it.

**Step 1**

> Both checks passed on a fresh copy. I also ran 60,000 random broken inputs through the original and ours. They differed in only two ways, and in both ours follows the HTML standard: a doctype without a name gives null instead of an empty string, and a comment that starts with a NUL character followed by ">" is not cut short.
> 
> Not checked or worth knowing:
> - Speed was not measured.
> - xmlViolation.test is copied but not run. It has no ordinary cases, and the original does not run it either.
> - The tokenizer expects UTF-8 text. Detecting the encoding of a page is left to a later task.
> - For the tree builder: in the Data and CDATA section states, NUL characters are passed on as they are, as the standard says. It must also set State and AllowCDATA itself.
> - LICENSE is MIT and names "The authors of soup" as copyright holder. The owner may want their own name there.
> - research/, with the two web pages, was already committed to git before this task. I left it untouched, so it must be left out when the project is published.

**Step 2**

> I ran all four checks here and they pass, as does a 90-second fuzz run, but I did not compare against a real browser. &lt;select> follows the rules from before 2025, because the test cases expect them; today's browsers allow more elements inside it. Fragments are always read in standards mode, never quirks mode. The tree is not cut at 512 levels, as some browsers do. Element positions (line and column) are not recorded in the tree, so the library will need them added if it copies Beautiful Soup's sourceline. The 20,000-&lt;div> check produces 400 MB of output: our driver used about 24 MB for it, but the checking script itself needs much more, which could matter on a machine with less than the 2 GB I had here. The Attr type gained a Namespace field, so code that writes Attr{"a", "b"} without field names no longer compiles.

**Step 3**

> Checks: I ran both new checks in full, and the project, vet and go test checks. For the tokenizer and tree checks I ran a shortened copy that tests only our side: 6,804 of 6,804 and 1,721 of 1,725. It did not run the original alongside, and it left out the two very large tree inputs; my own test does read a page 100,000 tags deep.
> 
> I also compared thousands of random broken pages, and the saved Hacker News and Wikipedia pages, with the original. These differences remain:
> 1. With html5lib, trees sometimes differ because our engine follows the HTML standard where Python's html5lib does not (&lt;template>, tags inside &lt;svg> or &lt;math>, a line break after &lt;pre>, some spaces around tables).
> 2. Moving a tag into one of its own children returns an error in ours. The original makes a loop and loses that part of the page.
> 3. Limit(0) always means no limit. From reading its code, the original returns one result for limit=0 when there are other conditions.
> 4. Search patterns use Go's regular expressions: no lookahead, and \w, \d and \s cover ASCII only.
> 
> Two oddities are copied from the original on purpose. With html5lib (the default), the text of &lt;script> and &lt;style> counts as normal page text, and asking a &lt;script> tag for its own text gives nothing. With html.parser, an empty comment gets a space.
> 
> Line numbers are only known with html.parser. Searches return a plain Go slice, so the ResultSet tests are translated to slices. Go has no warnings, so tests that also check a warning leave out that part and say so in a comment.

**Step 4**

> **Checks I ran**
> - The print comparison passes: 320 questions, 0 different.
> - I no longer had the exact scripts for the original-test check and the "must still pass" checks, so I rebuilt them.
> - In my rebuilt test check, all 407 original tests of these nine files (127 of them left out with reasons) and the 217 earlier ones are accounted for.
> - For the tokenizer, tree, find, walk and edit comparisons, I compared about 33,700 answers with the previous commit's program instead of the original, and none differed.
> - For the project check, I ran `go vet`, the tests and the module list, and confirmed that `originals` still matches `research`. I did not re-check the test data counts.
> 
> **Known differences from Beautiful Soup**
> - With the html5lib parser, a few odd pages give a different tree, because the engine follows the current HTML standard where html5lib does not. Examples are `<template>` before the body, `</p>` inside `<svg>`, `</br>` before `<frameset>`, and the first line break in a `<textarea>` in a table. This comes from the earlier engine work.
> - In one rare case, text inside a table, the line number of a reopened tag differs.
> - Rare encodings are not supported: hz, utf-7, johab, the JIS X 0213 family, and the less common iso-2022 variants.
> - `punycode` and `unicode_escape` can be written but not read.
> - For an empty page of bytes, the library does not claim that characters were replaced, while the original does.
> 
> **Tests adapted for Go**
> - A few tests are adapted because Go has no classes to replace, for example the custom builder, the rejected page and `new_tag`. A comment in each says what differs.
> 
> **Regenerating the encoding tables**
> - They were generated with Python 3.13, so another Python version may give slightly different tables.

**Step 5**

> 1. Known failures: following the owner's note, I changed engine/tree_test.go so that the four html5lib tree cases that need JavaScript are logged as "known failure" instead of skipped. The selector check needs this, because it allows no skips anywhere. These four still do not pass, but `go test` now shows them as PASS. COMPARISON.md must therefore take them from engine/known-failures.txt, or from the driver's real results, and not count them as passed. An unlisted failure, or a listed case that starts to pass, still fails the test.
> 
> 2. Checks: I ran both task checks on a fresh copy, along with vet, all Go tests and most of the project check. I did not rerun the other "must still pass" scripts (tokenizer, tree, find, print and the two test-name checks). The engine, find and print code is unchanged; I only added a "select" request to the driver.
> 
> 3. Extra comparison: about 49,000 random questions against the original, in the final version of my temporary test, gave no differences. Pages where html5lib and our engine build different trees were left out, because selectors can give different answers there. That test is not in the project.
> 
> 4. Small differences from soupsieve:
> - A tag taken out of an XML document is treated as HTML. No parser here produces XML.
> - There is no warning that :contains is an outdated name.
> - Filter works on the children of a tag, not on any list of tags.
> - Error messages have their own wording.

**Step 6**

> Passed: this task's check, go vet, all Go tests, and the selector-test check (60 pass, none skipped or failed). Not rerun: the other "must still pass" scripts that compare with the Python originals; I only added cmd/soup and a .gitignore line, and changed no engine or library file. Real websites and HTTPS were not tried because there is no network; web loading was only tested against local HTTP servers.
> 
> One deliberate difference from Beautiful Soup with html5lib: if neither the server nor the page names an encoding and the bytes are valid UTF-8, the command reads the page as UTF-8, not Windows-1252. Otherwise a piped "café" would come out garbled. The library itself is unchanged.
> 
> My own choices: requests stop after 30 seconds in total or 50 MB, and a page over the size limit is an error, not cut off. A match without text prints an empty line. --attr, --html and --json cannot be combined.

**Step 7**

> Checks: I ran the crawl check, go vet and all Go tests, and they pass. I did not run the separate "must still pass" scripts (comparisons with the original, and the one for files, pipes and web addresses). The library and engine are untouched, but I did change the loading and printing code of the one-page command; only its Go tests and a few runs by hand cover that. Nothing was tried on real websites or over https.
> 
> Choices the task did not spell out:
> - Failed pages count towards --max-pages. Links forbidden by robots.txt count only if robots.txt itself had to be requested for them.
> - If robots.txt answers with a server error or 429, or cannot be reached, the whole site counts as forbidden. A missing robots.txt allows everything.
> - A robots.txt that redirects to another site's robots.txt is followed there even without --any-site, as RFC 9309 asks.
> - http and https on their usual ports count as different sites, because the ports differ.
> - Pages after the start page that are not HTML or XML are skipped, with a note on stderr.
> - Only links in "a" and "area" elements are followed. rel=nofollow and robots meta tags are ignored.
> - With --json, the output appears only when the crawl ends.

**Step 8**

> - Only tested with Chromium 156 on Linux. The macOS and Windows parts pass Go's static check (go vet) but were never run.
> - This test machine cannot start the browser with its sandbox on, so every successful run used --no-sandbox. With the sandbox on, I only saw the browser refuse to start and soup explain why.
> - The engine, library and selector comparison checks against the Python originals were not run again. This change does not touch that code, and all Go tests pass. The checks for this task, the plain command and the plain crawl were run and pass.
> - robots.txt, the waits and the no-page-twice rule apply to page visits. Data, scripts and images that a page loads for itself are not held back, but frames, preloaded pages and pop-ups are blocked in a crawl.
> - The browser may refresh the system's usual font cache in the user's home folder. Its own profile and temporary files are removed.

**Step 9**

> The earlier try was sent back for taking over 2 minutes. The previous worker cut the time: with an empty Go build cache, that whole check now takes 26 seconds here, and the command alone about 18. A much busier computer could still be slow, and I could not recreate the slow run itself.
> 
> I ran all three checks of this task on fresh copies and they passed. So did `go vet` and all of the project's Go tests. I did not rerun the other earlier checks, such as those for the command and the crawler, because this task changed no code of the program itself.
> 
> Of 400 questions, 12 get a different answer, each with a written reason: 6 because Go's text patterns work differently from Python's, and 6 because the original does not know newer HTML rules. Ours fails 4 of the 1,725 tree cases, which need JavaScript to run while the page is read; the original fails them too.
> 
> The speed numbers vary a little with each run.

**Step 10**

> The three commands for real websites were never run. I tried the Hacker News and Wikipedia selectors on the saved copies only, and the JavaScript practice site is from memory.
> 
> The research folder is still tracked in git, because the checks need it. Leave it out when you publish, including from the git history, since it holds the Hacker News and Wikipedia pages. The comparison still works without it, but asks 262 questions instead of 400.
> 
> I ran the JavaScript example only with the browser's sandbox turned off, because the browser cannot start with it here.
> 
> I ran both checks for this task and all Go tests, but not each of the earlier checks again. No program code was changed.
