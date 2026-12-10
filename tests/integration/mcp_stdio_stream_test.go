//go:build integration

package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestMCPStdioStdoutCarriesOnlyJSONRPC drives the real binary over stdio with
// raw frames: stdout is the JSON-RPC channel, so every line on it must be a
// JSON-RPC 2.0 frame, and the always-on audit line of a tools/call must land
// on stderr. cli.Execute sets the root's Out, so a logger built on
// OutOrStderr would corrupt the protocol stream.
func TestMCPStdioStdoutCarriesOnlyJSONRPC(t *testing.T) {
	bin := buildPactoBinary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "mcp")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "XDG_CACHE_HOME="+t.TempDir(), "PACTO_NO_UPDATE_CHECK=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// The server drops what it has not answered on stdin EOF, so stdin stays
	// open until the tools/call reply arrives.
	_, _ = io.WriteString(stdin, strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",` +
			`"capabilities":{},"clientInfo":{"name":"stdio-stream","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"pacto_schema","arguments":{}}}`,
	}, "\n")+"\n")
	var stdout strings.Builder
	answered := map[float64]bool{}
	sc := bufio.NewScanner(pipe)
	sc.Buffer(nil, 64<<20)
	for sc.Scan() {
		line := sc.Text()
		stdout.WriteString(line + "\n")
		var frame map[string]any
		if err := json.Unmarshal([]byte(line), &frame); err != nil || frame["jsonrpc"] != "2.0" {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("stdout carries a non-JSON-RPC line %q\nstdout:\n%s\nstderr:\n%s", line, &stdout, &stderr)
		}
		if id, ok := frame["id"].(float64); ok {
			answered[id] = true
		}
		if answered[2] {
			_ = stdin.Close()
		}
	}
	_ = cmd.Wait() // the exit status on stdin EOF is not under test; the streams are
	if !answered[1] || !answered[2] {
		t.Fatalf("stdout answered ids %v, want 1 and 2\nstdout:\n%s\nstderr:\n%s", answered, &stdout, &stderr)
	}
	if !hasAuditLine(stderr.String(), "pacto_schema") {
		t.Fatalf("no mcp tool call audit line on stderr:\n%s", &stderr)
	}
}

// hasAuditLine reports whether logs hold the JSON "mcp tool call" audit
// record of tool.
func hasAuditLine(logs, tool string) bool {
	for _, line := range strings.Split(logs, "\n") {
		var rec map[string]any
		if json.Unmarshal([]byte(line), &rec) == nil && rec["msg"] == "mcp tool call" && rec["tool"] == tool {
			return true
		}
	}
	return false
}
