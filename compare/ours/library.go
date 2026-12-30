package main

import (
	"cmp"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"regexp"
	"slices"

	soup "github.com/krmayankk/beautifulsoup-go"
	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// place is the part that all requests about the library have in common.
type place struct {
	Parser string       `json:"parser"`
	Markup wtf8.String  `json:"markup"`
	Hex    *string      `json:"markup_hex"` // a page of bytes, instead of Markup
	At     *wtf8.String `json:"at"`
	Method string       `json:"method"`
}

// find returns the page and the node that the request is about.
func (p *place) find() (page, at *soup.Node, err error) {
	options := soup.Options{Parser: soup.Parser(p.Parser)}
	if p.Hex == nil {
		page, err = soup.ParseWith(string(p.Markup), options)
	} else {
		var b []byte
		if b, err = hex.DecodeString(*p.Hex); err == nil {
			page, err = soup.ParseBytes(b, options)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	at = page
	if p.At != nil && *p.At != "" {
		if at = page.Find(string(*p.At)); at == nil {
			return nil, nil, fmt.Errorf("no tag %q", *p.At)
		}
	}
	return page, at, nil
}

func unknownMethod(name string) error { return fmt.Errorf("unknown method %q", name) }

type (
	findAll = func(*soup.Node, any, ...soup.Option) []*soup.Node
	findOne = func(*soup.Node, any, ...soup.Option) *soup.Node
)

var findMethods = map[string]any{
	"find":                   (*soup.Node).Find,
	"find_all":               (*soup.Node).FindAll,
	"find_next":              (*soup.Node).FindNext,
	"find_all_next":          (*soup.Node).FindAllNext,
	"find_previous":          (*soup.Node).FindPrevious,
	"find_all_previous":      (*soup.Node).FindAllPrevious,
	"find_next_sibling":      (*soup.Node).FindNextSibling,
	"find_next_siblings":     (*soup.Node).FindNextSiblings,
	"find_previous_sibling":  (*soup.Node).FindPreviousSibling,
	"find_previous_siblings": (*soup.Node).FindPreviousSiblings,
	"find_parent":            (*soup.Node).FindParent,
	"find_parents":           (*soup.Node).FindParents,
}

// find answers with the results of a search. A result is a list, also for the
// methods that find one thing or nothing.
func find(request []byte) (any, error) {
	var q struct {
		place
		Name      condition                 `json:"name"`
		Attrs     map[wtf8.String]condition `json:"attrs"`
		String    condition                 `json:"string"`
		Limit     int                       `json:"limit"`
		Recursive *bool                     `json:"recursive"`
	}
	if err := json.Unmarshal(request, &q); err != nil {
		return nil, err
	}
	_, at, err := q.find()
	if err != nil {
		return nil, err
	}
	options := []soup.Option{soup.Text(q.String.value), soup.Limit(q.Limit)}
	for key, c := range q.Attrs {
		options = append(options, soup.Attr(string(key), c.value))
	}
	if q.Recursive != nil && q.Method != "find" && q.Method != "find_all" {
		return nil, fmt.Errorf("%s has no argument recursive", q.Method)
	}
	if q.Recursive != nil && !*q.Recursive {
		options = append(options, soup.Direct())
	}
	result := []wtf8.String{}
	switch method := findMethods[q.Method].(type) {
	case findAll:
		for _, n := range method(at, q.Name.value, options...) {
			result = append(result, wtf8.String(n.String()))
		}
	case findOne:
		if n := method(at, q.Name.value, options...); n != nil {
			result = append(result, wtf8.String(n.String()))
		}
	default:
		return nil, unknownMethod(q.Method)
	}
	return map[string]any{"result": result}, nil
}

// selectCSS answers with the results of a CSS selector. The limit 0 means all.
func selectCSS(request []byte) (any, error) {
	var q struct {
		place
		Selector wtf8.String `json:"selector"`
		Limit    int         `json:"limit"`
	}
	if err := json.Unmarshal(request, &q); err != nil {
		return nil, err
	}
	_, at, err := q.find()
	if err != nil {
		return nil, err
	}
	selector, err := soup.CompileSelector(string(q.Selector), soup.SelectorOptions{})
	if err != nil {
		return nil, errors.New("selector")
	}
	result := []wtf8.String{}
	for _, n := range selector.Select(at, q.Limit) {
		result = append(result, wtf8.String(n.String()))
	}
	return map[string]any{"result": result}, nil
}

// condition is what a search compares with: a JSON value, or {"re":"..."} for a
// regular expression.
type condition struct{ value any }

func (c *condition) UnmarshalJSON(b []byte) error {
	switch b[0] {
	case '"':
		var s wtf8.String
		if err := s.UnmarshalJSON(b); err != nil {
			return err
		}
		c.value = string(s)
	case '[':
		var list []condition
		if err := json.Unmarshal(b, &list); err != nil {
			return err
		}
		values := make([]any, len(list))
		for i := range list {
			values[i] = list[i].value
		}
		c.value = values
	case '{':
		var pattern struct {
			Re *wtf8.String `json:"re"`
		}
		if err := json.Unmarshal(b, &pattern); err != nil {
			return err
		}
		if pattern.Re == nil {
			return errors.New(`expected {"re":"..."}`)
		}
		re, err := regexp.Compile(string(*pattern.Re))
		if err != nil {
			return err
		}
		c.value = re
	case 't', 'f':
		c.value = b[0] == 't'
	case 'n':
		c.value = nil
	default:
		c.value = json.Number(b)
	}
	return nil
}

var walkMethods = map[string]func(*soup.Node) iter.Seq[*soup.Node]{
	"children":          (*soup.Node).Children,
	"descendants":       (*soup.Node).Descendants,
	"parents":           (*soup.Node).Parents,
	"next_siblings":     (*soup.Node).NextSiblings,
	"previous_siblings": (*soup.Node).PreviousSiblings,
	"next_elements":     (*soup.Node).NextElements,
	"previous_elements": (*soup.Node).PreviousElements,
	"strings":           func(n *soup.Node) iter.Seq[*soup.Node] { return n.Strings() },
}

// walk answers with everything that an iterator yields: the text of strings,
// and only the name of tags.
func walk(request []byte) (any, error) {
	var q place
	if err := json.Unmarshal(request, &q); err != nil {
		return nil, err
	}
	_, at, err := q.find()
	if err != nil {
		return nil, err
	}
	result := []wtf8.String{}
	if q.Method == "stripped_strings" {
		for s := range at.StrippedStrings() {
			result = append(result, wtf8.String(s))
		}
		return map[string]any{"result": result}, nil
	}
	method, ok := walkMethods[q.Method]
	if !ok {
		return nil, unknownMethod(q.Method)
	}
	for n := range method(at) {
		if n.IsString() {
			result = append(result, wtf8.String(n.Data))
		} else {
			result = append(result, wtf8.String("<"+n.Name+">"))
		}
	}
	return map[string]any{"result": result}, nil
}

// edit changes the page and answers with all of it. "arg" is {"tag":name} for a
// new tag, {"text":text}, or {"move":name} for the first such tag in the page.
func edit(request []byte) (any, error) {
	var q struct {
		place
		Arg *struct {
			Tag  *wtf8.String `json:"tag"`
			Text *wtf8.String `json:"text"`
			Move wtf8.String  `json:"move"`
		} `json:"arg"`
		Index int         `json:"index"`
		Name  wtf8.String `json:"name"`
		Value condition   `json:"value"`
	}
	if err := json.Unmarshal(request, &q); err != nil {
		return nil, err
	}
	page, at, err := q.find()
	if err != nil {
		return nil, err
	}
	var args []any
	var node *soup.Node // the argument, unless it is text
	if q.Arg != nil {
		switch {
		case q.Arg.Tag != nil:
			node = page.NewTag(string(*q.Arg.Tag), nil)
			args = append(args, node)
		case q.Arg.Text != nil:
			args = append(args, string(*q.Arg.Text))
		default:
			// Without such a tag the method is called without an argument.
			if node = page.Find(string(q.Arg.Move)); node != nil {
				args = append(args, node)
			}
		}
	}
	takes := func(count int) error {
		if len(args) != count {
			return fmt.Errorf("%s takes %d arguments", q.Method, count)
		}
		return nil
	}
	if slices.Contains([]string{"extract", "decompose", "unwrap", "clear", "set_attr", "del_attr"}, q.Method) {
		err = takes(0)
	} else if q.Method != "replace_with" && q.Method != "insert_before" && q.Method != "insert_after" {
		err = takes(1)
	}
	if err != nil {
		return nil, err
	}

	switch q.Method {
	case "extract":
		at.Extract()
	case "decompose":
		at.Decompose()
	case "unwrap":
		_, err = at.Unwrap()
	case "clear":
		at.Clear()
	case "append":
		_, err = at.Append(args...)
	case "insert":
		_, err = at.Insert(q.Index, args...)
	case "insert_before":
		_, err = at.InsertBefore(args...)
	case "insert_after":
		_, err = at.InsertAfter(args...)
	case "replace_with":
		_, err = at.ReplaceWith(args...)
	case "wrap":
		_, err = at.Wrap(node)
	case "set_string":
		text, ok := args[0].(string)
		if !ok {
			return nil, errors.New("set_string takes a text")
		}
		err = at.SetString(text)
	case "set_attr":
		value := q.Value.value
		if list, ok := value.([]any); ok {
			words := make([]string, len(list))
			for i := range list {
				words[i] = fmt.Sprint(list[i])
			}
			value = words
		}
		at.SetAttr(string(q.Name), value)
	case "del_attr":
		at.DelAttr(string(q.Name))
	default:
		err = unknownMethod(q.Method)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"result": wtf8.String(page.String())}, nil
}

// print answers with the page or a tag as text, or for "encode" as bytes in
// hexadecimal, and with the encoding that the page was found to have.
func print(request []byte) (any, error) {
	var q struct {
		place
		Formatter string      `json:"formatter"`
		Encoding  string      `json:"encoding"`
		Separator wtf8.String `json:"separator"`
		Strip     bool        `json:"strip"`
	}
	if err := json.Unmarshal(request, &q); err != nil {
		return nil, err
	}
	page, at, err := q.find()
	if err != nil {
		return nil, err
	}
	formatter, ok := soup.FormatterByName(cmp.Or(q.Formatter, "minimal"))
	if !ok {
		return nil, fmt.Errorf("unknown formatter %q", q.Formatter)
	}
	options := soup.PrintOptions{Formatter: &formatter, Encoding: q.Encoding}
	var result any
	switch q.Method {
	case "decode":
		result = wtf8.String(at.Print(options))
	case "prettify":
		options.Pretty = true
		result = wtf8.String(at.Print(options))
	case "encode":
		b, err := at.Encode(options)
		if err != nil {
			return nil, err
		}
		result = hex.EncodeToString(b)
	case "get_text":
		result = wtf8.String(at.GetText(soup.TextOptions{Separator: string(q.Separator), Strip: q.Strip}))
	default:
		return nil, unknownMethod(q.Method)
	}
	var encoding any
	if name := page.Info().Encoding; name != "" {
		encoding = name
	}
	return map[string]any{"result": result, "encoding": encoding}, nil
}
