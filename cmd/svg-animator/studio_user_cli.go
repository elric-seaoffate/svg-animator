package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/web"
)

func readStudioPassword(passwordEnv string, passwordStdin bool) (string, error) {
	envName := strings.TrimSpace(passwordEnv)
	if envName != "" && passwordStdin {
		return "", fmt.Errorf("specify either -studio-password-env or -studio-password-stdin, not both")
	}
	if envName != "" {
		val := os.Getenv(envName)
		if val == "" {
			return "", fmt.Errorf("environment variable %q is empty or unset", envName)
		}
		return val, nil
	}
	if passwordStdin {
		reader := bufio.NewReader(os.Stdin)
		line, err := reader.ReadString('\n')
		if err != nil && len(line) == 0 {
			return "", fmt.Errorf("reading password from stdin: %w", err)
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	return "", fmt.Errorf("supply -studio-password-env <ENV_VAR> or -studio-password-stdin (plaintext password CLI flags are not supported)")
}

func resolveStudioUserStorePath(workflowRoot, configFlag, dataDirFlag, modeFlag string) string {
	storeDir := resolveWorkflowTokenStoreDir(workflowRoot, configFlag, dataDirFlag, modeFlag)
	return filepath.Join(storeDir, "studio_users.json")
}

func runStudioUserCreateCLI(workflowRoot, configFlag, dataDirFlag, modeFlag, username, role, passwordEnv string, passwordStdin bool) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	pw, err := readStudioPassword(passwordEnv, passwordStdin)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	storePath := resolveStudioUserStorePath(workflowRoot, configFlag, dataDirFlag, modeFlag)
	store, err := web.NewStudioUserStore(storePath)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	rec, err := store.CreateUser(username, pw, role)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(map[string]any{
		"ok":                  true,
		"user":                rec,
		"studioUserStorePath": storePath,
	})
	return 0
}

func runStudioUserDeleteCLI(workflowRoot, configFlag, dataDirFlag, modeFlag, username string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	storePath := resolveStudioUserStorePath(workflowRoot, configFlag, dataDirFlag, modeFlag)
	store, err := web.NewStudioUserStore(storePath)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	if err := store.DeleteUser(username); err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(map[string]any{
		"ok":                  true,
		"deleted":             username,
		"studioUserStorePath": storePath,
	})
	return 0
}

func runStudioUserListCLI(workflowRoot, configFlag, dataDirFlag, modeFlag string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	storePath := resolveStudioUserStorePath(workflowRoot, configFlag, dataDirFlag, modeFlag)
	store, err := web.NewStudioUserStore(storePath)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	users := store.ListUsers()
	_ = enc.Encode(map[string]any{
		"ok":                  true,
		"count":               len(users),
		"users":               users,
		"studioUserStorePath": storePath,
	})
	return 0
}
