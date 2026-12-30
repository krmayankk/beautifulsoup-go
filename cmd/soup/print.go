package main

import (
	"bufio"
	"encoding/json"
	"io"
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
