// Package recoverycheck implements lightweight, pure-Go automated CI checks for
// the permanent docs/ai-recovery/ knowledge base (AGENTS.md §22).
// Note: Automated checks establish structural, link, path, ID, and live-registry
// consistency; semantic accuracy still requires source verification during review.
package recoverycheck

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
	"gitea.seaoffate.net/blackgrape/svg-animator/skills"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolving repo root: %v", err)
	}
	return abs
}

func recoveryRoot(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoRoot(t), "docs", "ai-recovery")
}

func TestRecoveryKBRequiredDocumentsExist(t *testing.T) {
	root := recoveryRoot(t)
	required := []string{
		"README.md",
		"MASTER.md",
		"CURRENT-STATE.md",
		"SYSTEM-MAP.md",
		"DATABASES.md",
		"INTERFACES.md",
		"DEPENDENCIES.md",
		"DECISIONS.md",
		"FUTURE-PLANS.md",
		"TODO.md",
		"OPERATIONS.md",
		"VERIFICATION.md",
		"CHANGELOG.md",
		"applications/INDEX.md",
		"databases/INDEX.md",
		"interfaces/INDEX.md",
		"decisions/INDEX.md",
		"procedures/INDEX.md",
	}
	for _, rel := range required {
		full := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err != nil {
			t.Errorf("missing required recovery document: docs/ai-recovery/%s (%v)", rel, err)
			continue
		}
		if info.Size() < 80 {
			t.Errorf("recovery document unexpectedly empty/tiny: docs/ai-recovery/%s (%d bytes)", rel, info.Size())
		}
	}
}

var reRelLink = regexp.MustCompile(`\[[^\]]+\]\(([^)#:\s]+)(?:#[^)\s]*)?\)`)

func TestRecoveryKBRelativeLinksResolve(t *testing.T) {
	root := recoveryRoot(t)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return walkErr
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		dir := filepath.Dir(p)
		for _, m := range reRelLink.FindAllStringSubmatch(string(raw), -1) {
			target := strings.TrimSpace(m[1])
			if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			resolved := filepath.Clean(filepath.Join(dir, filepath.FromSlash(target)))
			if _, serr := os.Stat(resolved); serr != nil {
				relDoc, _ := filepath.Rel(root, p)
				t.Errorf("broken relative link in docs/ai-recovery/%s: %q -> %s (%v)", filepath.ToSlash(relDoc), target, resolved, serr)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
}

func TestRecoveryKBSubdirectoryIndexCoverage(t *testing.T) {
	root := recoveryRoot(t)
	subdirs := []string{"applications", "databases", "interfaces", "decisions", "procedures"}
	for _, sub := range subdirs {
		subPath := filepath.Join(root, sub)
		idxBytes, err := os.ReadFile(filepath.Join(subPath, "INDEX.md"))
		if err != nil {
			t.Errorf("reading %s/INDEX.md: %v", sub, err)
			continue
		}
		idxTxt := string(idxBytes)
		entries, err := os.ReadDir(subPath)
		if err != nil {
			t.Errorf("ReadDir(%s): %v", sub, err)
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "INDEX.md" {
				continue
			}
			if !strings.Contains(idxTxt, e.Name()) {
				t.Errorf("document %s/%s is not linked in %s/INDEX.md", sub, e.Name(), sub)
			}
		}
	}
}

var reBacktickRepoPath = regexp.MustCompile("`((?:cmd|internal|pkg|skills|docs|scripts|packaging|examples)/[A-Za-z0-9._/-]+)`")

func TestRecoveryKBReferencedSourcePathsExist(t *testing.T) {
	repo := repoRoot(t)
	root := recoveryRoot(t)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return walkErr
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range reBacktickRepoPath.FindAllStringSubmatch(string(raw), -1) {
			candidate := strings.TrimSuffix(m[1], "/")
			// Skip deliberate globs or placeholder paths
			if strings.ContainsAny(candidate, "*{}<>") || strings.HasSuffix(candidate, "/...") {
				continue
			}
			full := filepath.Join(repo, filepath.FromSlash(candidate))
			if _, serr := os.Stat(full); serr != nil {
				relDoc, _ := filepath.Rel(root, p)
				t.Errorf("stale or missing repo path referenced in docs/ai-recovery/%s: `%s`", filepath.ToSlash(relDoc), candidate)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
}

func TestRecoveryKBApplicationTemplateSections(t *testing.T) {
	appsDir := filepath.Join(recoveryRoot(t), "applications")
	requiredFields := []string{
		"**Purpose:**",
		"**Status:**",
		"**Ownership:**",
		"**Entrypoints:**",
		"**Primary source files:**",
		"**Important types/interfaces:**",
		"**Inputs:**",
		"**Outputs:**",
		"**State/persistence:**",
		"**Dependencies:**",
		"**Called by:**",
		"**Calls:**",
		"**Failure modes:**",
		"**Security boundaries:**",
		"**Tests:**",
		"**Known limitations:**",
		"**Related documents:**",
	}
	entries, err := os.ReadDir(appsDir)
	if err != nil {
		t.Fatalf("ReadDir(applications): %v", err)
	}
	checked := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "INDEX.md" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(appsDir, e.Name()))
		if err != nil {
			t.Errorf("reading applications/%s: %v", e.Name(), err)
			continue
		}
		txt := string(raw)
		for _, field := range requiredFields {
			if !strings.Contains(txt, field) {
				t.Errorf("applications/%s missing required template field %s", e.Name(), field)
			}
		}
		checked++
	}
	if checked < 10 {
		t.Fatalf("expected >=10 subsystem documents in applications/, checked %d", checked)
	}
}

var reTodoID = regexp.MustCompile("(?m)^\\|\\s*`(TODO-[A-Z0-9]+-[0-9]+)`\\s*\\|")

func TestRecoveryKBNoDuplicateTaskIDs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(recoveryRoot(t), "TODO.md"))
	if err != nil {
		t.Fatalf("reading TODO.md: %v", err)
	}
	seen := map[string]int{}
	for _, m := range reTodoID.FindAllStringSubmatch(string(raw), -1) {
		id := m[1]
		seen[id]++
		if seen[id] > 1 {
			t.Errorf("duplicate task ID in TODO.md: %s", id)
		}
	}
	if len(seen) < 5 {
		t.Fatalf("expected >=5 TODO items in TODO.md, found %d", len(seen))
	}
}

func TestRecoveryKBLiveEngineSkillParityAndPublicIsolation(t *testing.T) {
	repo := repoRoot(t)
	root := recoveryRoot(t)

	// 1. Public skill bundle MUST NOT embed docs/ai-recovery/
	_ = fs.WalkDir(skills.FS, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if strings.Contains(strings.ToLower(p), "ai-recovery") {
			t.Errorf("internal recovery KB path leaked into public embedded skills.FS: %s", p)
		}
		return nil
	})

	// 2. Live Go engine skill count & MCP tool count match documented counts
	skillCount := len(enginewf.ListSkills(""))
	mcpCount := len(appwf.MCPToolCatalog())
	restDoc, err := os.ReadFile(filepath.Join(root, "interfaces", "rest-api.md"))
	if err != nil {
		t.Fatalf("reading interfaces/rest-api.md: %v", err)
	}
	restTxt := string(restDoc)
	wantSkills := fmt.Sprintf("%d skills", skillCount)
	wantMCP := fmt.Sprintf("%d MCP tools", mcpCount)
	if !strings.Contains(restTxt, wantSkills) {
		t.Errorf("interfaces/rest-api.md skill count out of sync with live engine (expected %q)", wantSkills)
	}
	if !strings.Contains(restTxt, wantMCP) {
		t.Errorf("interfaces/rest-api.md MCP tool count out of sync with live engine (expected %q)", wantMCP)
	}

	// 3. Every /api/agent/v1/* route registered in internal/web/agent_api.go is documented in interfaces/rest-api.md
	agentSrc, err := os.ReadFile(filepath.Join(repo, "internal", "web", "agent_api.go"))
	if err != nil {
		t.Fatalf("reading agent_api.go: %v", err)
	}
	reHandle := regexp.MustCompile(`mux\.HandleFunc\("(/api/agent/v1/[^"]+)"`)
	for _, m := range reHandle.FindAllStringSubmatch(string(agentSrc), -1) {
		route := strings.TrimSuffix(m[1], "/")
		if !strings.Contains(restTxt, route) {
			t.Errorf("live route %q in internal/web/agent_api.go missing from docs/ai-recovery/interfaces/rest-api.md", m[1])
		}
	}

	// 4. Every MCP tool in live MCPToolCatalog() is documented in interfaces/mcp-and-agent-skill.md
	mcpDoc, err := os.ReadFile(filepath.Join(root, "interfaces", "mcp-and-agent-skill.md"))
	if err != nil {
		t.Fatalf("reading interfaces/mcp-and-agent-skill.md: %v", err)
	}
	mcpTxt := string(mcpDoc)
	for _, tool := range appwf.MCPToolCatalog() {
		if !strings.Contains(mcpTxt, tool.Name) {
			t.Errorf("live MCP tool %q missing from docs/ai-recovery/interfaces/mcp-and-agent-skill.md", tool.Name)
		}
	}

	// 5. Every SQLite CREATE TABLE in internal/db/sqlite.go and internal/workflow/store.go is documented in DATABASES.md
	dbDocBytes, err := os.ReadFile(filepath.Join(root, "DATABASES.md"))
	if err != nil {
		t.Fatalf("reading DATABASES.md: %v", err)
	}
	dbDocTxt := string(dbDocBytes)
	reTable := regexp.MustCompile(`CREATE TABLE IF NOT EXISTS\s+([a-zA-Z0-9_]+)`)
	for _, srcRel := range []string{"internal/db/sqlite.go", "internal/workflow/store.go"} {
		srcBytes, rerr := os.ReadFile(filepath.Join(repo, filepath.FromSlash(srcRel)))
		if rerr != nil {
			t.Fatalf("reading %s: %v", srcRel, rerr)
		}
		for _, m := range reTable.FindAllStringSubmatch(string(srcBytes), -1) {
			tbl := m[1]
			if !strings.Contains(dbDocTxt, "`"+tbl+"`") {
				t.Errorf("SQLite table %q in %s is missing from docs/ai-recovery/DATABASES.md", tbl, srcRel)
			}
		}
	}

	// 6. No leaked secret tokens or private keys anywhere in docs/ai-recovery/
	reSecret := regexp.MustCompile(`(svawf_[0-9a-f]{32,}|ghp_[A-Za-z0-9]{20,}|BEGIN [A-Z ]*PRIVATE KEY)`)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return walkErr
		}
		b, rerr := os.ReadFile(p)
		if rerr == nil && reSecret.Match(b) {
			rel, _ := filepath.Rel(root, p)
			t.Errorf("potential secret/private key material detected in docs/ai-recovery/%s", filepath.ToSlash(rel))
		}
		return nil
	})
}
