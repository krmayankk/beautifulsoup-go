// Package css finds elements with CSS selectors. It is a rewrite of the Python
// package soupsieve, which Beautiful Soup uses for the same purpose.
//
// The package does not know what a page looks like in memory. It moves through one
// with the methods of a Tree. The package soup has such a Tree, and simpler
// functions for all of this.
package css

import (
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/krmayankk/beautifulsoup-go/internal/wtf8"
)

// Selector is a selector that has been read and can be used any number of times,
// also from several goroutines.
type Selector struct {
	text       string
	list       *selectorList
	namespaces map[string]string
	noCache    bool
}

// String returns the text that the selector was made from.
func (s *Selector) String() string { return s.text }

// Options change what a selector means. The zero value is all right.
type Options struct {
	// Namespaces gives a meaning to the prefixes in selectors such as "svg|a".
	// The empty prefix stands for tags without one.
	Namespaces map[string]string
	// Custom are pseudo-classes of your own. Each can use those before it.
	Custom []Custom
	// Ignore names pseudo-classes that are not allowed, such as ":has". That
	// can be useful for selectors from people you do not know.
	Ignore []string
	// MaxParts limits how many parts a selector can have. 0 stands for 8192.
	MaxParts int
	// NoStrict allows :has() inside of :has(), and more than one step in it, as
	// in ":has(> a > b)".
	NoStrict bool
	// NoCache makes it possible to change the page during a loop over the
	// results. That can be slow.
	NoCache bool
}

// Custom is a pseudo-class that stands for a selector. The name starts with a
// colon and two dashes, as in ":--heading".
type Custom struct{ Name, Selector string }

// SyntaxError says why a selector cannot be used.
type SyntaxError struct {
	Message string
	// Selector is the whole selector, and Offset the position in it, in bytes.
	Selector string
	Offset   int
}

func (e *SyntaxError) Error() string {
	offset := min(e.Offset, len(e.Selector))
	before := e.Selector[:offset]
	line := strings.Count(before, "\n") + 1
	column := utf8.RuneCountInString(before[strings.LastIndexByte(before, '\n')+1:]) + 1
	return fmt.Sprintf("css: %s (line %d, column %d of %q)", e.Message, line, column, e.Selector)
}

// Compile reads a selector. An error is always a *SyntaxError.
func Compile(selector string, o Options) (*Selector, error) {
	const limit = 8192
	if o.MaxParts <= 0 {
		o.MaxParts = limit
	}
	ignore := make(map[string]bool)
	for _, name := range o.Ignore {
		if !strings.HasPrefix(name, ":") || identifier(name, 1) != len(name) {
			return nil, &SyntaxError{"this is not the name of a pseudo-class, such as :has", name, 0}
		}
		ignore[normalize(name)] = true
	}
	custom := make(map[string]*selectorList)
	left := o.MaxParts
	for _, c := range o.Custom {
		if !strings.HasPrefix(c.Name, ":") || identifier(c.Name, 1) != len(c.Name) || !isCustomName(c.Name[1:]) {
			return nil, &SyntaxError{"this is not the name of a custom pseudo-class, such as :--name", c.Name, 0}
		}
		name := normalize(c.Name)
		if custom[name] != nil {
			return nil, &SyntaxError{"this pseudo-class is defined twice", c.Name, 0}
		}
		p := parser{custom: custom, ignore: ignore, noStrict: o.NoStrict, limit: left}
		list, err := p.parse(c.Selector, isPseudo)
		if err != nil {
			return nil, err
		}
		left -= list.count
		custom[name] = list
	}
	p := parser{custom: custom, ignore: ignore, noStrict: o.NoStrict, limit: o.MaxParts}
	list, err := p.parse(selector, 0)
	if err != nil {
		return nil, err
	}
	return &Selector{selector, list, maps.Clone(o.Namespaces), o.NoCache}, nil
}

// Escape writes a text so that it can be used as a name in a selector, as in
// "#" + Escape("a.b").
func Escape(name string) string {
	if name == "-" {
		return `\-`
	}
	var b strings.Builder
	digitAt := 0 // where a digit would be the start of a number
	if strings.HasPrefix(name, "-") {
		digitAt = 1
	}
	for i := 0; i < len(name); {
		r, size := wtf8.DecodeRune(name[i:])
		char := name[i : i+size]
		switch {
		case r == 0:
			b.WriteRune(utf8.RuneError)
		case r < ' ' || r == 0x7F || i <= digitAt && '0' <= r && r <= '9':
			fmt.Fprintf(&b, `\%x `, r)
		case r < utf8.RuneSelf && inName(char[0]) || r >= utf8.RuneSelf && inNameRanges(r):
			b.WriteString(char)
		default:
			b.WriteString(`\` + char)
		}
		i += size
	}
	return b.String()
}

// nameRanges are the characters outside of ASCII that a name can have according
// to the standard. Browsers and this package read all others too.
var nameRanges = [][2]rune{{0xB7, 0xB7}, {0xC0, 0xD6}, {0xD8, 0xF6}, {0xF8, 0x37D}, {0x37F, 0x1FFF},
	{0x200C, 0x200D}, {0x203F, 0x2040}, {0x2070, 0x218F}, {0x2C00, 0x2FEF}, {0x3001, 0xD7FF},
	{0xF900, 0xFDCF}, {0xFDF0, 0xFFFD}, {0x10000, 0x10FFFF}}

func inNameRanges(r rune) bool {
	return slices.ContainsFunc(nameRanges, func(p [2]rune) bool { return p[0] <= r && r <= p[1] })
}

// selectorList is a list with commas. An element has to match one of the parts,
// or with not, none of them.
type selectorList struct {
	parts []*compound
	not   bool
	// html is for lists that are built in. They only match in HTML, and have
	// prefixes of their own.
	html  bool
	count int // how many parts there are, also in nested lists
}

// compound is the part of a selector between two combinators, such as "a.b[c]".
type compound struct {
	tag        *tagTest
	ids        []string
	classes    []string
	attributes []attributeTest
	nth        []*nthTest
	lists      []*selectorList
	contains   []*containsTest
	langs      [][]string
	flags      flags

	// relation is another element that has to be there, or nil. Its field step
	// says where, seen from here: ' ' or '>' for an ancestor and '~' or '+' for a
	// sibling before this one. With forward it is a descendant or a sibling
	// after it, as in :has().
	relation *compound
	step     byte
	forward  bool

	never bool // it matches nothing, as :hover
}

// flags are tests without arguments.
type flags int

const (
	isRoot flags = 1 << iota
	isScope
	isEmpty
	isDefined
	isLTR
	isRTL

	// These are for the last part of a built-in list, which needs more than a
	// selector can say.
	isDefaultButton
	isIndeterminate
	isInRange
	isOutOfRange
	isPlaceholderShown
	isEditable
	isChecked
	isDisabledOption
)

type tagTest struct {
	name     string // or "*"
	prefix   string
	prefixed bool
}

type attributeTest struct {
	name, prefix string
	op           byte // 0 if any value is all right, or the first byte of the operator
	value        string
	lowered      string // the value with small letters
	ignoreCase   bool
	// onlyHTML limits ignoreCase to elements of HTML.
	onlyHTML bool
}

// nthTest counts siblings: those that match of, or with ofType those that have
// the same name. The position has to be a*k+b for some k from 0.
type nthTest struct {
	a, b   int
	big    []*big.Int // a and b, if one of them is too large
	ofType bool
	last   bool // count from the end
	of     *selectorList
}

func (n *nthTest) matches(position int) bool {
	if n.big != nil {
		a, b := n.big[0], n.big[1]
		diff := new(big.Int).Sub(big.NewInt(int64(position)), b)
		if a.Sign() == 0 {
			return diff.Sign() == 0
		}
		k, rest := new(big.Int).QuoRem(diff, a, new(big.Int))
		return rest.Sign() == 0 && k.Sign() >= 0
	}
	diff := position - n.b
	if n.a == 0 {
		return diff == 0
	}
	return diff%n.a == 0 && diff/n.a >= 0
}

type containsTest struct {
	texts []string
	own   bool // only the text directly in the element
}
