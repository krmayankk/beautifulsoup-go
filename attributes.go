package soup

import (
	"cmp"
	"fmt"
	"iter"
	"regexp"
	"slices"
	"strings"
)

// AttrName is the name of an attribute in a namespace, such as xlink:href.
type AttrName struct {
	Prefix, Local, Namespace string
}

// String returns the name as it is written in a page.
func (a AttrName) String() string {
	if a.Prefix == "" || a.Local == "" {
		return a.Prefix + a.Local
	}
	return a.Prefix + ":" + a.Local
}

// Attribute is one attribute of a tag.
type Attribute struct {
	// Key is the whole name.
	Key string
	// Name has the parts of the name if the attribute is in a namespace.
	Name AttrName
	// Value is mostly a string. It is a []string for attributes that hold a
	// list, such as class. Nil stands for a name without a value.
	Value any
}

// String returns the value as text. A list gets a space between its items.
func (a Attribute) String() string {
	switch v := a.Value.(type) {
	case nil:
		return ""
	case string:
		return v
	case []string:
		return strings.Join(v, " ")
	case bool: // as Python writes it
		if v {
			return "True"
		}
		return "False"
	}
	return fmt.Sprint(a.Value)
}

// List returns the items of a list, or else the value as the only item.
func (a Attribute) List() []string {
	if list, ok := a.Value.([]string); ok {
		return list
	}
	if a.Value == nil {
		return nil
	}
	return []string{a.String()}
}

// Attributes are the attributes of a tag, in the order in which they were set.
type Attributes struct {
	list  []Attribute
	rules attrRules
}

// attrRules say what happens to values that are not strings.
type attrRules int

const (
	keepValues attrRules = iota // in documents: nothing
	htmlValues                  // in single HTML tags: true is <p hidden="hidden">, false and nil are no attribute
	xmlValues                   // in XML: nil is an empty text
)

// All iterates over the attributes.
func (as *Attributes) All() iter.Seq[Attribute] { return slices.Values(as.list) }

// Len returns the number of attributes.
func (as *Attributes) Len() int { return len(as.list) }

// Get returns an attribute, or nil if there is none with that key.
func (as *Attributes) Get(key string) *Attribute {
	for i := range as.list {
		if as.list[i].Key == key {
			return &as.list[i]
		}
	}
	return nil
}

// Set adds an attribute or changes the one that has the same key.
func (as *Attributes) Set(key string, value any) { as.set(key, AttrName{}, value) }

// SetName does the same for an attribute in a namespace.
func (as *Attributes) SetName(name AttrName, value any) { as.set(name.String(), name, value) }

func (as *Attributes) set(key string, name AttrName, value any) {
	switch v := value.(type) {
	case nil:
		switch as.rules {
		case htmlValues:
			as.Delete(key)
			return
		case xmlValues:
			value = ""
		}
	case bool:
		if as.rules == htmlValues {
			if !v {
				as.Delete(key)
				return
			}
			value = cmp.Or(name.Local, key)
		}
	case string, []string, charsetValue, contentValue:
	default:
		value = fmt.Sprint(v)
	}
	if a := as.Get(key); a != nil {
		a.Value = value
		return
	}
	as.list = append(as.list, Attribute{Key: key, Name: name, Value: value})
}

// Delete removes an attribute if it is there.
func (as *Attributes) Delete(key string) {
	as.list = slices.DeleteFunc(as.list, func(a Attribute) bool { return a.Key == key })
}

// splitLists turns the values that hold a list into lists. For a <meta> tag it
// also marks the value that names the encoding of the page.
func (as *Attributes) splitLists(tag string, conf *config) {
	specific := conf.multiValued[strings.ToLower(tag)]
	for i := range as.list {
		a := &as.list[i]
		if s, ok := a.Value.(string); ok && (slices.Contains(conf.multiValued["*"], a.Key) || slices.Contains(specific, a.Key)) {
			a.Value = append([]string{}, strings.FieldsFunc(s, isSpace)...)
		}
	}
	if tag != "meta" {
		return
	}
	if charset := as.Get("charset"); charset != nil && charset.Value != nil {
		charset.Value = charsetValue(charset.String())
	} else if content := as.Get("content"); content != nil && content.Value != nil {
		equiv := as.Get("http-equiv")
		if equiv != nil && slices.ContainsFunc(equiv.List(), func(s string) bool { return strings.ToLower(s) == "content-type" }) {
			content.Value = contentValue(content.String())
		}
	}
}

// A page names its own encoding, as in <meta charset="latin1">. When it is
// printed, the name of the new encoding has to go there.
type encodingValue interface{ substitute(encoding string) string }

// charsetValue is the value of <meta charset>.
type charsetValue string

// contentValue is a value such as "text/html; charset=latin1".
type contentValue string

var charsetInContent = regexp.MustCompile(`(?m)((?:^|;)\s*charset=)[^;]*`)

// pythonEncodings are known to Python only, so a page must not name them.
var pythonEncodings = []string{"idna", "mbcs", "oem", "palmos", "punycode", "raw_unicode_escape", "undefined",
	"unicode_escape", "raw-unicode-escape", "unicode-escape", "string-escape", "string_escape"}

func (v charsetValue) substitute(encoding string) string {
	if slices.Contains(pythonEncodings, encoding) {
		return ""
	}
	return encoding
}

func (v contentValue) substitute(encoding string) string {
	if slices.Contains(pythonEncodings, encoding) {
		return charsetInContent.ReplaceAllLiteralString(string(v), "")
	}
	return charsetInContent.ReplaceAllStringFunc(string(v), func(s string) string {
		return s[:strings.IndexByte(s, '=')+1] + encoding
	})
}

// Attr returns the value of an attribute as text, and whether n has it.
func (n *Node) Attr(key string) (string, bool) {
	if a := n.Attrs.Get(key); a != nil {
		return a.String(), true
	}
	return "", false
}

// AttrList returns the items of an attribute that holds a list, such as class.
// For others it returns the value as the only item.
func (n *Node) AttrList(key string) []string {
	if a := n.Attrs.Get(key); a != nil {
		return a.List()
	}
	return nil
}

// HasAttr reports whether n has an attribute.
func (n *Node) HasAttr(key string) bool { return n.Attrs.Get(key) != nil }

// SetAttr adds or changes an attribute. A value is a string, a []string, a
// number, or nil for an attribute without a value.
func (n *Node) SetAttr(key string, value any) { n.Attrs.Set(key, value) }

// DelAttr removes an attribute if n has it.
func (n *Node) DelAttr(key string) { n.Attrs.Delete(key) }
