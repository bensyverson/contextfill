package antigravity

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/bensyverson/contextfill/fill"
)

const (
	stepPlannerResponse = "PLANNER_RESPONSE"
	stepGeneric         = "GENERIC"
)

// ToolCall is one tool invocation recorded on a PLANNER_RESPONSE line.
type ToolCall struct {
	Name string
	Args map[string]string
}

// Turn is a parsed PLANNER_RESPONSE turn from an Antigravity transcript.
type Turn struct {
	StepIndex int
	Reading   fill.Reading
	ToolCalls []ToolCall
}

// rawToolCall mirrors the JSON shape of one element in tool_calls.
type rawToolCall struct {
	Name string                     `json:"name"`
	Args map[string]json.RawMessage `json:"args"`
}

// rawEntry is the subset of a transcript.jsonl line this package reads.
type rawEntry struct {
	StepIndex       int           `json:"step_index"`
	Type            string        `json:"type"`
	Model           string        `json:"model"`
	InputTokens     int           `json:"input_tokens"`
	CacheReadTokens int           `json:"cache_read_tokens"`
	ToolCalls       []rawToolCall `json:"tool_calls"`
	Content         string        `json:"content"`
}

func (e rawEntry) used() int {
	return e.InputTokens + e.CacheReadTokens
}

func (e rawEntry) reading() fill.Reading {
	return fill.Reading{
		Model:  e.Model,
		Used:   e.used(),
		Window: WindowFor(e.Model),
	}
}

func (e rawEntry) toolCalls() []ToolCall {
	if len(e.ToolCalls) == 0 {
		return nil
	}
	out := make([]ToolCall, 0, len(e.ToolCalls))
	for _, tc := range e.ToolCalls {
		args := make(map[string]string, len(tc.Args))
		for k, raw := range tc.Args {
			args[k] = decodeArg(raw)
		}
		out = append(out, ToolCall{Name: tc.Name, Args: args})
	}
	return out
}

// decodeArg extracts a tool argument as a string. transcript_full.jsonl stores
// plain JSON strings, while compact transcript.jsonl double-encodes string
// args as a JSON-quoted string inside a JSON string; unwrap once when so.
func decodeArg(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return string(raw)
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var inner string
		if err := json.Unmarshal([]byte(s), &inner); err == nil {
			return inner
		}
	}
	return s
}

// scanTranscript calls fn for each valid JSON line in path, skipping blank or
// malformed lines.
func scanTranscript(path string, fn func(rawEntry)) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening transcript: %w", err)
	}
	defer f.Close()

	r := bufio.NewReader(f)
	for {
		line, readErr := r.ReadBytes('\n')
		if len(line) > 0 {
			var e rawEntry
			if json.Unmarshal(line, &e) == nil {
				fn(e)
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return fmt.Errorf("reading %s: %w", path, readErr)
		}
	}
}

// Latest returns the reading of the newest PLANNER_RESPONSE with positive
// input tokens in the transcript at path.
func Latest(path string) (fill.Reading, error) {
	var best *rawEntry
	if err := scanTranscript(path, func(e rawEntry) {
		if e.Type == stepPlannerResponse && e.used() > 0 {
			cp := e
			best = &cp
		}
	}); err != nil {
		return fill.Reading{}, err
	}
	if best == nil {
		return fill.Reading{}, fmt.Errorf("%s: %w", path, fill.ErrNoUsage)
	}
	return best.reading(), nil
}

// LastTurn returns the most recent PLANNER_RESPONSE in path, including its
// step index, reading, and unwrapped tool calls.
func LastTurn(path string) (Turn, error) {
	var last *rawEntry
	var lastUsable *rawEntry
	if err := scanTranscript(path, func(e rawEntry) {
		if e.Type != stepPlannerResponse {
			return
		}
		cp := e
		last = &cp
		if e.used() > 0 {
			lastUsable = &cp
		}
	}); err != nil {
		return Turn{}, err
	}
	if last == nil {
		return Turn{}, fmt.Errorf("%s: %w", path, fill.ErrNoUsage)
	}
	r := last.reading()
	if r.Used == 0 && lastUsable != nil {
		r = lastUsable.reading()
	}
	return Turn{
		StepIndex: last.StepIndex,
		Reading:   r,
		ToolCalls: last.toolCalls(),
	}, nil
}
