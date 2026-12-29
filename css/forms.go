package css

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// formInfo says what is in the forms of a document or another tree.
type formInfo[N comparable] struct {
	owners map[N]N // the form of each <input> and <button>, if there is one
	// submit is the first button of each form that sends it.
	submit map[N]N
	// checked is the last radio button of each group that is checked.
	checked map[radioGroup[N]]N
}

type radioGroup[N comparable] struct {
	form N
	name string
}

// formsIn reads all forms of the tree that n is in.
//
// A form inside of a form is only possible in XML and in a <template>, or if the
// parser is not that of a browser. A browser would ignore the inner form and take
// its end for the end of the outer one. So what is in the inner one belongs to the
// outer one, and what follows belongs to none.
func (m *Matcher[N]) formsIn(top N) *formInfo[N] {
	if info := m.forms[top]; info != nil {
		return info
	}
	info := &formInfo[N]{make(map[N]N), make(map[N]N), make(map[radioGroup[N]]N)}
	m.forms[top] = info

	ids := make(map[string]N)
	var controls []N
	nesting := m.xml || m.isTemplate(top)
	form := m.none        // that is open
	closed := false       // the end of an inner form has closed it
	outer := map[N]N{}    // for a form that is not ignored, the one around it
	inner := map[N]bool{} // forms that are ignored
	wasClosed := map[N]bool{}
	enter := func(n N) bool {
		if !m.isTag(n) {
			return false
		}
		name := m.htmlName(n)
		if name == "form" && form != m.none && !closed && !nesting {
			inner[n] = true
			return true
		}
		if id, _ := m.attribute(n, "id"); id != "" {
			if _, ok := ids[id]; !ok {
				ids[id] = n
			}
		}
		switch name {
		case "form":
			outer[n], wasClosed[n] = form, closed
			form, closed = n, false
		case "input", "button":
			controls = append(controls, n)
			if !closed {
				info.owners[n] = form
			}
		}
		return true
	}
	leave := func(n N) {
		if inner[n] {
			closed = true
		} else if around, ok := outer[n]; ok {
			form, closed = around, wasClosed[n]
		}
	}
	stop := false
	if m.isDocument(top) || m.isTemplate(top) {
		m.walk(top, &stop, enter, leave)
	} else {
		enter(top)
		m.walk(top, &stop, enter, leave)
	}

	for _, n := range controls {
		// The attribute form can name another form in the document.
		if id, ok := m.attribute(n, "form"); ok && m.isDocument(top) {
			owner := ids[id]
			if owner != m.none && m.htmlName(owner) != "form" {
				owner = m.none
			}
			info.owners[n] = owner
		}
		form := info.owners[n]
		name, _ := m.attribute(n, "name")
		if form != m.none && m.submits(n) {
			if _, ok := info.submit[form]; !ok {
				info.submit[form] = n
			}
		} else if name != "" && m.hasAttribute(n, "checked") && m.name(n) == "input" && m.keyword(n, "type") == "radio" {
			info.checked[radioGroup[N]{form, name}] = n
		}
	}
	return info
}

// submits reports whether an <input> or <button> sends its form.
func (m *Matcher[N]) submits(n N) bool {
	kind := m.keyword(n, "type")
	if m.name(n) == "input" {
		return kind == "submit" || kind == "image"
	}
	if kind == "submit" {
		return true
	}
	if kind == "button" || kind == "reset" || m.hasAttribute(n, "command") || m.hasAttribute(n, "commandfor") {
		return false
	}
	p := m.parent(n)
	return p == m.none || m.name(p) != "select"
}

func (m *Matcher[N]) isDefaultButton(n N) bool {
	info := m.formsIn(m.topOf(n))
	form := info.owners[n]
	return form != m.none && info.submit[form] == n
}

// checkedInGroup returns the radio button that is checked in the group of n.
func (m *Matcher[N]) checkedInGroup(n N) N {
	info := m.formsIn(m.topOf(n))
	name, _ := m.attribute(n, "name")
	return info.checked[radioGroup[N]{info.owners[n], name}]
}

func (m *Matcher[N]) isIndeterminate(n N) bool { return m.checkedInGroup(n) == m.none }

// isChecked is about an <option>, or a radio button with the attribute checked. If
// there are more of these in a group, only the last one stays checked.
func (m *Matcher[N]) isChecked(n N) bool {
	if m.name(n) == "option" {
		return m.isSelected(n)
	}
	if name, _ := m.attribute(n, "name"); name == "" || m.isTemplate(m.topOf(n)) {
		return true
	}
	return m.checkedInGroup(n) == n
}

func (m *Matcher[N]) isSelected(option N) bool {
	parent := climb(m.selects, option, func(n N) (N, N, bool) {
		p := m.parent(n)
		return p, p, p == m.none || m.htmlName(p) == "select"
	})
	if parent != m.none {
		if selected, ok := m.optionsOf(parent)[option]; ok {
			return selected
		}
	}
	return m.hasAttribute(option, "selected")
}

var sizeNumber = regexp.MustCompile(`^[ \t\r\n\f]*\+?([0-9]+)`)

// optionsOf returns the options of a <select>, and which of them are selected.
//
// Only in XML there can be an option in an option, or a group in a group.
// Otherwise the parser was not that of a browser, which would put them next to
// each other. A <select> in a <select> ends the outer one.
func (m *Matcher[N]) optionsOf(parent N) map[N]bool {
	if options := m.options[parent]; options != nil {
		return options
	}
	var options, marked, enabled []N
	type group struct {
		tag      N
		disabled bool
	}
	var open group
	around := make(map[N]group) // for a group, the one that it is in
	stop := false
	m.walk(parent, &stop, func(n N) bool {
		if !m.isTag(n) {
			return false
		}
		disabled := m.hasAttribute(n, "disabled")
		switch m.htmlName(n) {
		case "select":
			stop = !m.xml
			return false
		case "hr", "datalist":
			return false
		case "option":
			options = append(options, n)
			if m.hasAttribute(n, "selected") {
				marked = append(marked, n)
			}
			if !open.disabled && !disabled {
				enabled = append(enabled, n)
			}
			return !m.xml
		case "optgroup":
			if m.xml && open.tag != m.none {
				return false
			}
			around[n] = open
			open = group{n, disabled}
		}
		return true
	}, func(n N) {
		if g, ok := around[n]; ok {
			open = g
		}
	})

	if !m.hasAttribute(parent, "multiple") {
		if len(marked) > 0 {
			marked = marked[len(marked)-1:]
		} else {
			value, _ := m.attribute(parent, "size")
			size := sizeNumber.FindStringSubmatch(value)
			if size == nil || is(strings.TrimLeft(size[1], "0"), "", "1") {
				marked = enabled[:min(1, len(enabled))]
			}
		}
	}
	selected := make(map[N]bool)
	for _, n := range options {
		selected[n] = false
	}
	for _, n := range marked {
		selected[n] = true
	}
	m.options[parent] = selected
	return selected
}

// disabledStep is a place in the search of isDisabledOption.
type disabledStep[N comparable] struct {
	n    N
	step int
}

// isDisabledOption reports whether an <option> or <optgroup> is disabled by what
// is around it: the closest <optgroup>, then the closest <select>, then a
// <fieldset>.
func (m *Matcher[N]) isDisabledOption(n N) bool {
	const (
		inOption = iota
		inGroup
		inSelect
	)
	start := disabledStep[N]{n, inGroup}
	if m.name(n) == "option" {
		start.step = inOption
	}
	return climb(m.disabledOption, start, func(s disabledStep[N]) (disabledStep[N], bool, bool) {
		p := m.parent(s.n)
		if p == m.none {
			return s, false, true
		}
		name := m.htmlName(p)
		disabled := m.hasAttribute(p, "disabled")
		switch {
		case s.step == inSelect:
			if name == "fieldset" && disabled && !m.isFirstLegend(s.n) {
				return s, true, true
			}
		case name == "select":
			if disabled {
				return s, true, true
			}
			s.step = inSelect
		case name == "hr" || name == "datalist":
			return s, false, true
		case name == "optgroup" && s.step == inOption:
			if disabled {
				return s, true, true
			}
			s.step = inGroup
		case (name == "option" || name == "optgroup") && m.xml:
			return s, false, true
		}
		return disabledStep[N]{p, s.step}, false, false
	})
}

func (m *Matcher[N]) isFirstLegend(n N) bool {
	if m.htmlName(n) != "legend" {
		return false
	}
	for s := m.previousTag(n); s != m.none; s = m.previousTag(s) {
		if m.htmlName(s) == "legend" {
			return false
		}
	}
	return true
}

func (m *Matcher[N]) isPlaceholderShown(n N) bool {
	switch m.name(n) {
	case "input":
		kind := m.keyword(n, "type")
		value, _ := m.attribute(n, "value")
		if kind == "number" {
			return parseInput(kind, value) == nil
		}
		value = strings.NewReplacer("\r", "", "\n", "").Replace(value)
		if kind == "url" || kind == "email" {
			value = strings.Trim(value, " \t\f")
		}
		return value == ""
	case "textarea":
		text := strings.Join(m.ownText(n), "")
		return text == "" || text == "\n" && !m.xml
	}
	return false
}

// isEditable reports whether the closest attribute contenteditable allows it.
func (m *Matcher[N]) isEditable(n N) bool {
	return climb(m.editable, n, func(n N) (N, bool, bool) {
		if value, ok := m.attribute(n, "contenteditable"); ok && m.isHTML(n) {
			switch lower(value) {
			case "", "true", "plaintext-only":
				return n, true, true
			case "false":
				return n, false, true
			}
		}
		p := m.parent(n)
		return p, false, p == m.none
	})
}

// isDefined reports whether n is something that HTML knows, and not an element
// that a script has to define.
func (m *Matcher[N]) isDefined(n N) bool {
	name := m.name(n)
	custom := strings.Contains(name, "-") && 'a' <= name[0] && name[0] <= 'z' && name == lower(name) &&
		!is(name, "annotation-xml", "color-profile", "font-face", "font-face-src", "font-face-uri",
			"font-face-format", "font-face-name", "missing-glyph")
	return m.html && !((custom || m.hasAttribute(n, "is")) && m.isHTML(n))
}

// matchRange reports whether the value of an <input> is between its attributes min
// and max, or if inside is false, whether it is not. The rules are those that
// browsers agree on. A value that is missing or makes no sense is inside.
func (m *Matcher[N]) matchRange(n N, inside bool) bool {
	kind := m.keyword(n, "type")
	parse := func(name string) []float64 {
		value, _ := m.attribute(n, name) // an empty value is never valid
		return parseInput(kind, value)
	}
	least, most, value := parse("min"), parse("max"), parse("value")
	if kind == "range" {
		// The browser corrects the value, unless there is none that would do.
		if least == nil {
			least = []float64{0}
		}
		if most == nil {
			most = []float64{100}
		}
		return inside != (slices.Compare(most, least) < 0)
	}
	if least == nil && most == nil {
		return false
	}
	outside := false
	if value != nil {
		below := least != nil && slices.Compare(value, least) < 0
		above := most != nil && slices.Compare(value, most) > 0
		outside = below || above
		if kind == "time" && least != nil && most != nil && slices.Compare(least, most) > 0 {
			outside = below && above // such as from 22:00 to 02:00
		}
	}
	return inside != outside
}

var inputFormats = map[string]*regexp.Regexp{
	"date":           regexp.MustCompile(`^([0-9]{4,})-([0-9]{2})-([0-9]{2})$`),
	"month":          regexp.MustCompile(`^([0-9]{4,})-([0-9]{2})$`),
	"week":           regexp.MustCompile(`^([0-9]{4,})-W([0-9]{2})$`),
	"time":           regexp.MustCompile(`^([0-9]{2}):([0-9]{2})(?::([0-9]{2}(?:\.[0-9]{1,3})?))?$`),
	"datetime-local": regexp.MustCompile(`^([0-9]{4,})-([0-9]{2})-([0-9]{2})[T ]([0-9]{2}):([0-9]{2})(?::([0-9]{2}(?:\.[0-9]{1,3})?))?$`),
	"number":         regexp.MustCompile(`^(-?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?)$`),
}

// latest are the last dates that browsers can store.
var latest = map[string][]float64{
	"date":           {275760, 9, 13},
	"month":          {275760, 9},
	"week":           {275760, 37},
	"datetime-local": {275760, 9, 13, 0, 0, 0},
}

// parseInput returns the numbers in a value of an <input>, the most important one
// first. It returns nil if the value is not valid.
func parseInput(kind, value string) []float64 {
	if kind == "range" {
		kind = "number"
	}
	format := inputFormats[kind]
	if format == nil {
		return nil
	}
	parts := format.FindStringSubmatch(value)
	if parts == nil {
		return nil
	}
	var numbers []float64
	for _, part := range parts[1:] {
		if part == "" {
			part = "0" // there are no seconds
		}
		number, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return nil // it is too large
		}
		numbers = append(numbers, number)
	}
	if last := latest[kind]; last != nil && slices.Compare(numbers, last) > 0 {
		return nil
	}
	valid := true
	clock := numbers
	switch kind {
	case "number":
		return numbers
	case "week":
		// The calendar repeats itself after 400 years. The last week of a year
		// is that of the 28th of December.
		_, weeks := time.Date(2000+int(numbers[0])%400, time.December, 28, 0, 0, 0, 0, time.UTC).ISOWeek()
		return numbersIf(numbers[0] >= 1 && 1 <= numbers[1] && numbers[1] <= float64(weeks), numbers)
	case "date", "month", "datetime-local":
		year, month := int(numbers[0]), int(numbers[1])
		valid = year >= 1 && 1 <= month && month <= 12
		if valid && kind != "month" {
			// Day 0 of the next month is the last one of this month.
			days := time.Date(year, time.Month(month+1), 0, 0, 0, 0, 0, time.UTC).Day()
			valid = 1 <= numbers[2] && numbers[2] <= float64(days)
		}
		if kind != "datetime-local" {
			return numbersIf(valid, numbers)
		}
		clock = numbers[3:]
	}
	return numbersIf(valid && clock[0] <= 23 && clock[1] <= 59 && clock[2] < 60, numbers)
}

func numbersIf(valid bool, numbers []float64) []float64 {
	if !valid {
		return nil
	}
	return numbers
}
