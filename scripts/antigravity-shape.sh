#!/bin/sh
# Prints the shape of Antigravity's local transcripts, read-only: product
# directories present, distinct step types, key paths of PLANNER_RESPONSE lines,
# models seen, and tool_calls shapes for run_command and invoke_subagent.
# Prints no message content, prompts, or file paths from transcripts.
# Usage: scripts/antigravity-shape.sh [path/to/.gemini]
set -eu
root="${1:-$HOME/.gemini}"

echo "== product dirs under $root"
for d in antigravity-cli antigravity antigravity-ide config; do
	if [ -d "$root/$d" ]; then
		echo "present: $d"
	fi
done

python3 - "$root" <<'PY'
import glob, json, os, sys
from collections import Counter, defaultdict

root = sys.argv[1]
paths = sorted(glob.glob(os.path.join(root, "antigravity*", "brain", "*", ".system_generated", "logs", "transcript.jsonl")))
print(f"== transcripts found: {len(paths)}")

types = Counter()
planner_keys = Counter()
model_stats = defaultdict(lambda: [0, 0, 0])  # [total, no_tokens, zero_input]
tool_shapes = defaultdict(Counter)

for p in paths:
    with open(p, "r", encoding="utf-8", errors="replace") as f:
        for line in f:
            line = line.strip()
            if not line:
                continue
            try:
                obj = json.loads(line)
            except Exception:
                types["<parse_error>"] += 1
                continue
            t = obj.get("type", "<missing>")
            types[t] += 1
            if t == "PLANNER_RESPONSE":
                for k, v in obj.items():
                    planner_keys[f"{k}:{type(v).__name__}"] += 1
                m = obj.get("model", "<missing>")
                st = model_stats[m]
                st[0] += 1
                if "input_tokens" not in obj and "cache_read_tokens" not in obj:
                    st[1] += 1
                if (obj.get("input_tokens") or 0) + (obj.get("cache_read_tokens") or 0) == 0:
                    st[2] += 1
                for tc in obj.get("tool_calls") or []:
                    name = tc.get("name", "<missing>")
                    if name in ("run_command", "invoke_subagent"):
                        args = tc.get("args")
                        if isinstance(args, dict):
                            for ak, av in args.items():
                                tool_shapes[name][f"{ak}:{type(av).__name__}"] += 1

print("== step types")
for k, v in types.most_common():
    print(f"  {k}: {v}")

print("== PLANNER_RESPONSE keys")
for k, v in sorted(planner_keys.items()):
    print(f"  {k}: {v}")

print("== models (total, no_tokens, zero_input)")
for m, st in sorted(model_stats.items()):
    print(f"  {m}: total={st[0]} no_tokens={st[1]} zero_input={st[2]}")

for name in ("run_command", "invoke_subagent"):
    print(f"== tool_calls[{name}].args keys")
    for k, v in sorted(tool_shapes[name].items()):
        print(f"  {k}: {v}")
PY
