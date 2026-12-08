# 2026-12-07 — Antigravity: where a session's fill lives and how hooks work

Empirical findings from Antigravity CLI (`agy`) on Ben's machine. Sources: local transcripts surveyed read-only with `scripts/antigravity-shape.sh` (field paths and counts only, no content), `agy models`, `ConversationService` (`GetConversation` and `ListConversations`), and two disposable live `agy -p` hook probes (main thread and subagent) run in `/tmp`.

## 1. Where a session's transcript lives

- **Three product directories under `~/.gemini/`:** `antigravity-cli` (CLI), `antigravity` (desktop app), and `antigravity-ide` (IDE).
- **Transcript path:** `<appDataDir>/brain/<conversation-id>/.system_generated/logs/transcript.jsonl` (compact) and `transcript_full.jsonl` (untruncated).
- **Inside an agent shell, the sandbox allows reading the current session's own transcript** directly via `$ANTIGRAVITY_APP_DATA_DIR/brain/$ANTIGRAVITY_CONVERSATION_ID/.system_generated/logs/transcript.jsonl`, while blocking both `ls ~/.gemini` and HTTP calls to `$ANTIGRAVITY_LS_ADDRESS`. Reading the transcript file directly therefore works inside Antigravity's terminal sandbox with zero permission prompts.
- **Per-turn token fields:** Each model step is a JSONL line with `type == "PLANNER_RESPONSE"`, carrying `step_index`, `model`, `input_tokens`, `cache_read_tokens`, `output_tokens`, and optional `tool_calls`.
- **`input_tokens` excludes cached tokens.** Across consecutive turns in a live session, turn $N$'s `cache_read_tokens` matches turn $N-1$'s `input_tokens + cache_read_tokens`, confirming the input side of a turn is `input_tokens + cache_read_tokens` (same formula as Claude Code and OpenCode).
- **`tool_calls[].args` encoding quirk:** In `transcript_full.jsonl` (which hook payloads pass as `transcriptPath`), `tool_calls[].args` holds normal JSON values (`"CommandLine": "git commit ..."`). In compact `transcript.jsonl`, string values are JSON-encoded strings inside strings (`"CommandLine": "\"git commit ...\""`). Any reader inspecting `tool_calls[].args` must unwrap a JSON-quoted string when present.

## 2. How a shell inside Antigravity names its session

Every shell and hook process Antigravity starts receives:

- `ANTIGRAVITY_AGENT=1`
- `ANTIGRAVITY_CONVERSATION_ID=<uuid>` (the running conversation's own ID, including for subagents)
- `ANTIGRAVITY_APP_DATA_DIR=<abs path>` (e.g. `~/.gemini/antigravity-cli`)
- `ANTIGRAVITY_LS_ADDRESS` and `ANTIGRAVITY_CSRF_TOKEN` (for local `ConversationService`)

## 3. Model names and context windows

`agy models` reports the available models (`gemini-4-neon-*`, `gemini-4-carbon-*`, `gemini-4-hydrogen-*`, `gemini-pro-orchestrator*`, `claude-opus-5-5-*`, `claude-sonnet-5-5-*`), and subagents launched with `flash_lite` record `gemini-3.5-flash-lite`.

**Nothing per-session records the window:** neither `transcript.jsonl`, `ConversationService`, nor hook payloads include a context window field.

**Decision:** `antigravity.WindowFor` maps verified families from their documented windows:

- Gemini 2.5+, Gemini 3+, Gemini 3.5+, Gemini 4+, and `gemini-pro-orchestrator*`: **1M** (`1_000_000`).
- Claude models (`claude-*`): the same rule as `transcript.WindowFor` (1M for Opus 4.7+, Sonnet 5+, Haiku 5.5, Fable 5+, or `[1m]`; otherwise 200k). Effort suffixes (`-low`, `-medium`, `-high`) follow the version and are ignored.
- Any unrecognized model family: **0** (`"window unknown"`), never guessed.

**What would reopen this:** Antigravity recording the active context window in `transcript.jsonl` or `ConversationService`. Read it from there and retire the table.

## 4. Subagents

- Subagents are child conversations with their own UUID and transcript under `<appDataDir>/brain/<child-id>/.system_generated/logs/transcript.jsonl`.
- In the parent's transcript, an `invoke_subagent` tool call carries `Role` (description) and `Model`, and the following `GENERIC` step's text contains JSON with `"conversationId"`.
- Outside the sandbox, `ConversationService/ListConversations` (`POST http://$ANTIGRAVITY_LS_ADDRESS/product.v1.ConversationService/ListConversations` with `{"parentConversationId": "<id>", "includeArchived": true}`) returns each child's `id`, `metadata.parentConversationId`, and live `state.runState` (`RUN_STATE_IDLE` vs `RUN_STATE_RUNNING` / `RUN_STATE_CANCELLING`). Note `GetConversation` returns the `Conversation` object directly (not wrapped in `{"conversation": ...}`), and subagents have an empty `state.summary`, so `Role` from the parent transcript is the better task description.

## 5. Commit hook mechanics

- Antigravity discovers global lifecycle hooks from `~/.gemini/config/hooks.json` (a JSON object keyed by hook name, e.g. `"contextfill"`), and workspace hooks from `.agents/hooks.json`.
- **Why `PostToolUse` won't work:** Antigravity's documented `PostToolUse` output only supports `overwriteResult` (replacing the tool's output) and has no `additionalContext` field like Claude Code. Replacing `git commit`'s stdout/stderr would destroy commit hashes and pre-commit errors.
- **Why `PostInvocation` works cleanly (verified live on both main thread and subagent):**
  - `PostInvocation` fires once per model turn after tool calls finish, receives `conversationId`, `rootConversationId`, `transcriptPath` (pointing to `transcript_full.jsonl`), and `initialNumSteps`, and supports returning `{"injectSteps": [{"systemMessage": {"systemMessage": "..."}}]}`.
  - At the moment `PostInvocation` runs, `transcriptPath` already has the invocation's `PLANNER_RESPONSE` (with token counts and `tool_calls`) and its `GENERIC` tool result flushed to disk.
  - Guarding on `latestPlanner.StepIndex >= payload.InitialNumSteps` ensures a stale earlier commit can never re-fire on a later turn that didn't emit a new planner response.
  - **Subagent detection needs no network:** every hook payload includes both `conversationId` and `rootConversationId`. A subagent has `rootConversationId != "" && conversationId != rootConversationId` (verified live), and its `transcriptPath` is its own transcript.
  - When silent (no committing `run_command`), the hook must output `{}` (valid JSON object), not empty bytes.

## 6. Hook installation

**Decision:** `contextfill hook install --harness antigravity` merges a `"contextfill"` entry into `~/.gemini/config/hooks.json` directly (matching Claude Code's `settings.json` installer, with no extra plugin directory to distribute). Antigravity is considered present when any of `~/.gemini/antigravity-cli`, `~/.gemini/antigravity`, or `~/.gemini/antigravity-ide` exists.
