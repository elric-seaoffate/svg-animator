package scene

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ThemeConfig stores authoritative scene-level design tokens editable in Studio GUI, WASM, REST, and Macro scripts (Stage 23).
type ThemeConfig struct {
	Name              string            `json:"name,omitempty"`
	Version           string            `json:"version,omitempty"`
	Palette           map[string]string `json:"palette,omitempty"`
	Typography        map[string]string `json:"typography,omitempty"`
	Spacing           map[string]string `json:"spacing,omitempty"`
	Radii             map[string]string `json:"radii,omitempty"`
	AnimationDefaults map[string]string `json:"animationDefaults,omitempty"`
}

var (
	reThemeTokenRef = regexp.MustCompile(`^\$\{theme\.([a-zA-Z0-9_-]+)\.([a-zA-Z0-9_-]+)\}$`)
	reSafeTokenKey  = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,63}$`)
)

// DefaultThemeConfig returns a clean sci-fi Studio default theme token palette.
func DefaultThemeConfig() ThemeConfig {
	return ThemeConfig{
		Name:    "Studio Default",
		Version: "1.0.0",
		Palette: map[string]string{
			"bg":       "#050914",
			"panel":    "#0b132b",
			"surface":  "#111c3a",
			"accent":   "#22d3ee",
			"success":  "#10b981",
			"warning":  "#f59e0b",
			"critical": "#ef4444",
			"text":     "#f8fafc",
			"muted":    "#94a3b8",
		},
		Typography: map[string]string{
			"fontFamily": "tech-mono",
			"titleSize":  "16",
			"labelSize":  "13",
		},
		Spacing: map[string]string{
			"padding": "12",
			"gap":     "16",
		},
		Radii: map[string]string{
			"panelChamfer": "12",
			"cornerRadius": "6",
		},
		AnimationDefaults: map[string]string{
			"speed":  "2.4",
			"tracer": "3.0",
		},
	}
}

func validateThemeConfig(t ThemeConfig) error {
	checkMap := func(cat string, m map[string]string) error {
		if len(m) > 128 {
			return fmt.Errorf("theme category %q exceeds max 128 tokens", cat)
		}
		for k, v := range m {
			if !reSafeTokenKey.MatchString(k) {
				return fmt.Errorf("invalid theme token key %q in %s", k, cat)
			}
			if len(v) > 256 || strings.ContainsAny(v, "<>") {
				return fmt.Errorf("invalid theme token value for %s.%s", cat, k)
			}
		}
		return nil
	}
	if err := checkMap("palette", t.Palette); err != nil {
		return err
	}
	if err := checkMap("typography", t.Typography); err != nil {
		return err
	}
	if err := checkMap("spacing", t.Spacing); err != nil {
		return err
	}
	if err := checkMap("radii", t.Radii); err != nil {
		return err
	}
	if err := checkMap("animationDefaults", t.AnimationDefaults); err != nil {
		return err
	}
	return nil
}

// ResolveToken resolves a "${theme.<category>.<key>}" expression against ThemeConfig.
func (t *ThemeConfig) ResolveToken(expr string) (string, bool) {
	if t == nil {
		return "", false
	}
	m := reThemeTokenRef.FindStringSubmatch(strings.TrimSpace(expr))
	if len(m) != 3 {
		return "", false
	}
	cat, key := strings.ToLower(m[1]), m[2]
	switch cat {
	case "palette", "colors":
		v, ok := t.Palette[key]
		return v, ok
	case "typography", "fonts":
		v, ok := t.Typography[key]
		return v, ok
	case "spacing":
		v, ok := t.Spacing[key]
		return v, ok
	case "radii", "radius":
		v, ok := t.Radii[key]
		return v, ok
	case "animationdefaults", "animation":
		v, ok := t.AnimationDefaults[key]
		return v, ok
	}
	return "", false
}

// GetTheme returns the active Scene ThemeConfig (or a default copy if not yet initialized).
func (s *Scene) GetTheme() ThemeConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.theme == nil {
		return DefaultThemeConfig()
	}
	return *DeepCopyTheme(s.theme)
}

// SetTheme replaces the active Scene ThemeConfig and optionally reapplies bound tokens across all objects.
func (s *Scene) SetTheme(theme ThemeConfig, applyNow bool) (ThemeConfig, int, error) {
	if err := validateThemeConfig(theme); err != nil {
		return ThemeConfig{}, 0, err
	}
	if strings.TrimSpace(theme.Name) == "" {
		theme.Name = "Custom Theme"
	}
	if strings.TrimSpace(theme.Version) == "" {
		theme.Version = "1.0.0"
	}
	s.mu.Lock()
	s.theme = DeepCopyTheme(&theme)
	updated := 0
	if applyNow {
		updated = s.applyThemeTokensLocked()
	}
	s.revision++
	out := *DeepCopyTheme(s.theme)
	s.mu.Unlock()
	s.RecordHistory()
	return out, updated, nil
}

// UpdateThemeTokens merges token updates into a specific theme category and optionally reapplies bound objects.
func (s *Scene) UpdateThemeTokens(category string, tokens map[string]string, applyNow bool) (ThemeConfig, int, error) {
	if len(tokens) == 0 {
		return ThemeConfig{}, 0, errors.New("at least one theme token update is required")
	}
	cat := strings.ToLower(strings.TrimSpace(category))
	switch cat {
	case "", "palette", "colors", "typography", "fonts", "spacing", "radii", "radius", "animationdefaults", "animation":
	default:
		return ThemeConfig{}, 0, fmt.Errorf("unsupported theme category %q (expected palette, typography, spacing, radii, or animationDefaults)", category)
	}

	s.mu.Lock()
	if s.theme == nil {
		def := DefaultThemeConfig()
		s.theme = &def
	}
	cp := *DeepCopyTheme(s.theme)
	var target *map[string]string
	switch cat {
	case "", "palette", "colors":
		if cp.Palette == nil {
			cp.Palette = make(map[string]string)
		}
		target = &cp.Palette
	case "typography", "fonts":
		if cp.Typography == nil {
			cp.Typography = make(map[string]string)
		}
		target = &cp.Typography
	case "spacing":
		if cp.Spacing == nil {
			cp.Spacing = make(map[string]string)
		}
		target = &cp.Spacing
	case "radii", "radius":
		if cp.Radii == nil {
			cp.Radii = make(map[string]string)
		}
		target = &cp.Radii
	case "animationdefaults", "animation":
		if cp.AnimationDefaults == nil {
			cp.AnimationDefaults = make(map[string]string)
		}
		target = &cp.AnimationDefaults
	}
	for k, v := range tokens {
		(*target)[k] = v
	}
	if err := validateThemeConfig(cp); err != nil {
		s.mu.Unlock()
		return ThemeConfig{}, 0, err
	}
	if strings.TrimSpace(cp.Name) == "" {
		cp.Name = "Custom Theme"
	}
	if strings.TrimSpace(cp.Version) == "" {
		cp.Version = "1.0.0"
	}
	s.theme = DeepCopyTheme(&cp)
	updated := 0
	if applyNow {
		updated = s.applyThemeTokensLocked()
	}
	s.revision++
	out := *DeepCopyTheme(s.theme)
	s.mu.Unlock()
	s.RecordHistory()
	return out, updated, nil
}

// BindObjectThemeTokens attaches property -> "${theme.cat.key}" bindings to a node or lite effect and resolves them immediately.
func (s *Scene) BindObjectThemeTokens(objType SelectionType, id StringID, bindings map[string]string) (int, error) {
	if len(bindings) == 0 {
		return 0, errors.New("token bindings cannot be empty")
	}
	for prop, expr := range bindings {
		if strings.TrimSpace(prop) == "" || !reThemeTokenRef.MatchString(strings.TrimSpace(expr)) {
			return 0, fmt.Errorf("invalid token binding %q -> %q (expected ${theme.<category>.<key>})", prop, expr)
		}
	}
	s.mu.Lock()
	switch objType {
	case SelectionNode:
		n, ok := s.nodes[id]
		if !ok {
			s.mu.Unlock()
			return 0, fmt.Errorf("node %q not found", id)
		}
		if n.TokenBindings == nil {
			n.TokenBindings = make(map[string]string)
		}
		for k, v := range bindings {
			n.TokenBindings[k] = strings.TrimSpace(v)
		}
		s.nodes[id] = n
	case SelectionLite:
		le, ok := s.liteEffects[id]
		if !ok {
			s.mu.Unlock()
			return 0, fmt.Errorf("lite effect %q not found", id)
		}
		if le.TokenBindings == nil {
			le.TokenBindings = make(map[string]string)
		}
		for k, v := range bindings {
			le.TokenBindings[k] = strings.TrimSpace(v)
		}
		s.liteEffects[id] = le
	default:
		s.mu.Unlock()
		return 0, fmt.Errorf("theme token bindings unsupported for object type %q", objType)
	}
	updated := s.applyThemeTokensLocked()
	s.revision++
	s.mu.Unlock()
	s.RecordHistory()
	return updated, nil
}

// ApplyThemeTokens resolves and applies all active TokenBindings across nodes and lite effects.
func (s *Scene) ApplyThemeTokens() int {
	s.mu.Lock()
	updated := s.applyThemeTokensLocked()
	if updated > 0 {
		s.revision++
	}
	s.mu.Unlock()
	if updated > 0 {
		s.RecordHistory()
	}
	return updated
}

func (s *Scene) applyThemeTokensLocked() int {
	if s.theme == nil {
		return 0
	}
	updated := 0
	for _, id := range s.nodeIDs {
		n, ok := s.nodes[id]
		if !ok || len(n.TokenBindings) == 0 {
			continue
		}
		changed := false
		for prop, expr := range n.TokenBindings {
			val, found := s.theme.ResolveToken(expr)
			if !found {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(prop)) {
			case "fill", "fillcolor":
				if n.Fill != val {
					n.Fill = val
					n.FillColor = val
					changed = true
				}
			case "stroke", "strokecolor":
				if n.Stroke != val {
					n.Stroke = val
					n.StrokeColor = val
					changed = true
				}
			case "textcolor":
				if n.TextColor != val {
					n.TextColor = val
					changed = true
				}
			case "strokewidth":
				if num, err := strconv.ParseFloat(val, 64); err == nil && num >= 0 {
					n.StrokeWidth = num
					changed = true
				}
			case "fontsize":
				if num, err := strconv.ParseFloat(val, 64); err == nil && num >= 6 {
					n.FontSize = num
					changed = true
				}
			}
		}
		if changed {
			s.nodes[id] = n
			updated++
		}
	}
	for _, id := range s.liteEffectOrder {
		le, ok := s.liteEffects[id]
		if !ok || len(le.TokenBindings) == 0 {
			continue
		}
		changed := false
		for prop, expr := range le.TokenBindings {
			val, found := s.theme.ResolveToken(expr)
			if !found {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(prop)) {
			case "color":
				if le.Color != val {
					le.Color = val
					changed = true
				}
			case "bgcolor":
				if le.BgColor != val {
					le.BgColor = val
					changed = true
				}
			case "bordercolor":
				if le.BorderColor != val {
					le.BorderColor = val
					changed = true
				}
			case "speed":
				if num, err := strconv.ParseFloat(val, 64); err == nil && num > 0 {
					le.Speed = num
					changed = true
				}
			case "fontsize":
				if num, err := strconv.ParseFloat(val, 64); err == nil && num >= 8 {
					le.FontSize = num
					changed = true
				}
			case "fontfamily":
				if le.FontFamily != val {
					le.FontFamily = val
					changed = true
				}
			}
		}
		if changed {
			s.liteEffects[id] = le
			updated++
		}
	}
	return updated
}
