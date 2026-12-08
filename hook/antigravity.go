package hook

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/bensyverson/contextfill/antigravity"
	"github.com/bensyverson/contextfill/fill"
)

const (
	antigravityShellTool = "run_command"
	antigravityEvent     = "PostInvocation"
)

// antigravityInput is the subset of Antigravity's PostInvocation payload this
// package reads. A subagent has conversationId != rootConversationId, and its
// transcriptPath points to its own transcript_full.jsonl.
type antigravityInput struct {
	HookEventName      string `json:"hookEventName"`
	ConversationID     string `json:"conversationId"`
	RootConversationID string `json:"rootConversationId"`
	TranscriptPath     string `json:"transcriptPath"`
	InitialNumSteps    int    `json:"initialNumSteps"`
}

type antigravityResponse struct {
	InjectSteps []antigravityInjectStep `json:"injectSteps,omitempty"`
}

type antigravityInjectStep struct {
	SystemMessage antigravitySystemMessage `json:"systemMessage"`
}

type antigravitySystemMessage struct {
	SystemMessage string `json:"systemMessage"`
}

// RespondAntigravity reads an Antigravity PostInvocation payload on r and,
// when the invocation's latest PLANNER_RESPONSE ran a committing run_command,
// returns the injectSteps JSON that hands the model its context fill. Any
// other invocation gets "{}".
func RespondAntigravity(r io.Reader, limits Limits) ([]byte, error) {
	var in antigravityInput
	if err := json.NewDecoder(r).Decode(&in); err != nil {
		return nil, fmt.Errorf("reading the hook payload: %w", err)
	}
	if in.HookEventName != "" && in.HookEventName != antigravityEvent {
		return []byte("{}"), nil
	}
	turn, err := antigravity.LastTurn(in.TranscriptPath)
	if errors.Is(err, fill.ErrNoUsage) {
		return []byte("{}"), nil
	}
	if err != nil {
		return nil, err
	}
	if turn.StepIndex < in.InitialNumSteps || !ranCommit(turn.ToolCalls) {
		return []byte("{}"), nil
	}
	if turn.Reading.Used == 0 {
		return nil, fmt.Errorf("%s: %w", in.TranscriptPath, fill.ErrNoUsage)
	}

	subagent := in.RootConversationID != "" && in.ConversationID != "" && in.ConversationID != in.RootConversationID
	out := antigravityResponse{
		InjectSteps: []antigravityInjectStep{
			{SystemMessage: antigravitySystemMessage{SystemMessage: message(turn.Reading, limits.For(subagent))}},
		},
	}
	return json.Marshal(out)
}

func ranCommit(calls []antigravity.ToolCall) bool {
	for _, tc := range calls {
		if tc.Name == antigravityShellTool && Commits(tc.Args["CommandLine"]) {
			return true
		}
	}
	return false
}
