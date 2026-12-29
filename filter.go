package soup

import (
	"errors"
	"fmt"
	"iter"
	"reflect"
	"regexp"
	"slices"
)

// Filter decides which parts of a page are wanted. It can be given to Find and
// its relatives, or be used as Options.ParseOnly while a page is read.
//
// To write a filter of your own, embed ElementFilter in a struct and replace
// some of its methods.
type Filter interface {
	// Match reports whether a search finds the node.
	Match(n *Node) bool
	// AllowTag and AllowString report whether the parser may add a tag or a
	// string to the document. They are not asked about what is inside of a tag
	// that was allowed.
	AllowTag(prefix, name string, attrs *Attributes) bool
	AllowString(text string) bool
	// IncludesEverything and ExcludesEverything report whether that is clear
	// without looking at a page. Both can be false.
	IncludesEverything() bool
	ExcludesEverything() bool
}

// ElementFilter is the simplest Filter. It lets the parser add everything.
type ElementFilter struct {
	// MatchFunc says what a search finds. Nil finds every node.
	MatchFunc func(*Node) bool
}

func (f ElementFilter) Match(n *Node) bool                       { return f.MatchFunc == nil || f.MatchFunc(n) }
func (f ElementFilter) AllowTag(_, _ string, _ *Attributes) bool { return true }
func (f ElementFilter) AllowString(string) bool                  { return true }
func (f ElementFilter) IncludesEverything() bool                 { return f.MatchFunc == nil }
func (f ElementFilter) ExcludesEverything() bool                 { return false }

// search returns the nodes that match, at most limit if that is above 0.
func search(f Filter, nodes iter.Seq[*Node], limit int) []*Node {
	var found []*Node
	all := f.IncludesEverything()
	for n := range nodes {
		// As in the original, an empty string is only found by a filter that
		// finds everything.
		if !all && (n.IsString() && n.Data == "" || !f.Match(n)) {
			continue
		}
		if found = append(found, n); len(found) == limit {
			break
		}
	}
	return found
}

// MatchRule is one condition for a tag name, an attribute or a string. Exactly
// one of its fields is set.
type MatchRule struct {
	text       *string
	pattern    *regexp.Regexp
	tagFunc    func(*Node) bool
	stringFunc func(string) bool
	present    *bool
	nothing    bool // matches nothing
}

// NewMatchRule makes a rule from one condition:
//
//   - a string or []byte has to be equal,
//   - a *regexp.Regexp has to match some part,
//   - a func(string) bool or func(*Node) bool has to return true,
//   - true wants that there is a value, and false that there is none.
//
// It is an error if there is not exactly one condition. Nil does not count.
func NewMatchRule(conditions ...any) (MatchRule, error) {
	conditions = slices.DeleteFunc(slices.Clone(conditions), func(c any) bool { return c == nil })
	switch {
	case len(conditions) == 0:
		return MatchRule{}, errors.New("soup: a rule needs a string, pattern, function or bool")
	case len(conditions) > 1:
		return MatchRule{}, errors.New("soup: a rule can only have one string, pattern, function or bool")
	}
	switch c := conditions[0].(type) {
	case string:
		return MatchRule{text: &c}, nil
	case []byte:
		s := string(c)
		return MatchRule{text: &s}, nil
	case *regexp.Regexp:
		return MatchRule{pattern: c}, nil
	case func(*Node) bool:
		return MatchRule{tagFunc: c}, nil
	case func(string) bool:
		return MatchRule{stringFunc: c}, nil
	case bool:
		return MatchRule{present: &c}, nil
	}
	return MatchRule{}, fmt.Errorf("soup: a rule cannot be a %T", conditions[0])
}

// matchRules turns what a user asks for into rules, of which one has to match.
// Besides the conditions of NewMatchRule that can be a list of them. Anything
// else, such as a number, stands for its text.
func matchRules(condition any) []MatchRule {
	if condition == nil {
		return nil
	}
	if r, err := NewMatchRule(condition); err == nil {
		return []MatchRule{r}
	}
	list := reflect.ValueOf(condition)
	if list.Kind() != reflect.Slice {
		text := fmt.Sprint(condition)
		return []MatchRule{{text: &text}}
	}
	if list.Len() == 0 {
		return []MatchRule{{nothing: true}}
	}
	var rules []MatchRule
	for i := range list.Len() {
		item := list.Index(i).Interface()
		if _, isText := item.([]byte); !isText && reflect.ValueOf(item).Kind() == reflect.Slice {
			// A list could contain itself.
			rules = append(rules, MatchRule{nothing: true})
			continue
		}
		rules = append(rules, matchRules(item)...)
	}
	return rules
}

// matchesString reports whether a value fits. Nil means that there is none.
func (r MatchRule) matchesString(s *string) bool {
	switch {
	case r.present != nil:
		return *r.present == (s != nil)
	case s == nil:
		return false
	case r.text != nil:
		return *r.text == *s
	case r.pattern != nil:
		return r.pattern.MatchString(*s)
	case r.stringFunc != nil:
		return r.stringFunc(*s)
	}
	return false
}

// matchesTag reports whether the rule fits the name of a tag, or the tag itself
// if it is a function for tags.
func (r MatchRule) matchesTag(n *Node) bool {
	if r.tagFunc != nil {
		return r.tagFunc(n)
	}
	return r.matchesString(&n.Name) || n.Prefix != "" && r.matchesString(ptr(n.Prefix+":"+n.Name))
}

func anyMatches(rules []MatchRule, s *string) bool {
	return slices.ContainsFunc(rules, func(r MatchRule) bool { return r.matchesString(s) })
}

func ptr[T any](v T) *T { return &v }

// Strainer is the Filter that is made from the arguments of Find.
type Strainer struct {
	names   []MatchRule
	attrs   map[string][]MatchRule
	strings []MatchRule
}

// NewStrainer makes a filter that can be used more than once. The arguments are
// those of Find, but Limit and Direct have no effect.
func NewStrainer(name any, options ...Option) *Strainer {
	return newQuery(name, options).strainer()
}

func (q *query) strainer() *Strainer {
	s := &Strainer{names: matchRules(q.name), attrs: make(map[string][]MatchRule), strings: matchRules(q.text)}
	if q.name == nil && len(q.attrs) == 0 && isEmpty(q.text) {
		s.names = matchRules(true)
	}
	for _, a := range q.attrs {
		if a.value == nil {
			a.value = false
		}
		if rules := matchRules(a.value); rules != nil {
			s.attrs[a.key] = append(s.attrs[a.key], rules...)
		}
	}
	return s
}

// isEmpty reports whether Python calls a condition false.
func isEmpty(condition any) bool {
	if condition == nil {
		return true
	}
	v := reflect.ValueOf(condition)
	return v.IsZero() || v.Kind() == reflect.Slice && v.Len() == 0
}

// IncludesEverything implements Filter.
func (s *Strainer) IncludesEverything() bool {
	return len(s.names) == 0 && len(s.attrs) == 0 && len(s.strings) == 0
}

// ExcludesEverything implements Filter. It is about parsing: a Strainer with
// conditions for tags and strings can find a tag, but keeps the parser from
// adding anything.
func (s *Strainer) ExcludesEverything() bool {
	if len(s.strings) > 0 && (len(s.names) > 0 || len(s.attrs) > 0) {
		return true
	}
	nothing := func(r MatchRule) bool { return r.nothing }
	for _, rules := range s.attrs {
		if slices.ContainsFunc(rules, nothing) {
			return true
		}
	}
	return slices.ContainsFunc(s.names, nothing) || slices.ContainsFunc(s.strings, nothing)
}

// Match implements Filter.
func (s *Strainer) Match(n *Node) bool {
	if !n.IsString() {
		return s.IncludesEverything() || s.matchesTag(n)
	}
	return len(s.names) == 0 && len(s.attrs) == 0 && (len(s.strings) == 0 || anyMatches(s.strings, &n.Data))
}

func (s *Strainer) matchesTag(n *Node) bool {
	if len(s.names) == 0 && len(s.attrs) == 0 || !s.matchesNameAndAttrs(n) {
		return false
	}
	if len(s.strings) == 0 {
		return true
	}
	text := n.OnlyString()
	return text != nil && anyMatches(s.strings, &text.Data)
}

func (s *Strainer) matchesNameAndAttrs(n *Node) bool {
	if len(s.names) > 0 && !slices.ContainsFunc(s.names, func(r MatchRule) bool { return r.matchesTag(n) }) {
		return false
	}
	for key, rules := range s.attrs {
		if !matchesAttr(rules, n.Attrs.Get(key)) {
			return false
		}
	}
	return true
}

// matchesAttr reports whether one of the rules fits. For a list it is enough if
// one item fits, or all items together with spaces between them.
func matchesAttr(rules []MatchRule, a *Attribute) bool {
	if a == nil || a.Value == nil {
		return anyMatches(rules, nil)
	}
	if list, ok := a.Value.([]string); ok {
		for i := range list {
			if anyMatches(rules, &list[i]) {
				return true
			}
		}
	}
	return anyMatches(rules, ptr(a.String()))
}

// AllowTag implements Filter.
func (s *Strainer) AllowTag(prefix, name string, attrs *Attributes) bool {
	n := &Node{Type: TagNode, Prefix: prefix, Name: name}
	if attrs != nil {
		n.Attrs = *attrs
	}
	return len(s.strings) == 0 && s.matchesNameAndAttrs(n)
}

// AllowString implements Filter.
func (s *Strainer) AllowString(text string) bool {
	return len(s.names) == 0 && len(s.attrs) == 0 && (len(s.strings) == 0 || anyMatches(s.strings, &text))
}
