package css

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// parser turns the text of a selector into a selectorList.
type parser struct {
	text     string
	custom   map[string]*selectorList
	ignore   map[string]bool
	noStrict bool
	count    int
	limit    int
}

// listFlags say what kind of list is being read.
type listFlags int

const (
	// isPseudo: the list belongs to a pseudo-class, so it does not only match
	// the default namespace.
	isPseudo listFlags = 1 << iota
	isNested           // it ends with ")"
	isNot
	isRelative // for :has()
	isForgiving
	isHTML
)

// draft is a compound that is not complete yet.
type draft struct {
	compound
	relations []*draft
}

// context is the state of the parser in one list.
type context struct {
	flags     listFlags
	draft     *draft
	drafts    []*draft // the finished ones
	relations []*draft // what the draft is related to
	filled    bool     // there is something in the draft
	step      byte     // the combinator in front of the draft in :has()
	count     int      // of the parser at the start
	end       int      // of the last token
	done      func(*selectorList)
}

func newDraft() *draft { return new(draft) }

func (p *parser) open(flags listFlags, end int, done func(*selectorList)) *context {
	c := &context{flags: flags, draft: newDraft(), step: ' ', count: p.count, end: end, done: done}
	if flags&isRelative != 0 {
		c.drafts = []*draft{newDraft()}
	}
	return c
}

func (p *parser) fail(offset int, format string, args ...any) error {
	return &SyntaxError{fmt.Sprintf(format, args...), p.text, offset}
}

func (p *parser) add(count int) error {
	if p.count += count; p.count > p.limit {
		return p.fail(0, "the selector has more than %d parts", p.limit)
	}
	return nil
}

// parse reads a whole selector. The open lists are on a stack.
func (p *parser) parse(text string, flags listFlags) (*selectorList, error) {
	p.text = strings.ReplaceAll(text, "\x00", "\uFFFD")
	c := p.open(flags, 0, nil)
	var stack []*context
	for i := 0; i < len(p.text); {
		t := next(p.text, i)
		if t == nil {
			return nil, p.fail(i, "%s", complaint(p.text[i:]))
		}
		i = t.end
		if t.kind == consumedToken {
			continue
		}
		if t.kind == closeToken {
			if !c.filled {
				if c.flags&isForgiving == 0 {
					return nil, p.fail(t.start, "a selector is missing")
				}
				c.draft.never = true
			}
			if c.flags&isNested == 0 {
				return nil, p.fail(t.start, `there is no "(" for this ")"`)
			}
			list, err := p.finish(c)
			if err != nil {
				return nil, err
			}
			c.done(list)
			c, stack = stack[len(stack)-1], stack[:len(stack)-1]
			continue
		}
		if t.kind != combineToken {
			if err := p.add(1); err != nil {
				return nil, err
			}
		}
		nested, err := p.token(c, t)
		if err != nil {
			return nil, err
		}
		c.end = t.end
		if nested != nil {
			stack = append(stack, c)
			c = nested
		}
	}
	if c.flags&isNested != 0 {
		return nil, p.fail(c.end, `a ")" is missing`)
	}
	return p.finish(c)
}

// complaint says what is wrong with the start of a text that is no token.
func complaint(rest string) string {
	switch rest[0] {
	case '[':
		return "this is not a complete attribute selector"
	case '.':
		return "the name of a class is missing"
	case '#':
		return "an id is missing"
	case ':':
		return "the name of a pseudo-class is missing"
	}
	for _, r := range rest {
		return fmt.Sprintf("%q makes no sense here", r)
	}
	return ""
}

// token adds a token to the draft. If it opens a list, that is returned.
func (p *parser) token(c *context, t *token) (*context, error) {
	d := c.draft
	switch t.kind {
	case containsToken, nthChildToken, nthTypeToken, langToken, dirToken, customToken, pseudoToken:
		if p.ignore[t.name] {
			return nil, p.fail(t.start, "%s is not allowed", t.name)
		}
	case combineToken:
		if c.flags&isRelative != 0 {
			return nil, p.combineForward(c, t)
		}
		return nil, p.combine(c, t)
	case atRuleToken:
		return nil, p.fail(t.start, "at-rules are not supported")
	case pseudoElementToken:
		return nil, p.fail(t.start, "pseudo-elements are not supported")
	case tagToken:
		if c.filled {
			return nil, p.fail(t.start, "the name of a tag has to come first")
		}
	}

	c.filled = true
	switch t.kind {
	case tagToken:
		d.tag = &tagTest{t.name, t.prefix, t.prefixed}
	case idToken:
		d.ids = append(d.ids, t.name)
	case classToken:
		d.classes = append(d.classes, t.name)
	case attributeToken:
		d.attributes = append(d.attributes, newAttributeTest(t))
	case ampToken:
		d.flags |= isScope
	case containsToken:
		d.contains = append(d.contains, &containsTest{t.values, t.name == ":-soup-contains-own"})
	case langToken:
		d.langs = append(d.langs, t.values)
	case dirToken:
		switch lower(t.values[0]) {
		case "ltr":
			d.flags |= isLTR
		case "rtl":
			d.flags |= isRTL
		default:
			d.never = true
		}
	case customToken:
		list := p.custom[t.name]
		if list == nil {
			return nil, p.fail(t.start, "%s is not defined", t.name)
		}
		d.lists = append(d.lists, list)
		return nil, p.add(list.count)
	case nthChildToken, nthTypeToken:
		return p.nth(d, t)
	case pseudoToken:
		return p.pseudo(c, t)
	}
	return nil, nil
}

// caselessAttributes have values for which HTML does not distinguish between
// capital and small letters.
var caselessAttributes = func() map[string]bool {
	set := make(map[string]bool)
	for _, name := range strings.Fields(`accept accept-charset align alink axis bgcolor charset checked clear
		codetype color compact declare defer dir direction disabled enctype face frame hreflang http-equiv lang
		language link media method multiple nohref noresize noshade nowrap readonly rel rev rules scope scrolling
		selected shape target text type valign valuetype vlink`) {
		set[name] = true
	}
	return set
}()

func newAttributeTest(t *token) attributeTest {
	a := attributeTest{name: t.name, prefix: t.prefix, ignoreCase: t.flag == 'i'}
	if t.flag == 0 && caselessAttributes[lower(t.name)] {
		a.ignoreCase, a.onlyHTML = true, true
	}
	if t.op != "" {
		a.op, a.value, a.lowered = t.op[0], t.values[0], lower(t.values[0])
	}
	return a
}

func (p *parser) nth(d *draft, t *token) (*context, error) {
	n := &nthTest{ofType: t.kind == nthTypeToken, last: strings.Contains(t.name, "last")}
	var ok1, ok2 bool
	n.a, ok1 = small(t.nth.a)
	n.b, ok2 = small(t.nth.b)
	if !ok1 || !ok2 {
		n.big = []*big.Int{large(t.nth.a), large(t.nth.b)}
		if n.big[0] == nil || n.big[1] == nil {
			return nil, p.fail(t.start, "the number is too large")
		}
	}
	if t.of {
		return p.open(isPseudo|isNested, t.end, func(list *selectorList) {
			n.of = list
			d.nth = append(d.nth, n)
		}), nil
	}
	d.nth = append(d.nth, n)
	if t.kind == nthChildToken {
		return nil, p.add(1) // the original counts the "of *" that is implied
	}
	return nil, nil
}

// small returns a number if it is so small that calculating with it is safe.
func small(digits string) (int, bool) {
	if digits == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(digits, 10, 31)
	return int(n), err == nil
}

// large returns any number up to the length that Python allows, or else nil.
func large(digits string) *big.Int {
	const longest = 4300
	if digits == "" {
		return new(big.Int)
	}
	if len(strings.TrimPrefix(digits, "-")) > longest {
		return nil
	}
	n, _ := new(big.Int).SetString(digits, 10)
	return n
}

// neverPseudos are about things that do not happen here, such as a mouse. Those
// in the second list have an argument.
var (
	neverPseudos = strings.Fields(`:active :autofill :buffering :current :focus :focus-visible :focus-within
		:fullscreen :future :host :hover :local-link :past :paused :picture-in-picture :playing :popover-open
		:seeking :stalled :target :target-within :user-invalid :volume-locked :visited`)
	neverPseudosWithList = []string{":current", ":host", ":host-context"}
)

var pseudosWithList = map[string]listFlags{
	":contains":           0,
	":-soup-contains":     0,
	":-soup-contains-own": 0,
	":has":                isRelative,
	":is":                 isForgiving,
	":matches":            0,
	":not":                isNot,
	":where":              isForgiving,
}

func (p *parser) pseudo(c *context, t *token) (*context, error) {
	d := c.draft
	if t.open {
		if flags, ok := pseudosWithList[t.name]; ok {
			if flags == isRelative && c.flags&isRelative != 0 && !p.noStrict {
				return nil, p.fail(t.start, ":has() cannot be inside of :has()")
			}
			return p.open(isPseudo|isNested|flags, t.end, func(list *selectorList) {
				d.lists = append(d.lists, list)
			}), nil
		}
		if slices.Contains(neverPseudosWithList, t.name) {
			d.never = true
			return p.open(isPseudo|isNested, t.end, func(*selectorList) {}), nil
		}
		return nil, p.fail(t.start, "%s() is not supported, or not with what is in it", t.name)
	}
	if list := builtIn(t.name); list != nil {
		d.lists = append(d.lists, list)
		return nil, p.add(list.count)
	}
	first, last := &nthTest{b: 1}, &nthTest{b: 1, last: true}
	firstType, lastType := &nthTest{b: 1, ofType: true}, &nthTest{b: 1, ofType: true, last: true}
	switch t.name {
	case ":root":
		d.flags |= isRoot
	case ":scope":
		d.flags |= isScope
	case ":empty":
		d.flags |= isEmpty
	case ":defined":
		d.flags |= isDefined
	case ":first-child":
		d.nth = append(d.nth, first)
	case ":last-child":
		d.nth = append(d.nth, last)
	case ":only-child":
		d.nth = append(d.nth, first, last)
	case ":first-of-type":
		d.nth = append(d.nth, firstType)
	case ":last-of-type":
		d.nth = append(d.nth, lastType)
	case ":only-of-type":
		d.nth = append(d.nth, firstType, lastType)
	default:
		if !slices.Contains(neverPseudos, t.name) {
			return nil, p.fail(t.start, "%s is not supported, or needs an argument. "+
				`If the colon belongs to a name, write "\:"`, t.name)
		}
		d.never = true
	}
	return nil, nil
}

// combine ends the draft because of a combinator or a comma.
func (p *parser) combine(c *context, t *token) error {
	d := c.draft
	switch {
	case !c.filled && (c.flags&isForgiving == 0 || t.relation != ','):
		return p.fail(t.start, "there is nothing in front of this combinator")
	case !c.filled: // as in ":is(, a)"
		if err := p.add(1); err != nil {
			return err
		}
		c.relations = nil
	case t.relation == ',':
		p.complete(c)
	default:
		d.relations = append(d.relations, c.relations...)
		d.step = t.relation
		if d.step == 0 {
			d.step = ' '
		}
		c.relations = []*draft{d}
	}
	c.draft, c.filled = newDraft(), false
	return nil
}

// complete moves the draft to the finished ones.
func (p *parser) complete(c *context) {
	d := c.draft
	if d.tag == nil && c.flags&isPseudo == 0 {
		d.tag = &tagTest{name: "*"}
	}
	d.relations = append(d.relations, c.relations...)
	c.relations = nil
	c.drafts = append(c.drafts, d)
}

// relate connects the draft to the last of the finished ones, which stands for
// the element that has :has().
func (c *context) relate() {
	c.draft.step, c.draft.forward = c.step, true
	last := c.drafts[len(c.drafts)-1]
	last.relations = append(last.relations, c.draft)
}

// combineForward does the same as combine in :has(), where a selector can start
// with a combinator.
func (p *parser) combineForward(c *context, t *token) error {
	step := t.relation
	if step == 0 {
		step = ' '
	}
	switch {
	case step == ',':
		if !c.filled {
			return p.fail(t.start, "there is nothing in front of this comma")
		}
		c.relate()
		c.drafts = append(c.drafts, newDraft())
		step = ' '
	case c.filled && p.noStrict:
		c.relate()
	case c.filled:
		return p.fail(t.start, ":has() can only have one step")
	case c.step != ' ':
		return p.fail(t.start, "there are two combinators")
	}
	c.step = step
	c.draft, c.filled = newDraft(), false
	return nil
}

// finish returns the list of a context.
func (p *parser) finish(c *context) (*selectorList, error) {
	switch {
	case c.filled && c.flags&isRelative != 0:
		c.relate()
	case c.filled:
		p.complete(c)
	case c.flags&isForgiving != 0 && (len(c.drafts) == 0 || len(c.relations) == 0):
		if err := p.add(1); err != nil {
			return nil, err
		}
		c.draft.never = true
		c.drafts = append(c.drafts, c.draft)
	default:
		return nil, p.fail(c.end, "a selector is missing at the end")
	}
	list := &selectorList{not: c.flags&isNot != 0, html: c.flags&isHTML != 0, count: p.count - c.count}
	for _, d := range c.drafts {
		list.parts = append(list.parts, d.freeze())
	}
	return list, nil
}

// freeze turns the relations of a draft into a chain. All but the first are
// moved to its end.
func (d *draft) freeze() *compound {
	todo := []*draft{d}
	var last *draft
	for len(todo) > 0 {
		link := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if last != nil {
			last.relation = &link.compound
		}
		if link.never {
			break
		}
		for _, r := range slices.Backward(link.relations) {
			todo = append(todo, r)
		}
		last = link
	}
	return &d.compound
}
