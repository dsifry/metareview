---
name: review-epic-ready
description: Run metareview's deterministic epic-ready gate before closing or landing an epic; checks child review evidence, unresolved blockers, integration contradictions, and intent drift.
---

# Review Epic Ready

Run this before declaring an epic ready to land.

## Command

```bash
metareview review epic-ready <epic-id-or-path> [--base <ref>] [--previous-run <run-id>] [--max-attempts <n>] [--evidence <path>] [--shard-result <path>]... [--cross-shard-result <path>]
```

Use `--base` for the reviewed diff, `--previous-run` after fixes, and `--evidence` for validation or acceptance notes. Use `--max-attempts` only on the first run; it sets the chain budget (default 3), with the first blocker run as attempt 1. A branch name resolves to where HEAD forked from it; `--base last-reviewed` reviews only what is new since the last passing review of this scope (`metareview review checkpoint --scope epic-ready` prints that commit; with no passing review that covers the branch back to its fork point — or no local main/master to fork from — it exits 2).

## Workflow

1. Run the command from the repository root.
2. Exit handling: `0` means verify `PASS`/`PASS_ADVISORY` with zero blockers; `1` with a review path means follow that log; nonzero without a path means read stderr.
3. `NEEDS_REVISION`: fix blockers and re-run with `--previous-run <run-id>`.
4. `ESCALATED`: stop same-target retries; human must narrow, split, or redesign the target.
5. After a passing verdict, re-check that the final result still satisfies the original epic intent.

The review updates `.metareview/findings.jsonl`, `.metareview/runs.jsonl`, `docs/metareview/FINDINGS.md`, and Markdown review/context artifacts.

## Sharded review

When the epic's integration diff (base..HEAD) exceeds the review context limit, epic-ready shards it exactly as
task-done and pr-ready do: the gate returns `NEEDS_REVISION` with the context-risk blocker and writes one prompt
pack per shard under `.metareview/shards/epic-ready/<target-slug>/<planHash>/`, plus a `plan.json`.

1. Set `--max-attempts` on the **first** run (a plan run, a results run, and one run per fix round).
2. Dispatch one subagent per `shard-<id>.md` against `rubrics/epic-ready-review-rubric.md` (the rubric the pack
   names), and one over `cross-shard.md` when there is more than one shard.
3. Write the results into `resultsDir` as each pack states, or pass them with `--shard-result` (repeatable) and
   `--cross-shard-result` (once).
4. Re-run with `--previous-run <run-id>`. With every shard and the seams covered and passing, the context-risk
   blocker becomes advisory and the log's `## Sharded Review` section lists the coverage. The shard results do
   not replace the adjudicated `epic-review-loop` review; record that marker as usual.
5. Commit the results in `docs/metareview/shards/` with the review log.

Local content is in no pack: commit first (a dirty tree already blocks on `working-tree-unattested`).
