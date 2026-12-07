# Installation

metareview installs as a local review harness for coding agents. It can run standalone, or as a deeper review layer inside a repository that already uses metaswarm, Superpowers, and Beads.

## Prerequisites

- Git repository checkout.
- Node.js 18+ for the package launcher and manifest tests.
- Go 1.26+ when running from a source checkout.
- Optional: metaswarm, Superpowers, Beads (`bd`), and GitHub CLI (`gh`) for full lifecycle integration.

## npm Package

```bash
npm install -g metareview
metareview setup --check
```

Packaged releases include a built `bin/metareview` binary. The launcher uses that binary first.

## Source Checkout

```bash
git clone https://github.com/dsifry/metareview.git
cd metareview
npm install
npm run build
./bin/metareview setup --check
```

For development without a built binary:

```bash
go run ./cmd/metareview setup --check
```

## Codex Plugin

Install from the GitHub marketplace manifest:

```bash
codex plugin marketplace add dsifry/metareview
codex plugin add metareview@metareview
```

Restart Codex after installation so the plugin skills are loaded.

For local CLI development, use the source checkout flow above. To validate the Codex marketplace metadata from a local checkout without installing globally:

```bash
codex plugin marketplace add /path/to/metareview
codex plugin list --marketplace metareview
```

Then use the Codex skills with `$setup`, `$review-task-done`, `$review-epic-ready`, `$review-pr-ready`, `$review-artifact`, `$learn-post-merge`, `$status`, and `$fsm`.

## Claude Code Plugin

Install from the GitHub marketplace manifest:

```bash
claude plugin marketplace add dsifry/metareview
claude plugin install metareview@metareview
```

For local development:

```bash
claude plugin marketplace add /path/to/metareview
claude plugin install metareview@metareview
```

Then use `/setup`, `/review-task-done`, `/review-epic-ready`, `/review-pr-ready`, `/review-artifact`, `/learn-post-merge`, `/status`, and `/fsm`.

## Pi

[Pi](https://github.com/earendil-works/pi) consumes metareview through the **Agent Skills** standard — the
same `SKILL.md` skills used above. Install the CLI (`npm install -g metareview`) and make the bundled skills
discoverable to Pi under `.agents/skills/` (this repo) or `~/.agents/skills/` (global); Pi then invokes them
as `/skill:review-task-done`, etc. See **[docs/README.pi.md](docs/README.pi.md)** for the exact steps. Pi has
no MCP by design — a CLI plus a documenting skill is its intended model, which is exactly metareview's.

## Enforce the review gate (git hooks)

metareview can enforce review-before-push with **git-native hooks**. Because git runs them on the real
operation, no *spelling* of the push command walks around the gate — a plain command, a compound `a && b`, a
subshell, an alias, `eval`, a push from a plain terminal all reach it, which a command-string parser cannot
say. `git push --no-verify` skips the hook git-natively — the intended, honest escape hatch. Pushing a ref
that is **not** the checked-out branch (`git push origin other:main`, `HEAD~3:main`) is **blocked** rather
than silently waved through: the gate measures the checkout and cannot verify a different ref's content, so it
fails closed and asks you to check that ref out and push it (or `--no-verify`)
([#82](https://github.com/dsifry/metareview/issues/82), Option B). It is split:

- **`git push` is blocked** until the branch is review-clean. The `pre-push` hook runs `metareview review
  gate --push` (deterministic — no model call); a nonzero result aborts the push *before* anything leaves.
  It **fails closed** (a missing binary, a broken gate, or a timeout all block). `git push --no-verify` is
  the explicit escape hatch.
- **metareview never blocks a commit** — a commit saves work, and metareview's `post-commit` hook cannot
  block one anyway (post-commit runs *after* the commit exists). It only prints a *review-owed* nudge naming
  the files the commit wrote, so the agent reviews them before it pushes. (Other git hooks or git errors are
  outside metareview's control.)

Install it — interactive, and **non-destructive** (it refuses rather than override an existing
`core.hooksPath` or silently bypass hooks already in `.git/hooks`):

```bash
metareview setup --install-hooks            # interactive: shows the plan, asks [y/N] (default No)
metareview setup --install-hooks --dry-run  # preview only, changes nothing
metareview setup --install-hooks --yes      # headless (agents/CI); no prompt
metareview setup --install-hooks --force    # override a detected conflict
metareview setup --uninstall-hooks          # reverse it (only if it is metareview's)
```

Install also **opts this repository into the Stop-hook gate** by recording `metareview.stopGate=true` in its
local git config. The plugin registers its Stop hook (`hooks/pre-finish.sh`) in every host session, but the hook
does nothing — no output, no block — in a repository that has not opted in, so the plugin never gates your other
projects (#194). Upgrading from 0.13.x, re-run `setup --install-hooks` (or just `setup --enable-stop-gate`) in
each repository that should keep the Stop gate; the SessionStart notice and `setup --check` (`optedIn`) point
out a repository whose push gate is installed without the opt-in, and the Stop hook itself says so on stderr.
A repository whose own hook manager owns `core.hooksPath` (husky, lefthook, beads) — where `--install-hooks`
refuses rather than override it — opts into the Stop gate alone with `metareview setup --enable-stop-gate`
(`--disable-stop-gate` reverses it).

`--uninstall-hooks` unsets `core.hooksPath` and the Stop-gate opt-in (the user-level hook dir and `metareview.hooksId` stay, so a reinstall reuses them and nothing another repository may run from is removed), but
**leaves the `.gitignore` block in place** — editing a user's `.gitignore` on uninstall is riskier than
leaving inert ignore lines. To remove it, delete the block marked `# metareview: keep ephemeral review state
local …` from `.gitignore` by hand. Re-running install (or `learn --post-merge`) re-adds it.

With no TTY and no `--yes` (an agent or CI), it prints the plan and the flags and **changes nothing** rather
than hanging on a prompt. Install **materializes** the hook scripts into `${XDG_DATA_HOME:-~/.local/share}/metareview/git-hooks/<repo-id>/` (embedded in
the binary, so this works in *any* repo — not just metareview's own checkout), points `core.hooksPath` there,
and adds metareview's **ephemeral-state ignore block** to the repo's `.gitignore` (idempotently) so
metareview's ephemeral state (`runs.jsonl`, `findings.jsonl`, `shards/`) is never committed, while the **durable** learning state (`knowledge/metareview.jsonl`,
`calibration.jsonl`, `learning-runs.jsonl`) stays committable. Re-running install **refreshes materialized
hooks whose content has drifted** from the current binary (an upgrade), and `--force` always re-materializes —
so a hook fix reaches an already-installed repo. Git hooks are per-clone and never auto-install (git's security
model), so each clone runs this once. Keep `bin/metareview` built (or `metareview` on `PATH`, or
`METAREVIEW_BIN` set) — the pre-push gate fails closed if it cannot run.

## Standalone Setup

From a repository that does not already use metaswarm:

```bash
metareview setup --check
metareview setup --bootstrap-prereqs --dry-run
```

Review the dry-run output before applying prerequisites. Non-dry-run bootstrap is intentionally explicit because it may introduce Superpowers, Beads, metaswarm-compatible instructions, and a `docs/SERVICE_INVENTORY.md` registry when no equivalent exists.

## Metaswarm Extension Setup

In repositories that already use metaswarm, metareview should extend the existing workflow instead of replacing it:

```bash
metareview setup --check
```

Expected mode is `metaswarm-extension` when metaswarm/Superpowers/Beads signals are present. Keep metaswarm as lifecycle owner. Use metareview for deeper artifact, task-done, epic-ready, pr-ready, and post-merge learning gates.

## Verify Installation

```bash
metareview --version
metareview setup --check
metareview review artifact docs/quickstart.md
```

Artifact reviews create a Markdown review scaffold under `docs/metareview/reviews/` with an initial `NOT_REVIEWED` verdict. The default artifact command exits nonzero because the scaffold is not a completed review. Artifact review runs the required lenses as parallel subagents by default; use `in-session-emulated` only when subagents are unavailable or the human requests no delegation, and mark that result as not independently adversarial and weaker evidence. Use `--scaffold-only` only when you explicitly want scaffold creation without passing the gate.

Deterministic lifecycle gates such as `task-done`, `epic-ready`, and `pr-ready` use this result contract: `PASS`/`PASS_ADVISORY` proceed only with zero blockers; `NEEDS_REVISION` repairs via `--previous-run`; `ESCALATED` stops same-target retries; human must narrow, split, or redesign the target. Exit handling: `0` means verify a passing verdict; `1` with a review path means follow that log; nonzero without a path means read stderr. `NOT_REVIEWED` artifact scaffolds are also blocking until completed.

## Agent Workflow

Use the smallest gate that matches the lifecycle point:

```bash
tmp_evidence="$(mktemp)"
metareview evidence run -- go test ./... > "$tmp_evidence"
metareview evidence run -- git diff --check >> "$tmp_evidence"

metareview review artifact <path>
metareview review task-done <task-id-or-path> --base <base-ref> --evidence "$tmp_evidence"
metareview review epic-ready <epic-id-or-path> --base <base-ref> --evidence "$tmp_evidence"
metareview review pr-ready --base <base-ref> --evidence "$tmp_evidence"
metareview learn --post-merge <pr-number> --base <pre-merge-ref>
```

After a GitHub PR exists, append CI receipts with `metareview evidence import --github-checks <pr-number> [--repo <owner/repo>] >> "$tmp_evidence"`.

Task-done and PR-ready parse receipt files as validation evidence; epic-ready reads the supplied evidence text for child-completion signals.

Task-done, epic-ready, and PR-ready context packs include context profiles and generated-artifact filtering. All three add a Context Shard Plan and prompt packs when the reviewed diff exceeds the review context limit (for epic-ready, the integration diff; its packs name `rubrics/epic-ready-review-rubric.md`), plus a Review Manifest accounting for the shard results ingested.

Commit durable Markdown artifacts under `docs/metareview/`, including the shard review results under `docs/metareview/shards/`: a later gate reads them back. Keep transient `.metareview/findings.jsonl` and `.metareview/runs.jsonl` local unless a future contract says otherwise, along with the prompt packs under `.metareview/shards/`, which are regenerated per plan and ignore themselves. In ordinary project repositories, prefer exact `.gitignore` entries:

```gitignore
.metareview/findings.jsonl
.metareview/runs.jsonl
```

Do not ignore `docs/metareview/` or the whole `.metareview/` directory. FSM runs live in git's common directory (`<git-common-dir>/metareview/runs/` — the main checkout's `.git/metareview/runs/`), never tracked; `docs/metareview/fsm/` export bundles are durable. `metareview fsm` needs git ≥ 2.31 (`metareview setup --check` reports it).

## Judge models and providers

The review gates and the `metareview fsm` loop make **judge calls** (adjudicate / verify / symptom
review). The model is chosen per run with `--judge-model` (or `METAREVIEW_JUDGE_MODEL`) and is routed by
name — no code changes needed:

- **Claude** (`claude-*`, `anthropic/*`) → the Anthropic API (`ANTHROPIC_API_KEY`; `ANTHROPIC_BASE_URL`
  overrides the endpoint).
- **Codex/GPT** (`codex/gpt-5.6-sol`, …) → the local **Codex CLI** on its OAuth session under `~/.codex`
  (no API key needed).
- **Claude via Claude Code** (`claude-cli/opus`, `claude-cli/sonnet`, …) → the local **Claude Code
  CLI** (`claude -p`) on its logged-in session (no API key needed). The `claude-cli/` prefix names the
  transport; bare `claude-*` ids keep routing to the Anthropic API.
- **OpenAI-compatible providers** — GPT (`gpt*`, `openai/*`), **GLM** (`glm*`), **Kimi** (`kimi*`) → a
  `/v1/chat/completions` endpoint. Set `OPENAI_BASE_URL` and `OPENAI_API_KEY`:

  ```bash
  OPENAI_BASE_URL="https://your-openai-compatible-host"  OPENAI_API_KEY="your-api-key" \
    metareview fsm init --workflow sdlc-loop-proved --base <ref> --judge-model glm-5.3-flash --judge-effort medium
  ```

metareview appends `/v1/chat/completions` to `OPENAI_BASE_URL` and gives reasoning models (GLM/Kimi) a
generous token budget automatically. The model that judged a run stays recorded in its snapshot and
`metareview fsm export`. Never pass a secret via `--var`; use the declared env names above.

The `fsm` loop also needs git ≥ 2.31, and runs your project's **real test command** — the first `init`
with a non-default command prints a `cmds_sha256` you consent to with `--allow-custom-cmds <sha>` (a human
decision). Run the loop on throwaway clones; it makes commits. See [USAGE.md](USAGE.md) for the full
workflow.

## Update

For package installs:

```bash
npm update -g metareview
metareview --version
metareview setup --check
```

For source checkouts:

```bash
git pull
npm run build
bash tests/run-all.sh
```

## Troubleshooting

- `No packaged metareview binary or Go source checkout found`: run `npm run build` in a source checkout or install a packaged release.
- `setup --check` reports advisory mode: install or configure metaswarm, Superpowers, and Beads if full lifecycle integration is desired.
- Review returns `NEEDS_REVISION`: fix the cited blockers and re-run with `--previous-run <run-id>`.
- Review returns `ESCALATED`: stop same-target retries; human must narrow, split, or redesign the target.
