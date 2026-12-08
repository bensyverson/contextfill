package hook_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bensyverson/contextfill/hook"
)

const (
	agyRootID  = "11111111-2222-4333-8444-555555555555"
	agyChildID = "22222222-3333-4444-8555-666666666666"
)

func agyPlanner(step int, model string, input, cacheRead int, toolCalls ...map[string]any) string {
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
	b, _ := json.Marshal(m)
	return string(b) + "\n"
}

func agyPayload(transcript, convID, rootID string, initialNumSteps int) string {
	b, _ := json.Marshal(map[string]any{
		"hookEventName":      "PostInvocation",
		"conversationId":     convID,
		"rootConversationId": rootID,
		"transcriptPath":     transcript,
		"initialNumSteps":    initialNumSteps,
	})
	return string(b)
}

func agySystemMessage(t *testing.T, out []byte) string {
	t.Helper()
	var r struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, out)
	}
	if len(r.InjectSteps) != 1 {
		t.Fatalf("got %d injectSteps, want 1: %s", len(r.InjectSteps), out)
	}
	return r.InjectSteps[0].SystemMessage.SystemMessage
}

func TestAntigravityMainThreadInjectsFillAfterCommit(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "transcript_full.jsonl")
	write(t, transcript, agyPlanner(1, "gemini-4-neon-high", 50_000, 300_000, map[string]any{
		"name": "run_command",
		"args": map[string]any{"CommandLine": "git commit -F msg.txt"},
	}))

	out, err := hook.RespondAntigravity(strings.NewReader(agyPayload(transcript, agyRootID, agyRootID, 1)), hook.Limits{Max: 40, MainMax: 33})
	if err != nil {
		t.Fatalf("RespondAntigravity: %v", err)
	}
	want := "contextfill: 35% of 1M · 350k tokens in context after this commit (over 33%)."
	if got := agySystemMessage(t, out); got != want {
		t.Errorf("systemMessage = %q, want %q", got, want)
	}
}

func TestAntigravitySubagentUsesMaxNotMainMax(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "transcript_full.jsonl")
	write(t, transcript, agyPlanner(1, "gemini-3.5-flash-lite", 50_000, 300_000, map[string]any{
		"name": "run_command",
		"args": map[string]any{"CommandLine": `"git commit -F msg.txt"`}, // compact double-quoted form
	}))

	payload := agyPayload(transcript, agyChildID, agyRootID, 0)
	out, err := hook.RespondAntigravity(strings.NewReader(payload), hook.Limits{Max: 40, MainMax: 33})
	if err != nil {
		t.Fatalf("RespondAntigravity: %v", err)
	}
	if got := agySystemMessage(t, out); strings.Contains(got, "over") {
		t.Errorf("systemMessage = %q, want no over warning for 35%% under --max 40", got)
	}

	out, err = hook.RespondAntigravity(strings.NewReader(payload), hook.Limits{Max: 30, MainMax: 50})
	if err != nil {
		t.Fatalf("RespondAntigravity: %v", err)
	}
	if got := agySystemMessage(t, out); !strings.Contains(got, "(over 30%)") {
		t.Errorf("systemMessage = %q, want over 30%% warning", got)
	}
}

func TestAntigravitySilentCasesEmitEmptyJSONObject(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name            string
		content         string
		initialNumSteps int
	}{
		{
			name: "non-commit run_command",
			content: agyPlanner(1, "gemini-4-neon-high", 10_000, 0, map[string]any{
				"name": "run_command",
				"args": map[string]any{"CommandLine": "git status"},
			}),
			initialNumSteps: 1,
		},
		{
			name:            "no tool calls",
			content:         agyPlanner(4, "gemini-4-neon-high", 10_000, 20_000),
			initialNumSteps: 4,
		},
		{
			name: "stale commit from earlier invocation",
			content: agyPlanner(1, "gemini-4-neon-high", 10_000, 0, map[string]any{
				"name": "run_command",
				"args": map[string]any{"CommandLine": "git commit -F m"},
			}),
			initialNumSteps: 4,
		},
		{
			name: "different tool",
			content: agyPlanner(2, "gemini-4-neon-high", 10_000, 0, map[string]any{
				"name": "read_file",
				"args": map[string]any{"Path": "/tmp/a"},
			}),
			initialNumSteps: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, strings.ReplaceAll(tc.name, " ", "_")+".jsonl")
			write(t, p, tc.content)
			out, err := hook.RespondAntigravity(strings.NewReader(agyPayload(p, agyRootID, agyRootID, tc.initialNumSteps)), hook.Limits{Max: 40, MainMax: 33})
			if err != nil {
				t.Fatalf("RespondAntigravity: %v", err)
			}
			if strings.TrimSpace(string(out)) != "{}" {
				t.Errorf("got %q, want {}", out)
			}
		})
	}
}

func TestAntigravityUnreadableTranscriptErrors(t *testing.T) {
	_, err := hook.RespondAntigravity(strings.NewReader(agyPayload("/no/such/transcript.jsonl", agyRootID, agyRootID, 0)), hook.Limits{})
	if err == nil {
		t.Error("RespondAntigravity succeeded with unreadable transcript")
	}
}
