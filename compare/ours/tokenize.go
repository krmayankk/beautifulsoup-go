package main

import (
	"encoding/json"
	"fmt"

	"github.com/krmayankk/beautifulsoup-go/engine"
	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// tokenize answers with the tokens of the input, in the output format of the
// tokenizer tests in html5lib-tests.
func tokenize(request []byte) (any, error) {
	var q struct {
		Input wtf8.String  `json:"input"`
		State string       `json:"state"`
		Last  *wtf8.String `json:"last"`
	}
	if err := json.Unmarshal(request, &q); err != nil {
		return nil, err
	}
	state, ok := engine.StateByName(q.State)
	if !ok {
		return nil, fmt.Errorf("unknown state %q", q.State)
	}
	z := engine.NewTokenizer(string(q.Input))
	z.State = state
	if q.Last != nil {
		z.LastStartTag = string(*q.Last)
	}

	tokens := [][]any{}
	var text []byte
	for {
		t := z.Next()
		if t.Type == engine.TextToken {
			text = append(text, t.Data...)
			continue
		}
		if len(text) > 0 {
			tokens = append(tokens, []any{"Character", wtf8.String(text)})
			text = text[:0]
		}
		name := wtf8.String(t.Data)
		switch t.Type {
		case engine.EOFToken:
			return map[string]any{"tokens": tokens}, nil
		case engine.StartTagToken:
			token := []any{"StartTag", name, attrs(t.Attrs)}
			if t.SelfClosing {
				token = append(token, true)
			}
			tokens = append(tokens, token)
		case engine.EndTagToken:
			tokens = append(tokens, []any{"EndTag", name})
		case engine.CommentToken:
			tokens = append(tokens, []any{"Comment", name})
		case engine.DoctypeToken:
			doctype := &name
			if t.NoName {
				doctype = nil
			}
			tokens = append(tokens, []any{"DOCTYPE", doctype,
				(*wtf8.String)(t.PublicID), (*wtf8.String)(t.SystemID), !t.ForceQuirks})
		}
	}
}

// attrs is written as a JSON object in the order of the attributes. A Go map
// would lose that order, and lone surrogates in the names too.
type attrs []engine.Attr

func (as attrs) MarshalJSON() ([]byte, error) {
	b := []byte{'{'}
	for i, a := range as {
		if i > 0 {
			b = append(b, ',')
		}
		b = wtf8.AppendQuoted(b, a.Name)
		b = append(b, ':')
		b = wtf8.AppendQuoted(b, a.Value)
	}
	return append(b, '}'), nil
}
