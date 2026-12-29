package css

import "sync"

// Some pseudo-classes are short for a longer selector. An attribute such as type
// has a fixed set of values, for which capital letters do not matter in XHTML
// either. So the selectors here compare it with the flag "i".

// notText are the types of <input> that are not a plain text. Any other type,
// also a wrong one, is a text.
const notText = `[type=hidden i], [type=search i], [type=tel i], [type=url i], [type=email i], [type=password i],
	[type=date i], [type=month i], [type=week i], [type=time i], [type=datetime-local i], [type=number i],
	[type=range i], [type=color i], [type=checkbox i], [type=radio i], [type=file i], [type=submit i],
	[type=image i], [type=reset i], [type=button i]`

// neverRequired are the types of <input> for which required has no meaning.
const neverRequired = `[type=hidden i], [type=range i], [type=color i], [type=submit i], [type=image i],
	[type=reset i], [type=button i]`

// ranged are the inputs that can have a value out of range. As in browsers, those
// that cannot be changed do not count.
const ranged = `html|input:is(
		:is([type=date i], [type=month i], [type=week i], [type=time i], [type=datetime-local i],
			[type=number i]):is([min], [max]),
		[type=range i]
	):not(:disabled, [readonly], html|datalist html|*)`

const link = `html|*:is(a, area)[href], svg|a:is([href], [xlink|href])`

// builtIns are the selectors. The flag, if there is one, is for the last part.
var builtIns = map[string]struct {
	selector string
	last     flags
}{
	":link":     {link, 0},
	":any-link": {link, 0},
	":checked": {`html|input[type=checkbox i][checked],
		html|*:is(input[type=radio i][checked], option)`, isChecked},
	":default": {`html|*:is(input[type=checkbox i], input[type=radio i])[checked],
		html|option[selected],
		html|*:is(
			button:is([type=submit i], :not([type=button i], [type=reset i], [commandfor], [command])),
			input:is([type=submit i], [type=image i])
		)`, isDefaultButton},
	":indeterminate": {`html|input[type=checkbox i][indeterminate],
		html|input[type=radio i]:is(:not([name]), [name=""]):not([checked]),
		html|progress:not([value]),
		html|input[type=radio i][name]:not([name=""]):not([checked])`, isIndeterminate},
	// The second fieldset changes nothing, but the original has it, and all parts
	// count for Options.MaxParts. The same goes for :enabled.
	":disabled": {`html|*:is(input, button, select, textarea, fieldset, optgroup, option, fieldset)[disabled],
		html|fieldset[disabled] > html|*:is(input, button, select, textarea, fieldset),
		html|fieldset[disabled] >
			html|*:not(legend:nth-of-type(1)) html|*:is(input, button, select, textarea, fieldset),
		html|*:is(optgroup, option)`, isDisabledOption},
	":enabled": {`html|*:is(input, button, select, textarea, fieldset, optgroup, option, fieldset):not(:disabled)`, 0},
	":required": {`html|input:not(` + neverRequired + `)[required],
		html|*:is(textarea, select)[required]`, 0},
	":optional": {`html|*:is(input, textarea, select):not([required]),
		html|input:is(` + neverRequired + `)`, 0},
	":muted": {`html|*:is(video, audio)[muted]`, 0},
	":open":  {`html|*:is(details, dialog)[open]`, 0},
	":placeholder-shown": {`html|*:is(
			input:is(:not(` + notText + `), [type=search i], [type=url i], [type=tel i], [type=email i],
				[type=password i], [type=number i]),
			textarea
		)[placeholder]`, isPlaceholderShown},
	":read-write": {`html|*:is(
			textarea,
			input:is(:not(` + notText + `), [type=search i], [type=url i], [type=tel i], [type=email i],
				[type=number i], [type=password i], [type=date i], [type=datetime-local i], [type=month i],
				[type=time i], [type=week i])
		):not([readonly], :disabled),
		html|*:not(input, textarea, [contenteditable="false" i])`, isEditable},
	":read-only":    {`html|*:not(:read-write)`, 0},
	":in-range":     {ranged, isInRange},
	":out-of-range": {ranged, isOutOfRange},
}

// builtInNamespaces are the prefixes in the selectors above.
var builtInNamespaces = map[string]string{"html": xhtmlNamespace, "svg": svgNamespace, "xlink": xlinkNamespace}

// compiled holds the selectors above that have been used.
var compiled sync.Map

// builtIn returns the list that a pseudo-class is short for, or nil.
func builtIn(name string) *selectorList {
	if list, ok := compiled.Load(name); ok {
		return list.(*selectorList)
	}
	b, ok := builtIns[name]
	if !ok {
		return nil
	}
	p := parser{limit: 8192}
	list, err := p.parse(b.selector, isPseudo|isHTML)
	if err != nil {
		panic(err)
	}
	if b.last != 0 {
		list.parts[len(list.parts)-1].flags = b.last
	}
	stored, _ := compiled.LoadOrStore(name, list)
	return stored.(*selectorList)
}
