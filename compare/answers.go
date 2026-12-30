package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// question is one line of cases.json.
type question struct {
	ID     string                     `json:"id"`
	Page   string                     `json:"page"`
	Op     string                     `json:"op"`
	Parser string                     `json:"parser"`
	fields map[string]json.RawMessage // all of them
}

func (q *question) UnmarshalJSON(b []byte) error {
	type plain question
	if err := json.Unmarshal(b, (*plain)(q)); err != nil {
		return err
	}
	return json.Unmarshal(b, &q.fields)
}

// String writes the question like a call in Python.
func (q question) String() string {
	method := "select"
	if q.Op == "find" {
		json.Unmarshal(q.fields["method"], &method) // it was read before
	}
	var args []string
	for _, key := range []string{"at", "selector", "name", "attrs", "string", "recursive", "limit"} {
		if value, ok := q.fields[key]; ok {
			args = append(args, key+"="+string(value))
		}
	}
	return method + "(" + strings.Join(args, ", ") + ")"
}

func readCases(file string) ([]question, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var cases []question
	if err := json.Unmarshal(b, &cases); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	ids, same := map[string]bool{}, map[string]string{}
	for _, q := range cases {
		if q.ID == "" || ids[q.ID] {
			return nil, fmt.Errorf("%s: the id %q is empty or there twice", file, q.ID)
		}
		ids[q.ID] = true
		if q.Op != "select" && q.Op != "find" {
			return nil, fmt.Errorf("%s: %s has the unknown op %q", file, q.ID, q.Op)
		}
		key := q.Page + " " + q.Parser + " " + q.String()
		if other := same[key]; other != "" {
			return nil, fmt.Errorf("%s: %s asks the same as %s", file, q.ID, other)
		}
		same[key] = q.ID
	}
	return cases, nil
}

// answer is what both sides reply to a question, or how long something took.
type answer struct {
	Result []wtf8.String `json:"result"`
	Error  string        `json:"error"`
	Ms     float64       `json:"ms"`
}

// ask sends requests to a program and returns its answers.
func (p program) ask(ctx context.Context, requests []any) ([]answer, error) {
	var in bytes.Buffer
	for _, r := range requests {
		if err := json.NewEncoder(&in).Encode(r); err != nil {
			return nil, err
		}
	}
	out, err := p.output(ctx, in.Bytes())
	if err != nil {
		return nil, err
	}
	lines := bytes.Split(bytes.TrimSuffix(out, []byte("\n")), []byte("\n"))
	if len(lines) != len(requests) {
		return nil, fmt.Errorf("%s gave %d answers to %d requests", p[0], len(lines), len(requests))
	}
	answers := make([]answer, len(lines))
	for i := range lines {
		if err := json.Unmarshal(lines[i], &answers[i]); err != nil {
			return nil, err
		}
	}
	return answers, nil
}

// notFound says whether a page is not there and that is all right: the folder
// research is not published.
func notFound(page string, err error) bool {
	return errors.Is(err, fs.ErrNotExist) && strings.HasPrefix(page, "research/")
}

type difference struct {
	question
	original, ours answer
	why            string // empty if there is no good reason in differences.tsv
}

// pageAnswers counts the questions about one page.
type pageAnswers struct {
	page                  string
	asked, found, theSame int
}

type answersResult struct {
	pages       []pageAnswers
	missing     []string // pages that were not found
	notAsked    int      // questions about them
	differences []difference
	outdated    []string // questions with a reason, but without a difference
}

func (a answersResult) total() (t pageAnswers) {
	for _, p := range a.pages {
		t.asked += p.asked
		t.found += p.found
		t.theSame += p.theSame
	}
	return t
}

func compareAnswers(ctx context.Context, cases []question, reasons map[string]string, theirs, ours program) (r answersResult, err error) {
	markup := map[string]json.RawMessage{}
	var asked []question
	var requests []any
	for _, q := range cases {
		if slices.Contains(r.missing, q.Page) {
			r.notAsked++
			continue
		}
		if markup[q.Page] == nil {
			b, err := os.ReadFile(q.Page)
			if notFound(q.Page, err) {
				r.missing = append(r.missing, q.Page)
				r.notAsked++
				continue
			}
			if err != nil {
				return r, err
			}
			if markup[q.Page], err = json.Marshal(string(b)); err != nil {
				return r, err
			}
			r.pages = append(r.pages, pageAnswers{page: q.Page})
		}
		request := map[string]json.RawMessage{"markup": markup[q.Page]}
		for key, value := range q.fields {
			if key != "id" && key != "page" {
				request[key] = value
			}
		}
		asked = append(asked, q)
		requests = append(requests, request)
	}

	var original, our []answer
	err = together(
		func() (err error) { original, err = theirs.ask(ctx, requests); return err },
		func() (err error) { our, err = ours.ask(ctx, requests); return err },
	)
	if err != nil {
		return r, err
	}
	for i, q := range asked {
		// The original refuses wrong selectors. Any other error is a mistake in
		// the question.
		if e := original[i].Error; e != "" && e != "selector" {
			return r, fmt.Errorf("%s: the original cannot answer %s: %s", casesFile, q.ID, e)
		}
		p := &r.pages[slices.IndexFunc(r.pages, func(p pageAnswers) bool { return p.page == q.Page })]
		p.asked++
		if len(original[i].Result) > 0 {
			p.found++
		}
		if original[i].Error == our[i].Error && slices.Equal(original[i].Result, our[i].Result) {
			p.theSame++
			if reasons[q.ID] != "" {
				r.outdated = append(r.outdated, q.ID)
			}
			continue
		}
		d := difference{question: q, original: original[i], ours: our[i]}
		if goodReason(reasons[q.ID]) {
			d.why = reasons[q.ID]
		}
		r.differences = append(r.differences, d)
	}
	return r, nil
}

// goodReason says whether a reason has words in it and fits into a table.
func goodReason(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= 20 && !strings.Contains(s, "|")
}

// speedPages are read by both sides to measure their speed, with a selector to
// search each of them for.
var speedPages = []struct{ page, selector string }{
	{"research/en-wikipedia-org-wiki-web-scraping.html", "li:has(> a.external) a[href^=http]"},
	{"research/news-ycombinator-com.html", "tr.athing .titleline > a"},
	{"compare/pages/shop.html", "table td.price"},
	{"compare/pages/blog.html", "article.post > h2 a[href]"},
}

type speedRow struct {
	page, work     string
	original, ours float64 // milliseconds
}

type speedRequest struct {
	Op       string  `json:"op"`
	Work     string  `json:"work"`
	Parser   string  `json:"parser"`
	Markup   string  `json:"markup"`
	Selector string  `json:"selector"`
	Runs     int     `json:"runs"`
	Ms       float64 `json:"ms"`
}

// These are how often each thing is measured at least, and for how long.
const (
	speedRuns = 3
	speedMs   = 100
)

func compareSpeed(ctx context.Context, theirs, ours program) ([]speedRow, error) {
	var rows []speedRow
	var requests []any
	for _, p := range speedPages {
		b, err := os.ReadFile(p.page)
		if notFound(p.page, err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, w := range []struct{ work, parser, text string }{
			{"read", "html5lib", "read with html5lib"},
			{"read", "html.parser", "read with html.parser"},
			{"select", "html5lib", "select " + code(p.selector)},
			{"print", "html5lib", "print"},
		} {
			rows = append(rows, speedRow{page: filepath.Base(p.page), work: w.text})
			requests = append(requests, speedRequest{"time", w.work, w.parser, string(b), p.selector, speedRuns, speedMs})
		}
	}
	original, err := theirs.ask(ctx, requests)
	if err != nil {
		return nil, err
	}
	our, err := ours.ask(ctx, requests)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if e := original[i].Error + our[i].Error; e != "" {
			return nil, fmt.Errorf("measuring %s, %s: %s", rows[i].page, rows[i].work, e)
		}
		rows[i].original, rows[i].ours = original[i].Ms, our[i].Ms
	}
	return rows, nil
}
