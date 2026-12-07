# review-epic-ready

Run the local epic-ready review gate:

```bash
metareview review epic-ready <epic-id-or-path> [--base <ref>] [--previous-run <run-id>] [--max-attempts <n>] [--evidence <path>] [--shard-result <path>]... [--cross-shard-result <path>]
```

`--base <branch>` reviews from where HEAD forked from that branch; `--base <sha>` from that exact commit. `--base last-reviewed` reviews only what is new since the last passing review of this scope (the head `metareview review checkpoint --scope epic-ready` prints); with no passing review that covers the branch back to its fork point — or no local main/master to fork from — it exits 2.

Exit handling: `0` means verify `PASS`/`PASS_ADVISORY` with zero blockers; `1` with a review path means follow that log; nonzero without a path means read stderr. `NEEDS_REVISION` means fix blockers and rerun with `--previous-run`; `ESCALATED` means stop same-target retries and ask the human to narrow, split, or redesign.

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
