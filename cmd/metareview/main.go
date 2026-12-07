package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	fsmcli "github.com/dsifry/metareview/internal/fsm/cli"
	fsmrun "github.com/dsifry/metareview/internal/fsm/run"
	"gopkg.in/yaml.v3"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/dsifry/metareview/internal/artifactreview"
	"github.com/dsifry/metareview/internal/contextpack"
	"github.com/dsifry/metareview/internal/epicready"
	"github.com/dsifry/metareview/internal/evidence"
	"github.com/dsifry/metareview/internal/findings"
	"github.com/dsifry/metareview/internal/fsm/machine"
	"github.com/dsifry/metareview/internal/gitcontext"
	"github.com/dsifry/metareview/internal/learning"
	"github.com/dsifry/metareview/internal/mutation"
	"github.com/dsifry/metareview/internal/mutationfresh"
	"github.com/dsifry/metareview/internal/prready"
	"github.com/dsifry/metareview/internal/repo"
	"github.com/dsifry/metareview/internal/reviewmanifest"
	"github.com/dsifry/metareview/internal/reviewprompt"
	"github.com/dsifry/metareview/internal/reviewstate"
	"github.com/dsifry/metareview/internal/setup"
	"github.com/dsifry/metareview/internal/status"
	"github.com/dsifry/metareview/internal/taskdone"
	"github.com/dsifry/metareview/internal/version"
)

// Injectable process IO and working directory, so run() — and thus the whole command dispatch and
// its helpers — is testable without touching the real process. Defaults mirror the os values;
// run() overwrites all four per call. Tests run serially (no t.Parallel), so the shared state is safe.
var (
	stdout  io.Writer = os.Stdout
	stderr  io.Writer = os.Stderr
	stdin   io.Reader = os.Stdin
	workdir string
)

// exitCode is the panic sentinel run() recovers into its return value, so the dispatch and its
// helpers can end a command with a status code exactly as os.Exit did — but recoverably, under test.
type exitCode struct{ code int }

// exit ends the current command with the given status code. It replaces os.Exit throughout so the
// dispatch is testable; run() turns the panic back into a return value.
func exit(code int) { panic(exitCode{code}) }

// osExit and getwd are seams so main and realMain are testable without ending the test process.
// The evidence/import/executable seams default to the real functions and let tests drive the
// branches that would otherwise need a subprocess, the gh CLI + network, or an os.Executable failure.
var (
	osExit               = os.Exit
	getwd                = os.Getwd
	evidenceRun          = evidence.Run
	importGitHubChecks   = evidence.ImportGitHubChecks
	osExecutable         = os.Executable
	uninstallHookInstall = setup.UninstallHookInstall
)

func main() { osExit(realMain(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

// realMain resolves the working directory and delegates to run, returning the process exit code. It
// is the testable body of main (main itself is only the os.Exit wrapper around it).
func realMain(args []string, in io.Reader, out, errw io.Writer) int {
	cwd, err := getwd()
	if err != nil {
		_, _ = fmt.Fprintln(errw, err)
		return 1
	}
	return run(args, in, out, errw, cwd)
}

// run dispatches one command with explicit IO and working directory, returning its exit code. It is
// the testable core of main: it recovers the exit() sentinel so a command that would have called
// os.Exit(n) instead returns n.
func run(args []string, in io.Reader, out, errw io.Writer, cwd string) (code int) {
	stdin, stdout, stderr, workdir = in, out, errw, cwd
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(exitCode); ok {
				code = e.code
				return
			}
			panic(r)
		}
	}()
	dispatch(args)
	return 0
}

func printHelp() {
	_, _ = fmt.Fprintf(stdout, `metareview %s

Usage:
  metareview setup --check
  metareview setup --install-hooks | --uninstall-hooks | --enable-stop-gate | --disable-stop-gate
  metareview setup --bootstrap-prereqs --dry-run
  metareview status [--json]
  metareview fsm <subcommand> [flags]        (metareview fsm --agent-prompt for the driver contract)

  metareview override request <finding-id> --reason "<text>" [--by <who>] [--escalation <run-id>]
  metareview override grant <finding-id> --reason "<text>" [--by <who>]
  metareview override list [--pending]
  metareview override --help                 (who requests, who grants, and why)
  metareview session bind <session-id> <worktree-path> | resolve [<session-id>] | unbind <session-id>
  metareview context build <path>
  metareview context diff [--base <ref>]
  metareview evidence run -- <command> [args...]
  metareview evidence import --github-checks <pr-number> [--repo <owner/repo>]
  metareview review artifact <path> [--previous-run <run-id>] [--scaffold-only]
  metareview review task-done <task-id-or-path> [--base <ref>] [--previous-run <run-id>] [--max-attempts <n>] [--evidence <path>] [--mutation-report <path>]... [--mutation-view <name>]... [--shard-result <path>]... [--cross-shard-result <path>]
  metareview review epic-ready <epic-id-or-path> [--base <ref>] [--previous-run <run-id>] [--max-attempts <n>] [--evidence <path>] [--mutation-report <path>]... [--mutation-view <name>]...
  metareview review pr-ready [--base <ref>] [--previous-run <run-id>] [--max-attempts <n>] [--evidence <path>] [--mutation-report <path>]... [--mutation-view <name>]... [--github-pr <number>] [--include-working-tree] [--shard-result <path>]... [--cross-shard-result <path>]
  METAREVIEW_MUTATION_FRESHNESS=advisory|enforce  freshness of --mutation-report evidence (docs/mutation-harness.md)
  metareview review record-lenses [--scope pr-ready|task-done|epic-ready] [--base <ref>] [--verdict <v>] [--mode subagent-adjudicated|in-session-emulated] [--lenses a,b,c] [--from-run <fsm-run-id>]
  metareview review checkpoint --scope pr-ready|task-done|epic-ready
  metareview learn --post-merge <pr-number> [--base <ref>] [--github-pr <number>] [--session-root <path>]

  --base last-reviewed (task-done, epic-ready, pr-ready, record-lenses) reviews only what is new since the
  last passing review of that scope: the head printed by 'review checkpoint'.

Commands:
  setup --check              Detect repository mode and prerequisites without writing files
  setup --install-hooks      Install the git-native push gate and opt this repository into the Stop gate
  setup --enable-stop-gate   Opt this repository into the Stop gate only (when another tool owns core.hooksPath)
  setup --bootstrap-prereqs  Print or execute prerequisite bootstrap actions
  status [--all] [--json [--target <path> | --scope branch [--base <ref>]]]
                             Print repository review capability status; --json emits the
                             machine-readable contract a host hook branches on (exit 1 when
                             something must be cleared). --target narrows it to one path, so a
                             hook blocks on the work in hand rather than the whole history
  override request           Record an out-of-workflow escalation against a finding (still blocks); an
                             agent files it under its own --by
  override grant             Acknowledge a process exception from outside the workflow (stops blocking); a
                             human grants under their own name, never the requester
  override list              List process exceptions; --pending exits 1 while any are unacknowledged
  override --help            Who requests, who grants, and why
  session bind|resolve|unbind
                             Point a host session's Stop hook at the worktree its work is in
  context build <path>       Build a Markdown context pack for an artifact
  context diff               Print git diff context as JSON
  evidence run               Run a command and print a structured JSON receipt
  evidence import            Import external validation receipts
  review artifact <path>     Create an incomplete artifact review scaffold
  review task-done <target>  Run task-done code review
  review epic-ready <target> Run epic-ready integration review
  review pr-ready            Run PR-ready branch review
  review record-lenses       Record an adjudicated lens review over HEAD (satisfies the require-lenses gate)
  review checkpoint          Print the head of the last passing review of a scope on an ancestor of HEAD
  learn --post-merge         Curate post-merge repository learning
`, version.Version)
}

func printLearnHelp() {
	_, _ = fmt.Fprintf(stdout, `metareview learn

Usage:
  metareview learn --post-merge <pr-number> [--base <ref>] [--github-pr <number>] [--session-root <path>]

Commands:
  --post-merge <pr-number>  Curate local learning from a completed PR/review/session context
`)
}

func dispatch(args []string) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		printHelp()
		return
	}

	if args[0] == "--version" || args[0] == "-v" {
		_, _ = fmt.Fprintln(stdout, version.Version)
		return
	}

	// `review <subcommand> --help` prints usage and runs nothing: without this, the review
	// subcommands took "--help" as the target and ran (and logged) a full review of it.
	if args[0] == "review" && slices.ContainsFunc(args[1:], func(a string) bool { return a == "--help" || a == "-h" }) {
		printHelp()
		return
	}

	if len(args) >= 1 && args[0] == "setup" {
		handleSetup(args[1:])
		return
	}

	if args[0] == "fsm" {
		exit(fsmcli.Run(context.Background(), args[1:], stdin, stdout, stderr, workdir, fsmcli.RealDeps()))
	}

	// status --json is the contract a host hook branches on: one machine-readable answer to
	// "may work proceed, and if not, what must be cleared". Exits 1 when something must be
	// cleared, so a hook needs no parsing to make the common decision.
	// --all (#177) widens what status shows — every abandoned run, grouped by branch — and never its verdict: it is
	// taken out of the arguments here, so each form below parses exactly as without it.
	statusAll := false
	if len(args) >= 1 && args[0] == "status" {
		kept := []string{"status"}
		for _, a := range args[1:] {
			// An --all that is the operand of --target or --base is a value, not the flag.
			if prev := kept[len(kept)-1]; a == "--all" && prev != "--target" && prev != "--base" {
				statusAll = true
				continue
			}
			kept = append(kept, a)
		}
		args = kept
	}
	if len(args) >= 2 && args[0] == "status" && args[1] == "--json" {
		// --target narrows the answer to the work in hand. Unscoped, `blocked` spans the whole
		// review history, so a hook wired to it refuses an agent because of work it never
		// touched - a livelock rather than a gate.
		target, scopeBranch, base := "", false, ""
		// if/else-if rather than a tagless switch: Go's cover profile emits no counter for a
		// tagless-switch case expression, so the boundary mutants on these len/arg comparisons would
		// be reported not-covered and stay unkillable. See the #104/#106 precedent.
		if len(args) == 2 {
			// bare `status --json`: whole-history scope, no narrowing.
		} else if len(args) == 4 && args[2] == "--target" {
			target = args[3]
		} else if len(args) == 3 && args[2] == "--scope=branch" {
			scopeBranch = true
		} else if len(args) == 4 && args[2] == "--scope" && args[3] == "branch" {
			scopeBranch = true
		} else if len(args) == 6 && args[2] == "--scope" && args[3] == "branch" && args[4] == "--base" {
			scopeBranch, base = true, args[5]
		} else {
			_, _ = fmt.Fprintln(stderr, "Usage: metareview status --json [--all] [--target <path> | --scope branch [--base <ref>]]")
			exit(2)
		}
		if scopeBranch {
			// The scope a Stop hook wants: this branch's own commits and the files it changed.
			emitBranch := status.EmitForBranch
			if statusAll {
				emitBranch = status.EmitForBranchAll
			}
			code, err := emitBranch(repo.RootOr(workdir), base, nil, stdout)
			exitGateBroken(err)
			if code != 0 {
				exit(code)
			}
			return
		}
		// Resolved from the repository root, not the process cwd. A Stop hook inherits whatever
		// directory the session is standing in, and resolving there found no review logs and
		// reported nothing to clear — the gate was bypassed by working in a subdirectory.
		emitFor := status.EmitFor
		if statusAll {
			emitFor = status.EmitForAll
		}
		code, err := emitFor(repo.RootOr(workdir), target, stdout)
		exitGateBroken(err)
		if code != 0 {
			exit(code)
		}
		return
	}

	if len(args) == 1 && args[0] == "status" {
		report := repo.Detect(workdir)
		_, _ = fmt.Fprintf(stdout, "metareview %s\n", version.Version)
		_, _ = fmt.Fprintf(stdout, "mode: %s\n", report.Mode)
		_, _ = fmt.Fprintf(stdout, "git: %s\n", present(report.Capabilities.Git))
		_, _ = fmt.Fprintf(stdout, "beads: %s\n", present(report.Capabilities.Beads))
		_, _ = fmt.Fprintf(stdout, "metaswarm: %s\n", present(report.Capabilities.Metaswarm))
		for _, line := range fsmcli.StatusLines(context.Background(), fsmcli.RealDeps(), workdir) {
			_, _ = fmt.Fprintln(stdout, line)
		}
		for _, line := range abandonedLines(repo.RootOr(workdir), statusAll) {
			_, _ = fmt.Fprintln(stdout, line)
		}
		return
	}

	if args[0] == "override" {
		handleOverride(args[1:])
		return
	}

	if args[0] == "session" {
		handleSession(args[1:])
		return
	}

	if len(args) == 3 && args[0] == "context" && args[1] == "build" {
		result, err := contextpack.Build(workdir, args[2], time.Now())
		exitOnErr(err)
		_, _ = fmt.Fprintln(stdout, result.ContextRel)
		return
	}

	if len(args) >= 2 && args[0] == "context" && args[1] == "diff" {
		base := ""
		for i := 2; i < len(args); i++ {
			if args[i] == "--base" {
				base = flagValue(args, i, "--base")
				i++
				continue
			}
			_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
			exit(2)
		}
		result, err := gitcontext.Collect(workdir, base)
		exitOnErr(err)
		bytes, err := json.MarshalIndent(result, "", "  ")
		exitOnErr(err)
		_, _ = fmt.Fprintln(stdout, string(bytes))
		return
	}

	if len(args) >= 1 && args[0] == "evidence" {
		handleEvidence(args[1:])
		return
	}

	if len(args) >= 3 && args[0] == "review" && args[1] == "artifact" {
		previousRun := ""
		scaffoldOnly := false
		for i := 3; i < len(args); i++ {
			if args[i] == "--previous-run" {
				previousRun = flagValue(args, i, "--previous-run")
				i++
				continue
			}
			if args[i] == "--scaffold-only" {
				scaffoldOnly = true
				continue
			}
			_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
			exit(2)
		}
		result, err := artifactreview.Create(workdir, args[2], previousRun, time.Now())
		exitOnErr(err)
		_, _ = fmt.Fprintln(stdout, result.ReviewRel)
		if !scaffoldOnly {
			_, _ = fmt.Fprintln(stderr, "Artifact review scaffold created but not completed.")
			_, _ = fmt.Fprintln(stderr, "Complete all required reviewer rows and update the verdict to PASS or PASS_ADVISORY with zero blockers, or re-run with --scaffold-only when only scaffold creation is intended.")
			exit(1)
		}
		return
	}

	if len(args) >= 3 && args[0] == "review" && args[1] == "task-done" {
		refuseFlagShapedTarget("task-done", args[2])
		mustFreshnessMode()
		options := taskdone.Options{}
		for i := 3; i < len(args); i++ {
			switch args[i] {
			case "--base":
				options.Base = flagValue(args, i, "--base")
				i++
			case "--previous-run":
				options.PreviousRunID = flagValue(args, i, "--previous-run")
				i++
			case "--max-attempts":
				options.MaxAttempts = mustPositiveInt(flagValue(args, i, "--max-attempts"), "--max-attempts")
				i++
			case "--evidence":
				options.EvidencePath = flagValue(args, i, "--evidence")
				i++
			case "--mutation-report":
				options.MutationReportPaths = append(options.MutationReportPaths, mustMutationReport(flagValue(args, i, "--mutation-report")))
				i++
			case "--mutation-view":
				options.MutationViews = appendUnique(options.MutationViews, flagValue(args, i, "--mutation-view"))
				i++
			case "--shard-result":
				options.ShardResultPaths = append(options.ShardResultPaths, mustResultFile(flagValue(args, i, "--shard-result")))
				i++
			case "--cross-shard-result":
				options.CrossShardResultPaths = appendCrossShardResult(options.CrossShardResultPaths, flagValue(args, i, "--cross-shard-result"))
				i++
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		mustMutationViews(options.MutationReportPaths, options.MutationViews)
		options.Incremental = options.Base == reviewstate.LastReviewedBase
		options.Base = resolveBaseToken("task-done", options.Base)
		result, err := taskdone.Create(workdir, args[2], options)
		exitOnErr(err)
		_, _ = fmt.Fprintln(stdout, result.ReviewRel)
		if result.Blocking {
			exit(1)
		}
		return
	}

	if len(args) >= 3 && args[0] == "review" && args[1] == "epic-ready" {
		refuseFlagShapedTarget("epic-ready", args[2])
		mustFreshnessMode()
		options := epicready.Options{}
		for i := 3; i < len(args); i++ {
			switch args[i] {
			case "--base":
				options.Base = flagValue(args, i, "--base")
				i++
			case "--previous-run":
				options.PreviousRunID = flagValue(args, i, "--previous-run")
				i++
			case "--max-attempts":
				options.MaxAttempts = mustPositiveInt(flagValue(args, i, "--max-attempts"), "--max-attempts")
				i++
			case "--evidence":
				options.EvidencePath = flagValue(args, i, "--evidence")
				i++
			case "--mutation-report":
				options.MutationReportPaths = append(options.MutationReportPaths, mustMutationReport(flagValue(args, i, "--mutation-report")))
				i++
			case "--mutation-view":
				options.MutationViews = appendUnique(options.MutationViews, flagValue(args, i, "--mutation-view"))
				i++
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		mustMutationViews(options.MutationReportPaths, options.MutationViews)
		options.Incremental = options.Base == reviewstate.LastReviewedBase
		options.Base = resolveBaseToken("epic-ready", options.Base)
		result, err := epicready.Create(workdir, args[2], options)
		exitOnErr(err)
		_, _ = fmt.Fprintln(stdout, result.ReviewRel)
		if result.Blocking {
			exit(1)
		}
		return
	}

	if len(args) >= 2 && args[0] == "review" && args[1] == "prompt" {
		base := ""
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--base":
				base = flagValue(args, i, "--base")
				i++
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		// The same set the coverage gate measures: this branch's changed files (committed + staged +
		// working + untracked), exclude-filtered. Classifying that set keeps the prompt and the gate
		// talking about exactly the same files.
		root := repo.RootOr(workdir)
		scope, err := status.ResolveBranchScope(root, base, nil)
		exitOnErr(err)
		// Label and classify with the RESOLVED base (#175): `--base main` means the fork point, and a reviewer
		// told to read `main..HEAD` would diff main's tip instead.
		label := scope.Base
		if len(label) > 12 {
			label = label[:12]
		}
		_, _ = fmt.Fprint(stdout, reviewprompt.Build(label, scope.Files, status.ChangeKinds(root, scope.Base, nil)))
		exit(0)
	}
	if len(args) >= 2 && args[0] == "review" && args[1] == "checkpoint" {
		scope := ""
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--scope":
				scope = flagValue(args, i, "--scope")
				i++
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		if scope != "pr-ready" && scope != "task-done" && scope != "epic-ready" {
			_, _ = fmt.Fprintln(stderr, "review checkpoint: --scope must be pr-ready, task-done, or epic-ready")
			exit(2)
		}
		_, _ = fmt.Fprintln(stdout, resolveBaseToken(scope, reviewstate.LastReviewedBase))
		exit(0)
	}
	if len(args) >= 2 && args[0] == "review" && args[1] == "record-lenses" {
		// Record that an adjudicated lens review ran over the current head, satisfying the pr-ready/task-done/
		// epic-ready require-lenses gate (build B). The FSM review-loop records this automatically on completion; this
		// seam lets the agent record an in-session-emulated review (the labeled weaker escape hatch) when
		// subagents are unavailable, or mirror an FSM run with --mode subagent-adjudicated --from-run.
		scope, base, verdict := "pr-ready", "", "PASS"
		mode, lensesCSV, fromRun := reviewstate.ReviewModeInSessionEmulated, "", ""
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--scope":
				scope = flagValue(args, i, "--scope")
				i++
			case "--base":
				base = flagValue(args, i, "--base")
				i++
			case "--verdict":
				verdict = flagValue(args, i, "--verdict")
				i++
			case "--mode":
				mode = flagValue(args, i, "--mode")
				i++
			case "--lenses":
				lensesCSV = flagValue(args, i, "--lenses")
				i++
			case "--from-run":
				fromRun = flagValue(args, i, "--from-run")
				i++
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		if scope != "pr-ready" && scope != "task-done" && scope != "epic-ready" {
			_, _ = fmt.Fprintln(stderr, "record-lenses: --scope must be pr-ready, task-done, or epic-ready")
			exit(2)
		}
		if mode != reviewstate.ReviewModeSubagentAdjudicated && mode != reviewstate.ReviewModeInSessionEmulated {
			_, _ = fmt.Fprintln(stderr, "record-lenses: --mode must be subagent-adjudicated or in-session-emulated")
			exit(2)
		}
		root := repo.RootOr(workdir)
		gc, err := gitcontext.Collect(root, resolveBaseToken(scope, base))
		exitOnErr(err) // a repo with no HEAD/base fails here ("invalid git base"), so gc.HeadSHA is non-empty below
		if base == reviewstate.LastReviewedBase {
			gc.RequestedBase = base // the marker records the token it was asked for, beside the checkpoint SHA
		}
		// A CLI seam cannot witness that independent subagents actually ran, so it must not let a hand-typed
		// `--mode subagent-adjudicated` launder a self-attested review as independent, full-strength evidence
		// (the gate would then trust it with no advisory trace). subagent-adjudicated is therefore admitted
		// only when it mirrors a real FSM review run: --from-run must name a run that reviewed the SAME base..head
		// this marker claims (its init, or the head its lenses last reviewed before a clean/reviewed ending —
		// validateFromRunDiff). A self-attested review has no such run and must record the labeled,
		// advisory in-session-emulated mode.
		if mode == reviewstate.ReviewModeSubagentAdjudicated {
			if fromRun == "" {
				_, _ = fmt.Fprintln(stderr, "record-lenses: --mode subagent-adjudicated requires --from-run naming the FSM review run it mirrors; use --mode in-session-emulated for a self-attested review")
				exit(2)
			}
			// A run id is a single path segment under .metareview/runs/; reject separators/traversal so the
			// audit read can't be pointed outside the run store.
			if strings.ContainsAny(fromRun, `/\`) || fromRun == ".." {
				_, _ = fmt.Fprintf(stderr, "record-lenses: --from-run %q: not a valid run id\n", fromRun)
				exit(2)
			}
			// epic-ready subagent evidence must come from the epic review workflow (its lenses apply the epic
			// rubric); pr-ready/task-done accept any review workflow (they share the default rubric).
			wantWorkflow := ""
			if scope == "epic-ready" {
				wantWorkflow = "epic-review-loop"
			}
			// The run is read from the store the FSM wrote it to — git's common directory, shared by every
			// worktree (#169, #173) — while base..head above stays this worktree's diff.
			runsDir, warn := fromRunRunsDir(workdir, fromRun)
			if warn != "" {
				_, _ = fmt.Fprintln(stderr, "record-lenses: "+warn)
			}
			if err := validateFromRunDiff(runsDir, fromRun, gc.BaseSHA, gc.HeadSHA, wantWorkflow); err != nil {
				_, _ = fmt.Fprintf(stderr, "record-lenses: --from-run %q: %v\n", fromRun, err)
				exit(2)
			}
		}
		var lenses []string
		for _, l := range strings.Split(lensesCSV, ",") {
			if l = strings.TrimSpace(l); l != "" {
				lenses = append(lenses, l)
			}
		}
		// A review with no named lens is not evidence a lens ran; a PASS marker with an empty lens set would
		// let the gate pass on nothing. Require at least one.
		if len(lenses) == 0 {
			_, _ = fmt.Fprintln(stderr, "record-lenses: --lenses must name at least one lens that ran (e.g. --lenses security,correctness)")
			exit(2)
		}
		exitOnErr(reviewstate.RecordReviewEvidence(root, reviewstate.ReviewEvidence{
			ReviewedScope: scope, HeadSHA: gc.HeadSHA, BaseSHA: gc.BaseSHA, RequestedBase: gc.RequestedBase,
			LensSet: lenses, AdjudicatedVerdict: verdict, ExecutionMode: mode, FromFSMRunID: fromRun,
		}))
		_, _ = fmt.Fprintf(stdout, "Recorded %s review-evidence at head %s (mode=%s, verdict=%s).\n", scope, gc.HeadSHA, mode, verdict)
		exit(0)
	}
	if len(args) >= 2 && args[0] == "review" && args[1] == "gate" {
		base, push, all, prePushStdin := "", false, false, false
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--base":
				base = flagValue(args, i, "--base")
				i++
			case "--push":
				push = true // whole-branch (pre-push) scope instead of the staged (pre-commit) scope
			case "--all":
				all = true // mirror `git commit -a`: gate every tracked change, not just the staged index
			case "--pre-push-stdin":
				// Hook-internal: the pre-push hook forwards git's ref lines
				// ("<local-ref> <local-sha> <remote-ref> <remote-sha>") on stdin so the gate can gate the
				// PUSHED refs, not just the checked-out branch (issue #82). A human never passes this, so a
				// manual `review gate --push` never blocks on a tty stdin read.
				prePushStdin = true
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		// All the judgement is in status.CommitGate*/PushGate (tested); this is the thin CLI over it. The
		// block reason goes to STDERR so a PreToolUse hook surfaces it verbatim. --all is the -a/pathspec
		// scope: a commit that writes tracked working-tree content the index does not hold must be measured
		// against that content, or `git commit -am` slips the whole thing past a staged-only gate.
		root := repo.RootOr(workdir)
		var blocked bool
		var message string
		var err error
		switch {
		case push && prePushStdin:
			// Read git's pre-push ref lines from stdin and gate each PUSHED ref (issue #82). The hook is the
			// only caller; if stdin is empty (nothing to push) PushGateForRefs returns not-blocked.
			var raw []byte
			raw, err = io.ReadAll(stdin)
			if err == nil {
				blocked, message, err = status.PushGateForRefs(root, base, string(raw), nil)
			}
		case push:
			blocked, message, err = status.PushGate(root, base, nil)
		case all:
			blocked, message, err = status.CommitGateScoped(root, base, status.ScopeAll, nil)
		default:
			blocked, message, err = status.CommitGate(root, base, nil)
		}
		exitOnErr(err)
		if blocked {
			_, _ = fmt.Fprint(stderr, message)
			exit(1)
		}
		exit(0)
	}
	if len(args) >= 2 && args[0] == "review" && args[1] == "pr-ready" {
		mustFreshnessMode()
		options := prready.Options{}
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--base":
				options.Base = flagValue(args, i, "--base")
				i++
			case "--previous-run":
				options.PreviousRunID = flagValue(args, i, "--previous-run")
				i++
			case "--max-attempts":
				options.MaxAttempts = mustPositiveInt(flagValue(args, i, "--max-attempts"), "--max-attempts")
				i++
			case "--evidence":
				options.EvidencePath = flagValue(args, i, "--evidence")
				i++
			case "--mutation-report":
				options.MutationReportPaths = append(options.MutationReportPaths, mustMutationReport(flagValue(args, i, "--mutation-report")))
				i++
			case "--mutation-view":
				options.MutationViews = appendUnique(options.MutationViews, flagValue(args, i, "--mutation-view"))
				i++
			case "--github-pr":
				options.GitHubPR = flagValue(args, i, "--github-pr")
				i++
			case "--shard-result":
				options.ShardResultPaths = append(options.ShardResultPaths, mustResultFile(flagValue(args, i, "--shard-result")))
				i++
			case "--cross-shard-result":
				options.CrossShardResultPaths = appendCrossShardResult(options.CrossShardResultPaths, flagValue(args, i, "--cross-shard-result"))
				i++
			case "--include-working-tree":
				options.IncludeWorkingTree = true
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		mustMutationViews(options.MutationReportPaths, options.MutationViews)
		options.Incremental = options.Base == reviewstate.LastReviewedBase
		options.Base = resolveBaseToken("pr-ready", options.Base)
		result, err := prready.Create(workdir, options)
		exitOnErr(err)
		_, _ = fmt.Fprintln(stdout, result.ReviewRel)
		if result.Blocking {
			exit(1)
		}
		return
	}

	if len(args) >= 1 && args[0] == "learn" {
		if len(args) == 1 || args[1] == "--help" || args[1] == "-h" {
			printLearnHelp()
			return
		}
		options := learning.ReviewOptions{}
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--post-merge":
				options.PostMergePR = flagValue(args, i, "--post-merge")
				i++
			case "--base":
				options.Base = flagValue(args, i, "--base")
				i++
			case "--github-pr":
				options.GitHubPR = flagValue(args, i, "--github-pr")
				i++
			case "--session-root":
				options.SessionRoot = flagValue(args, i, "--session-root")
				i++
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		if options.PostMergePR == "" {
			_, _ = fmt.Fprintln(stderr, "Missing value for --post-merge")
			exit(2)
		}
		result, err := learning.RunPostMerge(workdir, options)
		exitOnErr(err)
		_, _ = fmt.Fprintln(stdout, result.AcceptedRel)
		return
	}

	_, _ = fmt.Fprintf(stderr, "Unknown command: %s\n", args[0])
	printHelp()
	exit(2)
}

func handleEvidence(args []string) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, _ = fmt.Fprintln(stdout, "Usage: metareview evidence run -- <command> [args...]")
		_, _ = fmt.Fprintln(stdout, "       metareview evidence import --github-checks <pr-number> [--repo <owner/repo>]")
		return
	}
	switch args[0] {
	case "run":
		separator := -1
		for i := 1; i < len(args); i++ {
			if args[i] == "--" {
				separator = i
				break
			}
		}
		if separator == -1 || separator+1 >= len(args) {
			_, _ = fmt.Fprintln(stderr, "Usage: metareview evidence run -- <command> [args...]")
			exit(2)
		}
		receipt, runErr := evidenceRun(context.Background(), args[separator+1:], evidence.RunOptions{})
		if runErr != nil && receipt.SchemaVersion == 0 {
			exitOnErr(runErr)
		}
		bytes, err := json.Marshal(receipt)
		exitOnErr(err)
		_, _ = fmt.Fprintln(stdout, string(bytes))
		if runErr != nil {
			_, _ = fmt.Fprintln(stderr, runErr)
			if receipt.ExitCode != 0 {
				exit(receipt.ExitCode)
			}
			exit(1)
		}
		if receipt.ExitCode != 0 {
			exit(receipt.ExitCode)
		}
	case "import":
		pr := ""
		repository := ""
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--github-checks":
				pr = flagValue(args, i, "--github-checks")
				i++
			case "--repo":
				repository = flagValue(args, i, "--repo")
				i++
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		if pr == "" {
			_, _ = fmt.Fprintln(stderr, "Missing value for --github-checks")
			exit(2)
		}
		bundle, err := importGitHubChecks(context.Background(), pr, evidence.GitHubCheckOptions{Repo: repository})
		exitOnErr(err)
		bytes, err := bundle.JSONL()
		exitOnErr(err)
		_, _ = fmt.Fprint(stdout, string(bytes))
		if bundleExitCode(bundle) != 0 {
			exit(1)
		}
	default:
		_, _ = fmt.Fprintf(stderr, "Unknown evidence command: %s\n", args[0])
		exit(2)
	}
}

func bundleExitCode(bundle evidence.Bundle) int {
	for _, receipt := range bundle.Receipts {
		if receipt.ExitCode != 0 {
			return 1
		}
	}
	return 0
}

// exitGateBroken ends a `status` run that could not produce an answer at all.
//
// It exits 2, not 1. Exit 1 is the documented contract for "something must be cleared", and
// hooks/pre-finish.sh branches on exactly that: reporting a gate that FAILED with the same code
// told the operator they had review findings, while emitting no JSON and so no blockers to act
// on — an unreadable review log became "you have work to do, and I cannot say what". A check that
// did not run must never be reported as a check that found something.
// validateFromRunDiff confirms that the FSM run named by --from-run is a real, non-mock review run that (a) reviewed
// the SAME base..head the marker claims — its init event's, or (mr-1ad) the head at which its final clean/reviewed
// transition passed when its last review-lenses node reviewed that very head — and (b) reached a PASSING terminal transition
// (outcome clean|reviewed|fixed). This keeps a subagent-adjudicated marker from being pointed at an empty
// audit, a run over a different diff, or a run that reviewed the diff and did NOT come out clean. It scans
// events leniently (in the spirit of the FSM's own peek) rather than folding the full chain.
// fromRunRunsDir names the runs directory to read an FSM run from (#173): the shared store in git's common directory
// (repo.StoreDir), where the FSM writes every run. For one release a run still in the 0.13.x location — the main
// checkout's .metareview/runs/, not yet migrated because no fsm command has run since the upgrade — is read there,
// with a warning naming how to migrate it. Nothing else is searched: no other worktree, no other checkout.
func fromRunRunsDir(start, runID string) (dir, warn string) {
	store, err := repo.StoreDir(start)
	if err != nil {
		store = filepath.Join(repo.RootOr(start), ".git", "metareview") // no repository: a path that holds nothing
	}
	dir = filepath.Join(store, "runs") // run-store: shared — git's common directory (repo.StoreDir)
	if _, err := os.Stat(filepath.Join(dir, runID)); err == nil {
		return dir, ""
	}
	// run-store: shared — the 0.13.x store lived in the main worktree (repo.RunStoreRoot).
	legacy := filepath.Join(repo.RunStoreRoot(start), ".metareview", "runs")
	if _, err := os.Stat(filepath.Join(legacy, runID)); err == nil {
		return legacy, "run " + runID + " is still in the 0.13.x store (" + legacy + "); any `metareview fsm` command migrates it into " + dir
	}
	return dir, ""
}

func validateFromRunDiff(runsDir, runID, wantBase, wantHead, wantWorkflow string) error {
	path := filepath.Join(runsDir, runID, "audit.jsonl")
	raw, err := os.ReadFile(path) // #nosec G304 -- runID is validated to a single path segment by the caller
	if err != nil {
		return errors.New("no such FSM run in the store")
	}
	var events []fsmrun.Event
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		var ev fsmrun.Event
		if json.Unmarshal([]byte(line), &ev) != nil {
			return errors.New("its audit.jsonl has a malformed event")
		}
		events = append(events, ev)
	}
	if len(events) == 0 || events[0].Type != fsmrun.TypeInit {
		return errors.New("its audit.jsonl does not start with a valid init event")
	}
	var d fsmrun.InitData
	if json.Unmarshal(events[0].Data, &d) != nil {
		return errors.New("its init event is unreadable")
	}
	// A mock run is test infrastructure: its judge verdicts come from a scripted scenario, so it is never evidence
	// that an independent review happened (#185). That covers a run initialised with a mock scenario and a real run
	// that took a mock-stamped event (the FSM's own mock taint).
	if d.Mock != "" {
		return errors.New("it is a mock run (init names a mock scenario); a mock run never satisfies a gate")
	}
	for _, ev := range events {
		if ev.Mock {
			return errors.New("it is mock-tainted (it carries a mock-stamped event); a mock run never satisfies a gate")
		}
	}
	// The LAST outcome-bearing transition is the run's verdict: a run that was `reviewed` and then looped and
	// came out `failed` must be rejected, so we cannot accept the first passing outcome we see. Unreadable
	// transition payloads are rejected rather than skipped (a run we cannot parse is not a run we can trust).
	var lastOutcome fsmrun.Outcome
	var lastOutcomeHead string
	sawOutcome := false
	for _, ev := range events {
		if ev.Type != fsmrun.TypeTransition {
			continue
		}
		var td fsmrun.TransitionData
		if json.Unmarshal(ev.Data, &td) != nil {
			return errors.New("its audit.jsonl has an unreadable transition event")
		}
		if td.Outcome != "" {
			lastOutcome, lastOutcomeHead, sawOutcome = td.Outcome, td.Head, true
		}
	}
	// The run reviewed its init head; a fix loop that ended with a fresh review passing (clean, or adjudicated) at a
	// head it committed reviewed that head too (mr-1ad). A `fixed` ending verified its fix without re-reviewing it, so
	// only its init head counts. The base is the run's either way.
	reviewedHead := d.Head == wantHead ||
		lastOutcomeHead == wantHead && (lastOutcome == fsmrun.OutcomeClean || lastOutcome == fsmrun.OutcomeReviewed) &&
			lensesReviewedFinalHead(filepath.Join(runsDir, runID), events, wantHead)
	if !reviewedHead || d.BaseSHA != wantBase {
		return fmt.Errorf("it reviewed a different diff (run base..head %s..%s, marker %s..%s)", short(d.BaseSHA), short(d.Head), short(wantBase), short(wantHead))
	}
	// For a scope whose lenses must apply a scope-specific rubric (epic-ready), the run must have been produced
	// by that scope's review workflow — otherwise a generic review-loop run (task-done rubric) over the same
	// diff could be recorded as subagent-adjudicated evidence for the epic gate, silently crediting a review
	// that never applied the epic lenses. wantWorkflow is empty for pr-ready/task-done (no constraint).
	if wantWorkflow != "" && d.Workflow != wantWorkflow {
		return fmt.Errorf("it was produced by workflow %q, but this scope requires %q (whose lenses apply the scope's rubric)", d.Workflow, wantWorkflow)
	}
	if sawOutcome && isPassingReviewOutcome(lastOutcome) {
		return nil // the run's final verdict was a passing review over the right diff
	}
	return errors.New("its final outcome is not a passing review (clean|reviewed|fixed)")
}

// lensesReviewedFinalHead reports whether the run's lenses reviewed head itself: the last review-lenses node event — its
// needs_input, or a node_output a driver recorded without asking (which carries no head, so it is taken at the head the
// run last recorded) — was at head, and no transition since moved away from it. The head a transition
// stamps is only git's HEAD when it fired — a commit made after the last review (discover at H1, commit H2, adjudicate
// to done) would otherwise launder unreviewed code into a marker for H2. The node kinds come from the workflow the run
// stored at init; without it nothing shows which node reviewed what, so the final head is not accepted (fail closed).
func lensesReviewedFinalHead(runDir string, events []fsmrun.Event, head string) bool {
	raw, err := os.ReadFile(filepath.Join(runDir, machine.SidecarWorkflow)) // #nosec G304 -- runDir is the validated run's own directory
	if err != nil {
		return false
	}
	var wf struct {
		Nodes map[string]struct {
			Kind string `yaml:"kind"`
		} `yaml:"nodes"`
	}
	if yaml.Unmarshal(raw, &wf) != nil {
		return false
	}
	// The run's head as its events recorded it (needs_input, transition and tree events carry one); an unreadable
	// payload leaves it empty, which matches nothing: fail closed.
	last, current, reviewed := -1, "", ""
	for i, ev := range events {
		var h struct {
			Head string `json:"head"`
		}
		switch ev.Type {
		case fsmrun.TypeNeedsInput, fsmrun.TypeTransition, fsmrun.TypeTree:
			_ = json.Unmarshal(ev.Data, &h)
			current = h.Head
		}
		if (ev.Type == fsmrun.TypeNeedsInput || ev.Type == fsmrun.TypeNodeOutput) && wf.Nodes[ev.Node].Kind == "review-lenses" {
			last, reviewed = i, current
		}
	}
	if last < 0 || reviewed != head {
		return false
	}
	for _, ev := range events[last+1:] {
		if ev.Type != fsmrun.TypeTransition {
			continue
		}
		var td fsmrun.TransitionData
		_ = json.Unmarshal(ev.Data, &td)
		if td.Head != head {
			return false
		}
	}
	return true
}

// isPassingReviewOutcome reports whether an FSM terminal outcome means the review passed — a clean review,
// an adjudicated review, or a completed fix — as opposed to stalled/overflow/failed.
func isPassingReviewOutcome(o fsmrun.Outcome) bool {
	return o == fsmrun.OutcomeClean || o == fsmrun.OutcomeReviewed || o == fsmrun.OutcomeFixed
}

// short trims a SHA to its first 12 chars for a diagnostic, leaving shorter strings untouched.
func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// resolveBaseToken turns the reserved `--base last-reviewed` into the scope's checkpoint (#176) — the nearest head
// on this branch whose latest review passed and whose reviews reach back to the fork point, read from the markers
// recorded in this checkout (reviewstate.Checkpoint); any other base is returned unchanged.
// With no such review there is nothing to be incremental from: exit 2 naming the problem, before anything is
// recorded.
func resolveBaseToken(scope, base string) string {
	if base != reviewstate.LastReviewedBase {
		return base
	}
	root := repo.RootOr(workdir)
	head, err := gitcontext.Head(root)
	exitOnErr(err)
	forkPoint, forked, err := gitcontext.ForkPoint(root)
	exitOnErr(err)
	if !forked {
		_, _ = fmt.Fprintf(stderr, "--base %s: HEAD has no fork point — there is no local main or master, or HEAD has no commits of its own past it (a detached main tip, a branch already in main) — so no review can be shown to cover the whole branch; pass an explicit --base\n", reviewstate.LastReviewedBase)
		exit(2)
	}
	sha, ok, err := reviewstate.Checkpoint(root, scope, head, forkPoint, func(ancestor, descendant string) (bool, error) {
		// A marker's head or base that no longer exists here (a rebased head pruned by gc, runs.jsonl copied from
		// another clone) is simply not an ancestor, not a fatal error.
		if exists, err := gitcontext.CommitExists(root, ancestor); err != nil || !exists {
			return false, err
		}
		return gitcontext.IsAncestor(root, ancestor, descendant)
	})
	exitOnErr(err)
	if !ok {
		_, _ = fmt.Fprintf(stderr, "--base %s: no passing %s review on an ancestor of HEAD covers the branch back to its fork point (a later NEEDS_REVISION, a narrow --base, or a marker with no recorded base does not); review from the fork point first (e.g. --base main)\n", reviewstate.LastReviewedBase, scope)
		exit(2)
	}
	return sha
}

// refuseFlagShapedTarget exits 2 when a review target starts with '-' once whitespace is trimmed: that is a flag
// typed where the target belongs (usually an omitted target), not a task or epic. Recording a review under it
// creates a log nobody can re-run or supersede (#187), so it is refused before anything runs.
func refuseFlagShapedTarget(scope, target string) {
	if strings.HasPrefix(strings.TrimSpace(target), "-") {
		_, _ = fmt.Fprintf(stderr, "review %s: the target must not start with '-' (got %q); pass the target before any options\n", scope, target)
		exit(2)
	}
}

func exitGateBroken(err error) {
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		exit(2)
	}
}

func exitOnErr(err error) {
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		exit(1)
	}
}

func handleSetup(args []string) {
	if len(args) == 1 && args[0] == "--check" {
		// Resolved from the repository root, like status. Answering from the process cwd made
		// `setup --check` report enforcement ACTIVE at the top of a checkout and INACTIVE two
		// directories down — same repo, same commit, opposite answers — which is the exact
		// inversion this layer exists to remove, left behind at one call site.
		report := setup.Check(repo.RootOr(workdir), setup.Options{ExecutablePath: executablePath()})
		bytes, err := json.MarshalIndent(report, "", "  ")
		exitOnErr(err)
		_, _ = fmt.Fprintln(stdout, string(bytes))
		return
	}

	// The Stop-gate opt-in alone (#194): for a repository whose own hook manager owns core.hooksPath, where
	// --install-hooks refuses rather than override it.
	if len(args) == 1 && args[0] == "--enable-stop-gate" {
		exitOnErr(setup.EnableStopGate(repo.RootOr(workdir), nil))
		_, _ = fmt.Fprintln(stdout, "metareview: this repository has opted into the Stop gate (metareview.stopGate=true); the plugin's Stop hook now gates session completion here.")
		return
	}
	if len(args) == 1 && args[0] == "--disable-stop-gate" {
		changed, err := setup.DisableStopGate(repo.RootOr(workdir), nil)
		exitOnErr(err)
		if changed {
			_, _ = fmt.Fprintln(stdout, "metareview: this repository no longer opts into the Stop gate.")
		} else {
			_, _ = fmt.Fprintln(stdout, "metareview: this repository had not opted into the Stop gate; nothing changed.")
		}
		return
	}

	bootstrap, installHooks, uninstallHooks, yes, force, dryRun := false, false, false, false, false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--bootstrap-prereqs":
			bootstrap = true
		case "--install-hooks":
			installHooks = true
		case "--uninstall-hooks":
			uninstallHooks = true
		case "--dry-run":
			dryRun = true
		case "--yes", "--confirm-bootstrap-prereqs":
			yes = true
		case "--force":
			force = true
		default:
			_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
			exit(2)
		}
	}

	if installHooks && uninstallHooks {
		_, _ = fmt.Fprintln(stderr, "Choose one of --install-hooks or --uninstall-hooks, not both.")
		exit(2)
	}
	if installHooks || uninstallHooks {
		handleHookInstall(uninstallHooks, yes, force, dryRun)
		return
	}

	if !bootstrap {
		_, _ = fmt.Fprintln(stderr, "Usage: metareview setup --check | --install-hooks [--dry-run|--yes|--force] | --uninstall-hooks [--dry-run|--yes] | --enable-stop-gate | --disable-stop-gate | --bootstrap-prereqs [--dry-run] [--confirm-bootstrap-prereqs]")
		exit(2)
	}
	options := setup.BootstrapOptions{DryRun: dryRun, Confirm: yes}
	plan, err := setup.BootstrapPrereqs(workdir, options)
	if errors.Is(err, setup.ErrConfirmationRequired) {
		_, _ = fmt.Fprintln(stderr, "setup --bootstrap-prereqs requires --confirm-bootstrap-prereqs without --dry-run")
		exit(2)
	}
	exitOnErr(err)
	_, _ = fmt.Fprintf(stdout, "metareview prerequisite bootstrap plan\n")
	_, _ = fmt.Fprintf(stdout, "dry-run: %t\n", plan.DryRun)
	for _, action := range plan.Actions {
		_, _ = fmt.Fprintf(stdout, "- %s\n", action)
	}
}

// handleHookInstall installs/uninstalls the git-native review gate (core.hooksPath). It gives the user total
// control: interactive by default (a [y/N] prompt that defaults to NO), non-destructive on any conflict, and
// — with no TTY and no --yes, almost certainly an AGENT — it prints the plan and the flags and changes
// nothing rather than hanging on a prompt. --yes installs headlessly, --dry-run previews, --force overrides a
// conflict.
func handleHookInstall(uninstall, yes, force, dryRun bool) {
	root := repo.RootOr(workdir)
	if uninstall {
		// Uninstall disables the gate, so it runs through the SAME guards as install: a read-only preview,
		// --dry-run, and the [y/N] / --yes / no-TTY gating. The old path unset core.hooksPath immediately,
		// ignoring --dry-run and letting a non-interactive caller disable the gate without --yes.
		status, err := setup.UninstallPreview(root, nil)
		exitOnErr(err)
		current := status.Current
		if current == "" {
			current = "unset"
		}
		_, _ = fmt.Fprintln(stdout, "metareview review gate — uninstall (git-native hooks)")
		_, _ = fmt.Fprintln(stdout, "  Currently: core.hooksPath = "+current)
		if !status.WouldChange {
			_, _ = fmt.Fprintln(stdout, "\nNothing to uninstall — core.hooksPath is not metareview's hook location. No changes made.")
			return
		}
		_, _ = fmt.Fprintln(stdout, "  Will UNSET core.hooksPath — the pre-push gate and post-commit nudge stop running on this repo.")
		if dryRun {
			_, _ = fmt.Fprintln(stdout, "\n(dry run — no changes made.)")
			return
		}
		proceed := yes
		if !yes {
			if isTTY(os.Stdin) {
				proceed = promptYesNo("Uninstall the review gate?")
			} else {
				// No TTY and no --yes: almost certainly an agent. Show the directions, change NOTHING.
				_, _ = fmt.Fprintln(stdout, "\nNo TTY and no --yes, so NOTHING was changed.")
				_, _ = fmt.Fprintln(stdout, "  uninstall: metareview setup --uninstall-hooks --yes")
				_, _ = fmt.Fprintln(stdout, "  preview:   metareview setup --uninstall-hooks --dry-run")
				return
			}
		}
		if !proceed {
			_, _ = fmt.Fprintln(stdout, "No changes made — core.hooksPath left as is. Re-run with --yes to uninstall.")
			return
		}
		changed, err := uninstallHookInstall(root, nil)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "metareview: "+err.Error())
			exit(1)
		}
		if changed {
			_, _ = fmt.Fprintln(stdout, "metareview: uninstalled — core.hooksPath unset; the git-native review gate no longer runs.")
		} else {
			_, _ = fmt.Fprintln(stdout, "metareview: nothing to uninstall — core.hooksPath was not metareview's hook location.")
		}
		return
	}

	plan, err := setup.PlanHookInstall(root, nil)
	exitOnErr(err)
	printHookPlan(plan)

	if plan.AlreadyDone && !force {
		_, _ = fmt.Fprintln(stdout, "\nAlready installed — no changes made (use --force to re-materialize the hook scripts).")
		return
	}
	if plan.AlreadyDone && force {
		_, _ = fmt.Fprintln(stdout, "\nAlready installed — --force will re-materialize the hook scripts from the current binary.")
	}
	if len(plan.Conflicts) > 0 && !force {
		_, _ = fmt.Fprintln(stdout, "\nCONFLICT — no changes made:")
		for _, c := range plan.Conflicts {
			_, _ = fmt.Fprintln(stdout, "  - "+c)
		}
		_, _ = fmt.Fprintln(stdout, "Resolve it, or re-run with --force to override.")
		// --force would override the other tool's hooks. The Stop gate does not need core.hooksPath (#194).
		_, _ = fmt.Fprintln(stdout, "To keep that tool's hooks and still gate session completion here, opt into the Stop gate alone: metareview setup --enable-stop-gate")
		exit(1)
	}
	if dryRun {
		_, _ = fmt.Fprintln(stdout, "\n(dry run — no changes made.)")
		return
	}

	proceed := yes
	if !yes {
		if isTTY(os.Stdin) {
			proceed = promptYesNo("Proceed?")
		} else {
			// No TTY and no --yes: almost certainly an agent. Show the directions, change NOTHING, never hang.
			_, _ = fmt.Fprintln(stdout, "\nNo TTY and no --yes, so NOTHING was changed.")
			_, _ = fmt.Fprintln(stdout, "  install: metareview setup --install-hooks --yes      (add --force to override a conflict)")
			_, _ = fmt.Fprintln(stdout, "  preview: metareview setup --install-hooks --dry-run")
			return
		}
	}
	if !proceed {
		_, _ = fmt.Fprintln(stdout, "No changes made — core.hooksPath was not set. Re-run with --yes to install.")
		return
	}

	exitOnErr(setup.ApplyHookInstall(root, plan, force, nil))
	_, _ = fmt.Fprintln(stdout, "\nInstalled — hook scripts written to "+plan.Target+" and core.hooksPath set to it.")
	_, _ = fmt.Fprintln(stdout, "The pre-push gate (blocks an unreviewed push) and post-commit review nudge are now active on this repo.")
}

func printHookPlan(plan setup.HookInstallPlan) {
	current := plan.Current
	if current == "" {
		current = "unset (git uses the default .git/hooks)"
	}
	_, _ = fmt.Fprintln(stdout, "metareview review gate — git-native hooks")
	_, _ = fmt.Fprintln(stdout, "  Will write: the pre-push + post-commit hook scripts into "+plan.Target)
	_, _ = fmt.Fprintln(stdout, "  Will set:   core.hooksPath = "+plan.Target+"   (this repository; its id is kept")
	_, _ = fmt.Fprintln(stdout, "              in metareview.hooksId, and a pre-#173 .metareview/git-hooks is migrated)")
	_, _ = fmt.Fprintln(stdout, "  Will add:   metareview's ephemeral-state block to .gitignore — ignore .metareview/* (runs,")
	_, _ = fmt.Fprintln(stdout, "              findings, shards) while keeping the durable learning files")
	_, _ = fmt.Fprintln(stdout, "              (knowledge/metareview.jsonl, calibration.jsonl, learning-runs.jsonl) committable")
	_, _ = fmt.Fprintln(stdout, "  Currently:  core.hooksPath = "+current)
	_, _ = fmt.Fprintln(stdout, "  Effect:     git runs the pre-push gate (BLOCKS an unreviewed push) and the")
	_, _ = fmt.Fprintln(stdout, "              post-commit review-owed nudge on this repo.")
	_, _ = fmt.Fprintln(stdout, "  Flags:      --dry-run (preview, no change) · --yes (install without prompting) · --force (override a conflict)")
}

// isTTY reports whether f is an interactive terminal, so a prompt is appropriate. A pipe, a file, or
// /dev/null (an agent, CI) is not, and must never be prompted. term.IsTerminal is a real ioctl check, so it
// correctly excludes /dev/null (which os.ModeCharDevice alone does not).
// isTTY is a seam (a var, not a plain func) so a test can drive the interactive-prompt branch
// deterministically; in production it is the real terminal check.
var isTTY = func(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

// promptYesNo asks a yes/no question defaulting to NO: a bare Return (empty line) does nothing.
func promptYesNo(question string) bool {
	_, _ = fmt.Fprintf(stdout, "%s [y/N] ", question)
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}

func executablePath() string {
	path, err := osExecutable()
	if err != nil {
		return ""
	}
	return path
}

func flagValue(args []string, index int, name string) string {
	if index+1 >= len(args) || strings.HasPrefix(args[index+1], "--") {
		_, _ = fmt.Fprintf(stderr, "Missing value for %s\n", name)
		exit(2)
	}
	return args[index+1]
}

func mustPositiveInt(value, name string) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		_, _ = fmt.Fprintf(stderr, "%s must be an integer greater than 0\n", name)
		exit(2)
	}
	return parsed
}

func present(value bool) string {
	if value {
		return "present"
	}
	return "missing"
}

// handleOverride implements the process-exception commands. An override records
// that the workflow was deliberately stepped outside of: requesting is available
// to whoever is driving the run, granting is the acknowledgement from outside it,
// and CI stays red while any request is unacknowledged.
func handleOverride(args []string) {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "Usage: metareview override request|grant|list")
		exit(2)
	}
	// Help only where a command or an ID goes (before this, `override grant --help` took "--help" as the finding ID):
	// never an option's value, which would skip the request or grant with exit 0, and never after `list`, whose unknown
	// options exit 2 so that a CI check on `list --pending` cannot be turned green.
	isHelp := func(arg string) bool { return arg == "--help" || arg == "-h" }
	if isHelp(args[0]) || (args[0] == "request" || args[0] == "grant") && len(args) > 1 && isHelp(args[1]) {
		_, _ = fmt.Fprint(stdout, overrideHelp)
		return
	}
	root := workdir
	switch args[0] {
	case "list":
		pendingOnly := false
		for _, arg := range args[1:] {
			// A silently ignored option (a misspelled --pending, say) would make a
			// CI check look green while overrides were still unacknowledged.
			if arg != "--pending" {
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", arg)
				exit(2)
			}
			pendingOnly = true
		}
		records, err := findings.ListOverrides(root)
		exitOnErr(err)
		pending := 0
		for _, record := range records {
			if record.Status == findings.StatusOverridePending {
				pending++
			}
			if pendingOnly && record.Status != findings.StatusOverridePending {
				continue
			}
			printOverride(record)
		}
		if len(records) == 0 {
			_, _ = fmt.Fprintln(stdout, "no process overrides recorded")
		}
		if pendingOnly && pending > 0 {
			_, _ = fmt.Fprintf(stderr, "%d override(s) awaiting acknowledgement\n", pending)
			exit(1)
		}
	case "request", "grant":
		if len(args) < 2 {
			_, _ = fmt.Fprintf(stderr, "Usage: metareview override %s <finding-id|run-id> --reason \"<text>\"\n", args[0])
			exit(2)
		}
		id := args[1]
		reason, by, escalation := "", "", ""
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--reason":
				if i+1 < len(args) {
					reason = args[i+1]
					i++
				}
			case "--by":
				if i+1 < len(args) {
					by = args[i+1]
					i++
				}
			case "--escalation":
				if i+1 < len(args) {
					escalation = args[i+1]
					i++
				}
			default:
				_, _ = fmt.Fprintf(stderr, "Unknown option: %s\n", args[i])
				exit(2)
			}
		}
		defaulted := by == ""
		if defaulted {
			by = defaultActor()
		}
		now := time.Now().UTC().Format(time.RFC3339)
		// An abandoned FSM run is closed through the same flow (#179): its ID takes a closure row when nothing else
		// knows it.
		subject, _ := status.RunClosureSubject(root, id, now)
		if args[0] == "request" {
			exitOnErr(findings.RequestOverride(root, id, findings.OverrideRequest{
				By: by, Reason: reason, Escalation: escalation, Now: now, Subject: subject,
			}))
			_, _ = fmt.Fprintf(stdout, "%s: override requested by %s (still blocking until granted)\n", id, by)
			if defaulted {
				_, _ = fmt.Fprintf(stderr, "note: --by defaulted to git user.email (%s). If an agent filed this request, it is now "+
					"filed under that person's name, and they cannot grant it: an agent requests under its own --by.\n", by)
			}
			return
		}
		detail, err := findings.GrantOverrideDetail(root, id, findings.OverrideGrant{By: by, Reason: reason, Now: now, Subject: subject})
		exitOnErr(err)
		_, _ = fmt.Fprintf(stdout, "%s: override granted by %s\n", id, by)
		if defaulted {
			_, _ = fmt.Fprintf(stderr, "note: --by defaulted to git user.email (%s), so this grant is recorded in that person's name. "+
				"Only they should run it: the grant comes from a human, or an authority explicitly designated as one, never the agent driving the run.\n", by)
		}
		if detail.Unrequested {
			_, _ = fmt.Fprintln(stderr, "note: no request is on record for this grant, so post-merge learning flags it as a self-served "+
				"override (§9.7). The recommended flow is an agent's `override request` under its own --by, then a human's grant "+
				"(metareview override --help).")
		}
	default:
		_, _ = fmt.Fprintln(stderr, "Usage: metareview override request|grant|list")
		exit(2)
	}
}

// overrideHelp is `metareview override --help`: the roles, the recommended flow, and the pitfalls that have stranded
// requests. The rule itself lives in internal/findings (RequestOverride, GrantOverride) and internal/learning
// (selfServed); this only explains it.
const overrideHelp = `metareview override: record a process exception instead of working around a blocker

Usage:
  metareview override request <finding-id|run-id> --reason "<text>" [--by <who>] [--escalation <run-id>]
  metareview override grant   <finding-id|run-id> --reason "<text>" [--by <who>]
  metareview override list [--pending]

  --escalation is recorded as free text, but only the escalated run's ID lifts that run's hard stop.

Requester and granter are separate roles:
  request  Whoever is driving the run, an agent included, files the request under its OWN name. Without --by,
           the actor is this checkout's git config user.email, which in a human's checkout is the human's.
           A request keeps the finding blocking, and override list --pending exits 1 while it waits.
  grant    The acknowledgement, from outside the workflow, under the granter's own name: a human, or an
           authority explicitly designated as one; never the agent driving the run. The CLI refuses a grant by
           the requester.

Why: --by is audit metadata, not authentication. §4.1 of docs/specs/2026-08-31-pins-and-bug-class.md left the
grant self-servable, to be tightened only if abused, so the separation of roles is what makes an override
two-party. That spec's §9.7 trajectory monitor is the abuse detector: post-merge learning flags an override as
self-served when its requester and granter are the same actor, or when it was granted with no request.

Recommended flow:
  1. The agent:  metareview override request <id> --by "<agent name>" --reason "<why the workflow was exited>"
  2. A human:    metareview override grant   <id> --by "<their name>" --reason "<why the exception is accepted>"

Pitfalls:
  - Never file a request in a human's name: that human can then never grant it.
  - A pending request cannot be re-filed, under any name. Its ways out are a grant by someone other than its
    requester, or the row closing on its own; the refusal names how for the row in hand.
  - An ESCALATED run keeps blocking until every blocker its log lists carries a granted override requested with
    --escalation <run-id>. Granting a request without it, or a grant with no request at all, lifts nothing,
    and leaves that row unable to take one.
  - Filed under the wrong name? Fix the finding so its row closes. For an ordinary finding: re-run its gate with
    --previous-run <run-id>, or, if that run escalated, commit and run the gate fresh at
    a new commit (a new head). The refusal names the way for other rows. If that run escalated,
    the agent then files, for a human to grant (a fixed finding takes it afresh):
    metareview override request <id> --by "<agent name>" --escalation <run-id> --reason "<why>"
  - A grant with no request is accepted, but it is recorded as self-served (§9.7). The agent driving the run
    never runs override grant, not even in a human's name, and never with a defaulted --by.
`

func printOverride(record findings.Record) {
	switch record.Status {
	case findings.StatusOverridePending:
		_, _ = fmt.Fprintf(stdout, "%s  pending  %s\n    requested by %s at %s: %s\n",
			record.ID, record.Title, record.OverrideRequestedBy, record.OverrideRequestedAt, record.OverrideRequestReason)
	default:
		_, _ = fmt.Fprintf(stdout, "%s  granted  %s\n    granted by %s at %s: %s\n",
			record.ID, record.Title, record.OverrideGrantedBy, record.OverrideGrantedAt, record.OverrideGrantReason)
	}
}

// defaultActor identifies who is acting, from git config.
func defaultActor() string {
	cmd := exec.Command("git", "config", "user.email")
	cmd.Dir = workdir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// appendCrossShardResult keeps --cross-shard-result single valued. A plan has
// exactly one cross-shard result, and discovery would otherwise let the last
// matching file win silently, making the outcome depend on flag order.
func appendCrossShardResult(existing []string, path string) []string {
	if len(existing) > 0 {
		_, _ = fmt.Fprintln(stderr, "Repeated --cross-shard-result: a plan has one cross-shard result")
		exit(2)
	}
	return append(existing, mustResultFile(path))
}

// mustResultFile validates an explicit shard result before the review package
// runs, so a bad path exits 2 with nothing written.
func mustResultFile(path string) string {
	reject := func(reason string) {
		_, _ = fmt.Fprintf(stderr, "Invalid result file %s: %s\n", path, reason)
		exit(2)
	}
	info, err := os.Stat(path)
	if err != nil {
		reject("does not exist")
	} else if !info.Mode().IsRegular() {
		reject("is not a regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		reject("cannot be read")
	}
	if _, _, err := reviewmanifest.ParseResult(data); err != nil {
		reject("is not a metareview review result")
	}
	return path
}

// mustFreshnessMode refuses an invalid METAREVIEW_MUTATION_FRESHNESS before any review runs (spec §6.4).
func mustFreshnessMode() {
	if _, err := mutationfresh.ModeFromEnv(os.Getenv); err != nil {
		_, _ = fmt.Fprintf(stderr, "%v\n", err)
		exit(2)
	}
}

// mustMutationViews rejects --mutation-view names the review could not scope (spec §11.3): a view
// without a report, an invalid name, or one missing from an attested report's view map.
func mustMutationViews(reportPaths, views []string) {
	if len(views) == 0 {
		return
	}
	if len(reportPaths) == 0 {
		_, _ = fmt.Fprintln(stderr, "--mutation-view needs --mutation-report")
		exit(2)
	}
	reports, err := mutation.LoadAll(reportPaths)
	if err == nil {
		err = mutationfresh.CheckViews(reports, views)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%v\n", err)
		exit(2)
	}
}

func appendUnique(list []string, value string) []string {
	if slices.Contains(list, value) {
		return list
	}
	return append(list, value)
}

// mustMutationReport rejects a --mutation-report file the review could not act on, at the point
// the operator can still fix it. Parsing here as well as in the review is deliberate: a typo in a
// path or a truncated report otherwise surfaces as a review that found nothing, which reads
// exactly like a clean one.
func mustMutationReport(path string) string {
	reject := func(reason string) {
		_, _ = fmt.Fprintf(stderr, "Invalid mutation report %s: %s\n", path, reason)
		exit(2)
	}
	info, err := os.Stat(path)
	if err != nil {
		reject("does not exist")
	} else if !info.Mode().IsRegular() {
		reject("is not a regular file")
	}
	if _, err := mutation.Load(path); err != nil {
		reject(err.Error())
	}
	return path
}

// abandonedLines renders abandoned FSM runs for plain `status` (#177): this branch's (the ones that block), then a
// count of the rest — or, with --all, the rest grouped by the branch they belong to, orphans labelled.
func abandonedLines(root string, all bool) []string {
	mine, elsewhere := status.ScanAbandonedRuns(root)
	if len(mine)+len(elsewhere) == 0 {
		return nil
	}
	lines := []string{fmt.Sprintf("abandoned runs on this branch: %d", len(mine))}
	for _, a := range mine {
		line := "  " + a.RunID + "  " + a.Workflow + " @ " + a.State
		if a.Branch != "" { // a stacked branch inherits its base's runs: say whose each one is
			line += "  (branch " + a.Branch + ")"
		}
		if a.CloseRequestedBy != "" { // #179: a request does not close it; say who is waiting on a grant
			line += "  (close requested by " + a.CloseRequestedBy + ")"
		}
		lines = append(lines, line)
	}
	if !all {
		closed := 0
		for _, a := range elsewhere {
			if a.Scope == status.ClosedScope {
				closed++
			}
		}
		if n := len(elsewhere) - closed; n > 0 {
			lines = append(lines, fmt.Sprintf("abandoned runs elsewhere: %d (metareview status --all lists them)", n))
		}
		if closed > 0 {
			lines = append(lines, fmt.Sprintf("closed runs: %d (metareview status --all lists them)", closed))
		}
		return lines
	}
	last := "\x00"
	for _, a := range elsewhere {
		if a.Branch != last {
			name := a.Branch
			if name == "" {
				name = "(no branch recorded)"
			}
			lines = append(lines, "branch "+name+":")
			last = a.Branch
		}
		line := "  " + a.RunID + "  " + a.Workflow + " @ " + a.State + "  [" + a.Scope + "]  " + a.Dir
		switch {
		case a.ClosedBy != "": // #179: who closed it and why
			line += "  closed by " + a.ClosedBy + " at " + a.ClosedAt + ": " + a.CloseReason
		case a.CloseRequestedBy != "":
			line += "  (close requested by " + a.CloseRequestedBy + ")"
		}
		lines = append(lines, line)
	}
	return lines
}
