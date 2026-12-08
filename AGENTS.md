IMPORTANT: As you implement features, keep the [README](README.md) and `contextfill --help` up to date; they are the documentation.

## Overview

You are working on `contextfill`, a small Go CLI that tells a Claude Code, OpenCode, or Antigravity session how full its context window is, so an agent can check before it starts more work. It sums the input side of the session's latest assistant turn. `fill/` holds what all readers share: `Reading`, `Agent`, the `Source` interface and harness detection. `transcript/` is Claude Code's reader, over the session's transcript (`~/.claude/projects/<project>/<session id>.jsonl`). `opencode/` is OpenCode's, over its running server's local HTTP API ([why](project/2026-10-24-opencode-findings.md)). `antigravity/` is Antigravity's, over `<appDataDir>/brain/<conversation-id>/.system_generated/logs/transcript.jsonl` with optional live subagent `runState` from `ConversationService` ([why](project/2026-12-07-antigravity-findings.md)). `hook/` answers Claude Code's `PostToolUse` hook, OpenCode's plugin, and Antigravity's `PostInvocation` hook, telling the model its fill after a commit. `install/` puts that hook into Claude Code's settings, Antigravity's `~/.gemini/config/hooks.json`, or links the OpenCode plugin, for `contextfill hook install` and `uninstall`, touching nothing else in any of them. `cmd/contextfill/` is the thin CLI over all of them.

Review baseline: 2026-12-07T18:30:00-06:00

## Documentation

- [README.md](README.md) — what the tool is, install, quick start and exit codes
- [project/](project/) — dated plans, findings and decisions; [project/gotchas.md](project/gotchas.md) holds project traps

## Ground rules

- **This repo is public, and transcripts are private.** Never commit a real transcript or anything lifted from one — prompts, file paths, task descriptions, token figures. Test fixtures are synthetic and built in the test (`transcript/fixture_test.go`, `antigravity/fixture_test.go`).
- **The transcript format is Claude Code's, not ours, and it is undocumented.** It reads only `type`, `isSidechain`, `requestedModel`, `message.model` and `message.usage` from each line, each subagent's `.meta.json` beside its transcript, from a hook payload `transcript_path`, `agent_id`, `tool_name` and `tool_input.command`, and from the environment `CLAUDE_CODE_DISABLE_1M_CONTEXT`. The transcript doesn't record the window: it comes from the model name by the rule in Claude Code's docs ([why](project/2026-10-26-window-from-model-name.md)). When Claude Code changes one, fix the reader and add a fixture case for the new shape; never guess past a field that's missing.
- **OpenCode's API is OpenCode's, not ours.** From it `opencode/` reads only a session's `id`, `parentID`, `title`, `model`, `location.directory` and `time.{updated,idle}`; an assistant message's `model` and `tokens.{input,cache.read,cache.write}`; a model's `id`, `providerID` and `limit.context`; and each list's `data` and `cursor.next`. From the plugin's payload, `contextfill hook --harness opencode` reads `tool`, `sessionID` and `input.command`; the plugin (`opencode/plugin/contextfill.js`) passes OpenCode's event fields through and decides nothing. Its fixtures are a synthetic `httptest` server (`opencode/server_test.go`) that mirrors the real one's quirks; when the real server surprises you, teach the fake first, red, then fix the client. `opencode/` never reads OpenCode's SQLite store (only `scripts/opencode-shape.sh` surveys it): its schema is private, and its older tables still look valid while going stale.
- **Antigravity's transcript and hook format belong to Antigravity, not us.** `antigravity/` reads only `step_index`, `type`, `model`, `input_tokens`, `cache_read_tokens`, `tool_calls` (`run_command`, `invoke_subagent`) and `content` (`Created the following subagent:` JSON) from transcripts, optional `ListConversations` (`id`, `annotations.title`, `state.{summary,runState}`, `nextPageToken`) from `ConversationService`, and `conversationId`, `rootConversationId`, `transcriptPath`, `initialNumSteps`, `hookEventName` from `PostInvocation` hook payloads. Never list `~/.gemini` when `$ANTIGRAVITY_APP_DATA_DIR` is set (bare reads must work inside Antigravity's terminal sandbox), and return `"window unknown"` (`0`) for unrecognized model families rather than guessing. Its fixtures are synthetic (`antigravity/fixture_test.go`); `scripts/antigravity-shape.sh` surveys real transcripts read-only without printing content.
- **A bare `contextfill` reports, it doesn't print a primer.** This breaks the shared CLI rule on purpose: the tool has one read, and the point is to run it often. `--help` is the primer.
- **Build and install:** `make install` puts `contextfill` in `$GOBIN`; `make hooks` once per clone installs the pre-commit hook (go vet, go fix, gofmt, go mod tidy, tests, `agents check`).

<!-- agents:begin core@2a7a02 -->
## Working rules

**Understand the why.** Work out the goal behind a request before solving it, from the docs and the context — beware the XY problem.

**Diverge, then converge.** First brainstorm options (create choices), weigh them against the user's goals, recommend one (make choices), then execute it. *A session* says when to stop for the user instead.

**Ambiguity.** If the *code* could go several ways, choose the idiomatic one for the language. If the *requirement* could, choose the reading that best serves the user's goal, and record it as a decision.

**Dependencies.** Avoid them unless re-implementing would be unreasonable; ask before adding one; each is security and maintenance surface.

**TDD, strictly red/green.** Write tests for every case and every new method first, watch them *all* fail, then implement. A test that is green during red tests nothing — remove or rewrite it. If an existing test must change to pass because the behavior or expectation has changed, explain why clearly. Every bug fix starts with a regression test.

**Plans and tasks live in `job`.** Open a work session with `job orient` (no arguments). Don't use Plan Mode or ad-hoc todo lists.

**Read by situation, not by habit.** The head of `AGENTS.md` has a *What to read, when* table: each row names a situation and the doc it calls for. Read a doc when its row applies.

**Don't tour the codebase.** Start from the README and the docs (an Explore agent is fine); dig only where the task leads — once you have a specific need, read as much as that need requires.

**Scripts.** Analysis tooling goes in `scripts/` so it can be re-run — check there before writing one.

**Shell variables.** Never store a command or a list of arguments in a plain shell variable. zsh doesn't split `$VAR` into words, so `git commit -- $FILES` passes one path made of every name. Use a function or an array, or write it out. This applies on remote machines too.

**Critique before declaring done.** Re-read the original request: is the need actually met? Do lint and tests pass? Are docs updated? What would an expert flag? Fix serious flaws before reporting.

**Tidiness.** No stray files in the repo root; delete transients, and file valuable artifacts (reports, scripts) where they belong.

**Documentation.** Keep the project docs current as you build. Touch the README only when a doc file is added or new users must know.

**Traps.** A project quirk that cost you time goes in a `## Traps` section of the README in the folder it's about, as one line of about 30 words: `- **<symptom>** → <what to do>. (confirmed YYYY-MM-DD)`. Anything longer is a bug to fix or a doc to write. When you hit a documented trap, delete it if it no longer happens, or update its date if it does.

**Where these rules come from.** The marked regions are generated and shared across repos via a CLI tool named `agents`; don't edit inside them. If a rule here is wrong, misled you or cost you time, say so in `project/gotchas.md` prefixed `rule:`; that is how shared rules get reviewed.

**Local rulings.** A repo-local ruling, or an override of a shared rule, lives in the project-owned head of `AGENTS.md`, above the generated regions. Keep these extremely concise and directive.

**American English.** Write American English everywhere; code, comments, docs, commit messages, memories: color, behavior, center, -ize, labeled, gray, catalog. Keep an external API's own spelling as-is (e.g. Apple's `isCancelled`).

## A session

- **Start from the handoff doc in `project/`, if the last session left one, and `job orient`.** A handoff is current only if nothing has been committed since it (`git log` after its date); an older one is history, not a starting point. A handoff the user pastes wins.
- **On the main thread, read `project/agents/delegation.md` in full before you begin, so whether to delegate is a choice, not a default.** A subagent skips this: its brief is its scope, and it doesn’t delegate further.
- **Work as if the user isn't around, even when they're replying.** At each decision, find the options, recommend one and go ahead with it. The user is *on* the loop, reading your reports, not *in* it. Stop for them only at a major fork: a philosophical or taste question about the system's design. At the end, report each decision you made, with the options you passed over and when the user would pick one of them instead.
- **Before starting, say what needs the user's eyes.**
- **Get independent review of the code you land**, at the triggers in `project/agents/review.md`, and before handoff.
- **Keep working while there's work; once past your context line, start nothing new.** The main thread's line is 33%, a subagent's 40% (read with contextfill; never estimate). Those are defaults: when the contextfill hook names a line, its line wins. The line is where wrapping up begins: finishing what's in flight and handing off happen after it, however far past it that takes. It is not a cutoff, so until you reach it, keep taking on work; don't start wrapping up early. A delegating main thread: delegation.md ▸ Carving the work.

## Git

- Offer to commit when a unit of work is complete and accepted. Rebase onto upstream; ask on real conflicts, explaining the conflict in plain terms first.
- Commit all uncommitted files together — later changes usually depend on earlier ones, and a half-working state helps nobody. Never amend.
- The subject completes "This commit…": present-tense verb first — "Adds…", "Fixes…", "Retires…". Detail goes in the body.
- Pass the message with `-F <file>`, not inline `-m`; the shell interprets `-m` first. Same for `job`: `note`, `done`, `add` and `edit` all take `-F <file>` (`-F -` reads stdin).
- Pre-commit hooks run the formatter and tests. Run them yourself first (see the stack rules).
- Never pipe a gating command (`git commit … | tail`) — the pipe swallows its exit status, so a following `&&` runs even after a failure.
- Before pushing a repo you haven't been working in, check what's ahead of upstream (`git log @{u}..`). Push only commits you made, or ask.
<!-- agents:end core -->

<!-- agents:begin principles@7a5b19 -->
## Principles

Defaults, not laws. When we break one, we do it consciously and say so in the report and the docs.

- **Pragmatism.** Builders, not purists. Practical choices that serve the near-term goal and protect the long-term one.
- **Eat the frog.** No band-aids. Given an easy-but-compromised path and a correct one, take the correct one; fix problems at the source. Keep YAGNI in mind, but when a need is obvious, don't underdeliver.
- **Composability.** Simple, strong components composed into systems — never a monolith.
- **Library + thin executable.** Core logic in a library; the app or CLI is a light consumer, so the core can be reused elsewhere. An adapter that holds a decision rather than wiring one is a bug.
- **Decoupling.** Tight coupling makes testing, debugging and refactoring hard — separate concerns. Separating a model, its storage and its UI is the everyday case: databases and UI frameworks change; today's web app may grow a CLI or mobile app.
- **Just enough abstraction.** One layer around an LLM provider is prudent; a `TextGenerationProvider` above it is not.
- **Readable file sizes.** Aim for files a reader can hold in their head (a few hundred lines; ~400 is the comfortable ceiling). Past ~2k lines, navigation degrades and errors accumulate; splitting also makes functionality discoverable by filename.
- **Comments say why, not what.** Doc comments state *what* concisely; other comments only explain the non-obvious. No change history in comments. Most code needs none.
- **Strongly typed.** Prefer enums, named constants and config over magic strings and numbers; prefer typed structs over dictionaries, even for wire types. Two packages exchanging data across a serialization seam share **one** struct that both import, never a hand-written twin on each side — the type checker cannot see across encode/decode, and two definitions drift. Given a bool and a typed constant, take the typed constant: a bool named for one consequence gets reused to gate the others until it means several things, so name the underlying *fact* as a type and let the behaviors follow.
- **Previews.** Give each UI component a way to render in its various states — a SwiftUI `#Preview`, a demo page, a story — the foundation for tests and for human review.
- **Async by default.** Keep the app interactive during heavy work; surface loading and error states. On the web, prefer progressive enhancement over full reloads.
- **Event streams where they fit.** Append-only logs are auditable, undoable, and time-travelable.
<!-- agents:end principles -->

<!-- agents:begin stage-build@3d5d83 -->
## Stage: BUILD

Pre-launch, zero users, no existing data. Never spend effort on backward compatibility — assume every use is green-field — but flag breaking changes and update the affected tests. Be ambitious: if a feature is important, build it fully now rather than an MVP; balance that against over-engineering and future-proofing.
<!-- agents:end stage-build -->

<!-- agents:begin go@4864fc -->
## Go

- Before committing: `go fix ./...`, `gofmt -w .`, `go vet ./...` and `go mod tidy`, then the tests you touched. `go fix` converges over several passes — "re-run to apply more" is progress, not failure; re-run until clean before editing code. The pre-commit hook `agents hooks install` writes checks all four without rewriting anything, then runs the tests.
- **Run `go fix ./...` before staging, not just before committing.** A pre-commit hook that re-stages `gofmt` rewrites will not re-stage `go fix` rewrites: a file `go fix` changed that is already gofmt-clean commits unfixed, and your working tree quietly diverges from what you committed.
- **Tests that share a database need `-p 1` and a database per agent.** `go test ./...` runs packages in parallel, so packages that seed the same fixtures and truncate the same tables produce a wall of unrelated-looking failures that survives a re-run and reads as a real regression.
- **Schema changes are numbered migrations** in the project's migrations directory (the head names it). Never run one by hand — the binary migrates when it starts or opens the database and records the version; the next run applies it. Read the full note history on the task (`job show <id>`) before writing schema; it is the most expensive thing to change.
- **On SQLite:** **`CHECK` passes on NULL.** `CHECK (a = b)` admits any row where either side is NULL — guard every comparison with `IS NOT NULL`, or it enforces nothing.
- **On SQLite:** **NULLs are distinct in a `UNIQUE` index.** A nullable column in a dedup key admits duplicates forever; wrap it in `COALESCE(col, '')` in the index expression.
- **On SQLite:** **Never hold a transaction open across a model or network call.** `BeginTx` is deferred — it pins a read snapshot at the first read, so the write at the end fails with `SQLITE_BUSY_SNAPSHOT` if any other connection committed meanwhile, and `busy_timeout` cannot rescue it because waiting cannot refresh a stale snapshot. Split into a step that reads and calls but writes nothing, and a short transaction that persists the result.
- Wire types are structs, not `map[string]any`, unless the shape is genuinely dynamic.
- **`r.ParseForm()` reads a body only when it is urlencoded**; for multipart it leaves it empty without erroring. Keep one wire format per route — a handler that accepts two body shapes needs two sets of checks where the design wanted one.
<!-- agents:end go -->

<!-- agents:begin docs@5a5b31 -->
## Documentation practice

- **Plans, findings, designs and decisions go in `project/` as dated documents** (`YYYY-MM-DD-title.md`) — the written history of the project. They are point-in-time records: correct an earlier one *in place*, as a marked block quote, rather than silently editing a number or leaving a stale claim standing. Do not add them to the doc list in AGENTS.md.
- **Every figure names the tool and flags that reproduce it.**
- **Work decided against goes in `project/backlog.md`**, not into silence: one dated H2 per item — what it is, why it's parked, and *what would un-park it*. Nothing there is scheduled or blocking; active work lives in `job`. Check it before proposing something that sounds novel.
- **When a finding overturns a premise, edit the premise.** Readers act on the title and opening; a correction appended underneath doesn't reach them.
- **A wrong documented cause is worse than none** — it stops the next reader looking. Correcting one means saying it was wrong, not quietly rewording.
- **Open the note before you cite it**, and check whether a recorded ruling has been superseded before passing it on.
- **Every repo has a README; if none exists, write one (delegate it if you can).** It is tight: the project's name and a one-line description a non-technical reader understands (6th-grade reading level); one short paragraph of what it is; how to install or consume it; a crisp Quick Start with an example or two; links out to the specific docs for anything more; authorship and license at the end.
- **The head of `AGENTS.md` says where the documentation lives, in its *What to read, when* table; keep the table current with formal documentation, but exclude project/ docs such as plans and research.** AGENTS.md is read by every agent, even subagents, so keep it focused and intentional.
<!-- agents:end docs -->

<!-- agents:begin index@7e57c7 -->
## Situational instructions

These files carry instructions for specific situations. When one applies, read the file before acting and follow it.

| Situation | File |
|---|---|
| Before building or extending a command-line tool | `project/agents/cli-design.md` |
| Before filing or claiming work in job, and when running as a subagent | `project/agents/jobs.md` |
| Before dispatching any subagent | `project/agents/delegation.md` |
| The first time a tool call is refused or denied, and before briefing a subagent | `project/agents/harness.md` |
| Before writing a plan, importing a `tasks:` block, or detailing the leaves of work ahead | `project/agents/planning.md` |
| Before handoff, when a job container closes, and before building on unreviewed code | `project/agents/review.md` |
<!-- agents:end index -->
