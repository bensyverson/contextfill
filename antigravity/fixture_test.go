package antigravity_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeSession writes lines as an Antigravity transcript under
// <appDir>/brain/<id>/.system_generated/logs/<filename>.
func writeSession(t *testing.T, appDir, id, filename string, lines ...string) string {
	t.Helper()
	dir := filepath.Join(appDir, "brain", id, ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, filename)
	body := strings.Join(lines, "\n")
	if body != "" {
		body += "\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func userLine(step int, text string) string {
	b, _ := json.Marshal(map[string]any{
		"step_index": step,
		"source":     "USER_EXPLICIT",
		"type":       "USER_INPUT",
		"status":     "DONE",
		"content":    text,
	})
	return string(b)
}

func plannerLine(step int, model string, input, cacheRead, output int, toolCalls ...map[string]any) string {
	m := map[string]any{
		"step_index":        step,
		"source":            "MODEL",
		"type":              "PLANNER_RESPONSE",
		"status":            "DONE",
		"model":             model,
		"input_tokens":      input,
		"cache_read_tokens": cacheRead,
		"output_tokens":     output,
	}
	if len(toolCalls) > 0 {
		m["tool_calls"] = toolCalls
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func genericLine(step int, content string) string {
	b, _ := json.Marshal(map[string]any{
		"step_index": step,
		"source":     "MODEL",
		"type":       "GENERIC",
		"status":     "DONE",
		"content":    content,
	})
	return string(b)
}

func subagentResult(childID string) string {
	return "Created the following subagent:\n{\n  \"conversationId\":  \"" + childID + "\",\n  \"logAbsoluteUri\":  \"file:///tmp/brain/" + childID + "/.system_generated/logs/transcript.jsonl\"\n}\nThe subagent will send you a message when it has completed its task."
}
