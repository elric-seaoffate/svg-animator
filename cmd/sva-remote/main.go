// Command sva-remote is a lightweight, zero-dependency, cross-platform Go CLI
// client for driving a remote SVG Animator Studio service from AI agents
// (Antigrav, Claude Code, Gemini CLI) or ordinary shells without requiring a
// Go compiler, Python, Bash, WSL, or a local SVG Animator source checkout.
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"syscall"
	"time"
)

var (
	ClientVersion = "1.4.1"
	GitCommit     = "dev"
)

type remoteClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newRemoteClient(baseURL, token string, timeout time.Duration) (*remoteClient, error) {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if u == "" {
		return nil, errors.New("remote server URL is required (--url or SVA_REMOTE_URL)")
	}
	parsed, err := url.Parse(u)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid server URL %q (must be http:// or https://)", baseURL)
	}
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	baseScheme := strings.ToLower(parsed.Scheme)
	baseHost := strings.ToLower(parsed.Host)
	client := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
			targetScheme := strings.ToLower(req.URL.Scheme)
			targetHost := strings.ToLower(req.URL.Host)
			if baseScheme == "https" && targetScheme != "https" {
				return fmt.Errorf("refusing redirect scheme downgrade from https to %s", targetScheme)
			}
			if targetScheme != baseScheme || targetHost != baseHost {
				req.Header.Del("Authorization")
			}
			return nil
		},
	}
	return &remoteClient{
		baseURL: u,
		token:   strings.TrimSpace(token),
		http:    client,
	}, nil
}

func (c *remoteClient) do(ctx context.Context, method, path string, body []byte, contentType string) (*http.Response, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	baseParsed, _ := url.Parse(c.baseURL)
	fullURL := path
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		targetParsed, perr := url.Parse(path)
		if perr != nil || baseParsed == nil ||
			!strings.EqualFold(targetParsed.Scheme, baseParsed.Scheme) ||
			!strings.EqualFold(targetParsed.Host, baseParsed.Host) {
			return nil, fmt.Errorf("refusing request to cross-origin URL %q (must match configured server %s)", path, c.baseURL)
		}
		fullURL = targetParsed.String()
	} else {
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		fullURL = c.baseURL + path
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, rdr)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("User-Agent", "sva-remote/"+ClientVersion)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	return c.http.Do(req)
}

func (c *remoteClient) doJSON(ctx context.Context, method, path string, payload any) (int, []byte, http.Header, error) {
	var body []byte
	var ct string
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return 0, nil, nil, err
		}
		ct = "application/json"
	}
	resp, err := c.do(ctx, method, path, body, ct)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	const maxAPIJSONBytes = 64 * 1024 * 1024
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, maxAPIJSONBytes+1))
	if rerr != nil {
		return resp.StatusCode, nil, resp.Header, rerr
	}
	if int64(len(raw)) > maxAPIJSONBytes {
		return resp.StatusCode, nil, resp.Header, fmt.Errorf("API response exceeded %d MiB safety limit", maxAPIJSONBytes/(1024*1024))
	}
	return resp.StatusCode, raw, resp.Header, nil
}

// downloadAtomic streams an HTTP response body into a temporary file alongside
// outPath, verifies any server-supplied SHA-256 header, and atomically renames
// it into place so interrupted or failed transfers never leave partial files.
func downloadAtomic(resp *http.Response, outPath string) (written int64, shaHex string, err error) {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return 0, "", err
	}
	partPath := fmt.Sprintf("%s.%d.part", outPath, time.Now().UnixNano())
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, "", err
	}
	cleanup := true
	defer func() {
		_ = f.Close()
		if cleanup {
			_ = os.Remove(partPath)
		}
	}()

	const maxDownloadBytes = 2 * 1024 * 1024 * 1024
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxDownloadBytes+1))
	if copyErr != nil {
		return 0, "", fmt.Errorf("streaming transfer interrupted: %w", copyErr)
	}
	if n > maxDownloadBytes {
		return 0, "", fmt.Errorf("artifact download exceeded 2 GiB safety limit")
	}
	if syncErr := f.Sync(); syncErr != nil {
		return 0, "", syncErr
	}
	if closeErr := f.Close(); closeErr != nil {
		return 0, "", closeErr
	}

	gotSHA := hex.EncodeToString(h.Sum(nil))
	expectedSHA := strings.TrimSpace(resp.Header.Get("X-Artifact-SHA256"))
	if expectedSHA == "" {
		expectedSHA = strings.TrimSpace(resp.Header.Get("X-Content-SHA256"))
	}
	if expectedSHA != "" && !strings.EqualFold(expectedSHA, gotSHA) {
		return 0, "", fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expectedSHA, gotSHA)
	}

	if err := os.Rename(partPath, outPath); err != nil {
		return 0, "", err
	}
	cleanup = false
	return n, gotSHA, nil
}

func loadToken(tokenFile string) (string, error) {
	if strings.TrimSpace(tokenFile) != "" {
		raw, err := os.ReadFile(strings.TrimSpace(tokenFile))
		if err != nil {
			return "", fmt.Errorf("reading token file: %w", err)
		}
		return strings.TrimSpace(string(raw)), nil
	}
	return strings.TrimSpace(os.Getenv("SVA_REMOTE_TOKEN")), nil
}

func printPrettyJSON(raw []byte) {
	var buf bytes.Buffer
	if json.Indent(&buf, raw, "", "  ") == nil {
		fmt.Println(buf.String())
		return
	}
	fmt.Println(string(raw))
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	// Parse global flags before the subcommand
	global := flag.NewFlagSet("sva-remote", flag.ContinueOnError)
	baseURL := global.String("url", os.Getenv("SVA_REMOTE_URL"), "Remote SVG Animator Studio base URL (e.g. https://svg-animator.example.com)")
	tokenFile := global.String("token-file", os.Getenv("SVA_REMOTE_TOKEN_FILE"), "Path to file containing Bearer token (never logged)")
	timeoutSec := global.Int("timeout", 120, "HTTP request timeout in seconds")
	versionFlag := global.Bool("version", false, "Print client version and exit")

	if err := global.Parse(args); err != nil {
		return 2
	}
	if *versionFlag {
		fmt.Printf("sva-remote %s (commit: %s, os/arch: %s/%s, agent-api: 1.0.0)\n", ClientVersion, GitCommit, goruntime.GOOS, goruntime.GOARCH)
		return 0
	}
	rest := global.Args()
	if len(rest) == 0 {
		printUsage()
		return 2
	}
	cmd := strings.ToLower(strings.TrimSpace(rest[0]))
	subArgs := rest[1:]

	if cmd == "version" || cmd == "-version" || cmd == "--version" {
		fmt.Printf("sva-remote %s (commit: %s, os/arch: %s/%s, agent-api: 1.0.0)\n", ClientVersion, GitCommit, goruntime.GOOS, goruntime.GOARCH)
		return 0
	}
	if cmd == "verify" {
		return cmdVerify(subArgs)
	}

	token, err := loadToken(*tokenFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	client, err := newRemoteClient(*baseURL, token, time.Duration(*timeoutSec)*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch cmd {
	case "discover":
		return cmdDiscover(ctx, client)
	case "capabilities":
		return cmdCapabilities(ctx, client, subArgs)
	case "fetch-skill":
		return cmdFetchSkill(ctx, client, subArgs)
	case "projects":
		return cmdProjects(ctx, client, subArgs)
	case "components":
		return cmdComponents(ctx, client, subArgs)
	case "workflows":
		return cmdWorkflows(ctx, client, subArgs)
	case "export", "render":
		return cmdExport(ctx, client, subArgs)
	case "download":
		return cmdDownload(ctx, client, subArgs)
	case "mcp":
		return cmdMCP(ctx, client, subArgs)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		printUsage()
		return 2
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `sva-remote — Standalone Cross-Platform SVG Animator Studio Remote Client

Usage:
  sva-remote [--url https://svg-animator.example.com] [--token-file path] [--timeout 120] <command> [args]

Commands:
  discover       Discover live server version, capabilities, skill URL/SHA-256, and storage limits
  capabilities   Retrieve workflow engine capabilities and built-in skill catalogue
  fetch-skill    Download, SHA-256 verify, and safely extract the matching svg-animator Agent Skill
  projects       List, inspect, or save SQLite Studio projects (list | get | save)
  components     List or inspect Studio reusable components (list | get)
  workflows      Manage and execute Go macro workflows (list | init | validate | execute | rerun | history | artifact)
  export         Render & stream/download svg, png, webp, apng, mp4, sva, html, widget-package, or dtpack
  download       Download a temporary artifact (/api/agent/v1/temp/{id}) atomically with SHA-256 verification
  mcp            Invoke authenticated JSON-RPC 2.0 MCP tools over HTTP (/api/agent/v1/mcp)
  verify         Validate a local SVG/PNG/WebP/MP4/ZIP artifact and optional SHA-256
  version        Print client version and platform info`)
}

func cmdDiscover(ctx context.Context, c *remoteClient) int {
	code, raw, _, err := c.doJSON(ctx, http.MethodGet, "/api/agent/v1/discovery", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "discover failed: %v\n", err)
		return 1
	}
	if code == http.StatusOK {
		printPrettyJSON(raw)
		return 0
	}
	if code == http.StatusNotFound {
		// Graceful fallback for pre-Stage 27 servers (e.g. 1.4.0-rc2)
		_, health, _, _ := c.doJSON(ctx, http.MethodGet, "/api/system/health", nil)
		_, diag, _, _ := c.doJSON(ctx, http.MethodGet, "/api/system/diagnostics", nil)
		_, wfCap, _, _ := c.doJSON(ctx, http.MethodGet, "/api/workflow/v1/capabilities", nil)
		out := map[string]any{
			"legacyServer":         true,
			"agentDiscoveryStatus": code,
			"note":                 "Server does not expose /api/agent/v1/discovery yet; showing legacy discovery endpoints.",
			"health":               json.RawMessage(health),
			"diagnostics":          json.RawMessage(diag),
			"workflowCapabilities": json.RawMessage(wfCap),
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
		return 0
	}
	fmt.Fprintf(os.Stderr, "discover failed (HTTP %d): %s\n", code, strings.TrimSpace(string(raw)))
	return 1
}

func cmdCapabilities(ctx context.Context, c *remoteClient, args []string) int {
	fs := flag.NewFlagSet("capabilities", flag.ContinueOnError)
	includeSkills := fs.Bool("skills", false, "List all built-in workflow skills")
	category := fs.String("category", "", "Filter skills by category")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	path := "/api/workflow/v1/capabilities"
	if *includeSkills {
		path = "/api/workflow/v1/skills"
		if strings.TrimSpace(*category) != "" {
			path += "?category=" + url.QueryEscape(strings.TrimSpace(*category))
		}
	}
	code, raw, _, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil || code != http.StatusOK {
		fmt.Fprintf(os.Stderr, "capabilities failed (HTTP %d): %v %s\n", code, err, strings.TrimSpace(string(raw)))
		return 1
	}
	printPrettyJSON(raw)
	return 0
}

func cmdFetchSkill(ctx context.Context, c *remoteClient, args []string) int {
	fs := flag.NewFlagSet("fetch-skill", flag.ContinueOnError)
	dest := fs.String("dest", "", "Directory to install svg-animator skill into (e.g. ~/.gemini/config/skills/svg-animator)")
	zipOnly := fs.String("zip-out", "", "Optional path to save the raw skill ZIP archive instead of extracting")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*dest) == "" && strings.TrimSpace(*zipOnly) == "" {
		fmt.Fprintln(os.Stderr, "error: specify --dest <dir> or --zip-out <file.zip>")
		return 2
	}

	resp, err := c.do(ctx, http.MethodGet, "/api/agent/v1/skill/bundle.zip", nil, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "fetch-skill failed: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "fetch-skill failed (HTTP %d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
		return 1
	}

	tmpZip := *zipOnly
	if tmpZip == "" {
		f, err := os.CreateTemp("", "sva-skill-*.zip")
		if err != nil {
			fmt.Fprintf(os.Stderr, "creating temp zip: %v\n", err)
			return 1
		}
		tmpZip = f.Name()
		_ = f.Close()
		defer os.Remove(tmpZip)
	}

	n, shaHex, err := downloadAtomic(resp, tmpZip)
	if err != nil {
		fmt.Fprintf(os.Stderr, "download skill bundle failed: %v\n", err)
		return 1
	}

	result := map[string]any{
		"skillName":    resp.Header.Get("X-Skill-Name"),
		"skillVersion": resp.Header.Get("X-Skill-Version"),
		"sizeBytes":    n,
		"sha256":       shaHex,
	}

	if strings.TrimSpace(*dest) != "" {
		targetDir, err := filepath.Abs(strings.TrimSpace(*dest))
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid dest: %v\n", err)
			return 1
		}
		extracted, err := extractSkillZipSafe(tmpZip, targetDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "extract skill failed: %v\n", err)
			return 1
		}
		result["installedDir"] = targetDir
		result["filesExtracted"] = extracted
	} else {
		result["zipPath"] = tmpZip
	}

	b, _ := json.MarshalIndent(result, "", "  ")
	fmt.Println(string(b))
	return 0
}

func extractSkillZipSafe(zipPath, targetDir string) (int, error) {
	const (
		maxSkillZipFiles      = 256
		maxSkillZipFileBytes  = 10 * 1024 * 1024 // 10 MiB per file
		maxSkillZipTotalBytes = 50 * 1024 * 1024 // 50 MiB total extracted
	)
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(absTarget, 0o755); err != nil {
		return 0, err
	}
	count := 0
	var totalBytes int64
	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return count, fmt.Errorf("symlink zip entry rejected: %q", f.Name)
		}
		rel := strings.TrimPrefix(f.Name, "svg-animator/")
		if rel == "" || strings.HasSuffix(rel, "/") {
			continue
		}
		if count >= maxSkillZipFiles {
			return count, fmt.Errorf("skill bundle exceeds maximum %d file entries", maxSkillZipFiles)
		}
		cleanRel := filepath.Clean(filepath.FromSlash(rel))
		if filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, "..") || cleanRel == "." {
			return count, fmt.Errorf("unsafe zip entry path %q", f.Name)
		}
		outPath := filepath.Join(absTarget, cleanRel)
		absOut, err := filepath.Abs(outPath)
		if err != nil || !strings.HasPrefix(absOut, absTarget+string(filepath.Separator)) {
			return count, fmt.Errorf("zip entry escapes target dir: %q", f.Name)
		}
		// Reject any pre-existing symlink along the target path
		cur := absTarget
		for _, seg := range strings.Split(filepath.ToSlash(cleanRel), "/") {
			if seg == "" || seg == "." {
				continue
			}
			cur = filepath.Join(cur, seg)
			if info, lerr := os.Lstat(cur); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
				return count, fmt.Errorf("refusing to extract through symlink %q", cur)
			}
		}
		if err := os.MkdirAll(filepath.Dir(absOut), 0o755); err != nil {
			return count, err
		}
		rc, err := f.Open()
		if err != nil {
			return count, err
		}
		data, rerr := io.ReadAll(io.LimitReader(rc, maxSkillZipFileBytes+1))
		_ = rc.Close()
		if rerr != nil {
			return count, rerr
		}
		if len(data) > maxSkillZipFileBytes {
			return count, fmt.Errorf("zip entry %q exceeds %d byte per-file limit", f.Name, maxSkillZipFileBytes)
		}
		totalBytes += int64(len(data))
		if totalBytes > maxSkillZipTotalBytes {
			return count, fmt.Errorf("skill bundle exceeds %d byte total extraction limit", maxSkillZipTotalBytes)
		}
		tmpFile, terr := os.CreateTemp(filepath.Dir(absOut), ".sva-skill-*")
		if terr != nil {
			return count, terr
		}
		tmpName := tmpFile.Name()
		_, werr := tmpFile.Write(data)
		cerr := tmpFile.Close()
		if werr != nil || cerr != nil {
			_ = os.Remove(tmpName)
			if werr != nil {
				return count, werr
			}
			return count, cerr
		}
		_ = os.Chmod(tmpName, 0o644)
		if err := os.Rename(tmpName, absOut); err != nil {
			_ = os.Remove(tmpName)
			return count, err
		}
		count++
	}
	return count, nil
}

func cmdProjects(ctx context.Context, c *remoteClient, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: sva-remote projects <list|get|save> [flags]")
		return 2
	}
	action := strings.ToLower(args[0])
	switch action {
	case "list":
		code, raw, _, err := c.doJSON(ctx, http.MethodGet, "/api/projects", nil)
		if err != nil || code != http.StatusOK {
			fmt.Fprintf(os.Stderr, "projects list failed (HTTP %d): %v %s\n", code, err, strings.TrimSpace(string(raw)))
			return 1
		}
		printPrettyJSON(raw)
		return 0
	case "get":
		fs := flag.NewFlagSet("projects get", flag.ContinueOnError)
		id := fs.Int64("id", 0, "SQLite project ID")
		if err := fs.Parse(args[1:]); err != nil || *id <= 0 {
			fmt.Fprintln(os.Stderr, "error: --id <positive integer> required")
			return 2
		}
		code, raw, _, err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/projects/get?id=%d", *id), nil)
		if err != nil || code != http.StatusOK {
			fmt.Fprintf(os.Stderr, "projects get failed (HTTP %d): %v %s\n", code, err, strings.TrimSpace(string(raw)))
			return 1
		}
		printPrettyJSON(raw)
		return 0
	case "save":
		fs := flag.NewFlagSet("projects save", flag.ContinueOnError)
		file := fs.String("file", "", "Path to ProjectRecord JSON file")
		if err := fs.Parse(args[1:]); err != nil || strings.TrimSpace(*file) == "" {
			fmt.Fprintln(os.Stderr, "error: --file <project.json> required")
			return 2
		}
		rawIn, err := os.ReadFile(strings.TrimSpace(*file))
		if err != nil {
			fmt.Fprintf(os.Stderr, "reading file: %v\n", err)
			return 1
		}
		resp, err := c.do(ctx, http.MethodPost, "/api/projects/save", rawIn, "application/json")
		if err != nil {
			fmt.Fprintf(os.Stderr, "projects save failed: %v\n", err)
			return 1
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			fmt.Fprintf(os.Stderr, "projects save failed (HTTP %d): %s\n", resp.StatusCode, strings.TrimSpace(string(out)))
			return 1
		}
		printPrettyJSON(out)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown projects action: %s\n", action)
		return 2
	}
}

func cmdComponents(ctx context.Context, c *remoteClient, args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch strings.ToLower(args[0]) {
	case "list":
		code, raw, _, err := c.doJSON(ctx, http.MethodGet, "/api/components", nil)
		if err != nil || code != http.StatusOK {
			fmt.Fprintf(os.Stderr, "components list failed (HTTP %d): %v %s\n", code, err, strings.TrimSpace(string(raw)))
			return 1
		}
		printPrettyJSON(raw)
		return 0
	case "get":
		fs := flag.NewFlagSet("components get", flag.ContinueOnError)
		id := fs.String("id", "", "Component ID")
		if err := fs.Parse(args[1:]); err != nil || strings.TrimSpace(*id) == "" {
			fmt.Fprintln(os.Stderr, "error: --id required")
			return 2
		}
		code, raw, _, err := c.doJSON(ctx, http.MethodGet, "/api/components/get?id="+url.QueryEscape(strings.TrimSpace(*id)), nil)
		if err != nil || code != http.StatusOK {
			fmt.Fprintf(os.Stderr, "components get failed (HTTP %d): %v %s\n", code, err, strings.TrimSpace(string(raw)))
			return 1
		}
		printPrettyJSON(raw)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown components action: %s\n", args[0])
		return 2
	}
}

type stringListFlag []string

func (s *stringListFlag) String() string     { return strings.Join(*s, ",") }
func (s *stringListFlag) Set(v string) error { *s = append(*s, v); return nil }

func cmdWorkflows(ctx context.Context, c *remoteClient, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: sva-remote workflows <list|init|validate|execute|rerun|history|artifact> [flags]")
		return 2
	}
	action := strings.ToLower(args[0])
	switch action {
	case "list":
		code, raw, _, err := c.doJSON(ctx, http.MethodGet, "/api/workflow/v1/projects", nil)
		if err != nil || code != http.StatusOK {
			fmt.Fprintf(os.Stderr, "workflows list failed (HTTP %d): %v %s\n", code, err, strings.TrimSpace(string(raw)))
			return 1
		}
		printPrettyJSON(raw)
		return 0

	case "init":
		fs := flag.NewFlagSet("workflows init", flag.ContinueOnError)
		proj := fs.String("project", "", "Workflow project ID slug")
		masterFile := fs.String("master", "", "Path to master.yaml / master.json")
		var childPairs stringListFlag
		fs.Var(&childPairs, "child", "Child script mapping relpath=localfile (repeatable)")
		if err := fs.Parse(args[1:]); err != nil || strings.TrimSpace(*proj) == "" || strings.TrimSpace(*masterFile) == "" {
			fmt.Fprintln(os.Stderr, "error: --project and --master are required")
			return 2
		}
		mRaw, err := os.ReadFile(*masterFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "reading master: %v\n", err)
			return 1
		}
		children := map[string]string{}
		for _, pair := range childPairs {
			parts := strings.SplitN(pair, "=", 2)
			if len(parts) != 2 {
				fmt.Fprintf(os.Stderr, "invalid --child %q (expected relpath=localfile)\n", pair)
				return 2
			}
			cRaw, err := os.ReadFile(parts[1])
			if err != nil {
				fmt.Fprintf(os.Stderr, "reading child %s: %v\n", parts[1], err)
				return 1
			}
			children[parts[0]] = string(cRaw)
		}
		payload := map[string]any{
			"projectId":    *proj,
			"masterScript": string(mRaw),
			"childScripts": children,
		}
		code, raw, _, err := c.doJSON(ctx, http.MethodPost, "/api/workflow/v1/projects", payload)
		if err != nil || (code != http.StatusCreated && code != http.StatusOK) {
			fmt.Fprintf(os.Stderr, "workflows init failed (HTTP %d): %v %s\n", code, err, strings.TrimSpace(string(raw)))
			return 1
		}
		printPrettyJSON(raw)
		return 0

	case "validate":
		fs := flag.NewFlagSet("workflows validate", flag.ContinueOnError)
		masterFile := fs.String("master", "", "Path to master.yaml")
		var childPairs stringListFlag
		fs.Var(&childPairs, "child", "Child script mapping relpath=localfile (repeatable)")
		if err := fs.Parse(args[1:]); err != nil || strings.TrimSpace(*masterFile) == "" {
			fmt.Fprintln(os.Stderr, "error: --master is required")
			return 2
		}
		mRaw, err := os.ReadFile(*masterFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "reading master: %v\n", err)
			return 1
		}
		children := map[string]string{}
		for _, pair := range childPairs {
			parts := strings.SplitN(pair, "=", 2)
			if len(parts) != 2 {
				fmt.Fprintf(os.Stderr, "invalid --child %q\n", pair)
				return 2
			}
			cRaw, err := os.ReadFile(parts[1])
			if err != nil {
				fmt.Fprintf(os.Stderr, "reading child %s: %v\n", parts[1], err)
				return 1
			}
			children[parts[0]] = string(cRaw)
		}
		code, raw, _, err := c.doJSON(ctx, http.MethodPost, "/api/workflow/v1/validate", map[string]any{
			"masterScript": string(mRaw),
			"childScripts": children,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "validate failed: %v\n", err)
			return 1
		}
		printPrettyJSON(raw)
		if code != http.StatusOK {
			return 1
		}
		return 0

	case "execute", "rerun":
		fs := flag.NewFlagSet("workflows "+action, flag.ContinueOnError)
		proj := fs.String("project", "", "Workflow project ID")
		scope := fs.String("scope", "full", "Execution scope")
		approve := fs.Bool("approve", false, "Approve execution")
		supersede := fs.Bool("supersede", false, "Supersede approved artifacts on rerun")
		if err := fs.Parse(args[1:]); err != nil || strings.TrimSpace(*proj) == "" {
			fmt.Fprintln(os.Stderr, "error: --project is required")
			return 2
		}
		endpoint := fmt.Sprintf("/api/workflow/v1/projects/%s/%s", url.PathEscape(*proj), action)
		code, raw, _, err := c.doJSON(ctx, http.MethodPost, endpoint, map[string]any{
			"scope":             *scope,
			"approved":          *approve,
			"supersedeApproved": *supersede,
		})
		if err != nil || (code != http.StatusOK && code != http.StatusAccepted) {
			fmt.Fprintf(os.Stderr, "workflows %s failed (HTTP %d): %v %s\n", action, code, err, strings.TrimSpace(string(raw)))
			return 1
		}
		printPrettyJSON(raw)
		return 0

	case "history":
		fs := flag.NewFlagSet("workflows history", flag.ContinueOnError)
		proj := fs.String("project", "", "Workflow project ID")
		if err := fs.Parse(args[1:]); err != nil || strings.TrimSpace(*proj) == "" {
			fmt.Fprintln(os.Stderr, "error: --project is required")
			return 2
		}
		code, raw, _, err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/workflow/v1/projects/%s/history", url.PathEscape(*proj)), nil)
		if err != nil || code != http.StatusOK {
			fmt.Fprintf(os.Stderr, "workflows history failed (HTTP %d): %v %s\n", code, err, strings.TrimSpace(string(raw)))
			return 1
		}
		printPrettyJSON(raw)
		return 0

	case "artifact":
		fs := flag.NewFlagSet("workflows artifact", flag.ContinueOnError)
		proj := fs.String("project", "", "Workflow project ID")
		artPath := fs.String("path", "", "Workspace-relative artifact path")
		outFile := fs.String("out", "", "Local output file path")
		if err := fs.Parse(args[1:]); err != nil || strings.TrimSpace(*proj) == "" || strings.TrimSpace(*artPath) == "" || strings.TrimSpace(*outFile) == "" {
			fmt.Fprintln(os.Stderr, "error: --project, --path, and --out are required")
			return 2
		}
		u := fmt.Sprintf("/api/workflow/v1/projects/%s/artifact?path=%s", url.PathEscape(*proj), url.QueryEscape(*artPath))
		resp, err := c.do(ctx, http.MethodGet, u, nil, "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "artifact download failed: %v\n", err)
			return 1
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b, _ := io.ReadAll(resp.Body)
			fmt.Fprintf(os.Stderr, "artifact download failed (HTTP %d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
			return 1
		}
		n, shaHex, err := downloadAtomic(resp, *outFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "saving artifact failed: %v\n", err)
			return 1
		}
		b, _ := json.MarshalIndent(map[string]any{"out": *outFile, "sizeBytes": n, "sha256": shaHex}, "", "  ")
		fmt.Println(string(b))
		return 0

	default:
		fmt.Fprintf(os.Stderr, "unknown workflows action: %s\n", action)
		return 2
	}
}

func cmdExport(ctx context.Context, c *remoteClient, args []string) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	projectID := fs.Int64("project-id", 0, "SQLite Studio project ID")
	wfProj := fs.String("workflow-project", "", "Workflow project ID")
	artPath := fs.String("artifact-path", "", "Workflow workspace-relative artifact path")
	schemaFile := fs.String("schema", "", "Local Studio schemaJson file")
	svgFile := fs.String("svg", "", "Local SVG file")
	format := fs.String("format", "svg", "Export format: svg|png|webp|apng|mp4|sva|html|widget-package|dtpack")
	name := fs.String("name", "", "Optional artifact base name")
	width := fs.Int("width", 0, "Optional width override")
	height := fs.Int("height", 0, "Optional height override")
	fps := fs.Int("fps", 24, "FPS for animated exports")
	dur := fs.Float64("duration", 2.0, "Duration in seconds for animated exports")
	delivery := fs.String("delivery", "stream", "Delivery mode: stream|temp|destination")
	ttl := fs.Int("ttl", 0, "Optional TTL in seconds for delivery=temp")
	dest := fs.String("destination", "", "Named destination for delivery=destination")
	relPath := fs.String("rel-path", "", "Relative path for delivery=destination")
	outFile := fs.String("out", "", "Local file path when delivery=stream")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	payload := map[string]any{
		"format":   *format,
		"delivery": *delivery,
		"fps":      *fps,
		"duration": *dur,
	}
	if *projectID > 0 {
		payload["projectId"] = *projectID
	}
	if strings.TrimSpace(*wfProj) != "" {
		payload["workflowProjectId"] = strings.TrimSpace(*wfProj)
		payload["artifactPath"] = strings.TrimSpace(*artPath)
	}
	if strings.TrimSpace(*schemaFile) != "" {
		raw, err := os.ReadFile(*schemaFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "reading schema: %v\n", err)
			return 1
		}
		payload["schemaJson"] = json.RawMessage(raw)
	}
	if strings.TrimSpace(*svgFile) != "" {
		raw, err := os.ReadFile(*svgFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "reading svg: %v\n", err)
			return 1
		}
		payload["svgMarkup"] = string(raw)
	}
	if strings.TrimSpace(*name) != "" {
		payload["name"] = strings.TrimSpace(*name)
	}
	if *width > 0 {
		payload["width"] = *width
	}
	if *height > 0 {
		payload["height"] = *height
	}
	if *ttl > 0 {
		payload["ttlSeconds"] = *ttl
	}
	if strings.TrimSpace(*dest) != "" {
		payload["destination"] = strings.TrimSpace(*dest)
		payload["relativePath"] = strings.TrimSpace(*relPath)
	}

	if strings.EqualFold(*delivery, "stream") && strings.TrimSpace(*outFile) == "" {
		fmt.Fprintln(os.Stderr, "error: --out <local-file> is required when --delivery stream")
		return 2
	}

	body, err := json.Marshal(payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding request: %v\n", err)
		return 1
	}

	resp, err := c.do(ctx, http.MethodPost, "/api/agent/v1/export", body, "application/json")
	if err != nil {
		fmt.Fprintf(os.Stderr, "export failed: %v\n", err)
		return 1
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		fmt.Fprintf(os.Stderr, "export failed (HTTP %d): %s\n", resp.StatusCode, strings.TrimSpace(string(raw)))
		return 1
	}

	if strings.EqualFold(*delivery, "stream") {
		n, shaHex, err := downloadAtomic(resp, *outFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "saving streamed export failed: %v\n", err)
			return 1
		}
		b, _ := json.MarshalIndent(map[string]any{
			"status":       "completed",
			"delivery":     "stream",
			"out":          *outFile,
			"artifactName": resp.Header.Get("X-Artifact-Name"),
			"format":       resp.Header.Get("X-Artifact-Format"),
			"sizeBytes":    n,
			"sha256":       shaHex,
		}, "", "  ")
		fmt.Println(string(b))
		return 0
	}

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	printPrettyJSON(raw)
	return 0
}

func cmdDownload(ctx context.Context, c *remoteClient, args []string) int {
	fs := flag.NewFlagSet("download", flag.ContinueOnError)
	path := fs.String("path", "", "Server download URL path (e.g. /api/agent/v1/temp/tmp-...)")
	outFile := fs.String("out", "", "Local output file path")
	if err := fs.Parse(args); err != nil || strings.TrimSpace(*path) == "" || strings.TrimSpace(*outFile) == "" {
		fmt.Fprintln(os.Stderr, "error: --path and --out are required")
		return 2
	}
	resp, err := c.do(ctx, http.MethodGet, strings.TrimSpace(*path), nil, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "download failed: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "download failed (HTTP %d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
		return 1
	}
	n, shaHex, err := downloadAtomic(resp, *outFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "saving download failed: %v\n", err)
		return 1
	}
	b, _ := json.MarshalIndent(map[string]any{
		"status":    "completed",
		"out":       *outFile,
		"sizeBytes": n,
		"sha256":    shaHex,
		"expiresAt": resp.Header.Get("X-Artifact-Expires-At"),
	}, "", "  ")
	fmt.Println(string(b))
	return 0
}

func cmdMCP(ctx context.Context, c *remoteClient, args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	method := fs.String("method", "tools/list", "JSON-RPC MCP method (initialize | tools/list | tools/call | resources/list)")
	tool := fs.String("tool", "", "MCP tool name (automatically sets method=tools/call)")
	toolArgs := fs.String("args", "{}", "JSON object of tool arguments")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	req := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  *method,
	}
	if strings.TrimSpace(*tool) != "" {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(*toolArgs), &parsed); err != nil {
			fmt.Fprintf(os.Stderr, "invalid --args JSON: %v\n", err)
			return 2
		}
		req["method"] = "tools/call"
		req["params"] = map[string]any{
			"name":      strings.TrimSpace(*tool),
			"arguments": parsed,
		}
	}
	code, raw, _, err := c.doJSON(ctx, http.MethodPost, "/api/agent/v1/mcp", req)
	if err != nil || code != http.StatusOK {
		fmt.Fprintf(os.Stderr, "mcp call failed (HTTP %d): %v %s\n", code, err, strings.TrimSpace(string(raw)))
		return 1
	}
	printPrettyJSON(raw)
	// Return non-zero exit code on JSON-RPC errors or MCP tool isError responses so scripts fail cleanly (C-26)
	var envelope struct {
		Error  any `json:"error"`
		Result struct {
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &envelope) == nil {
		if envelope.Error != nil || envelope.Result.IsError {
			return 1
		}
	}
	return 0
}

func cmdVerify(args []string) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	expectedSHA := fs.String("sha256", "", "Optional expected SHA-256 hex digest")
	if err := fs.Parse(args); err != nil || fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: sva-remote verify [--sha256 <hex>] <file>")
		return 2
	}
	target := fs.Arg(0)
	data, err := os.ReadFile(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "verify failed: %v\n", err)
		return 1
	}
	if len(data) == 0 {
		fmt.Fprintln(os.Stderr, "verify failed: file is empty (0 bytes)")
		return 1
	}
	sum := sha256.Sum256(data)
	gotSHA := hex.EncodeToString(sum[:])
	if strings.TrimSpace(*expectedSHA) != "" && !strings.EqualFold(strings.TrimSpace(*expectedSHA), gotSHA) {
		fmt.Fprintf(os.Stderr, "verify failed: sha256 mismatch (expected %s, got %s)\n", *expectedSHA, gotSHA)
		return 1
	}

	kind := "binary"
	valid := true
	detail := ""
	ext := strings.ToLower(filepath.Ext(target))
	switch ext {
	case ".svg":
		kind = "svg"
		dec := xml.NewDecoder(bytes.NewReader(data))
		dec.Strict = true
		foundSVG := false
		for {
			tok, derr := dec.Token()
			if errors.Is(derr, io.EOF) {
				break
			}
			if derr != nil {
				valid = false
				detail = "XML parse error: " + derr.Error()
				break
			}
			if se, ok := tok.(xml.StartElement); ok && strings.EqualFold(se.Name.Local, "svg") {
				foundSVG = true
			}
		}
		if valid && !foundSVG {
			valid = false
			detail = "missing <svg> root element"
		}
	case ".png":
		kind = "png"
		if len(data) < 8 || !bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
			valid = false
			detail = "invalid PNG header signature"
		}
	case ".webp":
		kind = "webp"
		if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
			valid = false
			detail = "invalid WebP RIFF header"
		}
	case ".mp4":
		kind = "mp4"
		if len(data) < 12 || string(data[4:8]) != "ftyp" {
			valid = false
			detail = "missing MP4 ftyp box"
		}
	case ".zip", ".sva", ".dtpack":
		kind = strings.TrimPrefix(ext, ".")
		if _, zerr := zip.NewReader(bytes.NewReader(data), int64(len(data))); zerr != nil {
			valid = false
			detail = "invalid ZIP archive: " + zerr.Error()
		}
	}

	out, _ := json.MarshalIndent(map[string]any{
		"file":      target,
		"kind":      kind,
		"sizeBytes": len(data),
		"sha256":    gotSHA,
		"valid":     valid,
		"detail":    detail,
	}, "", "  ")
	fmt.Println(string(out))
	if !valid {
		return 1
	}
	return 0
}
