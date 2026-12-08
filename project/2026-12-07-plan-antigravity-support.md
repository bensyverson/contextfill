# 2026-12-07 — Plan: Antigravity support

Add Google Antigravity (`agy` CLI, Antigravity desktop, Antigravity IDE) as a third harness alongside Claude Code and OpenCode, including bare context fill reads, `--agents`, the commit hook, and `contextfill hook install`/`uninstall`.

All design rulings come from [2026-12-07-antigravity-findings.md](2026-12-07-antigravity-findings.md):

- Read `<appDataDir>/brain/<conversation-id>/.system_generated/logs/transcript.jsonl` directly so bare `contextfill` works inside Antigravity's terminal sandbox with no network or directory listing under `~/.gemini`.
- Compute `Used = input_tokens + cache_read_tokens` from the latest `PLANNER_RESPONSE` with positive input tokens; resolve `Window` from verified model families and return `0` (`window unknown`) for unrecognized ones.
- Use `PostInvocation` (`injectSteps` with `systemMessage`) for the commit hook, guarding on `step_index >= initialNumSteps`, detecting subagents from `conversationId != rootConversationId`, and returning `{}` when silent.
- Install/uninstall the `"contextfill"` key in `~/.gemini/config/hooks.json` directly, preserving all other hooks and key order.

> Imported into `job` on 2026-12-07 under root `qJT3Cy`; the tracker is now the current plan.

```yaml
tasks:
  - title: Antigravity support
    ref: root
    desc: |
      Add Google Antigravity as a supported harness in contextfill: reading
      session fill and subagents from Antigravity transcripts, answering
      Antigravity's PostInvocation commit hook, installing/uninstalling that
      hook in ~/.gemini/config/hooks.json, and wiring everything through the
      CLI and documentation.

      Findings and binding rulings live in
      project/2026-12-07-antigravity-findings.md.
    children:
      - title: Add Antigravity harness detection and transcript reader
        ref: reader
        desc: |
          Add fill.Antigravity to package fill and implement the antigravity/
          reader package satisfying fill.Source, strictly red/green TDD with
          synthetic JSONL fixtures.

          Already decided (project/2026-12-07-antigravity-findings.md):
          - Harness name is "antigravity" with alias "agy"; Detect checks
            ANTIGRAVITY_AGENT == "1" (alongside OPENCODE == "1", falling back
            to ClaudeCode); SessionEnv is ANTIGRAVITY_CONVERSATION_ID.
          - Look up <appDataDir>/brain/<id>/.system_generated/logs/transcript.jsonl
            (falling back to transcript_full.jsonl) across $ANTIGRAVITY_APP_DATA_DIR
            when set, or ~/.gemini/{antigravity-cli,antigravity,antigravity-ide}.
            Never require listing ~/.gemini when $ANTIGRAVITY_APP_DATA_DIR is set,
            so bare contextfill works inside Antigravity's terminal sandbox.
          - Latest reads the newest PLANNER_RESPONSE line with
            input_tokens + cache_read_tokens > 0. WindowFor maps verified Gemini
            (2.5+, 3+, 3.5+, 4+, gemini-pro-orchestrator*) and Claude families
            (matching transcript.WindowFor, tolerating -low/-medium/-high effort
            suffixes) and returns 0 for unrecognized families.
          - Agents parses invoke_subagent tool calls and their following GENERIC
            conversationId results from the parent transcript (handling both
            normal JSON strings and compact transcript JSON-quoted strings),
            reads each child's transcript for model/reading/finished state, and
            optionally enriches live runState and child discovery from
            ConversationService when ANTIGRAVITY_LS_ADDRESS and
            ANTIGRAVITY_CSRF_TOKEN are reachable.

          Seams: fill/harness.go, fill/fill_test.go, new package antigravity/.
          Out of scope: hook payload handling, hook installation, CLI wiring.
        criteria:
          - fill.ParseHarness accepts "antigravity" and "agy", Detect recognizes ANTIGRAVITY_AGENT=1, and SessionEnv returns ANTIGRAVITY_CONVERSATION_ID.
          - antigravity.Latest reads synthetic transcript fixtures, sums input_tokens + cache_read_tokens, skips turns without usage, and returns ErrNoUsage when none exist.
          - antigravity.WindowFor returns 1M for verified Gemini and Claude 1M models, 200k for older Claude models, and 0 for unknown model families.
          - antigravity.Agents lists subagents from parent transcripts (both compact and full arg quoting) and merges live ConversationService runState when available, covered by httptest and fixture tests.
          - go test ./fill/... ./antigravity/... passes cleanly.

      - title: Add Antigravity PostInvocation commit hook handler
        ref: hook
        blockedBy: [reader]
        desc: |
          Add RespondAntigravity to package hook so contextfill hook --harness
          antigravity answers Antigravity's PostInvocation lifecycle hook.

          Already decided (project/2026-12-07-antigravity-findings.md):
          - Decode conversationId, rootConversationId, transcriptPath, and
            initialNumSteps from stdin JSON.
          - Inspect the latest PLANNER_RESPONSE in transcriptPath. Fire only
            when step_index >= initialNumSteps and at least one run_command
            tool call has a CommandLine matching hook.Commits (handling both
            plain and compact JSON-quoted string args).
          - Distinguish subagent from main thread via
            rootConversationId != "" && conversationId != "" &&
            conversationId != rootConversationId.
          - When firing, output JSON with injectSteps containing a
            systemMessage carrying hook's standard fill message (with --max
            and --main-max limits). When silent, output {}.

          Seams: hook/antigravity.go, hook/antigravity_test.go.
          Out of scope: hooks.json installer and CLI flag wiring.
        criteria:
          - RespondAntigravity emits valid injectSteps systemMessage JSON after a committing run_command on the current invocation.
          - RespondAntigravity applies MainMax for main thread (conversationId == rootConversationId) and Max for subagents (conversationId != rootConversationId).
          - RespondAntigravity emits {} for non-commit commands, invocations without tool calls, and stale commits whose step_index < initialNumSteps.
          - go test ./hook/... passes cleanly.

      - title: Add Antigravity hooks.json installer and uninstaller
        ref: install
        blockedBy: [reader]
        desc: |
          Add Antigravity hook install and uninstall support to package install,
          managing the "contextfill" top-level entry in ~/.gemini/config/hooks.json.

          Already decided (project/2026-12-07-antigravity-findings.md):
          - AntigravityPlace resolves ~/.gemini/config/hooks.json; Present is
            true when any of ~/.gemini/antigravity-cli, ~/.gemini/antigravity,
            or ~/.gemini/antigravity-ide exists.
          - Hook command includes --harness antigravity alongside --max and
            --main-max.
          - MergeAntigravity adds or replaces the "contextfill" PostInvocation
            command hook (timeout 10), keeping every other top-level hook entry
            untouched and in order; a second run is a no-op (Unchanged).
          - RemoveAntigravity removes only contextfill's hook entry, preserving
            all other hooks; invalid JSON fails with ErrInvalidSettings without
            writing.

          Seams: install/where.go, install/binary.go, install/antigravity.go,
          install/antigravity_test.go.
          Out of scope: CLI wiring and docs.
        criteria:
          - AntigravityPlace detects presence from ~/.gemini/antigravity-cli, ~/.gemini/antigravity, or ~/.gemini/antigravity-ide and targets ~/.gemini/config/hooks.json.
          - MergeAntigravity is idempotent, preserves unrelated hooks in order, replaces an outdated contextfill path/flags in place, and rejects invalid JSON without modifying the file.
          - RemoveAntigravity removes only the contextfill hook and leaves other hooks intact.
          - go test ./install/... passes cleanly.

      - title: Wire Antigravity into CLI, help, README, and smoke test
        ref: cli
        blockedBy: [reader, hook, install]
        desc: |
          Wire Antigravity through cmd/contextfill (bare reads, --agents,
          --json, --max, --harness antigravity|agy, hook, hook install, hook
          uninstall), update --help, README.md, and AGENTS.md, and verify both
          the full test suite and a live read of this running Antigravity
          session.

          Seams: cmd/contextfill/source.go, cmd/contextfill/run.go,
          cmd/contextfill/options.go, cmd/contextfill/install.go,
          cmd/contextfill/antigravity_test.go, README.md, AGENTS.md.
        criteria:
          - CLI tests cover bare read, --agents, --json, --max, hook, hook install, and hook uninstall for Antigravity.
          - contextfill --help, contextfill hook install --help, README.md, and AGENTS.md accurately document Antigravity support and its hook.
          - Running the built binary inside this Antigravity session reads the live session inside the sandbox and exits 0.
          - go fix ./..., gofmt, go vet ./..., go mod tidy, and go test ./... all pass cleanly.
```
