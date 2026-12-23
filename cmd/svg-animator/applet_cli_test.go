package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/sva"
)

func TestAppletCLIListAndInvokeAllStates(t *testing.T) {
	if code := runAppletListCLI(); code != 0 {
		t.Fatalf("expected runAppletListCLI exit 0, got %d", code)
	}

	tmp := t.TempDir()
	cases := []struct {
		name      string
		cpu       int
		wantState string
		wantColor string
	}{
		{name: "normal", cpu: 35, wantState: "NOMINAL", wantColor: "#22c55e"},
		{name: "warning", cpu: 78, wantState: "WARNING", wantColor: "#f59e0b"},
		{name: "critical", cpu: 96, wantState: "CRITICAL", wantColor: "#ef4444"},
	}

	for _, tc := range cases {
		svgOut := filepath.Join(tmp, tc.name+" out.svg")
		svaOut := filepath.Join(tmp, tc.name+" out.sva")
		params := `{"cpuPercent":` + strconv.Itoa(tc.cpu) + `,"serverName":"CLI-NODE","warnThreshold":70,"critThreshold":90,"theme":"dark-blue-gold"}`
		code := runAppletInvokeCLI("cpu-server-status", "cli-node", params, svgOut, svaOut, true)
		if code != 0 {
			t.Fatalf("%s: expected exit 0, got %d", tc.name, code)
		}
		svgBytes, err := os.ReadFile(svgOut)
		if err != nil {
			t.Fatalf("%s: reading SVG output: %v", tc.name, err)
		}
		svgText := string(svgBytes)
		if !strings.Contains(svgText, "CLI-NODE") || !strings.Contains(svgText, tc.wantState) || !strings.Contains(svgText, tc.wantColor) {
			t.Fatalf("%s: SVG missing expected server/state/color (%s/%s)", tc.name, tc.wantState, tc.wantColor)
		}
		svaBytes, err := os.ReadFile(svaOut)
		if err != nil {
			t.Fatalf("%s: reading SVA output: %v", tc.name, err)
		}
		decoded, err := sva.Decode(svaBytes)
		if err != nil {
			t.Fatalf("%s: decoding SVA output: %v", tc.name, err)
		}
		if len(decoded.Scene.ToSnapshot().Groups) != 1 {
			t.Fatalf("%s: expected 1 group in decoded SVA snapshot", tc.name)
		}
	}

	// Invalid parameters & unknown applet must exit non-zero and leave no output files.
	badSVG := filepath.Join(tmp, "should-not-exist.svg")
	if code := runAppletInvokeCLI("cpu-server-status", "cli-node", `{"cpuPercent":150}`, badSVG, "", true); code == 0 {
		t.Fatalf("expected non-zero exit for cpuPercent=150")
	}
	if _, err := os.Stat(badSVG); err == nil {
		t.Fatalf("unexpected SVG file written on invalid invocation")
	}
	if code := runAppletInvokeCLI("unknown-applet", "cli-node", `{}`, badSVG, "", false); code == 0 {
		t.Fatalf("expected non-zero exit for unknown applet")
	}
	if code := runAppletInvokeCLI("cpu-server-status", "cli-node", `{not valid json`, badSVG, "", false); code != 2 {
		t.Fatalf("expected exit code 2 for malformed -applet-params JSON, got %d", code)
	}
}
