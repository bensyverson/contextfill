package antigravity_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bensyverson/contextfill/antigravity"
	"github.com/bensyverson/contextfill/fill"
)

func TestLatestReadsNewestPlannerTurnAndSumsInputAndCache(t *testing.T) {
	appDir := t.TempDir()
	path := writeSession(t, appDir, "sess-1", "transcript.jsonl",
		userLine(0, "hello"),
		plannerLine(1, "gemini-4-neon-high", 14_000, 0, 200),
		"not json at all",
		plannerLine(2, "gemini-4-neon-high", 0, 0, 0), // skipped: zero usage
		plannerLine(3, "gemini-4-neon-high", 3_500, 14_200, 300),
	)

	r, err := antigravity.Latest(path)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if r.Model != "gemini-4-neon-high" || r.Used != 17_700 || r.Window != 1_000_000 {
		t.Errorf("got %+v, want model=gemini-4-neon-high used=17700 window=1000000", r)
	}
}

func TestLatestReturnsErrNoUsageWhenNoUsablePlannerTurnExists(t *testing.T) {
	appDir := t.TempDir()
	path := writeSession(t, appDir, "sess-empty", "transcript.jsonl",
		userLine(0, "hello"),
		plannerLine(1, "gemini-4-neon-high", 0, 0, 0),
	)
	if _, err := antigravity.Latest(path); !errors.Is(err, fill.ErrNoUsage) {
		t.Errorf("err = %v, want ErrNoUsage", err)
	}
}

func TestWindowForMapsVerifiedFamiliesAndLeavesUnknownZero(t *testing.T) {
	cases := map[string]int{
		"gemini-4-neon-high":           1_000_000,
		"gemini-4-neon-xhigh":          1_000_000,
		"gemini-4-carbon-medium":       1_000_000,
		"gemini-4-hydrogen-low":        1_000_000,
		"gemini-3.5-flash-lite":        1_000_000,
		"gemini-2.5-pro":               1_000_000,
		"gemini-pro-orchestrator-neon": 1_000_000,
		"gemini-pro-orchestrator":      1_000_000,
		"claude-opus-5-5-high":         1_000_000,
		"claude-sonnet-5-5-medium":     1_000_000,
		"claude-opus-4-7-low":          1_000_000,
		"claude-opus-4-6-high":         200_000,
		"claude-sonnet-4-5-medium":     200_000,
		"claude-sonnet-4-5[1m]":        1_000_000,
		"auto":                         0,
		"mystery-model-9":              0,
		"":                             0,
	}
	for model, want := range cases {
		if got := antigravity.WindowFor(model); got != want {
			t.Errorf("WindowFor(%q) = %d, want %d", model, got, want)
		}
	}
}

func TestLastTurnUnwrapsBothCompactAndFullToolCallArgs(t *testing.T) {
	appDir := t.TempDir()
	compact := writeSession(t, appDir, "compact", "transcript.jsonl",
		plannerLine(1, "gemini-4-hydrogen-low", 9_000, 0, 100, map[string]any{
			"name": "run_command",
			"args": map[string]any{"CommandLine": `"git commit -F msg.txt"`},
		}),
	)
	full := writeSession(t, appDir, "full", "transcript_full.jsonl",
		plannerLine(4, "gemini-4-hydrogen-low", 2_000, 8_000, 100, map[string]any{
			"name": "run_command",
			"args": map[string]any{"CommandLine": "git commit -F msg.txt"},
		}),
	)

	for _, tc := range []struct {
		name     string
		path     string
		wantStep int
	}{
		{"compact", compact, 1},
		{"full", full, 4},
	} {
		turn, err := antigravity.LastTurn(tc.path)
		if err != nil {
			t.Fatalf("%s LastTurn: %v", tc.name, err)
		}
		if turn.StepIndex != tc.wantStep {
			t.Errorf("%s StepIndex = %d, want %d", tc.name, turn.StepIndex, tc.wantStep)
		}
		if len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Name != "run_command" {
			t.Fatalf("%s ToolCalls = %+v", tc.name, turn.ToolCalls)
		}
		if got := turn.ToolCalls[0].Args["CommandLine"]; got != "git commit -F msg.txt" {
			t.Errorf("%s CommandLine = %q, want %q", tc.name, got, "git commit -F msg.txt")
		}
	}
}

func TestFindSearchesAppDirsAndFallsBackToTranscriptFull(t *testing.T) {
	cliDir := t.TempDir()
	appDir := t.TempDir()
	want1 := writeSession(t, cliDir, "id-1", "transcript.jsonl", plannerLine(1, "gemini-4-neon-high", 100, 0, 10))
	want2 := writeSession(t, appDir, "id-2", "transcript_full.jsonl", plannerLine(1, "gemini-4-neon-high", 100, 0, 10))

	got1, err := antigravity.Find([]string{cliDir, appDir}, "id-1")
	if err != nil || got1 != want1 {
		t.Errorf("Find(id-1) = %q, %v; want %q", got1, err, want1)
	}
	got2, err := antigravity.Find([]string{cliDir, appDir}, "id-2")
	if err != nil || got2 != want2 {
		t.Errorf("Find(id-2) = %q, %v; want %q", got2, err, want2)
	}
	if _, err := antigravity.Find([]string{cliDir, appDir}, "missing"); !errors.Is(err, fill.ErrNoSession) {
		t.Errorf("Find(missing) err = %v, want ErrNoSession", err)
	}
}

func TestAppDirsPrefersEnvAppDataDir(t *testing.T) {
	home := t.TempDir()
	custom := filepath.Join(home, "custom-agy")
	dirs, err := antigravity.AppDirs(func(k string) string {
		switch k {
		case "ANTIGRAVITY_APP_DATA_DIR":
			return custom
		case "HOME":
			return home
		}
		return ""
	})
	if err != nil {
		t.Fatalf("AppDirs: %v", err)
	}
	if len(dirs) == 0 || dirs[0] != custom {
		t.Fatalf("AppDirs = %v, want %q first", dirs, custom)
	}
}

func TestStoreAgentsReadsSubagentsFromTranscriptOffline(t *testing.T) {
	appDir := t.TempDir()
	parentID := "parent-1111"
	doneID := "child-done-2222"
	runID := "child-run-3333"

	writeSession(t, appDir, parentID, "transcript.jsonl",
		userLine(0, "do two things"),
		plannerLine(1, "gemini-4-neon-high", 12_000, 0, 100,
			map[string]any{
				"name": "invoke_subagent",
				"args": map[string]any{"Role": `"Codebase Researcher"`, "Model": `"flash_lite"`},
			},
			map[string]any{
				"name": "invoke_subagent",
				"args": map[string]any{"Role": "Test Runner", "Model": "inherit"},
			},
		),
		genericLine(2, subagentResult(doneID)),
		genericLine(3, subagentResult(runID)),
	)
	// Finished child: ends on a PLANNER_RESPONSE with no tool calls.
	writeSession(t, appDir, doneID, "transcript.jsonl",
		plannerLine(1, "gemini-3.5-flash-lite", 5_000, 15_000, 120),
	)
	// Running child: last step is a tool call / GENERIC result.
	writeSession(t, appDir, runID, "transcript.jsonl",
		plannerLine(1, "gemini-4-neon-high", 10_000, 0, 90, map[string]any{
			"name": "run_command",
			"args": map[string]any{"CommandLine": "go test ./..."},
		}),
		genericLine(2, "Command exited with code 0."),
	)

	store := antigravity.Store{Dirs: []string{appDir}}
	agents, err := store.Agents(parentID)
	if err != nil {
		t.Fatalf("Agents: %v", err)
	}
	if len(agents) != 2 {
		t.Fatalf("got %d agents, want 2: %+v", len(agents), agents)
	}

	byID := map[string]fill.Agent{}
	for _, a := range agents {
		byID[a.ID] = a
	}
	done := byID[doneID]
	if done.Description != "Codebase Researcher" || done.Model != "gemini-3.5-flash-lite" || !done.Finished || done.Reading.Used != 20_000 {
		t.Errorf("done child = %+v", done)
	}
	running := byID[runID]
	if running.Description != "Test Runner" || running.Model != "gemini-4-neon-high" || running.Finished || running.Reading.Used != 10_000 {
		t.Errorf("running child = %+v", running)
	}
}

func TestStoreAgentsMergesLiveRunStateFromConversationService(t *testing.T) {
	appDir := t.TempDir()
	parentID := "parent-live"
	childID := "child-live"

	writeSession(t, appDir, parentID, "transcript.jsonl",
		plannerLine(1, "gemini-4-neon-high", 12_000, 0, 100, map[string]any{
			"name": "invoke_subagent",
			"args": map[string]any{"Role": `"Reviewer"`, "Model": `"pro"`},
		}),
		genericLine(2, subagentResult(childID)),
	)
	// Child transcript looks finished (trailing PLANNER_RESPONSE without tools),
	// but the live ConversationService says it is still running.
	writeSession(t, appDir, childID, "transcript.jsonl",
		plannerLine(1, "gemini-4-neon-high", 8_000, 4_000, 80),
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/product.v1.ConversationService/ListConversations" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("x-antigravity-csrf-token") != "secret-csrf" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			ParentConversationID string `json:"parentConversationId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ParentConversationID != parentID {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"conversations": []map[string]any{
				{
					"id": childID,
					"state": map[string]any{
						"runState": "RUN_STATE_RUNNING",
					},
				},
			},
		})
	}))
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	store := antigravity.Store{
		Dirs:    []string{appDir},
		Service: antigravity.NewServiceClient(addr, "secret-csrf"),
	}
	agents, err := store.Agents(parentID)
	if err != nil {
		t.Fatalf("Agents: %v", err)
	}
	if len(agents) != 1 {
		t.Fatalf("got %d agents, want 1", len(agents))
	}
	if agents[0].Finished {
		t.Errorf("agent Finished = true, want false from ConversationService RUN_STATE_RUNNING")
	}
	if agents[0].Description != "Reviewer" || agents[0].Reading.Used != 12_000 {
		t.Errorf("agent = %+v", agents[0])
	}
}

func TestStoreAgentsHandlesFailedInvokeAndIgnoresUnrelatedGenericOutput(t *testing.T) {
	appDir := t.TempDir()
	parentID := "parent-edge"
	realChildID := "child-real-2"

	writeSession(t, appDir, parentID, "transcript.jsonl",
		// Turn 1: invoke_subagent fails (no "Created the following subagent:" result).
		plannerLine(1, "gemini-4-neon-high", 10_000, 0, 50, map[string]any{
			"name": "invoke_subagent",
			"args": map[string]any{"Role": `"Failed Agent"`, "Model": `"flash_lite"`},
		}),
		genericLine(2, "Error: permission denied"),
		// Turn 3: unrelated read_file output happens to contain subagent creation text.
		plannerLine(3, "gemini-4-neon-high", 2_000, 10_000, 50, map[string]any{
			"name": "read_file",
			"args": map[string]any{"Path": `"/tmp/fixture_test.go"`},
		}),
		genericLine(4, subagentResult("phantom-child")),
		// Turn 5: real invoke_subagent succeeds and must get its own Role/Model, not Failed Agent's.
		plannerLine(5, "gemini-4-neon-high", 2_000, 12_000, 50, map[string]any{
			"name": "invoke_subagent",
			"args": map[string]any{"Role": `"Real Reviewer"`, "Model": `"pro"`},
		}),
		genericLine(6, subagentResult(realChildID)),
	)
	writeSession(t, appDir, realChildID, "transcript.jsonl",
		plannerLine(1, "gemini-4-neon-high", 5_000, 0, 50),
	)

	store := antigravity.Store{Dirs: []string{appDir}}
	agents, err := store.Agents(parentID)
	if err != nil {
		t.Fatalf("Agents: %v", err)
	}
	if len(agents) != 1 {
		t.Fatalf("got %d agents, want 1 (no phantom): %+v", len(agents), agents)
	}
	if agents[0].ID != realChildID || agents[0].Description != "Real Reviewer" {
		t.Errorf("agent = %+v, want ID=%s Description=%q", agents[0], realChildID, "Real Reviewer")
	}
}

func TestStoreAgentsToleratesUnreadableChildTranscript(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses file permissions")
	}
	appDir := t.TempDir()
	parentID := "parent-perm"
	childID := "child-locked"

	writeSession(t, appDir, parentID, "transcript.jsonl",
		plannerLine(1, "gemini-4-neon-high", 10_000, 0, 50, map[string]any{
			"name": "invoke_subagent",
			"args": map[string]any{"Role": `"Sandboxed Helper"`, "Model": `"flash"`},
		}),
		genericLine(2, subagentResult(childID)),
	)
	childPath := writeSession(t, appDir, childID, "transcript.jsonl",
		plannerLine(1, "gemini-4-neon-high", 5_000, 0, 50),
	)
	if err := os.Chmod(childPath, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(childPath, 0o644) })

	store := antigravity.Store{Dirs: []string{appDir}}
	agents, err := store.Agents(parentID)
	if err != nil {
		t.Fatalf("Agents failed on unreadable child transcript: %v", err)
	}
	if len(agents) != 1 || agents[0].ID != childID || agents[0].Reading.Used != 0 {
		t.Errorf("agents = %+v, want 1 agent with zero reading", agents)
	}
}
