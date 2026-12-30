package web

import (
	"encoding/json"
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
		"img":           true,
		"html":          true,
		"head":          true,
		"body":          true,
		"xmp":           true,
		"noscript":      true,
		"noembed":       true,
		"noframes":      true,
		"template":      true,
	}
	reLeadingXMLDecl  = regexp.MustCompile(`(?i)^\s*<\?xml(?:\s|\?>)`)
	reValidXMLName    = regexp.MustCompile(`^[A-Za-z_:][A-Za-z0-9_.:-]*$`)
	reDangerousAtImp  = regexp.MustCompile(`(?is)@import\s*(?:url\s*\([^)]*\)|"[^"]*"|'[^']*'|[^;{}]*);?`)
	reDangerousCSS    = regexp.MustCompile(`(?i)(expression\s*\(|javascript\s*:|vbscript\s*:|@import\b|-moz-binding\s*:|behavior\s*:|image-set\s*\()`)
	reCSSImageSet     = regexp.MustCompile(`(?is)image-set\s*\([^)]*\)`)
	reCSSComment      = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reCSSInlineComm   = regexp.MustCompile(`(?s)/\*[^"'{};]*?\*/`)
	reCSSLineCont     = regexp.MustCompile(`\\(?:\r\n|[\r\n\f])`)
	reCSSHexEscape    = regexp.MustCompile(`\\([0-9a-fA-F]{1,6})(?:\r\n|[ \t\r\n\f])?`)
	reCSSURL          = regexp.MustCompile(`(?is)url\s*\(\s*(?:"([^"]*)"|'([^']*)'|([^)]*?))\s*\)`)
	reStyleEndBreak   = regexp.MustCompile(`(?i)<\s*/?\s*(?:style|script)\b`)
	textOnlySVGTags   = map[string]bool{
		"desc":  true,
		"title": true,
	}
)

func decodeCSSBackslashEscapes(s string) string {
	// Strip CSS string backslash-newline continuations first (e.g. "jav\<LF>ascript:")
	s = reCSSLineCont.ReplaceAllString(s, "")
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

func isDangerousCSSURLTarget(raw string) bool {
	trimmed := strings.TrimSpace(unescapeHTMLTwice(raw))
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return false
	}
	return isDangerousExternalOrActiveURI(trimmed)
}

func hasDangerousCSS(raw string) bool {
	// Decode HTML entities first (critical for inline style="...&#x6a;avascript:...")
	decoded := unescapeHTMLTwice(raw)
	// ADV-A-05: Always inspect raw escape-decoded CSS WITHOUT stripping comments first so
	// CSS string-wrapped `"/*"` ... `"*/"` cannot hide real CSS rules from comment stripping.
	rawUnescaped := decodeCSSBackslashEscapes(decoded)
	// Decode CSS backslash escapes BEFORE stripping comments so `java\73/**/cript:`
	// decodes `\73` -> `s` before `/**/` is removed (never merging `\73` + `c` -> `\73c`).
	unEscBeforeComment := reCSSComment.ReplaceAllString(rawUnescaped, "")
	// Also check comment-stripped-to-space then escape-decoded in case comments split an escape prefix.
	commentSpaced := decodeCSSBackslashEscapes(reCSSComment.ReplaceAllString(decoded, " "))

	for _, candidate := range []string{rawUnescaped, unEscBeforeComment, commentSpaced} {
		if reDangerousCSS.MatchString(candidate) || reStyleEndBreak.MatchString(candidate) {
			return true
		}
		for _, m := range reCSSURL.FindAllStringSubmatch(candidate, -1) {
			u := m[1]
			if u == "" {
				u = m[2]
			}
			if u == "" {
				u = m[3]
			}
			if isDangerousCSSURLTarget(u) {
				return true
			}
		}
	}
	return false
}

func neutralizeStyleMarkup(s string) string {
	s = reStyleEndBreak.ReplaceAllString(s, "/*sanitized*/")
	// ADV-A-11: Neutralize '<', HTML comment closers '-->', and CDATA closers ']]>'
	// without breaking legitimate CSS child combinators ('>').
	s = strings.ReplaceAll(s, "]]>", "/*endcdata*/")
	s = strings.ReplaceAll(s, "-->", "/*endcomment*/")
	s = strings.ReplaceAll(s, "<", "/*lt*/")
	return s
}

func sanitizeCSSChunk(chunk string) string {
	if hasDangerousCSS(chunk) {
		// Decode CSS escapes, collapse inline token-splitting comments (`@/**/import`, `java/*x*/script:`),
		// and strip any leftover string-wrapped `/*`/`*/` markers without erasing rules between them (ADV-A-05).
		cleaned := decodeCSSBackslashEscapes(unescapeHTMLTwice(chunk))
		cleaned = reCSSInlineComm.ReplaceAllString(cleaned, "")
		cleaned = strings.ReplaceAll(cleaned, "/*", "")
		cleaned = strings.ReplaceAll(cleaned, "*/", "")
		cleaned = reDangerousAtImp.ReplaceAllString(cleaned, "/*sanitized*/")
		cleaned = reCSSImageSet.ReplaceAllString(cleaned, "none")
		cleaned = reDangerousCSS.ReplaceAllString(cleaned, "/*sanitized*/")
		cleaned = reCSSURL.ReplaceAllStringFunc(cleaned, func(full string) string {
			m := reCSSURL.FindStringSubmatch(full)
			if len(m) >= 4 {
				u := m[1]
				if u == "" {
					u = m[2]
				}
				if u == "" {
					u = m[3]
				}
				if isDangerousCSSURLTarget(u) {
					return "none"
				}
			}
			return full
		})
		return neutralizeStyleMarkup(cleaned)
	}
	return neutralizeStyleMarkup(chunk)
}

func svgLocalName(name string) string {
	if idx := strings.LastIndexByte(name, ':'); idx >= 0 {
		name = name[idx+1:]
	}
	return strings.ToLower(strings.TrimSpace(name))
}

func unescapeHTMLTwice(raw string) string {
	decoded := raw
	for i := 0; i < 3; i++ {
		next := html.UnescapeString(decoded)
		if next == decoded {
			break
		}
		decoded = next
	}
	return decoded
}

func normalizeURIForSchemeCheck(raw string) string {
	decoded := unescapeHTMLTwice(raw)
	var b strings.Builder
	b.Grow(len(decoded))
	for i := 0; i < len(decoded); i++ {
		c := decoded[i]
		if c <= 0x20 || c == 0x7f {
			continue
		}
		b.WriteByte(c)
	}
	return strings.ToLower(b.String())
}

// isDangerousSVGURI checks general attribute values for active script/data schemes
// (allowing http/https namespace URIs on xmlns attributes).
func isDangerousSVGURI(raw string) bool {
	norm := normalizeURIForSchemeCheck(raw)
	if strings.HasPrefix(norm, "javascript:") || strings.HasPrefix(norm, "vbscript:") || strings.HasPrefix(norm, "file:") {
		return true
	}
	if strings.HasPrefix(norm, "data:") {
		if strings.HasPrefix(norm, "data:image/png;base64,") ||
			strings.HasPrefix(norm, "data:image/jpeg;base64,") ||
			strings.HasPrefix(norm, "data:image/jpg;base64,") ||
			strings.HasPrefix(norm, "data:image/webp;base64,") ||
			strings.HasPrefix(norm, "data:image/gif;base64,") ||
			strings.HasPrefix(norm, "data:image/avif;base64,") {
			return false
		}
		return true
	}
	return false
}

// isDangerousExternalOrActiveURI restricts resource-loading attributes (href, xlink:href, src,
// action, formaction, CSS url()) to local #fragment references, relative asset paths, or safe
// raster data:image/* URIs — blocking javascript:, vbscript:, file:, http:, https:, //, \\, /\, \/ beacons.
func isDangerousExternalOrActiveURI(raw string) bool {
	if isDangerousSVGURI(raw) {
		return true
	}
	norm := normalizeURIForSchemeCheck(raw)
	normSlash := strings.ReplaceAll(norm, "\\", "/")
	if strings.HasPrefix(normSlash, "http:") || strings.HasPrefix(normSlash, "https:") || strings.HasPrefix(normSlash, "//") {
		return true
	}
	return false
}

func hasDangerousSMILValues(raw string) bool {
	for _, part := range strings.Split(raw, ";") {
		if isDangerousExternalOrActiveURI(part) {
			return true
		}
	}
	return false
}

type svgAttr struct {
	name     string
	val      string
	hasValue bool
}

func isSVGWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f'
}

// scanAndParseSVGTag tokenizes a single `<...>` tag starting at `svg[start] == '<'`
// using HTML5/XML-aligned quote rules: `"` and `'` ONLY open a quoted region when
// appearing immediately after `=` (plus optional whitespace), preventing unquoted
// attribute values like `x=1" >` from desynchronizing tag boundary detection.
func scanAndParseSVGTag(svg string, start int) (nextIdx int, isClosing bool, tagName string, attrs []svgAttr, selfClosing bool, ok bool) {
	n := len(svg)
	i := start + 1
	for i < n && isSVGWhitespace(svg[i]) {
		i++
	}
	if i >= n {
		return n, false, "", nil, false, false
	}
	if svg[i] == '/' {
		isClosing = true
		i++
		for i < n && isSVGWhitespace(svg[i]) {
			i++
		}
		nameStart := i
		for i < n && !isSVGWhitespace(svg[i]) && svg[i] != '>' && svg[i] != '/' {
			i++
		}
		tagName = svg[nameStart:i]
		end := strings.IndexByte(svg[i:], '>')
		if end < 0 {
			return n, true, tagName, nil, false, false
		}
		return i + end + 1, true, tagName, nil, false, tagName != ""
	}

	nameStart := i
	for i < n && !isSVGWhitespace(svg[i]) && svg[i] != '/' && svg[i] != '>' && svg[i] != '=' {
		i++
	}
	tagName = svg[nameStart:i]
	if tagName == "" {
		end := strings.IndexByte(svg[i:], '>')
		if end < 0 {
			return n, false, "", nil, false, false
		}
		return i + end + 1, false, "", nil, false, false
	}

	for i < n {
		for i < n && isSVGWhitespace(svg[i]) {
			i++
		}
		if i >= n {
			return n, false, tagName, nil, false, false
		}
		if svg[i] == '>' {
			return i + 1, false, tagName, attrs, selfClosing, true
		}
		if svg[i] == '/' {
			i++
			for i < n && isSVGWhitespace(svg[i]) {
				i++
			}
			if i < n && svg[i] == '>' {
				return i + 1, false, tagName, attrs, true, true
			}
			continue
		}

		aStart := i
		for i < n && !isSVGWhitespace(svg[i]) && svg[i] != '=' && svg[i] != '/' && svg[i] != '>' {
			i++
		}
		aName := svg[aStart:i]
		for i < n && isSVGWhitespace(svg[i]) {
			i++
		}
		if i < n && svg[i] == '=' {
			i++
			for i < n && isSVGWhitespace(svg[i]) {
				i++
			}
			if i >= n {
				return n, false, tagName, nil, false, false
			}
			if svg[i] == '"' || svg[i] == '\'' {
				q := svg[i]
				i++
				vStart := i
				for i < n && svg[i] != q {
					i++
				}
				if i >= n {
					return n, false, tagName, nil, false, false
				}
				val := svg[vStart:i]
				i++ // consume closing quote
				attrs = append(attrs, svgAttr{name: aName, val: val, hasValue: true})
			} else {
				// Unquoted value: per HTML5 §13.2.5.38, ends at whitespace or '>' (quotes do NOT open a quoted string!)
				vStart := i
				for i < n && !isSVGWhitespace(svg[i]) && svg[i] != '>' {
					if svg[i] == '/' && i+1 < n && svg[i+1] == '>' {
						break
					}
					i++
				}
				attrs = append(attrs, svgAttr{name: aName, val: svg[vStart:i], hasValue: true})
			}
		} else if aName != "" {
			attrs = append(attrs, svgAttr{name: aName, hasValue: false})
		}
	}
	return n, false, tagName, nil, false, false
}

// sanitizeSVGMarkup strips active scripting and parser-differential XSS vectors while
// canonically re-serializing allowed SVG elements and double-quoted attributes.
func sanitizeSVGMarkup(svg string) string {
	if svg == "" {
		return ""
	}
	var out strings.Builder
	out.Grow(len(svg))

	if reLeadingXMLDecl.MatchString(svg) {
		out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	}

	n := len(svg)
	i := 0
	svgDepth := 0
	openTags := []string{}
	skipStack := []string{}
	styleDepth := 0
	var styleBuf strings.Builder
	inTextOnlyDepth := 0

	for i < n {
		lt := strings.IndexByte(svg[i:], '<')
		if lt < 0 {
			chunk := svg[i:]
			if svgDepth > 0 && len(skipStack) == 0 {
				if styleDepth > 0 {
					styleBuf.WriteString(chunk)
				} else {
					out.WriteString(chunk)
				}
			}
			break
		}
		if lt > 0 {
			chunk := svg[i : i+lt]
			if svgDepth > 0 && len(skipStack) == 0 {
				if styleDepth > 0 {
					styleBuf.WriteString(chunk)
				} else {
					out.WriteString(chunk)
				}
			}
			i += lt
		}

		// 1. Comments: respect HTML5 abrupt/bang comment closers (<!-->, <!--->, -->, --!>).
		// Outside <svg>, strip comments completely; inside <svg>, sanitize comment body characters
		// ('<', '>', '-') so comments can never desync HTML5 vs XML parsers while preserving safe padding/notes.
		if strings.HasPrefix(svg[i:], "<!--") {
			if styleDepth > 0 {
				if svgDepth > 0 && len(skipStack) == 0 {
					styleBuf.WriteString("/*")
				}
				i += 4
				continue
			}
			if strings.HasPrefix(svg[i:], "<!-->") {
				i += 5
				continue
			}
			if strings.HasPrefix(svg[i:], "<!--->") {
				i += 6
				continue
			}
			rest := svg[i+4:]
			endStd := strings.Index(rest, "-->")
			endBang := strings.Index(rest, "--!>")
			if endStd < 0 && endBang < 0 {
				break
			}
			var body string
			if endBang >= 0 && (endStd < 0 || endBang < endStd) {
				body = rest[:endBang]
				i += 4 + endBang + 4
			} else {
				body = rest[:endStd]
				i += 4 + endStd + 3
			}
			if svgDepth > 0 && len(skipStack) == 0 {
				safeBody := strings.Map(func(r rune) rune {
					if r == '<' || r == '>' || r == '-' {
						return ' '
					}
					return r
				}, body)
				out.WriteString("<!--")
				out.WriteString(safeBody)
				out.WriteString("-->")
			}
			continue
		}

		// 2. CDATA: drop completely outside <svg>; inside <svg>, re-emit safely (or sanitize inside <style>)
		if strings.HasPrefix(svg[i:], "<![CDATA[") {
			end := strings.Index(svg[i+9:], "]]>")
			if end < 0 {
				break
			}
			if svgDepth > 0 && len(skipStack) == 0 {
				inner := svg[i+9 : i+9+end]
				if styleDepth > 0 {
					styleBuf.WriteString(inner)
				} else {
					out.WriteString(html.EscapeString(inner))
				}
			}
			i += 9 + end + 3
			continue
		}

		// 3. Processing instructions <? ... ?>: strip all raw PIs (blocking HTML5 <?...> bogus-comment desync & XSLT).
		// Terminate at the VERY FIRST '>' so `<?x><script>alert(1)</script><?y?>` cannot hide `<script>` inside `<?...?>`!
		if strings.HasPrefix(svg[i:], "<?") {
			endGt := strings.IndexByte(svg[i+2:], '>')
			if endGt < 0 {
				break
			}
			i += 2 + endGt + 1
			continue
		}

		// 4. DOCTYPE / ENTITY / other <! ... > declarations: drop completely
		if strings.HasPrefix(svg[i:], "<!") {
			end := strings.IndexByte(svg[i+2:], '>')
			if end < 0 {
				break
			}
			i += 2 + end + 1
			continue
		}

		// 5. Element start / end / self-closing tag
		nextIdx, isClosing, tagName, attrs, selfClosing, ok := scanAndParseSVGTag(svg, i)
		i = nextIdx
		if !ok || !reValidXMLName.MatchString(tagName) {
			continue
		}
		local := svgLocalName(tagName)

		if isClosing {
			if len(skipStack) > 0 {
				if skipStack[len(skipStack)-1] == local {
					skipStack = skipStack[:len(skipStack)-1]
				}
				continue
			}
			if svgDepth == 0 || disallowedSVGLocalTags[local] {
				continue
			}
			if inTextOnlyDepth > 0 && !textOnlySVGTags[local] {
				continue
			}
			// ADV-A-04: Inside <style>, ignore any closing tag other than </style> or an ancestor closer.
			// Match against openTags stack to guarantee balanced XML output and update depth counters accurately.
			matchIdx := -1
			for k := len(openTags) - 1; k >= 0; k-- {
				if svgLocalName(openTags[k]) == local {
					matchIdx = k
					break
				}
			}
			if matchIdx < 0 {
				continue
			}
			for k := len(openTags) - 1; k >= matchIdx; k-- {
				closingTag := openTags[k]
				closingLocal := svgLocalName(closingTag)
				if closingLocal == "style" && styleDepth > 0 {
					styleDepth--
					if styleDepth == 0 && styleBuf.Len() > 0 {
						out.WriteString(sanitizeCSSChunk(styleBuf.String()))
						styleBuf.Reset()
					}
				}
				out.WriteString("</")
				out.WriteString(closingTag)
				out.WriteByte('>')
				if closingLocal == "svg" && svgDepth > 0 {
					svgDepth--
				}
				if textOnlySVGTags[closingLocal] && inTextOnlyDepth > 0 {
					inTextOnlyDepth--
				}
			}
			openTags = openTags[:matchIdx]
			continue
		}

		// Start or self-closing tag
		if len(skipStack) > 0 {
			if !selfClosing && local == skipStack[len(skipStack)-1] {
				skipStack = append(skipStack, local)
			}
			continue
		}

		// Drop any element appearing outside the root <svg>...</svg> envelope
		if svgDepth == 0 && local != "svg" {
			if !selfClosing {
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

		// ADV-A-04: Never allow nested child tags (including nested <style>) inside <style> or text-only tags (<desc>/<title>).
		if styleDepth > 0 || inTextOnlyDepth > 0 {
			if !selfClosing {
				skipStack = append(skipStack, local)
			}
			continue
		}

		// Never emit self-closing <style/> (prevents HTML5 RAWTEXT desync)
		if local == "style" && selfClosing {
			continue
		}

		// Block SMIL <set>/<animate>/<animateColor> targeting href, xlink:href, src, action, formaction, style, or on* event attributes,
		// or supplying dangerous URIs / external CSS url(...) in to/from/by/values (ADV-A-12).
		if local == "set" || local == "animate" || local == "animatecolor" {
			dangerousSMIL := false
			for _, a := range attrs {
				al := svgLocalName(a.name)
				if al == "attributename" {
					tgt := svgLocalName(unescapeHTMLTwice(a.val))
					if tgt == "href" || tgt == "src" || tgt == "action" || tgt == "formaction" || tgt == "style" || strings.HasPrefix(tgt, "on") {
						dangerousSMIL = true
						break
					}
				}
				if (al == "to" || al == "from" || al == "by") && (isDangerousExternalOrActiveURI(a.val) || hasDangerousCSS(a.val)) {
					dangerousSMIL = true
					break
				}
				if al == "values" && (hasDangerousSMILValues(a.val) || hasDangerousCSS(a.val)) {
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

		if local == "svg" && !selfClosing {
			svgDepth++
		}
		if textOnlySVGTags[local] && !selfClosing {
			inTextOnlyDepth++
		}
		if local == "style" && !selfClosing {
			styleDepth++
		}

		// Always serialize allowed tags canonically with validated attribute names and escaped double-quoted values
		out.WriteByte('<')
		out.WriteString(tagName)
		for _, a := range attrs {
			if !reValidXMLName.MatchString(a.name) {
				continue
			}
			al := svgLocalName(a.name)
			if strings.HasPrefix(al, "on") {
				continue
			}
			if al == "src" || al == "action" || al == "formaction" {
				if isDangerousExternalOrActiveURI(a.val) {
					continue
				}
			}
			if al == "href" && isDangerousExternalOrActiveURI(a.val) {
				out.WriteByte(' ')
				out.WriteString(a.name)
				out.WriteString(`=""`)
				continue
			}
			if al == "style" && hasDangerousCSS(a.val) {
				continue
			}
			switch al {
			case "filter", "fill", "stroke", "clip-path", "mask", "marker", "marker-start", "marker-mid", "marker-end", "cursor":
				if hasDangerousCSS(a.val) {
					continue
				}
			}
			if isDangerousSVGURI(a.val) {
				continue
			}
			out.WriteByte(' ')
			out.WriteString(a.name)
			if a.hasValue {
				out.WriteString(`="`)
				out.WriteString(html.EscapeString(html.UnescapeString(a.val)))
				out.WriteByte('"')
			}
		}
		if selfClosing {
			out.WriteString(" />")
		} else {
			openTags = append(openTags, tagName)
			out.WriteByte('>')
		}
	}

	for k := len(openTags) - 1; k >= 0; k-- {
		closingLocal := svgLocalName(openTags[k])
		if closingLocal == "style" && styleDepth > 0 {
			styleDepth--
			if styleDepth == 0 && styleBuf.Len() > 0 {
				out.WriteString(sanitizeCSSChunk(styleBuf.String()))
				styleBuf.Reset()
			}
		}
		out.WriteString("</")
		out.WriteString(openTags[k])
		out.WriteByte('>')
	}

	return out.String()
}

var (
	reWidgetManifestScriptBlock = regexp.MustCompile(`(?is)<script\b([^>]*)>([\s\S]*?)</script\s*>`)
	reWidgetManifestTypeAttr    = regexp.MustCompile(`(?i)(?:^|\s)type\s*=\s*["']application/json["']`)
	reWidgetManifestIDAttr      = regexp.MustCompile(`(?i)(?:^|\s)id\s*=\s*["']([a-zA-Z0-9_-]*sva-widget-manifest)["']`)
)

// sanitizeWidgetSVGMarkup sanitizes widget SVG markup via sanitizeSVGMarkup while safely
// preserving ONLY a valid, re-serialized <script type="application/json" id="...sva-widget-manifest"> block.
func sanitizeWidgetSVGMarkup(svg string) string {
	var manifestID string
	var manifestJSON string
	for _, m := range reWidgetManifestScriptBlock.FindAllStringSubmatch(svg, -1) {
		if len(m) >= 3 && reWidgetManifestTypeAttr.MatchString(m[1]) {
			if idSub := reWidgetManifestIDAttr.FindStringSubmatch(m[1]); len(idSub) >= 2 {
				var parsed any
				if err := json.Unmarshal([]byte(strings.TrimSpace(m[2])), &parsed); err == nil {
					if cleanBytes, mErr := json.Marshal(parsed); mErr == nil {
						s := strings.ReplaceAll(string(cleanBytes), "\u2028", `\u2028`)
						s = strings.ReplaceAll(s, "\u2029", `\u2029`)
						manifestID = idSub[1]
						manifestJSON = s
						break
					}
				}
			}
		}
	}
	cleaned := sanitizeSVGMarkup(svg)
	if manifestID != "" && manifestJSON != "" {
		tag := "\n  <script type=\"application/json\" id=\"" + manifestID + "\">" + manifestJSON + "</script>\n"
		if idx := strings.LastIndex(cleaned, "</svg>"); idx >= 0 {
			cleaned = cleaned[:idx] + tag + cleaned[idx:]
		}
	}
	return cleaned
}
