package main

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/krmayankk/beautifulsoup-go/engine"
	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// tree answers with the tree of a page, or of a fragment inside an element such
// as "div" or "svg path", in the #document format of html5lib-tests.
func tree(request []byte) (any, error) {
	var q struct {
		Input     wtf8.String `json:"input"`
		Fragment  *string     `json:"fragment"`
		Scripting bool        `json:"scripting"`
	}
	if err := json.Unmarshal(request, &q); err != nil {
		return nil, err
	}
	options := engine.Options{Scripting: q.Scripting}
	var root *engine.Node
	if q.Fragment == nil {
		root = engine.Parse(string(q.Input), options)
	} else {
		context := &engine.Node{Type: engine.ElementNode, Namespace: engine.HTMLNamespace, Data: *q.Fragment}
		if name, ok := strings.CutPrefix(*q.Fragment, "svg "); ok {
			context.Namespace, context.Data = engine.SVGNamespace, name
		} else if name, ok := strings.CutPrefix(*q.Fragment, "math "); ok {
			context.Namespace, context.Data = engine.MathMLNamespace, name
		}
		root = engine.ParseFragment(string(q.Input), context, options)
	}
	return treeAnswer{root}, nil
}

// treeAnswer writes itself piece by piece, because the dump of a very deep tree
// takes hundreds of megabytes.
type treeAnswer struct{ root *engine.Node }

func (a treeAnswer) writeJSON(w io.Writer) error {
	if _, err := io.WriteString(w, `{"tree":"`); err != nil {
		return err
	}
	if err := a.root.Dump(&stringWriter{w: w}); err != nil {
		return err
	}
	_, err := io.WriteString(w, `"}`)
	return err
}

// stringWriter writes text as the inside of a JSON string. No call of Write may
// end in the middle of a character.
type stringWriter struct {
	w   io.Writer
	buf []byte
}

func (s *stringWriter) Write(p []byte) (int, error) {
	s.buf = wtf8.AppendQuoted(s.buf[:0], string(p))
	if _, err := s.w.Write(s.buf[1 : len(s.buf)-1]); err != nil {
		return 0, err
	}
	return len(p), nil
}
