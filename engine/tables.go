package engine

import "strings"

// The elements that the standard calls special.
var special = nameSet(`
	address applet area article aside base basefont bgsound blockquote body br button
	caption center col colgroup dd details dir div dl dt embed fieldset figcaption figure
	footer form frame frameset h1 h2 h3 h4 h5 h6 head header hgroup hr html iframe img input
	keygen li link listing main marquee menu meta nav noembed noframes noscript object ol p
	param plaintext pre script search section select source style summary table tbody td
	template textarea tfoot th thead title tr track ul wbr xmp`)

// The elements that stop the search for an open element in the usual scope.
var scopeEnds = nameSet("applet caption html table td th marquee object template")

// The elements whose end tags may be left out.
var impliedEnds = nameSet("dd dt li optgroup option p rb rp rt rtc")

// The foreign elements that can have HTML inside, or plain text.
var (
	mathMLText  = nameSet("mi mo mn ms mtext")
	svgWithHTML = nameSet("foreignObject desc title")
)

// The start tags that end SVG and MathML.
var endsForeign = nameSet(`
	b big blockquote body br center code dd div dl dt em embed h1 h2 h3 h4 h5 h6 head hr i
	img li listing menu meta nobr ol p pre ruby s small span strong strike sub sup table tt
	u ul var`)

// The tokenizer writes all names in lower case. These get their capitals back.
var svgTags = capitals(`
	altGlyph altGlyphDef altGlyphItem animateColor animateMotion animateTransform clipPath
	feBlend feColorMatrix feComponentTransfer feComposite feConvolveMatrix feDiffuseLighting
	feDisplacementMap feDistantLight feDropShadow feFlood feFuncA feFuncB feFuncG feFuncR
	feGaussianBlur feImage feMerge feMergeNode feMorphology feOffset fePointLight
	feSpecularLighting feSpotLight feTile feTurbulence foreignObject glyphRef linearGradient
	radialGradient textPath`)

var svgAttrs = capitals(`
	attributeName attributeType baseFrequency baseProfile calcMode clipPathUnits
	diffuseConstant edgeMode filterUnits glyphRef gradientTransform gradientUnits
	kernelMatrix kernelUnitLength keyPoints keySplines keyTimes lengthAdjust
	limitingConeAngle markerHeight markerUnits markerWidth maskContentUnits maskUnits
	numOctaves pathLength patternContentUnits patternTransform patternUnits pointsAtX
	pointsAtY pointsAtZ preserveAlpha preserveAspectRatio primitiveUnits refX refY
	repeatCount repeatDur requiredExtensions requiredFeatures specularConstant
	specularExponent spreadMethod startOffset stdDeviation stitchTiles surfaceScale
	systemLanguage tableValues targetX targetY textLength viewBox viewTarget
	xChannelSelector yChannelSelector zoomAndPan`)

func capitals(names string) map[string]string {
	m := make(map[string]string)
	for _, name := range strings.Fields(names) {
		m[lowerASCII(name)] = name
	}
	return m
}

// The attributes that belong to a namespace inside SVG and MathML.
var foreignAttrs = map[string]string{
	"xlink:actuate": XLinkNamespace,
	"xlink:arcrole": XLinkNamespace,
	"xlink:href":    XLinkNamespace,
	"xlink:role":    XLinkNamespace,
	"xlink:show":    XLinkNamespace,
	"xlink:title":   XLinkNamespace,
	"xlink:type":    XLinkNamespace,
	"xml:lang":      XMLNamespace,
	"xml:space":     XMLNamespace,
	"xmlns":         XMLNSNamespace,
	"xmlns:xlink":   XMLNSNamespace,
}

// isQuirky reports whether a doctype is so old that browsers show the page in
// quirks mode. That changes whether a table can be inside a paragraph.
func isQuirky(t *Token) bool {
	public, system := lowerASCII(deref(t.PublicID)), lowerASCII(deref(t.SystemID))
	if t.ForceQuirks || t.Data != "html" ||
		system == "http://www.ibm.com/data/dtd/v11/ibmxhtml1-transitional.dtd" {
		return true
	}
	switch public {
	case "-//w3o//dtd w3 html strict 3.0//en//", "-/w3c/dtd html 4.0 transitional/en", "html":
		return true
	}
	if t.SystemID == nil && (strings.HasPrefix(public, "-//w3c//dtd html 4.01 frameset//") ||
		strings.HasPrefix(public, "-//w3c//dtd html 4.01 transitional//")) {
		return true
	}
	for _, p := range quirkyDoctypes {
		if strings.HasPrefix(public, p) {
			return true
		}
	}
	return false
}

// How the public identifiers of such old doctypes start.
var quirkyDoctypes = []string{
	"+//silmaril//dtd html pro v0r11 19970101//",
	"-//advasoft ltd//dtd html 3.0 aswedit + extensions//",
	"-//as//dtd html 3.0 aswedit + extensions//",
	"-//ietf//dtd html 2.0 level 1//",
	"-//ietf//dtd html 2.0 level 2//",
	"-//ietf//dtd html 2.0 strict level 1//",
	"-//ietf//dtd html 2.0 strict level 2//",
	"-//ietf//dtd html 2.0 strict//",
	"-//ietf//dtd html 2.0//",
	"-//ietf//dtd html 2.1e//",
	"-//ietf//dtd html 3.0//",
	"-//ietf//dtd html 3.2 final//",
	"-//ietf//dtd html 3.2//",
	"-//ietf//dtd html 3//",
	"-//ietf//dtd html level 0//",
	"-//ietf//dtd html level 1//",
	"-//ietf//dtd html level 2//",
	"-//ietf//dtd html level 3//",
	"-//ietf//dtd html strict level 0//",
	"-//ietf//dtd html strict level 1//",
	"-//ietf//dtd html strict level 2//",
	"-//ietf//dtd html strict level 3//",
	"-//ietf//dtd html strict//",
	"-//ietf//dtd html//",
	"-//metrius//dtd metrius presentational//",
	"-//microsoft//dtd internet explorer 2.0 html strict//",
	"-//microsoft//dtd internet explorer 2.0 html//",
	"-//microsoft//dtd internet explorer 2.0 tables//",
	"-//microsoft//dtd internet explorer 3.0 html strict//",
	"-//microsoft//dtd internet explorer 3.0 html//",
	"-//microsoft//dtd internet explorer 3.0 tables//",
	"-//netscape comm. corp.//dtd html//",
	"-//netscape comm. corp.//dtd strict html//",
	"-//o'reilly and associates//dtd html 2.0//",
	"-//o'reilly and associates//dtd html extended 1.0//",
	"-//o'reilly and associates//dtd html extended relaxed 1.0//",
	"-//softquad software//dtd hotmetal pro 6.0::19990601::extensions to html 4.0//",
	"-//softquad//dtd hotmetal pro 4.0::19971010::extensions to html 4.0//",
	"-//spyglass//dtd html 2.0 extended//",
	"-//sq//dtd html 2.0 hotmetal + extensions//",
	"-//sun microsystems corp.//dtd hotjava html//",
	"-//sun microsystems corp.//dtd hotjava strict html//",
	"-//w3c//dtd html 3 1995-03-24//",
	"-//w3c//dtd html 3.2 draft//",
	"-//w3c//dtd html 3.2 final//",
	"-//w3c//dtd html 3.2//",
	"-//w3c//dtd html 3.2s draft//",
	"-//w3c//dtd html 4.0 frameset//",
	"-//w3c//dtd html 4.0 transitional//",
	"-//w3c//dtd html experimental 19960712//",
	"-//w3c//dtd html experimental 970421//",
	"-//w3c//dtd w3 html//",
	"-//w3o//dtd w3 html 3.0//",
	"-//webtechs//dtd mozilla html 2.0//",
	"-//webtechs//dtd mozilla html//",
}
