package applets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

func init() {
	engineai.RegisterAppletParamValidator(func(appletID string, params map[string]any) error {
		a, ok := DefaultRegistry().Get(appletID)
		if !ok {
			return &AppletError{
				Code:    ErrCodeNotFound,
				Field:   "appletId",
				Message: fmt.Sprintf("compiled applet %q is not registered", appletID),
			}
		}
		if params != nil {
			if _, err := a.ValidateParams(params); err != nil {
				return err
			}
		}
		return nil
	})
	scene.RegisterAIAppletInvoker(func(s *scene.Scene, rawParams map[string]any) (string, error) {
		rawBytes, err := json.Marshal(rawParams)
		if err != nil {
			return "", fmt.Errorf("encoding AI applet params: %w", err)
		}
		var req InvokeRequest
		if err := json.Unmarshal(rawBytes, &req); err != nil {
			return "", fmt.Errorf("decoding AI applet invocation: %w", err)
		}
		if strings.TrimSpace(req.AppletID) == "" && rawParams != nil {
			if alt, ok := rawParams["applet"].(string); ok && strings.TrimSpace(alt) != "" {
				req.AppletID = strings.TrimSpace(alt)
			}
		}
		res, err := DefaultRegistry().Invoke(s, req)
		if err != nil {
			return "", err
		}
		if res == nil {
			return "", nil
		}
		return string(res.GroupID), nil
	})
}

// Registry manages all registered compiled Go applets with explicit safety and boundary checks.
type Registry struct {
	mu      sync.RWMutex
	applets map[string]Applet
}

// NewRegistry creates an empty compiled Go applet registry.
func NewRegistry() *Registry {
	return &Registry{
		applets: make(map[string]Applet),
	}
}

var (
	defaultOnce sync.Once
	defaultReg  *Registry
)

// DefaultRegistry returns the singleton built-in compiled Go applet registry.
func DefaultRegistry() *Registry {
	defaultOnce.Do(func() {
		r := NewRegistry()
		for _, a := range []Applet{
			NewCPUServerStatusApplet(),
			NewNetworkLinkStatusApplet(),
			NewServerRackStatusApplet(),
		} {
			if err := r.Register(a); err != nil {
				panic(fmt.Sprintf("failed to register built-in applet %q: %v", a.Manifest().ID, err))
			}
		}
		defaultReg = r
	})
	return defaultReg
}

// Register registers a compiled Go applet after validating its manifest contract.
func (r *Registry) Register(a Applet) error {
	if r == nil {
		return errors.New("registry is nil")
	}
	if a == nil {
		return errors.New("applet is nil")
	}
	m := a.Manifest()
	id := strings.TrimSpace(m.ID)
	if !reAppletID.MatchString(id) {
		return fmt.Errorf("invalid applet id %q: must match %s", m.ID, reAppletID.String())
	}
	if strings.TrimSpace(m.Version) == "" || strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("applet %q must declare non-empty name and version", id)
	}
	if strings.TrimSpace(m.SchemaVersion) == "" {
		return fmt.Errorf("applet %q must declare schemaVersion", id)
	}
	seenParam := make(map[string]bool, len(m.Parameters))
	for _, p := range m.Parameters {
		pn := strings.TrimSpace(p.Name)
		if pn == "" || seenParam[pn] {
			return fmt.Errorf("applet %q has empty or duplicate parameter %q", id, p.Name)
		}
		seenParam[pn] = true
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.applets[id]; exists {
		return fmt.Errorf("applet %q is already registered", id)
	}
	r.applets[id] = a
	return nil
}

// Get looks up a registered applet by ID.
func (r *Registry) Get(id string) (Applet, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.applets[strings.TrimSpace(id)]
	return a, ok
}

// Manifest returns a registered applet's self-describing manifest by ID.
func (r *Registry) Manifest(id string) (AppletManifest, bool) {
	a, ok := r.Get(id)
	if !ok {
		return AppletManifest{}, false
	}
	return a.Manifest(), true
}

// List returns all registered applet manifests sorted deterministically by ID.
func (r *Registry) List() []AppletManifest {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	ids := make([]string, 0, len(r.applets))
	for id := range r.applets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]AppletManifest, 0, len(ids))
	for _, id := range ids {
		out = append(out, r.applets[id].Manifest())
	}
	r.mu.RUnlock()
	return out
}

// Validate validates raw input parameters for the specified applet without mutating any scene.
func (r *Registry) Validate(id string, raw map[string]any) (map[string]any, error) {
	a, ok := r.Get(id)
	if !ok {
		return nil, &AppletError{
			Code:    ErrCodeNotFound,
			Field:   "appletId",
			Message: fmt.Sprintf("compiled applet %q is not registered", id),
		}
	}
	return a.ValidateParams(raw)
}

// Invoke validates inputs, executes the compiled Go applet against sc within bounded invariants,
// optionally compiles and validates SVG output, and returns typed InvokeResult metadata.
func (r *Registry) Invoke(sc *scene.Scene, req InvokeRequest) (res *InvokeResult, retErr error) {
	if sc == nil {
		return nil, &AppletError{
			Code:    ErrCodeExecutionFailed,
			Field:   "scene",
			Message: "target scene cannot be nil",
		}
	}
	appletID := strings.TrimSpace(req.AppletID)
	a, ok := r.Get(appletID)
	if !ok {
		return nil, &AppletError{
			Code:    ErrCodeNotFound,
			Field:   "appletId",
			Message: fmt.Sprintf("compiled applet %q is not registered", appletID),
		}
	}

	mode := InvokeMode(strings.ToLower(strings.TrimSpace(string(req.Mode))))
	if mode == "" {
		mode = ModeUpsert
	}
	switch mode {
	case ModeUpsert, ModeCreate, ModeUpdate:
	default:
		return nil, &AppletError{
			Code:    ErrCodeInvalidParam,
			Field:   "mode",
			Message: fmt.Sprintf("unsupported invocation mode %q (allowed: upsert, create, update)", req.Mode),
		}
	}
	req.Mode = mode
	req.AppletID = appletID

	if strings.TrimSpace(req.InstanceName) != "" {
		cleanInst := strings.TrimSpace(req.InstanceName)
		if !reSafeInst.MatchString(cleanInst) {
			return nil, &AppletError{
				Code:    ErrCodeInvalidParam,
				Field:   "instanceName",
				Message: fmt.Sprintf("invalid instanceName %q: must match %s", req.InstanceName, reSafeInst.String()),
			}
		}
		req.InstanceName = cleanInst
	}

	rawParams := req.Params
	if prep, ok := a.(SceneParamPreparer); ok {
		rawParams = prep.PrepareParamsForScene(sc, req)
	}
	validatedParams, err := a.ValidateParams(rawParams)
	if err != nil {
		return nil, err
	}
	req.Params = validatedParams

	beforeSnap := sc.GetSnapshot()
	beforeSel := sc.GetSelection()
	restoreScene := func() {
		sc.SetFromSnapshot(beforeSnap)
		switch {
		case beforeSel.Type == scene.SelectionNone || beforeSel.Type == "":
			sc.ClearSelection()
		case beforeSel.Type == scene.SelectionGroup || len(beforeSel.Items) <= 1:
			_, _ = sc.SetSelection(beforeSel.Type, beforeSel.ID)
		default:
			prim := scene.SelectionItem{Type: beforeSel.Type, ID: beforeSel.ID}
			_, _ = sc.SetMultiSelection(beforeSel.Items, &prim)
		}
	}

	defer func() {
		if rec := recover(); rec != nil {
			restoreScene()
			res = nil
			retErr = &AppletError{
				Code:    ErrCodeExecutionFailed,
				Message: fmt.Sprintf("panic recovered inside compiled applet %q: %v", appletID, rec),
			}
		} else if retErr != nil {
			restoreScene()
		}
	}()

	res, err = a.Apply(sc, req)
	if err != nil {
		return nil, err
	}
	if req.CompileSVG || req.DTSafe {
		svgStr, cerr := sc.CompileSVG(scene.SVGCompileOptions{
			DTSafeMode:    req.DTSafe,
			IncludeBgRect: true,
		})
		if cerr != nil {
			return nil, &AppletError{
				Code:    ErrCodeExecutionFailed,
				Message: fmt.Sprintf("SVG compilation after applet %q failed: %v", appletID, cerr),
			}
		}
		if req.DTSafe {
			if dtErr := scene.ValidateDTSafeSceneSVG([]byte(svgStr)); dtErr != nil {
				return nil, &AppletError{
					Code:    ErrCodeExecutionFailed,
					Message: fmt.Sprintf("DT-safe validation after applet %q failed: %v", appletID, dtErr),
				}
			}
		}
		sum := sha256.Sum256([]byte(svgStr))
		res.SVG = svgStr
		res.SVGSHA256 = hex.EncodeToString(sum[:])
	}
	res.Revision = sc.Revision()
	return res, nil
}

// Preview renders an isolated, non-mutating Go-authoritative SVG preview inside a temporary Scene.
// baseScene is only read (never mutated); omitted parameters for an existing matching instance in baseScene
// are preserved during preview compilation so edit previews accurately match update behaviour.
func (r *Registry) Preview(baseScene *scene.Scene, req InvokeRequest) (*PreviewResult, error) {
	appletID := strings.TrimSpace(req.AppletID)
	if appletID == "" {
		return nil, &AppletError{
			Code:    ErrCodeInvalidParam,
			Field:   "appletId",
			Message: "appletId is required for preview",
		}
	}
	a, ok := r.Get(appletID)
	if !ok {
		return nil, &AppletError{
			Code:    ErrCodeNotFound,
			Field:   "appletId",
			Message: fmt.Sprintf("compiled applet %q is not registered", appletID),
		}
	}

	tmp := scene.NewScene()
	mergedParams := make(map[string]any, len(req.Params))
	for k, v := range req.Params {
		mergedParams[k] = v
	}

	if baseScene != nil {
		tmp.SetCanvas(baseScene.Canvas())
		cleanInst := strings.TrimSpace(req.InstanceName)
		normMode := InvokeMode(strings.ToLower(strings.TrimSpace(string(req.Mode))))
		if normMode == ModeUpdate || normMode == ModeUpsert || normMode == "" {
			if prep, ok := a.(SceneParamPreparer); ok {
				prepReq := req
				prepReq.Mode = ModeUpdate
				mergedParams = prep.PrepareParamsForScene(baseScene, prepReq)
			} else if cleanInst != "" {
				if existingGrp, found := findAppletGroup(baseScene, appletID, cleanInst); found && existingGrp.Metadata != nil {
					if storedRaw, ok := existingGrp.Metadata["appletParams"].(map[string]any); ok {
						combined := make(map[string]any, len(storedRaw)+len(mergedParams))
						for k, v := range storedRaw {
							combined[k] = v
						}
						for k, v := range mergedParams {
							combined[k] = v
						}
						mergedParams = combined
					}
				}
			}
		}
	}

	previewReq := InvokeRequest{
		AppletID:      appletID,
		Mode:          ModeCreate,
		InstanceName:  req.InstanceName,
		Params:        mergedParams,
		ResizeCanvas:  req.ResizeCanvas,
		DTSafe:        req.DTSafe,
		CompileSVG:    false,
		MetricBinding: req.MetricBinding,
	}
	res, err := r.Invoke(tmp, previewReq)
	if err != nil {
		return nil, err
	}

	svgStr, cerr := tmp.CompileSVG(scene.SVGCompileOptions{
		WidgetIsolated: true,
		InstancePrefix: "applet_prev_",
		DTSafeMode:     req.DTSafe,
		IncludeBgRect:  true,
	})
	if cerr != nil {
		return nil, &AppletError{
			Code:    ErrCodeExecutionFailed,
			Message: fmt.Sprintf("preview SVG compilation for applet %q failed: %v", appletID, cerr),
		}
	}
	if req.DTSafe {
		if dtErr := scene.ValidateDTSafeSceneSVG([]byte(svgStr)); dtErr != nil {
			return nil, &AppletError{
				Code:    ErrCodeExecutionFailed,
				Message: fmt.Sprintf("DT-safe validation for preview %q failed: %v", appletID, dtErr),
			}
		}
	}
	sum := sha256.Sum256([]byte(svgStr))
	res.SVG = svgStr
	res.SVGSHA256 = hex.EncodeToString(sum[:])

	cv := tmp.Canvas()
	cw, ch := cv.Width, cv.Height
	if cw <= 0 {
		cw = 1280
	}
	if ch <= 0 {
		ch = 720
	}

	warnings := append([]string(nil), res.Warnings...)
	offCanvas := false
	if minX, minY, maxX, maxY, bErr := tmp.ComputeGroupBounds(res.GroupID, cw, ch); bErr == nil {
		// ComputeGroupBounds returns normalized canvas percentages [0..100].
		if minX < -0.5 || minY < -0.5 || maxX > 100.5 || maxY > 100.5 {
			offCanvas = true
			warnings = append(warnings, fmt.Sprintf("Placement extends outside canvas (%.0f×%.0f); adjust X/Y or enable Resize Canvas to Fit.", cw, ch))
		}
	}

	normParams, _ := r.Validate(appletID, mergedParams)

	return &PreviewResult{
		Result:           res,
		SVG:              res.SVG,
		SVGSHA256:        res.SVGSHA256,
		NormalizedParams: normParams,
		CanvasWidth:      cw,
		CanvasHeight:     ch,
		OffCanvas:        offCanvas,
		Warnings:         warnings,
	}, nil
}
