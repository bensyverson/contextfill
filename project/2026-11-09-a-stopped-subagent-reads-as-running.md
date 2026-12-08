# 2026-11-09 — A stopped subagent reads as `running` indefinitely

Found while finishing two subagents in `gbcli` under OpenCode. `contextfill --agents` reported both as `running` for **33 minutes after they had stopped**, with their context fill still advancing between calls. The tool did not cause the stop; its report hid it, and half an hour went to deciding whether to wait.

## What happened

- Two subagents were dispatched in parallel, each in its own worktree. Both were writing files normally.
- At 16:46 CST both stopped mid-edit. The likely cause is the harness: a user message arrived at that moment, and it appears to abort in-flight subagent tool calls. No file in either worktree changed afterwards, and no build process for them was alive.
- At 17:11 CST both job claims expired, which the tracker stated plainly.
- `contextfill --agents`, run at 17:19 CST and again a few minutes later, still printed `running` for both, with fill readings above the values from before the stop (21% and 26%, where they were 12% and 19% at their last writes).
- The work resumed only by re-dispatching / finishing on the main thread.

## Why it reads that way

`opencode/read.go`'s `Agents` sets

```go
Finished: child.Time.Idle != 0 && child.Time.Idle >= child.Time.Updated
```

and `cmd/contextfill/run.go` prints `running` for every agent that isn't finished. When a session is aborted before OpenCode writes `time.idle`, `Idle` stays 0 and the row reads `running` forever — even though `time.updated` has not moved. The state is "no idle recorded", not "running", and the report collapses the two.

A second, smaller contributor: the fill shown for a stopped agent is its last assistant step, so it looks alive. It is the last reading, not a new one.

**A caller did believe it.** The person running the check had already printed the worktrees' last file writes (16:46, 33 minutes earlier) and seen no build process for either agent, and still answered "both are live" on the strength of the word `running`. That is the failure this note is about: the row reads as liveness, and nothing in it says it means "no idle recorded". The label should not require reading `opencode/read.go` to distrust.

## What would have helped

Three shapes, cheapest first:

1. **Say how old the last update is.** Print `running (33m)` from `now - time.updated`, and carry the absolute `updated` (and whether `idle` is set) in `--json`. This claims nothing new and makes a stale row obvious.
2. **A third state.** After a documented threshold with no `updated` change and no `idle` (ten minutes, say), print `stale?` rather than `running`, and give `--json` a status enum. A genuinely long model step would false-positive, so the label should admit doubt (`stale?`, not `dead`), and the threshold belongs in `--help`.
3. **Leave the binary and let callers decide.** Enough only if `--json` carries the times from (1), which it does not today.

(1) and the `--json` half of (1) are the parts I would ship first; (2) is a judgement call for this tool to make explicitly rather than for each caller to rediscover.

## Meanwhile, what a caller can check

Liveness that does not depend on the server's session state: the worktree's last file write (`find <worktree> -newermt '-5 min'`) and whether the agent's build is running (`ps -Ao args | grep cargo`). Both said "stopped" while `contextfill --agents` said `running`.

Recorded as feedback at Ben's request; no code changed here.
