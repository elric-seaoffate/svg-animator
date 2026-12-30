package scene

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"regexp"
	"sort"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

// SVGCompileOptions controls authoritative pure-Go SVG output from Scene.CompileSVG.
type SVGCompileOptions struct {
	WidgetIsolated bool   `json:"widgetIsolated,omitempty"`
	InstancePrefix string `json:"instancePrefix,omitempty"`
	DTSafeMode     bool   `json:"dtSafeMode,omitempty"` // Emit strictly Digital Twin 0.5.0-rc1 compliant SVG
	IncludeBgRect  bool   `json:"includeBgRect,omitempty"`
}

var (
	reSlugID             = regexp.MustCompile(`[^a-zA-Z0-9._:-]+`)
	reInlineURLF         = regexp.MustCompile(`url\(\s*["']?#([^)"'\s]+)["']?\s*\)`)
	reSafeCompileColor   = regexp.MustCompile(`(?i)^(?:#(?:[0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})|(?:rgba?|hsla?)\([0-9.,%\s/+-]+\)|url\(#?[a-zA-Z0-9_.:-]+\)|[a-zA-Z]{2,32})$`)
	reSafeRasterDataHref = regexp.MustCompile(`(?i)^data:image/(?:png|jpeg|jpg|webp|gif|avif);base64,[A-Za-z0-9+/=\s]+$`)
)

func sanitizeCompileColor(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "url(") && !strings.HasPrefix(lower, "url(#") {
		return fallback
	}
	if !reSafeCompileColor.MatchString(s) {
		return fallback
	}
	return s
}

func isSafeCompiledImageHref(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] <= 0x20 || s[i] == 0x7f {
			continue
		}
		b.WriteByte(s[i])
	}
	norm := strings.ToLower(b.String())
	normSlash := strings.ReplaceAll(norm, "\\", "/")
	if strings.HasPrefix(normSlash, "javascript:") || strings.HasPrefix(normSlash, "vbscript:") ||
		strings.HasPrefix(normSlash, "file:") || strings.HasPrefix(normSlash, "http:") ||
		strings.HasPrefix(normSlash, "https:") || strings.HasPrefix(normSlash, "//") {
		return false
	}
	if strings.HasPrefix(norm, "data:") {
		return reSafeRasterDataHref.MatchString(s)
	}
	return true
}

func sanitizeDOMID(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	s = reSlugID.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = fallback
	}
	if s[0] >= '0' && s[0] <= '9' {
		s = "id-" + s
	}
	if len(s) > 96 {
		s = s[:96]
	}
	return s
}

func fmtSVGNum(v float64) string {
	rounded := math.Round(v*100) / 100
	if math.Abs(rounded-math.Trunc(rounded)) < 1e-6 {
		return fmt.Sprintf("%.0f", rounded)
	}
	return fmt.Sprintf("%.2f", rounded)
}

// SanitizeInlineSVGFragment parses a workspace SVG file via strict XML tokenization,
// rejects XXE/DOCTYPE/<script>/<foreignObject>/SMIL/on*/external URLs, extracts its
// inner vector elements and viewBox, and prefixes internal IDs to avoid collisions.
func SanitizeInlineSVGFragment(rawSVG []byte, idPrefix string) (innerMarkup string, viewBox string, err error) {
	if err := ValidateDTSafeSceneSVG(rawSVG); err != nil {
		return "", "", fmt.Errorf("unsafe SVG asset: %w", err)
	}
	dec := xml.NewDecoder(bytes.NewReader(rawSVG))
	dec.Strict = true
	var out strings.Builder
	depth := 0
	viewBox = "0 0 64 64"

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			local := strings.ToLower(t.Name.Local)
			if depth == 0 && local == "svg" {
				for _, a := range t.Attr {
					if strings.EqualFold(a.Name.Local, "viewBox") && strings.TrimSpace(a.Value) != "" {
						viewBox = strings.TrimSpace(a.Value)
					}
				}
				depth++
				continue
			}
			depth++
			out.WriteString("<" + t.Name.Local)
			for _, a := range t.Attr {
				if a.Name.Space != "" && a.Name.Space != "http://www.w3.org/2000/svg" {
					continue
				}
				val := a.Value
				if strings.EqualFold(a.Name.Local, "id") && idPrefix != "" {
					val = idPrefix + "-" + sanitizeDOMID(val, "el")
				} else if strings.EqualFold(a.Name.Local, "href") && strings.HasPrefix(val, "#") && idPrefix != "" {
					val = "#" + idPrefix + "-" + sanitizeDOMID(strings.TrimPrefix(val, "#"), "el")
				} else if idPrefix != "" && strings.Contains(val, "url(") {
					val = reInlineURLF.ReplaceAllStringFunc(val, func(m string) string {
						sub := reInlineURLF.FindStringSubmatch(m)
						if len(sub) < 2 {
							return m
						}
						return "url(#" + idPrefix + "-" + sanitizeDOMID(sub[1], "el") + ")"
					})
				}
				out.WriteString(fmt.Sprintf(` %s="%s"`, a.Name.Local, html.EscapeString(val)))
			}
			out.WriteString(">")
		case xml.EndElement:
			depth--
			if depth == 0 {
				continue
			}
			out.WriteString("</" + t.Name.Local + ">")
		case xml.CharData:
			if depth > 1 {
				out.WriteString(html.EscapeString(string(t)))
			}
		}
	}
	return out.String(), viewBox, nil
}

// ComposeNodesBoolean computes a deterministic 2D Boolean compound primitive node
// ("union", "difference", "intersection", "exclusion") from two existing scene Nodes.
func (s *Scene) ComposeNodesBoolean(op string, nodeAID, nodeBID StringID, resultName string) (Node, error) {
	na := s.GetNode(nodeAID)
	if na == nil {
		return Node{}, fmt.Errorf("source node A %q not found", nodeAID)
	}
	nb := s.GetNode(nodeBID)
	if nb == nil {
		return Node{}, fmt.Errorf("source node B %q not found", nodeBID)
	}

	cw, ch := s.Canvas().Width, s.Canvas().Height
	if cw <= 0 {
		cw = 1280
	}
	if ch <= 0 {
		ch = 720
	}

	polyA, err := sampleNodeWorldPoly(*na, cw, ch)
	if err != nil {
		return Node{}, fmt.Errorf("sampling node A: %w", err)
	}
	polyB, err := sampleNodeWorldPoly(*nb, cw, ch)
	if err != nil {
		return Node{}, fmt.Errorf("sampling node B: %w", err)
	}

	loops, _, err := geometry.ComposePolygons(op, polyA, polyB)
	if err != nil {
		return Node{}, err
	}
	if len(loops) == 0 {
		return Node{}, fmt.Errorf("boolean %q produced empty geometry", op)
	}

	// Compute combined bounding box & center in canvas pixels, then translate loops to local (0, 0)
	minX, maxX := loops[0][0].X, loops[0][0].X
	minY, maxY := loops[0][0].Y, loops[0][0].Y
	for _, loop := range loops {
		for _, p := range loop {
			if p.X < minX {
				minX = p.X
			}
			if p.X > maxX {
				maxX = p.X
			}
			if p.Y < minY {
				minY = p.Y
			}
			if p.Y > maxY {
				maxY = p.Y
			}
		}
	}
	cx := (minX + maxX) * 0.5
	cy := (minY + maxY) * 0.5
	w := math.Max(8, maxX-minX)
	h := math.Max(8, maxY-minY)

	localLoops := make([][]geometry.Point, len(loops))
	for i, loop := range loops {
		localLoops[i] = make([]geometry.Point, len(loop))
		for j, p := range loop {
			localLoops[i][j] = geometry.Point{X: p.X - cx, Y: p.Y - cy}
		}
	}
	localD := geometry.PolygonsToSVGPathD(localLoops)
	fillRule := "nonzero"
	if strings.EqualFold(op, "difference") || strings.EqualFold(op, "exclusion") {
		fillRule = "evenodd"
	}

	name := strings.TrimSpace(resultName)
	if name == "" {
		name = fmt.Sprintf("%s-%s-%s", strings.ToLower(op), na.ID, nb.ID)
	}
	created := s.CreateNode(Node{
		Name:        name,
		Shape:       "path",
		X:           (cx / cw) * 100.0,
		Y:           (cy / ch) * 100.0,
		Width:       w,
		Height:      h,
		Fill:        na.Fill,
		FillColor:   na.FillColor,
		FillOpacity: na.FillOpacity,
		Stroke:      na.Stroke,
		StrokeColor: na.StrokeColor,
		StrokeWidth: na.StrokeWidth,
		TextColor:   na.TextColor,
		Opacity:     na.Opacity,
		Primitive: &geometry.PrimitiveSpec{
			Kind:     "path",
			PathD:    localD,
			FillRule: fillRule,
			BooleanSource: &geometry.BooleanSourceSpec{
				Op:      strings.ToLower(strings.TrimSpace(op)),
				NodeAID: string(nodeAID),
				NodeBID: string(nodeBID),
			},
		},
	}, nil, false)
	s.RecordHistory()
	return created, nil
}

func sampleNodeWorldPoly(n Node, cw, ch float64) ([]geometry.Point, error) {
	var spec geometry.PrimitiveSpec
	if n.Primitive != nil {
		spec = *n.Primitive
	} else {
		switch geometry.NormalizeShapeID(n.Shape) {
		case "circle":
			spec = geometry.PrimitiveSpec{Kind: "circle"}
		case "hexagon":
			spec = geometry.PrimitiveSpec{Kind: "regular-polygon", Sides: 6}
		case "diamond":
			spec = geometry.PrimitiveSpec{Kind: "regular-polygon", Sides: 4, RotationOffsetDeg: -90}
		default:
			spec = geometry.PrimitiveSpec{Kind: "rect"}
		}
	}
	localPts, err := geometry.SamplePrimitivePolygon(spec, n.Width, n.Height)
	if err != nil {
		return nil, err
	}
	sx := n.ScaleX
	if sx <= 0 {
		sx = 1.0
	}
	sy := n.ScaleY
	if sy <= 0 {
		sy = 1.0
	}
	rad := n.Rotation * math.Pi / 180.0
	cosR, sinR := math.Cos(rad), math.Sin(rad)
	cx := (n.X / 100.0) * cw
	cy := (n.Y / 100.0) * ch
	world := make([]geometry.Point, len(localPts))
	for i, p := range localPts {
		px, py := p.X*sx, p.Y*sy
		rx := px*cosR - py*sinR
		ry := px*sinR + py*cosR
		world[i] = geometry.Point{X: cx + rx, Y: cy + ry}
	}
	return world, nil
}

// CompileSVG compiles the authoritative Go Scene into standalone, deterministic SVG markup.
// When opts.DTSafeMode is true, the emitted SVG strictly satisfies Digital Twin 0.5.0-rc1's
// dt-presenter/internal/web/svg_validate.go safe-SVG and safe-CSS rules (no <script>, no SMIL,
// no CSS url(), pure CSS @keyframes + prefers-reduced-motion, unique semantic IDs).
func (s *Scene) CompileSVG(opts SVGCompileOptions) (string, error) {
	snap := s.GetSnapshot()
	cw := snap.Canvas.Width
	ch := snap.Canvas.Height
	if cw < MinCanvasDimension {
		cw = 1280
	}
	if ch < MinCanvasDimension {
		ch = 720
	}

	prefix := ""
	if strings.TrimSpace(opts.InstancePrefix) != "" {
		prefix = sanitizeDOMID(opts.InstancePrefix, "inst") + "__"
	}

	usedIDs := make(map[string]bool)
	allocID := func(candidate string) string {
		base := prefix + sanitizeDOMID(candidate, "el")
		if !usedIDs[base] {
			usedIDs[base] = true
			return base
		}
		for n := 2; ; n++ {
			alt := fmt.Sprintf("%s-%d", base, n)
			if !usedIDs[alt] {
				usedIDs[alt] = true
				return alt
			}
		}
	}

	var defsBuf strings.Builder
	var styleBuf strings.Builder
	var bodyBuf strings.Builder

	// Base declarative CSS animations + Digital Twin reduced-motion compliance
	styleBuf.WriteString(`
@keyframes sva-pulse-border { 0%,100% { opacity: 1; } 50% { opacity: 0.58; } }
@keyframes sva-float { 0%,100% { transform: translateY(0px); } 50% { transform: translateY(-5px); } }
@keyframes sva-breathe { 0%,100% { transform: scale(1); } 50% { transform: scale(1.04); } }
@keyframes sva-fade { 0%,100% { opacity: 1; } 50% { opacity: 0.35; } }
@keyframes sva-fade-in { 0% { opacity: 0; } 100% { opacity: 1; } }
@keyframes sva-scale-in { 0% { opacity: 0; transform: scale(0.82); } 100% { opacity: 1; transform: scale(1); } }
@keyframes sva-slide-up { 0% { opacity: 0; transform: translateY(16px); } 100% { opacity: 1; transform: translateY(0px); } }
@keyframes sva-flow-dash { from { stroke-dashoffset: 120; } to { stroke-dashoffset: 0; } }
@keyframes sva-tracer-cw { from { stroke-dashoffset: 1000; } to { stroke-dashoffset: 0; } }
@keyframes sva-tracer-ccw { from { stroke-dashoffset: 0; } to { stroke-dashoffset: 1000; } }
@keyframes sva-flash { 0%,100% { opacity: 0.2; } 50% { opacity: 1; } }
@keyframes sva-radar-ping { 0% { transform: scale(0.25); opacity: 0.9; } 100% { transform: scale(1.0); opacity: 0; } }
.sva-anim-pulse-border, .sva-anim-pulse { animation: sva-pulse-border 2.2s ease-in-out infinite; }
.sva-anim-float { animation: sva-float 2.8s ease-in-out infinite; }
.sva-anim-breathe { transform-box: fill-box; transform-origin: center; animation: sva-breathe 2.6s ease-in-out infinite; }
.sva-anim-glow { animation: sva-pulse-border 2.0s ease-in-out infinite; }
.sva-anim-fade { animation: sva-fade 3.0s ease-in-out infinite; }
.sva-anim-fade-in { animation: sva-fade-in 0.8s ease-out 1 both; }
.sva-anim-scale-in { transform-box: fill-box; transform-origin: center; animation: sva-scale-in 0.8s ease-out 1 both; }
.sva-anim-slide-up { animation: sva-slide-up 0.8s ease-out 1 both; }
@media (prefers-reduced-motion: reduce) { * { animation: none; transition: none; } }
html[data-reduced-motion="true"] * { animation: none; transition: none; }
`)

	// Index objects by (type, id)
	nodeMap := make(map[StringID]Node, len(snap.Nodes))
	for _, n := range snap.Nodes {
		nodeMap[n.ID] = n
	}
	flowMap := make(map[StringID]Flow, len(snap.Flows))
	for _, f := range snap.Flows {
		flowMap[f.ID] = f
	}
	glowMap := make(map[StringID]Glow, len(snap.Glows))
	for _, g := range snap.Glows {
		glowMap[g.ID] = g
	}
	rippleMap := make(map[StringID]Ripple, len(snap.Ripples))
	for _, r := range snap.Ripples {
		rippleMap[r.ID] = r
	}
	imageMap := make(map[StringID]Image, len(snap.Images))
	for _, im := range snap.Images {
		imageMap[im.ID] = im
	}
	liteMap := make(map[StringID]LiteEffect, len(snap.LiteEffects))
	for _, le := range snap.LiteEffects {
		liteMap[le.ID] = le
	}

	buildNodeTransform := func(n Node) string {
		cx, cy := (n.X/100.0)*cw, (n.Y/100.0)*ch
		tf := fmt.Sprintf("translate(%s,%s)", fmtSVGNum(cx), fmtSVGNum(cy))
		if n.Rotation != 0 {
			tf += fmt.Sprintf(" rotate(%s)", fmtSVGNum(n.Rotation))
		}
		sx, sy := n.ScaleX, n.ScaleY
		if (sx != 0 && sx != 1) || (sy != 0 && sy != 1) {
			if sx == 0 {
				sx = 1
			}
			if sy == 0 {
				sy = 1
			}
			tf += fmt.Sprintf(" scale(%s,%s)", fmtSVGNum(sx), fmtSVGNum(sy))
		}
		return tf
	}

	// Build clipPath and mask defs for any nodes referenced by ClipTargetID / MaskTargetID (Stage 23)
	clipDefMap := make(map[string]string)
	maskDefMap := make(map[string]string)
	for _, n := range snap.Nodes {
		if strings.TrimSpace(n.ClipTargetID) != "" {
			if _, already := clipDefMap[n.ClipTargetID]; !already {
				if targetNode, ok := nodeMap[StringID(n.ClipTargetID)]; ok {
					cid := allocID("clip-" + string(targetNode.ID))
					clipDefMap[n.ClipTargetID] = cid
					defsBuf.WriteString(fmt.Sprintf(`<clipPath id="%s"><g transform="%s">%s</g></clipPath>`,
						cid, buildNodeTransform(targetNode), renderNodeShapeElements(targetNode, "", "", 0)))
				}
			}
		}
		if strings.TrimSpace(n.MaskTargetID) != "" {
			mode := strings.ToLower(strings.TrimSpace(n.MaskMode))
			if mode == "" {
				mode = "luminance"
			}
			mKey := n.MaskTargetID + "|" + mode
			if _, already := maskDefMap[mKey]; !already {
				if targetNode, ok := nodeMap[StringID(n.MaskTargetID)]; ok {
					mid := allocID("mask-" + string(targetNode.ID))
					maskDefMap[mKey] = mid
					tf := buildNodeTransform(targetNode)
					maskTypeAttr := ""
					if mode == "alpha" {
						maskTypeAttr = ` mask-type="alpha"`
					}
					if mode == "invert" {
						defsBuf.WriteString(fmt.Sprintf(`<mask id="%s"%s><rect x="0" y="0" width="%s" height="%s" fill="#ffffff"/><g transform="%s">%s</g></mask>`,
							mid, maskTypeAttr, fmtSVGNum(cw), fmtSVGNum(ch), tf, renderNodeShapeElements(targetNode, "#000000", "#000000", 0)))
					} else {
						defsBuf.WriteString(fmt.Sprintf(`<mask id="%s"%s><g transform="%s">%s</g></mask>`,
							mid, maskTypeAttr, tf, renderNodeShapeElements(targetNode, "#ffffff", "#ffffff", 0)))
					}
				}
			}
		}
	}

	// Background rect (respects transparent canvas settings cleanly)
	bgTransparent := snap.Canvas.Transparent || snap.Canvas.BgTransparent
	if !bgTransparent && opts.IncludeBgRect {
		bgColor := sanitizeCompileColor(snap.Canvas.BgColor, "#0f172a")
		bodyBuf.WriteString(fmt.Sprintf(`  <rect id="%s" x="0" y="0" width="%s" height="%s" fill="%s"/>`+"\n",
			allocID("canvas-bg"), fmtSVGNum(cw), fmtSVGNum(ch), html.EscapeString(bgColor)))
	}

	// Map each member to its top-level group so grouped objects render inside semantic <g> wrappers
	memberGroup := make(map[string]StringID)
	groupMap := make(map[StringID]Group, len(snap.Groups))
	for _, g := range snap.Groups {
		groupMap[g.ID] = g
		for _, m := range g.Members {
			memberGroup[string(m.Type)+":"+string(m.ID)] = g.ID
		}
	}

	renderItem := func(typ SelectionType, id StringID, indent string) string {
		switch typ {
		case SelectionNode:
			n, ok := nodeMap[id]
			if !ok || !n.IsVisible() {
				return ""
			}
			return renderCompiledNode(n, cw, ch, allocID, clipDefMap, maskDefMap, &styleBuf, indent)
		case SelectionFlow:
			f, ok := flowMap[id]
			if !ok || !f.IsVisible() {
				return ""
			}
			return renderCompiledFlow(f, nodeMap, cw, ch, allocID, &styleBuf, indent)
		case SelectionGlow:
			g, ok := glowMap[id]
			if !ok || !g.IsVisible() {
				return ""
			}
			return renderCompiledGlow(g, cw, ch, allocID, &defsBuf, &styleBuf, indent)
		case SelectionRipple:
			r, ok := rippleMap[id]
			if !ok || !r.IsVisible() {
				return ""
			}
			return renderCompiledRipple(r, cw, ch, allocID, &styleBuf, indent)
		case SelectionImage:
			im, ok := imageMap[id]
			if !ok || !im.IsVisible() {
				return ""
			}
			return renderCompiledImage(im, cw, ch, allocID, opts.DTSafeMode, indent)
		case SelectionLite:
			le, ok := liteMap[id]
			if !ok || !le.IsVisible() {
				return ""
			}
			return renderCompiledLite(le, cw, ch, allocID, &styleBuf, indent)
		}
		return ""
	}

	// Render in unified layer order (grouping members under their Group <g> on first encounter)
	renderedGroups := make(map[StringID]bool)
	renderedItems := make(map[string]bool)

	var entries []LayerEntry
	if len(snap.Layers) > 0 {
		entries = snap.Layers
	} else {
		for _, n := range snap.Nodes {
			entries = append(entries, LayerEntry{Type: SelectionNode, ID: n.ID})
		}
		for _, im := range snap.Images {
			entries = append(entries, LayerEntry{Type: SelectionImage, ID: im.ID})
		}
		for _, f := range snap.Flows {
			entries = append(entries, LayerEntry{Type: SelectionFlow, ID: f.ID})
		}
		for _, g := range snap.Glows {
			entries = append(entries, LayerEntry{Type: SelectionGlow, ID: g.ID})
		}
		for _, r := range snap.Ripples {
			entries = append(entries, LayerEntry{Type: SelectionRipple, ID: r.ID})
		}
		for _, le := range snap.LiteEffects {
			entries = append(entries, LayerEntry{Type: SelectionLite, ID: le.ID})
		}
	}

	memberPaintRank := func(t SelectionType) int {
		switch t {
		case SelectionGlow:
			return 0
		case SelectionNode:
			return 1
		case SelectionImage:
			return 2
		case SelectionFlow:
			return 3
		case SelectionRipple:
			return 4
		case SelectionLite:
			return 5
		default:
			return 6
		}
	}

	var renderGroup func(gid StringID, indent string)
	renderGroup = func(gid StringID, indent string) {
		if renderedGroups[gid] {
			return
		}
		renderedGroups[gid] = true
		grp, ok := groupMap[gid]
		if !ok || !grp.IsVisible() {
			return
		}
		domGrpID := allocID(defaultNonEmpty(grp.Name, string(grp.ID)) + "-group")
		semObj := sanitizeDOMID(defaultNonEmpty(grp.Name, string(grp.ID)), string(grp.ID))
		bodyBuf.WriteString(fmt.Sprintf(`%s<g id="%s" class="scene-group" data-group-id="%s" data-semantic-target="%s" data-semantic-name="%s" data-semantic-object="%s"`,
			indent, domGrpID, html.EscapeString(string(grp.ID)), html.EscapeString(string(grp.ID)), html.EscapeString(grp.Name), semObj))
		if grp.ComponentID != "" {
			bodyBuf.WriteString(fmt.Sprintf(` data-component-id="%s" data-component-version="%s"`, html.EscapeString(grp.ComponentID), html.EscapeString(grp.ComponentVersion)))
		}
		if grp.ParentGroupID != "" {
			bodyBuf.WriteString(fmt.Sprintf(` data-parent-group-id="%s"`, html.EscapeString(string(grp.ParentGroupID))))
		}
		if grp.ActiveAnimationState != "" {
			bodyBuf.WriteString(fmt.Sprintf(` data-animation-state="%s"`, html.EscapeString(grp.ActiveAnimationState)))
		}
		bodyBuf.WriteString(">\n")
		orderedMembers := make([]GroupMember, len(grp.Members))
		copy(orderedMembers, grp.Members)
		sort.SliceStable(orderedMembers, func(i, j int) bool {
			return memberPaintRank(orderedMembers[i].Type) < memberPaintRank(orderedMembers[j].Type)
		})
		for _, m := range orderedMembers {
			mk := string(m.Type) + ":" + string(m.ID)
			if renderedItems[mk] {
				continue
			}
			renderedItems[mk] = true
			bodyBuf.WriteString(renderItem(m.Type, m.ID, indent+"  "))
		}
		for _, childGID := range grp.ChildGroupIDs {
			renderGroup(childGID, indent+"  ")
		}
		bodyBuf.WriteString(indent + "</g>\n")
	}

	for _, ent := range entries {
		if ent.Visible != nil && !*ent.Visible {
			continue
		}
		key := string(ent.Type) + ":" + string(ent.ID)
		if renderedItems[key] {
			continue
		}
		if gid, grouped := memberGroup[key]; grouped {
			// Walk up to outermost root parent group so nested child groups render inside their parent <g>
			rootGID := gid
			for depth := 0; depth <= MaxComponentNestingDepth; depth++ {
				if g, ok := groupMap[rootGID]; ok && g.ParentGroupID != "" {
					if _, pExists := groupMap[g.ParentGroupID]; pExists {
						rootGID = g.ParentGroupID
						continue
					}
				}
				break
			}
			renderGroup(rootGID, "  ")
			continue
		}
		renderedItems[key] = true
		bodyBuf.WriteString(renderItem(ent.Type, ent.ID, "  "))
	}

	var svg strings.Builder
	rootID := allocID("sva-scene-root")
	svg.WriteString(fmt.Sprintf(`<svg id="%s" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s">`,
		rootID, fmtSVGNum(cw), fmtSVGNum(ch), fmtSVGNum(cw), fmtSVGNum(ch)))
	svg.WriteString("\n  <defs>\n")
	if defsBuf.Len() > 0 {
		svg.WriteString("    " + defsBuf.String() + "\n")
	}
	svg.WriteString("    <style>" + styleBuf.String() + "</style>\n  </defs>\n")
	svg.WriteString(bodyBuf.String())
	svg.WriteString("</svg>\n")

	out := svg.String()
	if opts.WidgetIsolated {
		instID := strings.TrimSpace(opts.InstancePrefix)
		if instID == "" {
			instID = "sva-widget"
		}
		isolated, _, isoErr := IsolateSVGWidget(out, WidgetIsolationOptions{
			InstanceID: instID,
			ScopeCSS:   true,
		})
		if isoErr != nil {
			return "", fmt.Errorf("isolating compiled widget SVG: %w", isoErr)
		}
		out = isolated
	}
	if opts.DTSafeMode {
		if err := ValidateDTSafeSceneSVG([]byte(out)); err != nil {
			return "", fmt.Errorf("compiled DT-safe SVG failed validation: %w", err)
		}
	}
	return out, nil
}

func renderNodeShapeElements(n Node, fill, stroke string, strokeW float64) string {
	var desc geometry.ShapeGeometryDescription
	if n.Primitive != nil {
		d, err := geometry.DescribePrimitive(*n.Primitive, n.Width, n.Height, n.Text, n.Subtext, n.FontSize)
		if err == nil {
			desc = d
		}
	}
	if len(desc.Elements) == 0 {
		desc = geometry.DescribeShape(n.Shape, n.Width, n.Height, n.Text, n.Subtext, n.FontSize)
	}
	var b strings.Builder
	for _, el := range desc.Elements {
		b.WriteString("<" + el.Type)
		keys := make([]string, 0, len(el.Attributes))
		for k := range el.Attributes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		hasFill := false
		for _, k := range keys {
			if k == "fill" {
				hasFill = true
			}
			b.WriteString(fmt.Sprintf(` %s="%s"`, k, html.EscapeString(el.Attributes[k])))
		}
		if !hasFill && fill != "" {
			b.WriteString(fmt.Sprintf(` fill="%s"`, html.EscapeString(fill)))
			if n.FillOpacity > 0 && n.FillOpacity < 1 {
				b.WriteString(fmt.Sprintf(` fill-opacity="%s"`, fmtSVGNum(n.FillOpacity)))
			}
		}
		if stroke != "" && strokeW > 0 {
			b.WriteString(fmt.Sprintf(` stroke="%s" stroke-width="%s"`, html.EscapeString(stroke), fmtSVGNum(strokeW)))
		}
		b.WriteString("/>")
	}
	return b.String()
}

func renderCompiledNode(n Node, cw, ch float64, allocID func(string) string, clipDefs, maskDefs map[string]string, styleBuf *strings.Builder, indent string) string {
	cx := (n.X / 100.0) * cw
	cy := (n.Y / 100.0) * ch
	fill := sanitizeCompileColor(defaultNonEmpty(n.Fill, n.FillColor), "#1e293b")
	stroke := sanitizeCompileColor(defaultNonEmpty(n.Stroke, n.StrokeColor), "#38bdf8")
	strokeW := n.StrokeWidth
	if strokeW <= 0 {
		strokeW = 2
	}
	txtColor := sanitizeCompileColor(n.TextColor, "#f8fafc")
	fontSize := n.FontSize
	if fontSize <= 0 {
		fontSize = 15
	}
	opacity := n.Opacity
	if opacity <= 0 {
		opacity = 1.0
	}

	transform := fmt.Sprintf("translate(%s,%s)", fmtSVGNum(cx), fmtSVGNum(cy))
	if n.Rotation != 0 {
		transform += fmt.Sprintf(" rotate(%s)", fmtSVGNum(n.Rotation))
	}
	sx := n.ScaleX
	sy := n.ScaleY
	if (sx > 0 && math.Abs(sx-1) > 1e-4) || (sy > 0 && math.Abs(sy-1) > 1e-4) {
		if sx <= 0 {
			sx = 1
		}
		if sy <= 0 {
			sy = 1
		}
		transform += fmt.Sprintf(" scale(%s,%s)", fmtSVGNum(sx), fmtSVGNum(sy))
	}

	semName := defaultNonEmpty(n.Name, "node-"+string(n.ID))
	domID := allocID(semName)
	animClass := ""
	animName := strings.ToLower(strings.TrimSpace(defaultNonEmpty(n.Animation, n.Anim)))
	if animName != "" && animName != "none" && n.IsPlaying() {
		baseCls := "sva-anim-" + sanitizeDOMID(animName, "pulse-border")
		if n.AnimDur > 0 || n.AnimDelay > 0 {
			customCls := "sva-nd-" + sanitizeDOMID(string(n.ID), "1")
			var rules []string
			if n.AnimDur > 0 {
				rules = append(rules, fmt.Sprintf("animation-duration: %ss;", fmtSVGNum(n.AnimDur)))
			}
			if n.AnimDelay > 0 {
				rules = append(rules, fmt.Sprintf("animation-delay: %ss;", fmtSVGNum(n.AnimDelay)))
			}
			styleBuf.WriteString(fmt.Sprintf(".%s { %s }\n", customCls, strings.Join(rules, " ")))
			animClass = fmt.Sprintf(` class="%s %s"`, baseCls, customCls)
		} else {
			animClass = fmt.Sprintf(` class="%s"`, baseCls)
		}
	}
	clipAttr := ""
	if cid, ok := clipDefs[n.ClipTargetID]; ok {
		clipAttr = fmt.Sprintf(` clip-path="url(#%s)"`, cid)
	}
	maskAttr := ""
	if strings.TrimSpace(n.MaskTargetID) != "" {
		mode := strings.ToLower(strings.TrimSpace(n.MaskMode))
		if mode == "" {
			mode = "luminance"
		}
		if mid, ok := maskDefs[n.MaskTargetID+"|"+mode]; ok {
			maskAttr = fmt.Sprintf(` mask="url(#%s)"`, mid)
		}
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf(`%s<g id="%s" transform="%s" opacity="%s" data-semantic-target="node-%s" data-semantic-name="%s"%s%s>`,
		indent, domID, transform, fmtSVGNum(opacity), html.EscapeString(string(n.ID)), html.EscapeString(n.Name), clipAttr, maskAttr))
	if animClass != "" {
		b.WriteString(fmt.Sprintf(`<g%s>`, animClass))
	}
	b.WriteString(renderNodeShapeElements(n, fill, stroke, strokeW))

	// Render text label if non-empty (skip auto-generated "Node N" placeholder on parametric primitives)
	lbl := defaultNonEmpty(n.Text, n.Label)
	if n.Primitive != nil && strings.HasPrefix(strings.TrimSpace(lbl), "Node ") {
		lbl = ""
	}
	if strings.TrimSpace(lbl) != "" {
		tp := geometry.ComputeTextPlacement(lbl, n.Subtext, n.Shape, n.Width, n.Height, fontSize)
		for i, line := range tp.Lines {
			b.WriteString(fmt.Sprintf(`<text id="%s" x="0" y="%s" text-anchor="%s" fill="%s" font-family="Segoe UI, Inter, sans-serif" font-size="%s" font-weight="600">%s</text>`,
				allocID(semName+"-label"), fmtSVGNum(tp.LineYs[i]), tp.Anchor, html.EscapeString(txtColor), fmtSVGNum(tp.FontSize), html.EscapeString(line)))
		}
		if tp.HasSubtext {
			b.WriteString(fmt.Sprintf(`<text id="%s" x="0" y="%s" text-anchor="%s" fill="%s" opacity="0.8" font-family="Segoe UI, Inter, sans-serif" font-size="%s">%s</text>`,
				allocID(semName+"-subtext"), fmtSVGNum(tp.SubY), tp.Anchor, html.EscapeString(txtColor), fmtSVGNum(tp.SubSize), html.EscapeString(tp.Subtext)))
		}
	}
	if animClass != "" {
		b.WriteString("</g>")
	}
	b.WriteString("</g>\n")
	return b.String()
}

func renderCompiledFlow(f Flow, nodes map[StringID]Node, cw, ch float64, allocID func(string) string, styleBuf *strings.Builder, indent string) string {
	pts := make([]geometry.Point, 0, len(f.Nodes)+2)
	if f.FromNodeID != "" {
		if n, ok := nodes[f.FromNodeID]; ok {
			pts = append(pts, geometry.Point{X: n.X, Y: n.Y})
		}
	}
	for _, p := range f.Nodes {
		pts = append(pts, p)
	}
	if f.ToNodeID != "" {
		if n, ok := nodes[f.ToNodeID]; ok {
			pts = append(pts, geometry.Point{X: n.X, Y: n.Y})
		}
	}
	if len(pts) < 2 {
		pts = []geometry.Point{{X: 15, Y: 50}, {X: 85, Y: 50}}
	}
	var d strings.Builder
	for i, p := range pts {
		px, py := (p.X/100.0)*cw, (p.Y/100.0)*ch
		if i == 0 {
			d.WriteString(fmt.Sprintf("M %s %s", fmtSVGNum(px), fmtSVGNum(py)))
		} else {
			d.WriteString(fmt.Sprintf(" L %s %s", fmtSVGNum(px), fmtSVGNum(py)))
		}
	}
	color := sanitizeCompileColor(f.Color, "#38bdf8")
	lw := f.LineWidth
	if lw <= 0 {
		lw = 3
	}
	speed := f.Speed
	if speed <= 0 {
		speed = 2.0
	}
	domID := allocID(defaultNonEmpty(f.Name, "flow-"+string(f.ID)))
	animAttr := ""
	if f.IsPlaying() {
		cls := "sva-flow-" + sanitizeDOMID(string(f.ID), "1")
		styleBuf.WriteString(fmt.Sprintf(".%s { animation: sva-flow-dash %ss linear infinite; }\n", cls, fmtSVGNum(speed)))
		animAttr = fmt.Sprintf(` class="%s"`, cls)
	}
	return fmt.Sprintf(`%s<path id="%s"%s d="%s" fill="none" stroke="%s" stroke-width="%s" stroke-dasharray="18 12" stroke-linecap="round" opacity="%s" data-semantic-target="flow-%s" data-semantic-name="%s"/>`+"\n",
		indent, domID, animAttr, html.EscapeString(d.String()), html.EscapeString(color), fmtSVGNum(lw), fmtSVGNum(defaultPos(f.Opacity, 1.0)), html.EscapeString(string(f.ID)), html.EscapeString(f.Name))
}

func renderCompiledGlow(g Glow, cw, ch float64, allocID func(string) string, defsBuf, styleBuf *strings.Builder, indent string) string {
	cx, cy := (g.X/100.0)*cw, (g.Y/100.0)*ch
	r := defaultPos(g.Size, 48)
	color := sanitizeCompileColor(g.Color, "#38bdf8")
	gradID := allocID("glow-grad-" + string(g.ID))
	defsBuf.WriteString(fmt.Sprintf(`<radialGradient id="%s"><stop offset="0%%" stop-color="%s" stop-opacity="0.75"/><stop offset="100%%" stop-color="%s" stop-opacity="0"/></radialGradient>`,
		gradID, html.EscapeString(color), html.EscapeString(color)))
	domID := allocID(defaultNonEmpty(g.Name, "glow-"+string(g.ID)))
	cls := ""
	if g.IsPlaying() && !strings.EqualFold(g.Playback, "static") {
		c := "sva-glow-" + sanitizeDOMID(string(g.ID), "1")
		iter := "infinite"
		if strings.EqualFold(g.Playback, "once") {
			iter = "1 forwards"
		} else if strings.EqualFold(g.Playback, "pingpong") {
			iter = "infinite alternate"
		}
		styleBuf.WriteString(fmt.Sprintf(".%s { transform-box: fill-box; transform-origin: center; animation: sva-breathe %ss ease-in-out %s; }\n", c, fmtSVGNum(defaultPos(g.Duration, 2.2)), iter))
		cls = fmt.Sprintf(` class="%s"`, c)
	}
	return fmt.Sprintf(`%s<circle id="%s"%s cx="%s" cy="%s" r="%s" fill="url(#%s)" opacity="%s" data-semantic-target="glow-%s" data-semantic-name="%s"/>`+"\n",
		indent, domID, cls, fmtSVGNum(cx), fmtSVGNum(cy), fmtSVGNum(r), gradID, fmtSVGNum(defaultPos(g.Opacity, 0.85)), html.EscapeString(string(g.ID)), html.EscapeString(g.Name))
}

func renderCompiledRipple(r Ripple, cw, ch float64, allocID func(string) string, styleBuf *strings.Builder, indent string) string {
	cx, cy := (r.X/100.0)*cw, (r.Y/100.0)*ch
	rad := defaultPos(r.OuterR, 64)
	domID := allocID(defaultNonEmpty(r.Name, "ripple-"+string(r.ID)))
	cls := ""
	if r.IsPlaying() {
		c := "sva-ripple-" + sanitizeDOMID(string(r.ID), "1")
		styleBuf.WriteString(fmt.Sprintf(".%s { transform-box: fill-box; transform-origin: center; animation: sva-radar-ping %ss ease-out infinite; }\n", c, fmtSVGNum(defaultPos(r.Duration, 2.5))))
		cls = fmt.Sprintf(` class="%s"`, c)
	}
	strokeColor := sanitizeCompileColor(r.Color, "#38bdf8")
	strokeWidth := defaultPos(r.Thick, 2.0)
	return fmt.Sprintf(`%s<circle id="%s"%s cx="%s" cy="%s" r="%s" fill="none" stroke="%s" stroke-width="%s" opacity="%s" data-semantic-target="ripple-%s" data-semantic-name="%s"/>`+"\n",
		indent, domID, cls, fmtSVGNum(cx), fmtSVGNum(cy), fmtSVGNum(rad), html.EscapeString(strokeColor), fmtSVGNum(strokeWidth), fmtSVGNum(defaultPos(r.Opacity, 0.75)), html.EscapeString(string(r.ID)), html.EscapeString(r.Name))
}

func renderCompiledImage(im Image, cw, ch float64, allocID func(string) string, dtSafe bool, indent string) string {
	cx, cy := (im.X/100.0)*cw, (im.Y/100.0)*ch
	w, h := defaultPos(im.Width, 64), defaultPos(im.Height, 64)
	domID := allocID(defaultNonEmpty(im.Name, "image-"+string(im.ID)))
	// If inline SVG vector markup is stored in Metadata["inlineSvg"] or Src starts with "<svg", embed sanitized vector subtree!
	var rawSVG string
	if im.Metadata != nil {
		if v, ok := im.Metadata["inlineSvg"].(string); ok && strings.Contains(v, "<svg") {
			rawSVG = v
		}
	}
	if rawSVG == "" && strings.Contains(strings.TrimSpace(im.Src), "<svg") {
		rawSVG = im.Src
	}
	if rawSVG != "" {
		inner, vb, err := SanitizeInlineSVGFragment([]byte(rawSVG), domID)
		if err == nil {
			return fmt.Sprintf(`%s<svg id="%s" x="%s" y="%s" width="%s" height="%s" viewBox="%s" opacity="%s" data-semantic-target="image-%s" data-semantic-name="%s">%s</svg>`+"\n",
				indent, domID, fmtSVGNum(cx-w/2), fmtSVGNum(cy-h/2), fmtSVGNum(w), fmtSVGNum(h), html.EscapeString(vb), fmtSVGNum(defaultPos(im.Opacity, 1.0)), html.EscapeString(string(im.ID)), html.EscapeString(im.Name), inner)
		}
	}
	href := defaultNonEmpty(im.AssetRef, defaultNonEmpty(im.Src, im.Data))
	lowerHref := strings.ToLower(strings.TrimSpace(href))
	if !isSafeCompiledImageHref(href) || (dtSafe && (strings.HasPrefix(lowerHref, "data:") || strings.HasPrefix(lowerHref, "http:") || strings.HasPrefix(lowerHref, "https:"))) {
		// Reject unsafe schemes/external URLs (ADV-A-09) and in DT-safe mode never emit data:/external <image> links
		return fmt.Sprintf(`%s<rect id="%s" x="%s" y="%s" width="%s" height="%s" rx="6" fill="#1e293b" stroke="#38bdf8" stroke-width="1.5" opacity="%s" data-semantic-target="image-%s"/>`+"\n",
			indent, domID, fmtSVGNum(cx-w/2), fmtSVGNum(cy-h/2), fmtSVGNum(w), fmtSVGNum(h), fmtSVGNum(defaultPos(im.Opacity, 1.0)), html.EscapeString(string(im.ID)))
	}
	return fmt.Sprintf(`%s<image id="%s" x="%s" y="%s" width="%s" height="%s" href="%s" opacity="%s" data-semantic-target="image-%s" data-semantic-name="%s"/>`+"\n",
		indent, domID, fmtSVGNum(cx-w/2), fmtSVGNum(cy-h/2), fmtSVGNum(w), fmtSVGNum(h), html.EscapeString(href), fmtSVGNum(defaultPos(im.Opacity, 1.0)), html.EscapeString(string(im.ID)), html.EscapeString(im.Name))
}

func renderCompiledLite(le LiteEffect, cw, ch float64, allocID func(string) string, styleBuf *strings.Builder, indent string) string {
	cx, cy := le.X, le.Y
	// Support both pixel coordinates and percentage coordinates (if <= 100 and Metadata["coordMode"]=="pct")
	if le.Metadata != nil {
		if cm, ok := le.Metadata["coordMode"].(string); ok && cm == "pct" {
			cx = (le.X / 100.0) * cw
			cy = (le.Y / 100.0) * ch
		}
	}
	w := defaultPos(le.Width, 160)
	h := defaultPos(le.Height, 120)
	color := sanitizeCompileColor(le.Color, "#38bdf8")
	opacity := defaultPos(le.Opacity, 1.0)
	semName := defaultNonEmpty(le.Name, "lite-"+string(le.ID))
	domID := allocID(semName)

	var extraAttrs strings.Builder
	extraAttrs.WriteString(fmt.Sprintf(` data-lite-play="%t"`, le.IsPlaying()))
	if le.Rotation != 0 {
		extraAttrs.WriteString(fmt.Sprintf(` transform="rotate(%s %s %s)"`, fmtSVGNum(le.Rotation), fmtSVGNum(cx), fmtSVGNum(cy)))
	}

	var inner strings.Builder
	switch le.Kind {
	case "perimeter-tracer":
		sw := defaultPos(le.StrokeWidth, 3)
		speed := defaultPos(le.Speed, 2.5)
		var pathD string
		switch {
		case strings.TrimSpace(le.PathD) != "":
			pathD = strings.TrimSpace(le.PathD)
		case le.Sides >= 3 || strings.EqualFold(le.Variant, "polygon"):
			sides := le.Sides
			if sides < 3 {
				sides = 6
			}
			pathD = geometry.BuildRegularPolygonPathD(sides, cx, cy, w, h, -90)
		case strings.EqualFold(le.Variant, "circle") || strings.EqualFold(le.Variant, "ellipse"):
			rx, ry := w/2, h/2
			pathD = fmt.Sprintf("M %s %s A %s %s 0 1 0 %s %s A %s %s 0 1 0 %s %s Z",
				fmtSVGNum(cx+rx), fmtSVGNum(cy), fmtSVGNum(rx), fmtSVGNum(ry), fmtSVGNum(cx-rx), fmtSVGNum(cy), fmtSVGNum(rx), fmtSVGNum(ry), fmtSVGNum(cx+rx), fmtSVGNum(cy))
		case strings.EqualFold(le.Variant, "rounded") || strings.EqualFold(le.Variant, "pill") || le.CornerRadius > 0:
			x0, y0 := cx-w/2, cy-h/2
			cr := le.CornerRadius
			if strings.EqualFold(le.Variant, "pill") {
				cr = math.Min(w, h) / 2
			} else if cr <= 0 {
				cr = 8
			}
			maxR := math.Min(w, h) / 2
			if cr > maxR {
				cr = maxR
			}
			pathD = fmt.Sprintf(
				"M %s %s L %s %s A %s %s 0 0 1 %s %s L %s %s A %s %s 0 0 1 %s %s L %s %s A %s %s 0 0 1 %s %s L %s %s A %s %s 0 0 1 %s %s Z",
				fmtSVGNum(x0+cr), fmtSVGNum(y0),
				fmtSVGNum(x0+w-cr), fmtSVGNum(y0),
				fmtSVGNum(cr), fmtSVGNum(cr), fmtSVGNum(x0+w), fmtSVGNum(y0+cr),
				fmtSVGNum(x0+w), fmtSVGNum(y0+h-cr),
				fmtSVGNum(cr), fmtSVGNum(cr), fmtSVGNum(x0+w-cr), fmtSVGNum(y0+h),
				fmtSVGNum(x0+cr), fmtSVGNum(y0+h),
				fmtSVGNum(cr), fmtSVGNum(cr), fmtSVGNum(x0), fmtSVGNum(y0+h-cr),
				fmtSVGNum(x0), fmtSVGNum(y0+cr),
				fmtSVGNum(cr), fmtSVGNum(cr), fmtSVGNum(x0+cr), fmtSVGNum(y0),
			)
		default:
			x0, y0 := cx-w/2, cy-h/2
			pathD = fmt.Sprintf("M %s %s L %s %s L %s %s L %s %s Z",
				fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(x0+w), fmtSVGNum(y0), fmtSVGNum(x0+w), fmtSVGNum(y0+h), fmtSVGNum(x0), fmtSVGNum(y0+h))
		}
		escPathD := html.EscapeString(pathD)
		guideVis := ""
		if le.ShowGuide != nil && !*le.ShowGuide {
			guideVis = ` visibility="hidden"`
		}
		inner.WriteString(fmt.Sprintf(`<path id="%s" class="lite-guide" d="%s" fill="none" stroke="%s" stroke-width="%s" opacity="0.22"%s/>`,
			allocID(semName+"-guide"), escPathD, html.EscapeString(color), fmtSVGNum(math.Max(1, sw*0.6)), guideVis))

		pbMode := strings.ToLower(strings.TrimSpace(defaultNonEmpty(le.PlaybackMode, "loop")))
		clsList := "lite-payload"
		if le.IsPlaying() {
			cls := "sva-tr-" + sanitizeDOMID(string(le.ID), "1")
			kf := "sva-tracer-cw"
			if strings.EqualFold(le.Direction, "ccw") || strings.EqualFold(le.Direction, "reverse") {
				kf = "sva-tracer-ccw"
			}
			iter := "infinite"
			if pbMode == "once" {
				iter = "1 forwards"
			} else if pbMode == "pingpong" {
				iter = "infinite alternate"
			}
			delayRule := ""
			if le.Delay > 0 {
				delayRule = fmt.Sprintf(" %ss", fmtSVGNum(le.Delay))
			}
			styleBuf.WriteString(fmt.Sprintf(".%s { animation: %s %ss linear%s %s; }\n", cls, kf, fmtSVGNum(speed), delayRule, iter))
			clsList = cls + " lite-payload"
		}
		segs := le.Segments
		if segs <= 0 {
			segs = 2
		}
		dashLen, gapLen := ComputePerimeterDash(segs, defaultNonEmpty(le.LineGapRatio, "1:3"))
		capStyle := "round"
		switch strings.ToLower(strings.TrimSpace(le.SegmentStyle)) {
		case "flat", "butt":
			capStyle = "butt"
		case "square":
			capStyle = "square"
		}
		extraAttrs.WriteString(fmt.Sprintf(` data-playback-mode="%s"`, html.EscapeString(pbMode)))
		inner.WriteString(fmt.Sprintf(`<path id="%s" class="%s" data-playback-mode="%s" d="%s" pathLength="1000" fill="none" stroke="%s" stroke-width="%s" stroke-dasharray="%s %s" stroke-linecap="%s"/>`,
			allocID(semName+"-tracer"), clsList, html.EscapeString(pbMode), escPathD, html.EscapeString(color), fmtSVGNum(sw), fmtSVGNum(dashLen), fmtSVGNum(gapLen), capStyle))

	case "gauge-lite":
		minV := 0.0
		if le.MinValue != nil {
			minV = *le.MinValue
		}
		maxV := 100.0
		if le.MaxValue != nil && *le.MaxValue > minV {
			maxV = *le.MaxValue
		}
		val := 50.0
		if le.Value != nil {
			val = *le.Value
		}
		pct := (val - minV) / (maxV - minV)
		if pct < 0 {
			pct = 0
		}
		if pct > 1 {
			pct = 1
		}
		activeColor := color
		if le.UseThresholds {
			var enabledBands []GaugeThresholdBand
			for _, th := range le.Thresholds {
				if th.Enabled && strings.TrimSpace(th.Color) != "" {
					enabledBands = append(enabledBands, th)
				}
			}
			if len(enabledBands) > 0 {
				sort.SliceStable(enabledBands, func(i, j int) bool {
					return enabledBands[i].Value < enabledBands[j].Value
				})
				for _, th := range enabledBands {
					if val >= th.Value {
						activeColor = sanitizeCompileColor(th.Color, activeColor)
					}
				}
			} else {
				if le.CritThreshold != nil && val >= *le.CritThreshold {
					activeColor = sanitizeCompileColor(le.CritColor, "#ef4444")
				} else if le.WarnThreshold != nil && val >= *le.WarnThreshold {
					activeColor = sanitizeCompileColor(le.WarnColor, "#f59e0b")
				}
			}
		}
		style := strings.ToLower(strings.TrimSpace(le.Variant))
		if style == "" {
			style = "ring"
		}
		trackBg := sanitizeCompileColor(le.BgColor, "#1e293b")
		unit := le.Unit
		valText := fmt.Sprintf("%s%s", fmtSVGNum(val), unit)
		cleanLabel := strings.TrimSpace(le.LabelText)
		isRev := strings.EqualFold(le.Direction, "ccw") || strings.EqualFold(le.Direction, "reverse")
		dirAttr := "forward"
		if isRev {
			dirAttr = "reverse"
		}
		segCount := le.Segments
		if segCount < 2 {
			segCount = 10
		} else if segCount > 32 {
			segCount = 32
		}
		trackVisAttr := ""
		if le.ShowGuide != nil && !*le.ShowGuide {
			trackVisAttr = ` visibility="hidden"`
		}
		extraAttrs.WriteString(fmt.Sprintf(
			` data-gauge-variant="%s" data-gauge-min="%s" data-gauge-max="%s" data-gauge-value="%s" data-gauge-base-color="%s" data-gauge-bg-color="%s" data-gauge-use-thresholds="%t" data-gauge-unit="%s" data-gauge-label="%s" data-gauge-direction="%s" data-gauge-segments="%d"`,
			html.EscapeString(style), fmtSVGNum(minV), fmtSVGNum(maxV), fmtSVGNum(val),
			html.EscapeString(color), html.EscapeString(trackBg), le.UseThresholds,
			html.EscapeString(unit), html.EscapeString(cleanLabel), dirAttr, segCount,
		))
		if le.WarnThreshold != nil {
			extraAttrs.WriteString(fmt.Sprintf(` data-gauge-warn-threshold="%s" data-gauge-warn-color="%s"`, fmtSVGNum(*le.WarnThreshold), html.EscapeString(sanitizeCompileColor(le.WarnColor, "#f59e0b"))))
		}
		if le.CritThreshold != nil {
			extraAttrs.WriteString(fmt.Sprintf(` data-gauge-crit-threshold="%s" data-gauge-crit-color="%s"`, fmtSVGNum(*le.CritThreshold), html.EscapeString(sanitizeCompileColor(le.CritColor, "#ef4444"))))
		}
		for idx, th := range le.Thresholds {
			if idx >= 4 {
				break
			}
			extraAttrs.WriteString(fmt.Sprintf(` data-gauge-t%d-enabled="%t" data-gauge-t%d-value="%s" data-gauge-t%d-color="%s"`,
				idx+1, th.Enabled, idx+1, fmtSVGNum(th.Value), idx+1, html.EscapeString(sanitizeCompileColor(th.Color, color))))
		}

		x0, y0 := cx-w/2, cy-h/2
		switch style {
		case "hbar":
			cr := le.CornerRadius
			if cr <= 0 {
				cr = 6
			}
			cr = math.Min(cr, h/2)
			extraAttrs.WriteString(fmt.Sprintf(` data-gauge-x="%s" data-gauge-y="%s" data-gauge-w="%s" data-gauge-h="%s" data-gauge-cr="%s"`,
				fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(w), fmtSVGNum(h), fmtSVGNum(cr)))
			fillW := math.Round(math.Max(0, w*pct)*100) / 100
			fillX := x0
			if isRev {
				fillX = x0 + (w - fillW)
			}
			rxFill := math.Min(cr, fillW/2)
			inner.WriteString(fmt.Sprintf(`<rect id="%s" class="lite-gauge-track" x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s" stroke="#334155" stroke-width="1.5"%s/>`,
				allocID(semName+"-track"), fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(w), fmtSVGNum(h), fmtSVGNum(cr), html.EscapeString(trackBg), trackVisAttr))
			inner.WriteString(fmt.Sprintf(`<rect id="%s" class="lite-payload lite-gauge-hbar" x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s"/>`,
				allocID(semName+"-bar"), fmtSVGNum(fillX), fmtSVGNum(y0), fmtSVGNum(fillW), fmtSVGNum(h), fmtSVGNum(rxFill), html.EscapeString(activeColor)))
			disp := valText
			if cleanLabel != "" {
				disp = cleanLabel + ": " + valText
			}
			fs := math.Max(10, math.Min(16, math.Round(h*0.42)))
			inner.WriteString(fmt.Sprintf(`<text id="%s" class="lite-gauge-value-text" x="%s" y="%s" text-anchor="middle" dominant-baseline="central" fill="#f8fafc" font-family="Segoe UI, Inter, sans-serif" font-size="%s" font-weight="700">%s</text>`,
				allocID(semName+"-value"), fmtSVGNum(cx), fmtSVGNum(cy), fmtSVGNum(fs), html.EscapeString(disp)))

		case "vbar":
			cr := le.CornerRadius
			if cr <= 0 {
				cr = 6
			}
			cr = math.Min(cr, w/2)
			extraAttrs.WriteString(fmt.Sprintf(` data-gauge-x="%s" data-gauge-y="%s" data-gauge-w="%s" data-gauge-h="%s" data-gauge-cr="%s"`,
				fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(w), fmtSVGNum(h), fmtSVGNum(cr)))
			fillH := math.Round(math.Max(0, h*pct)*100) / 100
			fillY := y0 + (h - fillH)
			if isRev {
				fillY = y0
			}
			rxFill := math.Min(cr, fillH/2)
			inner.WriteString(fmt.Sprintf(`<rect id="%s" class="lite-gauge-track" x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s" stroke="#334155" stroke-width="1.5"%s/>`,
				allocID(semName+"-track"), fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(w), fmtSVGNum(h), fmtSVGNum(cr), html.EscapeString(trackBg), trackVisAttr))
			inner.WriteString(fmt.Sprintf(`<rect id="%s" class="lite-payload lite-gauge-vbar" x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s"/>`,
				allocID(semName+"-vbar"), fmtSVGNum(x0), fmtSVGNum(fillY), fmtSVGNum(w), fmtSVGNum(fillH), fmtSVGNum(rxFill), html.EscapeString(activeColor)))
			fs := math.Max(10, math.Min(16, math.Round(w*0.28)))
			valY := cy
			if cleanLabel != "" {
				valY = cy - fs*0.42
			}
			inner.WriteString(fmt.Sprintf(`<text id="%s" class="lite-gauge-value-text" x="%s" y="%s" text-anchor="middle" dominant-baseline="central" fill="#f8fafc" font-family="Segoe UI, Inter, sans-serif" font-size="%s" font-weight="700">%s</text>`,
				allocID(semName+"-value"), fmtSVGNum(cx), fmtSVGNum(valY), fmtSVGNum(fs), html.EscapeString(valText)))
			if cleanLabel != "" {
				lblFs := math.Max(9, math.Min(13, math.Round(fs*0.78)))
				inner.WriteString(fmt.Sprintf(`<text id="%s" class="lite-gauge-label-text" x="%s" y="%s" text-anchor="middle" dominant-baseline="central" fill="#94a3b8" font-family="Segoe UI, Inter, sans-serif" font-size="%s" font-weight="600">%s</text>`,
					allocID(semName+"-label"), fmtSVGNum(cx), fmtSVGNum(cy+fs*0.62), fmtSVGNum(lblFs), html.EscapeString(cleanLabel)))
			}

		case "segmented":
			cr := le.CornerRadius
			if cr <= 0 {
				cr = 3
			}
			extraAttrs.WriteString(fmt.Sprintf(` data-gauge-x="%s" data-gauge-y="%s" data-gauge-w="%s" data-gauge-h="%s" data-gauge-cr="%s"`,
				fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(w), fmtSVGNum(h), fmtSVGNum(cr)))
			activeCells := int(math.Round(pct * float64(segCount)))
			gap := math.Min(4.0, (w/float64(segCount))*0.22)
			cellW := math.Max(1.0, (w-gap*float64(segCount-1))/float64(segCount))
			cellH := h
			textH := math.Min(18.0, math.Max(11.0, h*0.32))
			if h >= 32 {
				cellH = math.Max(8.0, h-textH-4.0)
			}
			cellRx := math.Min(cr, math.Min(cellW, cellH)/2)
			for i := 0; i < segCount; i++ {
				cellIdx := i
				if isRev {
					cellIdx = segCount - 1 - i
				}
				isActive := cellIdx < activeCells
				cFill := trackBg
				cOp := "1"
				if isActive {
					cFill = activeColor
				} else if le.ShowGuide != nil && !*le.ShowGuide {
					cOp = "0"
				}
				cellX := x0 + float64(i)*(cellW+gap)
				inner.WriteString(fmt.Sprintf(`<rect id="%s" class="lite-payload lite-gauge-cell" data-cell-index="%d" data-cell-lit="%t" x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s" opacity="%s"/>`,
					allocID(fmt.Sprintf("%s-cell-%d", semName, i)), cellIdx, isActive, fmtSVGNum(cellX), fmtSVGNum(y0), fmtSVGNum(cellW), fmtSVGNum(cellH), fmtSVGNum(cellRx), html.EscapeString(cFill), cOp))
			}
			disp := valText
			if cleanLabel != "" {
				disp = cleanLabel + ": " + valText
			}
			textY := cy
			if h >= 32 {
				textY = y0 + cellH + (h-cellH)/2 + 1
			}
			inner.WriteString(fmt.Sprintf(`<text id="%s" class="lite-gauge-value-text" x="%s" y="%s" text-anchor="middle" dominant-baseline="central" fill="#f8fafc" font-family="Segoe UI, Inter, sans-serif" font-size="%s" font-weight="700">%s</text>`,
				allocID(semName+"-value"), fmtSVGNum(cx), fmtSVGNum(textY), fmtSVGNum(math.Round(textH*0.78)), html.EscapeString(disp)))

		case "level":
			sw := defaultPos(le.StrokeWidth, 2)
			cr := le.CornerRadius
			if cr <= 0 {
				cr = 8
			}
			cr = math.Min(cr, math.Min(w, h)/2)
			extraAttrs.WriteString(fmt.Sprintf(` data-gauge-x="%s" data-gauge-y="%s" data-gauge-w="%s" data-gauge-h="%s" data-gauge-cr="%s"`,
				fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(w), fmtSVGNum(h), fmtSVGNum(cr)))
			pad := math.Max(2.0, sw)
			innerX, innerY := x0+pad, y0+pad
			innerW := math.Max(2.0, w-pad*2)
			innerH := math.Max(2.0, h-pad*2)
			fillH := math.Round(innerH*pct*100) / 100
			fillY := innerY + (innerH - fillH)
			if isRev {
				fillY = innerY
			}
			innerRx := math.Max(0, math.Min(cr-pad*0.5, math.Min(innerW, math.Max(1, fillH))/2))
			inner.WriteString(fmt.Sprintf(`<rect id="%s" class="lite-gauge-vessel" x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s" stroke="%s" stroke-width="%s"%s/>`,
				allocID(semName+"-vessel"), fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(w), fmtSVGNum(h), fmtSVGNum(cr), html.EscapeString(trackBg), html.EscapeString(activeColor), fmtSVGNum(sw), trackVisAttr))
			inner.WriteString(fmt.Sprintf(`<rect id="%s" class="lite-payload lite-gauge-level" data-inner-x="%s" data-inner-y="%s" data-inner-w="%s" data-inner-h="%s" x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s" fill-opacity="0.82"/>`,
				allocID(semName+"-level"), fmtSVGNum(innerX), fmtSVGNum(innerY), fmtSVGNum(innerW), fmtSVGNum(innerH), fmtSVGNum(innerX), fmtSVGNum(fillY), fmtSVGNum(innerW), fmtSVGNum(fillH), fmtSVGNum(innerRx), html.EscapeString(activeColor)))
			fs := math.Max(11, math.Min(20, math.Round(math.Min(w, h)*0.22)))
			valY := cy
			if cleanLabel != "" {
				valY = cy - fs*0.42
			}
			inner.WriteString(fmt.Sprintf(`<text id="%s" class="lite-gauge-value-text" x="%s" y="%s" text-anchor="middle" dominant-baseline="central" fill="#f8fafc" font-family="Segoe UI, Inter, sans-serif" font-size="%s" font-weight="700">%s</text>`,
				allocID(semName+"-value"), fmtSVGNum(cx), fmtSVGNum(valY), fmtSVGNum(fs), html.EscapeString(valText)))
			if cleanLabel != "" {
				lblFs := math.Max(9, math.Min(13, math.Round(fs*0.72)))
				inner.WriteString(fmt.Sprintf(`<text id="%s" class="lite-gauge-label-text" x="%s" y="%s" text-anchor="middle" dominant-baseline="central" fill="#cbd5e1" font-family="Segoe UI, Inter, sans-serif" font-size="%s" font-weight="600">%s</text>`,
					allocID(semName+"-label"), fmtSVGNum(cx), fmtSVGNum(cy+fs*0.65), fmtSVGNum(lblFs), html.EscapeString(cleanLabel)))
			}

		default: // "ring"
			sw := defaultPos(le.StrokeWidth, 10)
			r := math.Max(6, math.Min(w, h)*0.38)
			if sw > math.Min(w, h)*0.3 {
				sw = math.Max(2, math.Min(w, h)*0.3)
			}
			extraAttrs.WriteString(fmt.Sprintf(` data-gauge-x="%s" data-gauge-y="%s" data-gauge-w="%s" data-gauge-h="%s" data-gauge-cr="6"`,
				fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(w), fmtSVGNum(h)))
			arcLen := math.Round(pct*100*1000) / 1000
			dashAttr := "0 200"
			capAttr := "butt"
			if arcLen > 0.001 {
				dashAttr = fmt.Sprintf("%s 200", fmtSVGNum(arcLen))
				capAttr = "round"
			}
			tfAttr := fmt.Sprintf("rotate(-90 %s %s)", fmtSVGNum(cx), fmtSVGNum(cy))
			if isRev {
				tfAttr = fmt.Sprintf("translate(%s %s) scale(-1 1) rotate(-90) translate(%s %s)", fmtSVGNum(cx), fmtSVGNum(cy), fmtSVGNum(-cx), fmtSVGNum(-cy))
			}
			inner.WriteString(fmt.Sprintf(`<circle id="%s" class="lite-gauge-track" cx="%s" cy="%s" r="%s" fill="none" stroke="%s" stroke-width="%s"%s/>`,
				allocID(semName+"-track"), fmtSVGNum(cx), fmtSVGNum(cy), fmtSVGNum(r), html.EscapeString(trackBg), fmtSVGNum(sw), trackVisAttr))
			inner.WriteString(fmt.Sprintf(`<circle id="%s" class="lite-payload lite-gauge-arc" cx="%s" cy="%s" r="%s" pathLength="100" fill="none" stroke="%s" stroke-width="%s" stroke-linecap="%s" stroke-dasharray="%s" transform="%s"/>`,
				allocID(semName+"-arc"), fmtSVGNum(cx), fmtSVGNum(cy), fmtSVGNum(r), html.EscapeString(activeColor), fmtSVGNum(sw), capAttr, dashAttr, tfAttr))
			valFs := math.Max(12, math.Round(r*0.44))
			valY := cy + valFs*0.32
			if cleanLabel != "" {
				valY = cy + valFs*0.08
			}
			inner.WriteString(fmt.Sprintf(`<text id="%s" class="lite-gauge-value-text" x="%s" y="%s" text-anchor="middle" fill="#f8fafc" font-family="Segoe UI, Inter, sans-serif" font-size="%s" font-weight="700">%s</text>`,
				allocID(semName+"-value"), fmtSVGNum(cx), fmtSVGNum(valY), fmtSVGNum(valFs), html.EscapeString(valText)))
			if cleanLabel != "" {
				lblFs := math.Max(9, math.Min(13, math.Round(r*0.24)))
				inner.WriteString(fmt.Sprintf(`<text id="%s" class="lite-gauge-label-text" x="%s" y="%s" text-anchor="middle" fill="#94a3b8" font-family="Segoe UI, Inter, sans-serif" font-size="%s" font-weight="600">%s</text>`,
					allocID(semName+"-label"), fmtSVGNum(cx), fmtSVGNum(cy+r*0.46), fmtSVGNum(lblFs), html.EscapeString(cleanLabel)))
			}
		}

	case "text-lite":
		fs := defaultPos(le.FontSize, 18)
		txt := le.LabelText
		bgOp := 0.0
		if le.BgOpacity != nil {
			bgOp = *le.BgOpacity
		}
		hasBg := le.BgColor != "" && bgOp > 0
		hasBorder := strings.TrimSpace(le.BorderColor) != "" && le.StrokeWidth > 0
		if hasBg || hasBorder {
			rx := le.CornerRadius
			if strings.EqualFold(le.Variant, "pill") {
				rx = h / 2
			} else if rx <= 0 && strings.EqualFold(le.Variant, "rounded") {
				rx = 8
			}
			fillVal := "none"
			fillOpAttr := ""
			if hasBg {
				fillVal = html.EscapeString(sanitizeCompileColor(le.BgColor, "#0f172a"))
				fillOpAttr = fmt.Sprintf(` fill-opacity="%s"`, fmtSVGNum(bgOp))
			}
			strokeAttr := ""
			if hasBorder {
				strokeAttr = fmt.Sprintf(` stroke="%s" stroke-width="%s"`, html.EscapeString(sanitizeCompileColor(le.BorderColor, "#38bdf8")), fmtSVGNum(le.StrokeWidth))
			}
			inner.WriteString(fmt.Sprintf(`<rect id="%s" class="lite-text-box" x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s"%s%s/>`,
				allocID(semName+"-bg"), fmtSVGNum(cx-w/2), fmtSVGNum(cy-h/2), fmtSVGNum(w), fmtSVGNum(h), fmtSVGNum(rx), fillVal, fillOpAttr, strokeAttr))
		}
		fw := defaultNonEmpty(le.FontWeight, "700")
		fontStack := resolveTextLiteFontStack(le.FontFamily)
		pad := math.Max(0, le.Padding)
		anchor := "middle"
		tx := cx
		switch strings.ToLower(strings.TrimSpace(le.TextAlign)) {
		case "left", "start":
			anchor = "start"
			tx = cx - w/2 + pad
		case "right", "end":
			anchor = "end"
			tx = cx + w/2 - pad
		}
		ty := cy + fs*0.35
		switch strings.ToLower(strings.TrimSpace(le.VerticalAlign)) {
		case "top":
			ty = cy - h/2 + pad + fs*0.85
		case "bottom":
			ty = cy + h/2 - pad - fs*0.18
		}
		lsAttr := ""
		if le.LetterSpacing != 0 {
			lsAttr = fmt.Sprintf(` letter-spacing="%s"`, fmtSVGNum(le.LetterSpacing))
		}
		inner.WriteString(fmt.Sprintf(`<text id="%s" class="lite-text-element" x="%s" y="%s" text-anchor="%s" fill="%s" font-family="%s" font-size="%s" font-weight="%s"%s>%s</text>`,
			allocID(semName+"-text"), fmtSVGNum(tx), fmtSVGNum(ty), anchor, html.EscapeString(color), html.EscapeString(fontStack), fmtSVGNum(fs), html.EscapeString(fw), lsAttr, html.EscapeString(txt)))

	case "pulse", "flash", "radar-lite":
		r := defaultPos(le.Radius, math.Min(w, h)*0.32)
		clsAttr := ` class="lite-payload"`
		if le.IsPlaying() {
			cls := "sva-le-" + sanitizeDOMID(string(le.ID), "1")
			kf := "sva-breathe"
			dur := defaultPos(le.Period, defaultPos(le.Speed, 2.0))
			iter := "infinite"
			if le.Kind == "flash" {
				kf = "sva-flash"
				if le.Repeat {
					dur = defaultPos(le.Duration, 0.3) + defaultPos(le.RepeatInterval, 0.9)
				} else {
					dur = defaultPos(le.Duration, 0.4)
					iter = "1 forwards"
				}
			} else if le.Kind == "radar-lite" {
				kf = "sva-radar-ping"
			}
			styleBuf.WriteString(fmt.Sprintf(".%s { transform-box: fill-box; transform-origin: center; animation: %s %ss ease-in-out %s; }\n", cls, kf, fmtSVGNum(dur), iter))
			clsAttr = fmt.Sprintf(` class="lite-payload %s"`, cls)
		}
		fillAttr := color
		strokeAttr := ""
		if le.Kind == "radar-lite" {
			fillAttr = "none"
			strokeAttr = fmt.Sprintf(` stroke="%s" stroke-width="%s"`, html.EscapeString(color), fmtSVGNum(defaultPos(le.StrokeWidth, 2.5)))
		}
		inner.WriteString(fmt.Sprintf(`<circle id="%s"%s cx="%s" cy="%s" r="%s" fill="%s"%s opacity="0.88"/>`,
			allocID(semName+"-shape"), clsAttr, fmtSVGNum(cx), fmtSVGNum(cy), fmtSVGNum(r), html.EscapeString(fillAttr), strokeAttr))

	case "oscilloscope-lite":
		x0, y0 := cx-w/2, cy-h/2
		oscBg := sanitizeCompileColor(le.BgColor, "#0b1220")
		oscSw := defaultPos(le.StrokeWidth, 2.2)
		inner.WriteString(fmt.Sprintf(`<rect id="%s" class="lite-osc-screen" x="%s" y="%s" width="%s" height="%s" rx="6" fill="%s" stroke="#334155" stroke-width="1.5"/>`,
			allocID(semName+"-bg"), fmtSVGNum(x0), fmtSVGNum(y0), fmtSVGNum(w), fmtSVGNum(h), html.EscapeString(oscBg)))
		var wave strings.Builder
		steps := 24
		amp := defaultPos(le.Intensity, 0.64) * 0.5
		if amp > 0.45 {
			amp = 0.45
		}
		cycles := float64(le.Segments)
		if cycles < 1 {
			cycles = 2
		}
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			px := x0 + 6 + t*(w-12)
			py := cy + math.Sin(t*cycles*2*math.Pi)*(h*amp)
			if i == 0 {
				wave.WriteString(fmt.Sprintf("M %s %s", fmtSVGNum(px), fmtSVGNum(py)))
			} else {
				wave.WriteString(fmt.Sprintf(" L %s %s", fmtSVGNum(px), fmtSVGNum(py)))
			}
		}
		inner.WriteString(fmt.Sprintf(`<path id="%s" class="lite-payload lite-osc-wave" d="%s" fill="none" stroke="%s" stroke-width="%s" stroke-linecap="round"/>`,
			allocID(semName+"-wave"), wave.String(), html.EscapeString(color), fmtSVGNum(oscSw)))

	case "flow-lite":
		pts := le.Points
		if len(pts) < 2 {
			pts = []geometry.Point{{X: 15, Y: 50}, {X: 85, Y: 50}}
		}
		dStr := geometry.GenerateFlowLitePath(pts, le.Bends, le.Curvature, cw, ch)
		escD := html.EscapeString(dStr)
		sw := defaultPos(le.StrokeWidth, 3)
		guideVis := ""
		if le.ShowGuide != nil && !*le.ShowGuide {
			guideVis = ` visibility="hidden"`
		}
		inner.WriteString(fmt.Sprintf(`<path id="%s" class="lite-guide" d="%s" fill="none" stroke="%s" stroke-width="%s" opacity="0.22"%s/>`,
			allocID(semName+"-guide"), escD, html.EscapeString(color), fmtSVGNum(math.Max(1, sw*0.65)), guideVis))

		dashLen := defaultPos(le.DashLength, 16)
		gapLen := defaultPos(le.GapLength, 12)
		if strings.EqualFold(le.Variant, "dotted") {
			dashLen = defaultPos(le.DotSize, math.Max(1.5, sw*0.6))
		}
		cycleDist := dashLen + gapLen
		clsAttr := ` class="lite-payload"`
		if le.IsPlaying() {
			sid := sanitizeDOMID(string(le.ID), "1")
			kf := "sva-fld-" + sid
			cls := "sva-fl-" + sid
			fromOff, toOff := fmtSVGNum(cycleDist), "0"
			if strings.EqualFold(le.Direction, "reverse") || strings.EqualFold(le.Direction, "ccw") {
				fromOff, toOff = "0", fmtSVGNum(cycleDist)
			}
			pbMode := strings.ToLower(strings.TrimSpace(defaultNonEmpty(le.PlaybackMode, "loop")))
			iter := "infinite"
			if pbMode == "once" {
				iter = "1 forwards"
			} else if pbMode == "pingpong" {
				iter = "infinite alternate"
			}
			delayRule := ""
			if le.Delay > 0 {
				delayRule = fmt.Sprintf(" %ss", fmtSVGNum(le.Delay))
			}
			styleBuf.WriteString(fmt.Sprintf("@keyframes %s { from { stroke-dashoffset: %s; } to { stroke-dashoffset: %s; } }\n", kf, fromOff, toOff))
			styleBuf.WriteString(fmt.Sprintf(".%s { animation: %s %ss linear%s %s; }\n", cls, kf, fmtSVGNum(defaultPos(le.Speed, 2.0)), delayRule, iter))
			clsAttr = fmt.Sprintf(` class="%s lite-payload"`, cls)
		}
		inner.WriteString(fmt.Sprintf(`<path id="%s"%s d="%s" fill="none" stroke="%s" stroke-width="%s" stroke-dasharray="%s %s" stroke-linecap="round"/>`,
			allocID(semName+"-flow"), clsAttr, escD, html.EscapeString(color), fmtSVGNum(sw), fmtSVGNum(dashLen), fmtSVGNum(gapLen)))
	}

	return fmt.Sprintf(`%s<g id="%s" opacity="%s" data-lite-kind="%s" data-semantic-target="lite-%s" data-semantic-name="%s"%s>%s</g>`+"\n",
		indent, domID, fmtSVGNum(opacity), html.EscapeString(le.Kind), html.EscapeString(string(le.ID)), html.EscapeString(le.Name), extraAttrs.String(), inner.String())
}

func defaultNonEmpty(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}

func defaultPos(val, fallback float64) float64 {
	if val > 0 {
		return val
	}
	return fallback
}

func resolveTextLiteFontStack(family string) string {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "humanist-sans":
		return "'Trebuchet MS', 'Gill Sans', 'Lucida Sans', sans-serif"
	case "geometric-sans":
		return "'Century Gothic', Futura, 'Avant Garde', system-ui, sans-serif"
	case "formal-serif":
		return "Georgia, 'Times New Roman', Cambria, serif"
	case "traditional-serif":
		return "'Palatino Linotype', Palatino, 'Book Antiqua', Garamond, serif"
	case "tech-mono":
		return "'JetBrains Mono', 'Fira Code', Consolas, 'Courier New', monospace"
	case "condensed-display":
		return "'Arial Narrow', Impact, 'Haettenschweiler', sans-serif-condensed, sans-serif"
	case "casual-lettering":
		return "'Comic Sans MS', 'Marker Felt', 'Chalkboard SE', cursive, sans-serif"
	case "informal-hand":
		return "'Bradley Hand', 'Segoe Print', 'Lucida Handwriting', cursive"
	case "classic-script":
		return "'Brush Script MT', 'Snell Roundhand', 'Edwardian Script ITC', cursive"
	default:
		return "Segoe UI, Inter, system-ui, -apple-system, sans-serif"
	}
}
