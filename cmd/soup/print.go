package main

import (
	"bufio"
	"encoding/json"
	"io"
	"slices"
	"strings"

	soup "github.com/krmayankk/beautifulsoup-go"
)

// format returns the line to print for a match, if there is one.
type format func(*soup.Node) (line string, ok bool)

func formatText(n *soup.Node) (string, bool) { return squeezedText(n), true }
func formatHTML(n *soup.Node) (string, bool) { return n.HTML(), true }

func formatAttr(name string) format {
	return func(n *soup.Node) (string, bool) { return n.Attr(name) }
}

func formatBlockText(n *soup.Node) (string, bool) { return blockText(n), true }

func formatTextAndAttr(name string) format {
	return func(n *soup.Node) (string, bool) {
		value, ok := n.Attr(name)
		if !ok {
			return "", false
		}
		return blockText(n) + "\t" + value, true
	}
}

// printLines writes a line for every match, with prefix before it.
func printLines(w io.Writer, f format, prefix string, matches []*soup.Node) error {
	b := bufio.NewWriter(w)
	for _, n := range matches {
		if line, ok := f(n); ok {
			b.WriteString(prefix)
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.Flush()
}

// match is a match in JSON.
type match struct {
	Tag   string            `json:"tag"`
	Attrs map[string]string `json:"attrs"`
	Text  string            `json:"text"`
	HTML  string            `json:"html"`
}

func newMatch(n *soup.Node) match {
	attrs := make(map[string]string)
	for a := range n.Attrs.All() {
		attrs[a.Key] = a.String()
	}
	return match{n.Name, attrs, squeezedText(n), n.HTML()}
}

// pageMatch is a match of a crawl in JSON.
type pageMatch struct {
	URL string `json:"url"`
	match
}

func printJSON(w io.Writer, list any) error {
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	return e.Encode(list)
}

// squeezedText returns the text in n with single spaces instead of all white
// space.
func squeezedText(n *soup.Node) string { return strings.Join(strings.Fields(n.Text()), " ") }

// blocks are the tags that begin and end a piece of text of their own.
var blocks = make(map[string]bool)

func init() {
	for _, name := range strings.Fields(`address article aside blockquote br caption
		dd details dialog div dl dt fieldset figcaption figure footer form
		h1 h2 h3 h4 h5 h6 header hr legend li main menu nav ol option p pre section
		summary table tbody td tfoot th thead title tr ul`) {
		blocks[name] = true
	}
}

// blockText is like squeezedText, but with a space wherever a block begins or
// ends.
func blockText(n *soup.Node) string {
	texts := slices.Collect(n.Strings()) // what counts as text depends on n
	var b strings.Builder
	var walk func(*soup.Node)
	walk = func(n *soup.Node) {
		if n.IsString() {
			if len(texts) > 0 && n == texts[0] {
				b.WriteString(n.Data)
				texts = texts[1:]
			}
			return
		}
		block := blocks[n.Name]
		if block {
			b.WriteByte(' ')
		}
		for c := range n.Children() {
			walk(c)
		}
		if block {
			b.WriteByte(' ')
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}
