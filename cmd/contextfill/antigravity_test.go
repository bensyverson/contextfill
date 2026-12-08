package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	agySessionID = "11111111-2222-4333-8444-555555555555"
	agyChildID   = "22222222-3333-4444-8555-666666666666"
)

func writeAgyTranscript(t *testing.T, appDir, id, filename string, lines ...map[string]any) string {
	t.Helper()
	path := filepath.Join(appDir, "brain", id, ".system_generated", "logs", filename)
	var b strings.Builder
	for _, line := range lines {
		raw, _ := json.Marshal(line)
		b.Write(raw)
		b.WriteByte('\n')
	}
	write(t, path, b.String())
	return path
}

func agyTurn(step int, model string, input, cacheRead int, toolCalls ...map[string]any) map[string]any {
	m := map[string]any{
		"step_index":        step,
		"source":            "MODEL",
		"type":              "PLANNER_RESPONSE",
		"status":            "DONE",
		"model":             model,
		"input_tokens":      input,
		"cache_read_tokens": cacheRead,
	}
	if len(toolCalls) > 0 {
		m["tool_calls"] = toolCalls
	}
	return m
}

func TestInsideAntigravityItReadsTheCurrentSession(t *testing.T) {
	appDir := t.TempDir()
	writeAgyTranscript(t, appDir, agySessionID, "transcript.jsonl",
		agyTurn(1, "gemini-4-neon-high", 50_000, 180_000),
	)
	env := map[string]string{
		"ANTIGRAVITY_AGENT":           "1",
		"ANTIGRAVITY_CONVERSATION_ID": agySessionID,
		"ANTIGRAVITY_APP_DATA_DIR":    appDir,
		"CLAUDECODE":                  "1",
		"CLAUDE_CODE_SESSION_ID":      sessionID,
	}
	code, out, errOut := invoke(env)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if out != "23% of 1M · 230k tokens · gemini-4-neon-high · session 11111111\n" {
		t.Errorf("stdout = %q", out)
	}
}

func TestAntigravityHarnessFlagAndAgyAliasReadViaHome(t *testing.T) {
	home := t.TempDir()
	writeAgyTranscript(t, filepath.Join(home, ".gemini", "antigravity-cli"), agySessionID, "transcript.jsonl",
		agyTurn(1, "claude-opus-5-5-high", 100_000, 200_000),
	)
	env := map[string]string{"HOME": home}
	for _, flag := range []string{"antigravity", "agy"} {
		code, out, errOut := invoke(env, "--harness", flag, agySessionID)
		if code != 0 || !strings.HasPrefix(out, "30% of 1M · 300k tokens · claude-opus-5-5-high") {
			t.Errorf("--harness %s: exit %d, stdout %q, stderr %q", flag, code, out, errOut)
		}
	}
}

func TestAntigravityAgentsAndJSON(t *testing.T) {
	appDir := t.TempDir()
	writeAgyTranscript(t, appDir, agySessionID, "transcript.jsonl",
		agyTurn(1, "gemini-4-neon-high", 20_000, 100_000, map[string]any{
			"name": "invoke_subagent",
			"args": map[string]any{"Role": `"Code Reviewer"`, "Model": `"flash_lite"`},
		}),
		map[string]any{
			"step_index": 2,
			"type":       "GENERIC",
			"content":    "Created the following subagent:\n{\"conversationId\": \"" + agyChildID + "\"}\n",
		},
	)
	writeAgyTranscript(t, appDir, agyChildID, "transcript.jsonl",
		agyTurn(1, "gemini-3.5-flash-lite", 15_000, 25_000),
	)

	env := map[string]string{
		"ANTIGRAVITY_AGENT":           "1",
		"ANTIGRAVITY_CONVERSATION_ID": agySessionID,
		"ANTIGRAVITY_APP_DATA_DIR":    appDir,
	}
	code, out, errOut := invoke(env, "--agents")
	if code != 0 {
		t.Fatalf("--agents exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, agyChildID) || !strings.Contains(out, "4% of 1M") || !strings.Contains(out, "finished") || !strings.Contains(out, "Code Reviewer") {
		t.Errorf("--agents stdout =\n%s", out)
	}

	code, jsonOut, errOut := invoke(env, "--json")
	if code != 0 {
		t.Fatalf("--json exit %d, stderr %q", code, errOut)
	}
	var r struct {
		Harness string `json:"harness"`
		Used    int    `json:"used"`
		Window  int    `json:"window"`
		Agents  []struct {
			ID          string `json:"id"`
			Description string `json:"description"`
			Finished    bool   `json:"finished"`
		} `json:"agents"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &r); err != nil {
		t.Fatalf("--json parse: %v\n%s", err, jsonOut)
	}
	if r.Harness != "antigravity" || r.Used != 120_000 || r.Window != 1_000_000 || len(r.Agents) != 1 || r.Agents[0].ID != agyChildID || !r.Agents[0].Finished {
		t.Errorf("--json decoded = %+v", r)
	}
}

func TestAntigravityMaxAndErrors(t *testing.T) {
	appDir := t.TempDir()
	writeAgyTranscript(t, appDir, agySessionID, "transcript.jsonl",
		agyTurn(1, "gemini-4-neon-high", 450_000, 0),
	)
	env := map[string]string{
		"ANTIGRAVITY_AGENT":           "1",
		"ANTIGRAVITY_CONVERSATION_ID": agySessionID,
		"ANTIGRAVITY_APP_DATA_DIR":    appDir,
	}
	if code, out, _ := invoke(env, "--max", "40"); code != 1 || !strings.Contains(out, "over 40%") {
		t.Errorf("--max 40: exit %d, stdout %q", code, out)
	}

	// Missing conversation ID reports ANTIGRAVITY_CONVERSATION_ID.
	noIDEnv := map[string]string{"ANTIGRAVITY_AGENT": "1", "ANTIGRAVITY_APP_DATA_DIR": appDir}
	if code, _, errOut := invoke(noIDEnv); code != 5 || !strings.Contains(errOut, "ANTIGRAVITY_CONVERSATION_ID") {
		t.Errorf("no session: exit %d, stderr %q", code, errOut)
	}

	// Unknown session ID names how to list them.
	if code, _, errOut := invoke(noIDEnv, "missing-id"); code != 4 || !strings.Contains(errOut, "agy conversations list") {
		t.Errorf("unknown session: exit %d, stderr %q", code, errOut)
	}
}

func TestHookForAntigravityAnswersCommitAndStaysSilentOtherwise(t *testing.T) {
	appDir := t.TempDir()
	tp := writeAgyTranscript(t, appDir, agySessionID, "transcript_full.jsonl",
		agyTurn(1, "gemini-4-neon-high", 50_000, 300_000, map[string]any{
			"name": "run_command",
			"args": map[string]any{"CommandLine": "git commit -F msg.txt"},
		}),
	)
	payload, _ := json.Marshal(map[string]any{
		"hookEventName":      "PostInvocation",
		"conversationId":     agySessionID,
		"rootConversationId": agySessionID,
		"transcriptPath":     tp,
		"initialNumSteps":    1,
	})
	code, out, errOut := invokeWithInput(nil, string(payload), "hook", "--harness", "antigravity", "--max", "40", "--main-max", "33")
	if code != 0 {
		t.Fatalf("hook commit: exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, `"injectSteps"`) || !strings.Contains(out, "35% of 1M") || !strings.Contains(out, "(over 33%)") {
		t.Errorf("hook commit stdout = %q", out)
	}

	// Stale invocation stays silent with {}.
	stale, _ := json.Marshal(map[string]any{
		"hookEventName":      "PostInvocation",
		"conversationId":     agySessionID,
		"rootConversationId": agySessionID,
		"transcriptPath":     tp,
		"initialNumSteps":    4,
	})
	code, out, errOut = invokeWithInput(nil, string(stale), "hook", "--harness", "agy")
	if code != 0 || strings.TrimSpace(out) != "{}" {
		t.Errorf("hook silent: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestHookInstallAndUninstallForAntigravity(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".gemini", "antigravity-cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	origExe := executable
	executable = func() (string, error) { return "/usr/local/bin/contextfill", nil }
	t.Cleanup(func() { executable = origExe })

	env := map[string]string{"HOME": home}
	code, out, errOut := invoke(env, "hook", "install")
	if code != 0 {
		t.Fatalf("hook install: exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "Antigravity: added a PostInvocation hook") {
		t.Errorf("install stdout = %q", out)
	}
	hooksPath := filepath.Join(home, ".gemini", "config", "hooks.json")
	data, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatalf("reading hooks.json: %v", err)
	}
	if !strings.Contains(string(data), "/usr/local/bin/contextfill hook --harness antigravity --max 40 --main-max 33") {
		t.Errorf("hooks.json =\n%s", data)
	}

	// Uninstall via --harness agy.
	code, out, errOut = invoke(env, "hook", "uninstall", "--harness", "agy")
	if code != 0 {
		t.Fatalf("hook uninstall: exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "Antigravity: removed") {
		t.Errorf("uninstall stdout = %q", out)
	}
	data, _ = os.ReadFile(hooksPath)
	if strings.Contains(string(data), "contextfill") {
		t.Errorf("hooks.json still has contextfill after uninstall:\n%s", data)
	}
}

func TestHookInstallClaudeWithConfigDirDoesNotRequireHome(t *testing.T) {
	origExe := executable
	executable = func() (string, error) { return "/usr/local/bin/contextfill", nil }
	t.Cleanup(func() { executable = origExe })

	claudeDir := t.TempDir()
	code, _, errOut := invoke(map[string]string{"CLAUDE_CONFIG_DIR": claudeDir}, "hook", "install", "--harness", "claude-code")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q; want 0 when CLAUDE_CONFIG_DIR is set without HOME", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(claudeDir, "settings.json")); err != nil {
		t.Errorf("settings.json not written: %v", err)
	}
}
