package web

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

var (
	disallowedSVGLocalTags = map[string]bool{
		"script":        true,
		"iframe":        true,
		"object":        true,
		"embed":         true,
		"foreignobject": true,
		"handler":       true,
		"listener":      true,
		"meta":          true,
		"base":          true,
		"link":          true,
		"form":          true,
		"input":         true,
		"button":        true,
		"textarea":      true,
		"select":        true,
		"option":        true,
		"details":       true,
		"marquee":       true,
		"audio":         true,
		"video":         true,
		"source":        true,
		"applet":        true,
		"frame":         true,
		"frameset":      true,
		"bgsound":       true,
		"portal":        true,
		"math":          true,
	}
	reDangerousCSS    = regexp.MustCompile(`(?i)(expression\s*\(|javascript\s*:|vbscript\s*:|@import\b)`)
	reCSSComment      = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reCSSHexEscape    = regexp.MustCompile(`\\([0-9a-fA-F]{1,6})(?:\r\n|[ \t\r\n\f])?`)
	reStyleEndBreak   = regexp.MustCompile(`(?i)<\s*/?\s*(?:style|script)\b`)
	textOnlySVGTags   = map[string]bool{
		"desc":  true,
		"title": true,
	}
)

func decodeCSSBackslashEscapes(s string) string {
	s = reCSSHexEscape.ReplaceAllStringFunc(s, func(m string) string {
		hexStr := strings.TrimSpace(strings.TrimPrefix(m, `\`))
		cp, err := strconv.ParseInt(hexStr, 16, 32)
		if err != nil || cp <= 0 || cp > 0x10FFFF {
			return ""
		}
		return string(rune(cp))
	})
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			next := s[i+1]
			if next != '\n' && next != '\r' && next != '\f' {
				b.WriteByte(next)
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func sanitizeCSSChunk(chunk string) string {
	norm := decodeCSSBackslashEscapes(reCSSComment.ReplaceAllString(chunk, ""))
	if reDangerousCSS.MatchString(norm) {
		cleaned := reCSSComment.ReplaceAllString(chunk, " ")
		cleaned = decodeCSSBackslashEscapes(cleaned)
		chunk = reDangerousCSS.ReplaceAllString(cleaned, "/*sanitized*/")
	} else {
		chunk = reDangerousCSS.ReplaceAllString(chunk, "/*sanitized*/")
	}
	return reStyleEndBreak.ReplaceAllString(chunk, "/*sanitized*/")
}

func svgLocalName(name string) string {
	if idx := strings.LastIndexByte(name, ':'); idx >= 0 {
		name = name[idx+1:]
	}
	return strings.ToLower(strings.TrimSpace(name))
}

func unescapeHTMLTwice(raw string) string {
	decoded := raw
	for i := 0; i < 2; i++ {
		next := html.UnescapeString(decoded)
		if next == decoded {
			break
		}
		decoded = next
	}
	return decoded
}

func isDangerousSVGURI(raw string) bool {
	// Iteratively decode HTML entities to catch double-encoded schemes like &#x6a;avascript:
	decoded := unescapeHTMLTwice(raw)
	// Strip ASCII whitespace and control characters before checking scheme
	var b strings.Builder
	b.Grow(len(decoded))
	for i := 0; i < len(decoded); i++ {
		c := decoded[i]
		if c <= 0x20 || c == 0x7f {
			continue
		}
		b.WriteByte(c)
	}
	norm := strings.ToLower(b.String())
	if strings.HasPrefix(norm, "javascript:") || strings.HasPrefix(norm, "vbscript:") {
		return true
	}
	if strings.HasPrefix(norm, "data:") {
		// Permit safe raster data URIs used by Studio images; block active HTML/SVG/JS data URIs
		if strings.HasPrefix(norm, "data:image/png") ||
			strings.HasPrefix(norm, "data:image/jpeg") ||
			strings.HasPrefix(norm, "data:image/jpg") ||
			strings.HasPrefix(norm, "data:image/webp") ||
			strings.HasPrefix(norm, "data:image/gif") {
			return false
		}
		return true
	}
	return false
}

func hasDangerousSMILValues(raw string) bool {
	for _, part := range strings.Split(raw, ";") {
		if isDangerousSVGURI(part) {
			return true
		}
	}
	return false
}

type svgAttr struct {
	name      string
	val       string
	quote     byte
	hasValue  bool
}

// parseSVGTagAttributes parses attributes inside an SVG start/self-closing tag body,
// properly handling whitespace and slash separators (e.g. `<svg/onload=alert(1)>`).
func parseSVGTagAttributes(body string) (tagName string, attrs []svgAttr, selfClosing bool) {
	n := len(body)
	i := 0
	for i < n && (body[i] == ' ' || body[i] == '\t' || body[i] == '\r' || body[i] == '\n') {
		i++
	}
	nameStart := i
	for i < n && body[i] != ' ' && body[i] != '\t' && body[i] != '\r' && body[i] != '\n' && body[i] != '/' && body[i] != '>' {
		i++
	}
	tagName = body[nameStart:i]

	for i < n {
		for i < n && (body[i] == ' ' || body[i] == '\t' || body[i] == '\r' || body[i] == '\n' || body[i] == '/') {
			if body[i] == '/' && i+1 == n {
				selfClosing = true
			}
			i++
		}
		if i >= n {
			break
		}
		aStart := i
		for i < n && body[i] != '=' && body[i] != ' ' && body[i] != '\t' && body[i] != '\r' && body[i] != '\n' && body[i] != '/' {
			i++
		}
		aName := body[aStart:i]
		if aName == "" {
			i++
			continue
		}
		for i < n && (body[i] == ' ' || body[i] == '\t' || body[i] == '\r' || body[i] == '\n') {
			i++
		}
		if i < n && body[i] == '=' {
			i++
			for i < n && (body[i] == ' ' || body[i] == '\t' || body[i] == '\r' || body[i] == '\n') {
				i++
			}
			if i < n && (body[i] == '"' || body[i] == '\'') {
				q := body[i]
				i++
				vStart := i
				for i < n && body[i] != q {
					i++
				}
				val := body[vStart:i]
				if i < n && body[i] == q {
					i++
				}
				attrs = append(attrs, svgAttr{name: aName, val: val, quote: q, hasValue: true})
			} else {
				vStart := i
				for i < n && body[i] != ' ' && body[i] != '\t' && body[i] != '\r' && body[i] != '\n' && body[i] != '>' {
					if body[i] == '/' && i+1 == n {
						break
					}
					i++
				}
				attrs = append(attrs, svgAttr{name: aName, val: body[vStart:i], quote: '"', hasValue: true})
			}
		} else {
			attrs = append(attrs, svgAttr{name: aName, hasValue: false})
		}
	}
	if strings.HasSuffix(strings.TrimSpace(body), "/") {
		selfClosing = true
	}
	return tagName, attrs, selfClosing
}

// sanitizeSVGMarkup strips active scripting vectors (<script>, namespace-prefixed
// <s:script>, <foreignObject>, <iframe>, <object>, <embed>, <handler>, <listener>,
// all on* event attributes regardless of whitespace/slash separator, entity-encoded
// javascript:/vbscript:/data:text/html URIs, and SMIL animations targeting href/on*)
// while preserving legitimate SVG, CSS <style>, SMIL animations, filters, masks,
// clipPaths, textPaths, and raster data:image/* assets.
func sanitizeSVGMarkup(svg string) string {
	if svg == "" {
		return ""
	}
	var out strings.Builder
	out.Grow(len(svg))

	n := len(svg)
	i := 0
	skipStack := []string{}
	inStyle := false
	inTextOnlyDepth := 0

	for i < n {
		lt := strings.IndexByte(svg[i:], '<')
		if lt < 0 {
			chunk := svg[i:]
			if len(skipStack) == 0 {
				if inStyle {
					chunk = sanitizeCSSChunk(chunk)
				}
				out.WriteString(chunk)
			}
			break
		}
		if lt > 0 {
			chunk := svg[i : i+lt]
			if len(skipStack) == 0 {
				if inStyle {
					chunk = sanitizeCSSChunk(chunk)
				}
				out.WriteString(chunk)
			}
			i += lt
		}

		// Handle comments <!-- ... --> (never swallow </style> breakouts when inside <style>)
		if strings.HasPrefix(svg[i:], "<!--") {
			if inStyle {
				// Emit comment opener text safely and keep scanning so </style> cannot be hidden inside <!-- ... -->
				if len(skipStack) == 0 {
					out.WriteString("/*")
				}
				i += 4
				continue
			}
			end := strings.Index(svg[i+4:], "-->")
			if end < 0 {
				break
			}
			if len(skipStack) == 0 {
				out.WriteString(svg[i : i+4+end+3])
			}
			i += 4 + end + 3
			continue
		}
		// Handle CDATA <![CDATA[ ... ]]>
		if strings.HasPrefix(svg[i:], "<![CDATA[") {
			end := strings.Index(svg[i+9:], "]]>")
			if end < 0 {
				break
			}
			if len(skipStack) == 0 {
				inner := svg[i+9 : i+9+end]
				if inStyle {
					inner = sanitizeCSSChunk(inner)
				}
				out.WriteString("<![CDATA[")
				out.WriteString(inner)
				out.WriteString("]]>")
			}
			i += 9 + end + 3
			continue
		}
		// Handle processing instructions <? ... ?> and DOCTYPE <! ... >
		if strings.HasPrefix(svg[i:], "<?") {
			end := strings.Index(svg[i+2:], "?>")
			if end < 0 {
				break
			}
			if len(skipStack) == 0 {
				out.WriteString(svg[i : i+2+end+2])
			}
			i += 2 + end + 2
			continue
		}
		if strings.HasPrefix(svg[i:], "<!") {
			end := strings.IndexByte(svg[i+2:], '>')
			if end < 0 {
				break
			}
			// Drop DOCTYPE/ENTITY declarations to prevent entity expansion tricks
			i += 2 + end + 1
			continue
		}

		// Find matching '>' respecting quoted attribute values
		j := i + 1
		var quote byte
		for j < n {
			c := svg[j]
			if quote != 0 {
				if c == quote {
					quote = 0
				}
			} else {
				if c == '"' || c == '\'' {
					quote = c
				} else if c == '>' {
					break
				}
			}
			j++
		}
		if j >= n {
			// Unterminated tag — drop to be safe
			break
		}
		rawBody := svg[i+1 : j]
		i = j + 1

		trimmed := strings.TrimSpace(rawBody)
		if trimmed == "" {
			continue
		}

		// Closing tag </...>
		if trimmed[0] == '/' {
			closeName := strings.TrimSpace(trimmed[1:])
			if sp := strings.IndexAny(closeName, " \t\r\n/"); sp >= 0 {
				closeName = closeName[:sp]
			}
			local := svgLocalName(closeName)
			if len(skipStack) > 0 {
				if skipStack[len(skipStack)-1] == local {
					skipStack = skipStack[:len(skipStack)-1]
				}
				continue
			}
			if disallowedSVGLocalTags[local] {
				continue
			}
			if inTextOnlyDepth > 0 && !textOnlySVGTags[local] {
				// Strip closing tag of any HTML integration-point child element nested inside <desc> or <title>.
				continue
			}
			if textOnlySVGTags[local] && inTextOnlyDepth > 0 {
				inTextOnlyDepth--
			}
			if local == "style" {
				inStyle = false
			}
			out.WriteString("</")
			out.WriteString(closeName)
			out.WriteByte('>')
			continue
		}

		tagName, attrs, selfClosing := parseSVGTagAttributes(rawBody)
		local := svgLocalName(tagName)

		if len(skipStack) > 0 {
			if !selfClosing && local == skipStack[len(skipStack)-1] {
				skipStack = append(skipStack, local)
			}
			continue
		}

		if disallowedSVGLocalTags[local] {
			if !selfClosing {
				skipStack = append(skipStack, local)
			}
			continue
		}
		// Prevent HTML5 foreign-content integration point breakouts (<svg><desc><meta ...></desc></svg>):
		// <desc> and <title> may contain plain text only, never nested child elements.
		if inTextOnlyDepth > 0 {
			if !selfClosing {
				skipStack = append(skipStack, local)
			}
			continue
		}
		if textOnlySVGTags[local] && !selfClosing {
			inTextOnlyDepth++
		}

		// Block SMIL <set>/<animate> targeting href, xlink:href, or on* event attributes (entity-decoded)
		if local == "set" || local == "animate" {
			dangerousSMIL := false
			for _, a := range attrs {
				al := svgLocalName(a.name)
				if al == "attributename" {
					tgt := svgLocalName(unescapeHTMLTwice(a.val))
					if tgt == "href" || tgt == "src" || strings.HasPrefix(tgt, "on") {
						dangerousSMIL = true
						break
					}
				}
				if (al == "to" || al == "from") && isDangerousSVGURI(a.val) {
					dangerousSMIL = true
					break
				}
				if al == "values" && hasDangerousSMILValues(a.val) {
					dangerousSMIL = true
					break
				}
			}
			if dangerousSMIL {
				if !selfClosing {
					skipStack = append(skipStack, local)
				}
				continue
			}
		}

		if local == "style" && !selfClosing {
			inStyle = true
		}

		// Fast path: if every attribute is safe, preserve exact original tag formatting
		modified := false
		for _, a := range attrs {
			al := svgLocalName(a.name)
			if strings.HasPrefix(al, "on") ||
				((al == "src" || al == "action" || al == "formaction" || al == "href") && isDangerousSVGURI(a.val)) ||
				(al == "style" && reDangerousCSS.MatchString(decodeCSSBackslashEscapes(reCSSComment.ReplaceAllString(a.val, "")))) ||
				isDangerousSVGURI(a.val) {
				modified = true
				break
			}
		}
		if !modified {
			out.WriteByte('<')
			out.WriteString(rawBody)
			out.WriteByte('>')
			continue
		}

		out.WriteByte('<')
		out.WriteString(tagName)
		for _, a := range attrs {
			al := svgLocalName(a.name)
			if strings.HasPrefix(al, "on") {
				continue
			}
			if al == "src" || al == "action" || al == "formaction" {
				if isDangerousSVGURI(a.val) {
					continue
				}
			}
			if al == "href" && isDangerousSVGURI(a.val) {
				out.WriteByte(' ')
				out.WriteString(a.name)
				out.WriteString(`=""`)
				continue
			}
			if al == "style" && reDangerousCSS.MatchString(decodeCSSBackslashEscapes(reCSSComment.ReplaceAllString(a.val, ""))) {
				// Drop the entire inline style attribute when it contains dangerous CSS expressions/schemes
				continue
			}
			if isDangerousSVGURI(a.val) {
				continue
			}
			out.WriteByte(' ')
			out.WriteString(a.name)
			if a.hasValue {
				out.WriteByte('=')
				q := a.quote
				if q == 0 {
					q = '"'
				}
				out.WriteByte(q)
				out.WriteString(a.val)
				out.WriteByte(q)
			}
		}
		if selfClosing {
			out.WriteString(" />")
		} else {
			out.WriteByte('>')
		}
	}

	return out.String()
}
