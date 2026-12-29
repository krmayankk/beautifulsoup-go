package main

import (
	"errors"
	"fmt"
	"html"
	"maps"
	"path"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// report is everything that was measured.
type report struct {
	versions struct{ Python, Beautifulsoup, Html5lib, Soupsieve string }
	engine   engineResult
	library  []libraryTest
	ours     goResults
	leftOut  map[string]map[string]string
	answers  answersResult
	speed    []speedRow
}

// engineRow is one half of the engine's tests.
type engineRow struct {
	name                           string
	original                       map[string]bool
	test                           string // the Go test that runs the cases
	passed, passedOurs, onlyTheirs int
	failed                         []string // cases that ours fails
}

func (r *report) engineRows() []engineRow {
	rows := []engineRow{
		{name: "tokenizer", original: r.engine.Tokenizer, test: "TestHTML5LibTokenizer/"},
		{name: "tree construction", original: r.engine.Tree, test: "TestHTML5LibTree/"},
	}
	for i := range rows {
		row := &rows[i]
		for _, key := range slices.Sorted(maps.Keys(row.original)) {
			theirs, ours := row.original[key], r.ours.passes(row.test+key)
			if theirs {
				row.passed++
			}
			if ours {
				row.passedOurs++
			} else {
				row.failed = append(row.failed, key)
				if theirs {
					row.onlyTheirs++
				}
			}
		}
	}
	return rows
}

// libraryRow counts the tests of one file. Variants of a test count one each.
type libraryRow struct {
	file                                 string
	passed, skipped, passedOurs, leftOut int
	failed, failedOurs                   []string
}

func (r *report) libraryRows() []libraryRow {
	counts := map[libraryTest]int{}
	variant := func(t libraryTest) libraryTest { return libraryTest{File: t.File, Name: t.Name} }
	for _, t := range r.library {
		counts[variant(t)]++
	}
	rows := map[string]*libraryRow{}
	seen := map[libraryTest]bool{}
	for _, t := range r.library {
		row := rows[t.File]
		if row == nil {
			row = &libraryRow{file: t.File}
			rows[t.File] = row
		}
		switch t.Outcome {
		case "passed":
			row.passed++
		case "skipped":
			row.skipped++
		default:
			row.failed = append(row.failed, t.File+" "+t.Name)
		}
		key := variant(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		if r.leftOut[t.File][t.Name] != "" {
			row.leftOut += counts[key]
			continue
		}
		passed := r.ours.variants(t, counts[key])
		row.passedOurs += passed
		if passed < counts[key] {
			row.failedOurs = append(row.failedOurs, fmt.Sprintf("%s %s: %d of %d", t.File, t.Name, passed, counts[key]))
		}
	}
	total := libraryRow{file: "total"}
	var list []libraryRow
	for _, file := range slices.Sorted(maps.Keys(rows)) {
		row := *rows[file]
		list = append(list, row)
		total.passed += row.passed
		total.skipped += row.skipped
		total.passedOurs += row.passedOurs
		total.leftOut += row.leftOut
		total.failed = append(total.failed, row.failed...)
		total.failedOurs = append(total.failedOurs, row.failedOurs...)
	}
	return append(list, total)
}

// checkLeftOut makes sure that the folder leftout only names tests that exist.
func (r *report) checkLeftOut() error {
	exists := map[string]bool{}
	for _, t := range r.library {
		exists[t.File+" "+t.Name] = true
	}
	for file, tests := range r.leftOut {
		for name := range tests {
			if !exists[file+" "+name] {
				return fmt.Errorf("leftout: %s has no test %s", file, name)
			}
		}
	}
	return nil
}

// problem returns an error if a difference is not explained.
func (r *report) problem() error {
	var errs []error
	for _, d := range r.answers.differences {
		if d.why == "" {
			errs = append(errs, fmt.Errorf("the answers to %s differ, and %s has no reason of 20 letters or more without %q", d.ID, differencesFile, "|"))
		}
	}
	return errors.Join(errs...)
}

// table writes the lines with the results of all tests.
func (r *report) table() string {
	var b strings.Builder
	for _, row := range r.engineRows() {
		n := len(row.original)
		fmt.Fprintf(&b, "| Engine: %s | %d of %d | %d of %d |\n", row.name, row.passed, n, row.passedOurs, n)
	}
	for _, row := range r.libraryRows() {
		fmt.Fprintf(&b, "| Beautiful Soup: %s | %d passed, %d skipped | %d passed, %d left out |\n",
			row.file, row.passed, row.skipped, row.passedOurs, row.leftOut)
	}
	return b.String()
}

func (r *report) answersLine() string {
	t := r.answers.total()
	line := fmt.Sprintf("Answers compared: %d. Same: %d. Different: %d.\n", t.asked, t.theSame, len(r.answers.differences))
	if len(r.answers.missing) > 0 {
		line += fmt.Sprintf("\nPages not found: %s. Questions about them that were not asked: %d.\n",
			strings.Join(r.answers.missing, ", "), r.answers.notAsked)
	}
	return line
}

// summary is what the command prints.
func (r *report) summary() string {
	s := r.table() + "\n" + r.answersLine()
	for _, id := range r.answers.outdated {
		s += fmt.Sprintf("%s explains %s, but the answers are the same.\n", differencesFile, id)
	}
	return s
}

func (r *report) markdown() string {
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	list := func(items []string) {
		for _, item := range items {
			p("- %s", item)
		}
		if len(items) == 0 {
			p("None.")
		}
		p("")
	}
	v := r.versions
	library := r.libraryRows()
	total := library[len(library)-1]

	p("# Beautiful Soup and the rewrite in Go")
	p("")
	p("`go run ./compare` ran both and wrote this file. Do not change it by hand.")
	p("")
	p("- Original: Beautiful Soup %s, html5lib %s and soupsieve %s on Python %s", v.Beautifulsoup, v.Html5lib, v.Soupsieve, v.Python)
	p("- Ours: this project on %s", strings.Replace(runtime.Version(), "go", "Go ", 1))
	p("- Computer: %s/%s with %d processors", runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
	p("")
	p("## Tests passed")
	p("")
	p("The engine is tested with the cases of html5lib-tests. The original is judged by")
	p("html5lib's own test code, with its full etree tree builder. The library is tested")
	p("with Beautiful Soup's own tests, which were translated to Go for ours. A test with")
	p("several variants counts once for each.")
	p("")
	p("| Tests | Original | Ours |")
	p("| --- | --- | --- |")
	p("%s", r.table())

	reasons := map[string]int{}
	for _, t := range r.library {
		if t.Outcome == "skipped" {
			reasons[t.Reason]++
		}
	}
	p("Why the original skips tests here:")
	p("")
	var skipped []string
	for _, reason := range slices.Sorted(maps.Keys(reasons)) {
		skipped = append(skipped, fmt.Sprintf("%d: %s", reasons[reason], reason))
	}
	list(skipped)

	p("## Engine cases ours fails")
	p("")
	for _, row := range r.engineRows() {
		p("### %s", strings.ToUpper(row.name[:1])+row.name[1:])
		p("")
		var cases []string
		for _, key := range row.failed {
			file, number := path.Split(key)
			reason, verdict := r.ours.known[row.test+key], "The original fails it too."
			if reason == "" {
				reason = "no reason known, `go test ./engine` shows more"
			}
			if row.original[key] {
				verdict = "The original passes it."
			}
			cases = append(cases, fmt.Sprintf("`%s`, case %s: %s. %s", strings.TrimSuffix(file, "/"), number, reason, verdict))
		}
		list(cases)
		p("Cases that the original passes and ours fails: %d. The other way round: %d.",
			row.onlyTheirs, row.passedOurs-row.passed+row.onlyTheirs)
		p("")
	}

	p("## Library tests that fail")
	p("")
	p("With the original:")
	p("")
	list(total.failed)
	p("With ours, and how many of the variants pass:")
	p("")
	list(total.failedOurs)

	p("## Tests left out")
	p("")
	p("These tests of Beautiful Soup were not translated, because they make no sense in Go.")
	p("")
	for _, file := range slices.Sorted(maps.Keys(r.leftOut)) {
		p("### %s", file)
		p("")
		var tests []string
		for _, name := range slices.Sorted(maps.Keys(r.leftOut[file])) {
			tests = append(tests, fmt.Sprintf("`%s`: %s", name, r.leftOut[file][name]))
		}
		list(tests)
	}

	p("## Answers")
	p("")
	p("Both got the same questions, those in [%s](%s), about the same pages. An answer", casesFile, casesFile)
	p("is a list of tags and texts, printed as HTML, or that a selector is refused. Two")
	p("answers are the same if every character is.")
	p("")
	p("%s", r.answersLine())
	p("| page | questions | original finds something | same answer |")
	p("| --- | --- | --- | --- |")
	for _, page := range r.answers.pages {
		p("| %s | %d | %d | %d |", page.page, page.asked, page.found, page.theSame)
	}
	p("")

	p("## Differences in answers")
	p("")
	if len(r.answers.differences) == 0 {
		p("None.")
	} else {
		p("The two answers are cut to the place where they start to differ.")
		p("")
		p("| id | question | original | ours | why |")
		p("| --- | --- | --- | --- | --- |")
		for _, d := range r.answers.differences {
			original, ours := excerpts(d.original, d.ours)
			why := d.why
			if why == "" {
				why = "NO REASON"
			}
			p("| %s | %s, %s: %s | %s | %s | %s |", d.ID, path.Base(d.Page), d.Parser, code(d.question.String()), original, ours, why)
		}
	}
	p("")

	p("## Speed")
	p("")
	p("Both do the same work on the same page, one after the other and with nothing else")
	p("running. Each number is the median of at least %d times and %d ms, inside a program", speedRuns, speedMs)
	p("that is already running. So the start of Python and Go is not in it.")
	p("")
	p("| page | original | ours | how many times faster ours is | work |")
	p("| --- | --- | --- | --- | --- |")
	for _, row := range r.speed {
		p("| %s | %s ms | %s ms | %.1f | %s |", row.page, short(row.original), short(row.ours), row.original/row.ours, row.work)
	}
	return b.String()
}

// short writes a number with about three digits, but never as zero.
func short(ms float64) string {
	digits := 0
	for limit := 100.0; ms < limit && digits < 6; limit /= 10 {
		digits++
	}
	return strconv.FormatFloat(ms, 'f', digits, 64)
}

// excerpts describes two answers around the first place where they differ.
func excerpts(a, b answer) (string, string) {
	n := 0
	for n < len(a.Result) && n < len(b.Result) && a.Result[n] == b.Result[n] {
		n++
	}
	item := func(x answer) []rune {
		if n < len(x.Result) {
			return []rune(string(x.Result[n]))
		}
		return nil
	}
	ra, rb := item(a), item(b)
	same := 0
	for same < len(ra) && same < len(rb) && ra[same] == rb[same] {
		same++
	}
	show := func(x answer, item []rune) string {
		if x.Error == "selector" {
			return "refuses the selector"
		}
		if x.Error != "" {
			return "error: " + code(x.Error)
		}
		found := fmt.Sprintf("%d found", len(x.Result))
		if item == nil {
			return found
		}
		const before, length = 40, 120
		from := max(0, same-before)
		to := min(len(item), from+length)
		text := string(item[from:to])
		if from > 0 {
			text = "…" + text
		}
		if to < len(item) {
			text += "…"
		}
		return fmt.Sprintf("%s, number %d: %s", found, n+1, code(text))
	}
	return show(a, ra), show(b, rb)
}

// code writes text as code that can stand in a table.
func code(s string) string {
	s = strings.ReplaceAll(s, "\n", `\n`)
	if !strings.ContainsAny(s, "|`") {
		return "`" + s + "`"
	}
	s = html.EscapeString(s)
	for _, c := range "|`*_[]\\~" {
		s = strings.ReplaceAll(s, string(c), fmt.Sprintf("&#%d;", c))
	}
	return "<code>" + s + "</code>"
}
