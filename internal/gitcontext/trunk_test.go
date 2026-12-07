package gitcontext

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// trunkRepo builds main → sprint1/integration (two commits past main's fork) → feat (two commits of its own), with
// main moved on after sprint1/integration left it, and returns the repo standing on feat with the two fork points.
func trunkRepo(t *testing.T) (r *repo, mainFork, trunkFork string) {
	t.Helper()
	t.Setenv(TrunkEnv, "")
	r = newRepo(t)
	mainFork = strings.TrimSpace(r.git("rev-parse", "HEAD"))
	r.git("checkout", "-q", "-b", "sprint1/integration")
	r.write("s1.go", "package p\n")
	r.commit("sprint 1")
	r.write("s2.go", "package p\n")
	r.commit("sprint 2")
	trunkFork = strings.TrimSpace(r.git("rev-parse", "HEAD"))
	r.git("checkout", "-q", "main")
	r.write("m.go", "package p\n")
	r.commit("main moves on")
	r.git("checkout", "-q", "-b", "feat", "sprint1/integration")
	r.write("f.go", "package p\n")
	r.commit("feat 1")
	r.write("g.go", "package p\n")
	r.commit("feat 2")
	return r, mainFork, trunkFork
}

// Unset, the trunk is main then master exactly as before; set, metareview.trunk names the branch the fork point is
// measured from, so a branch cut from sprint1/integration forks where it left that branch — not where
// sprint1/integration left main, which would make every review based on the trunk too narrow to vouch for the branch.
func TestForkPointFromAConfiguredTrunk(t *testing.T) {
	r, mainFork, trunkFork := trunkRepo(t)
	if got, ok, err := ForkPoint(r.root); err != nil || !ok || got != mainFork {
		t.Fatalf("unset: ForkPoint = %s %v %v, want main's fork %s", got, ok, err, mainFork)
	}
	r.git("config", TrunkConfigKey, "sprint1/integration")
	if got, ok, err := ForkPoint(r.root); err != nil || !ok || got != trunkFork {
		t.Fatalf("configured: ForkPoint = %s %v %v, want the trunk's fork %s", got, ok, err, trunkFork)
	}
	if got, err := resolveBase(r.root, ""); err != nil || got != trunkFork {
		t.Fatalf("configured: default base = %s %v, want %s", got, err, trunkFork)
	}
	if ctx, err := Collect(r.root, ""); err != nil || strings.Join(ctx.ChangedFiles, ",") != "f.go,g.go" {
		t.Fatalf("configured: the default range must hold only the branch's own files: %v %v", ctx.ChangedFiles, err)
	}
	// git resolves a short name to a tag before a branch; the trunk is the branch, whatever a same-named tag marks.
	r.git("tag", "sprint1/integration", mainFork)
	if got, ok, err := ForkPoint(r.root); err != nil || !ok || got != trunkFork {
		t.Fatalf("with a same-named tag: ForkPoint = %s %v %v, want the branch's fork %s", got, ok, err, trunkFork)
	}
	r.git("tag", "-d", "sprint1/integration")
	// With no main or master at all, the configured trunk still gives a fork point.
	r.git("branch", "-q", "-D", "main")
	if got, ok, err := ForkPoint(r.root); err != nil || !ok || got != trunkFork {
		t.Fatalf("no main: ForkPoint = %s %v %v, want %s", got, ok, err, trunkFork)
	}
}

// The environment overrides the git config, and an empty value is no override.
func TestTrunkEnvironmentOverridesConfig(t *testing.T) {
	r, mainFork, trunkFork := trunkRepo(t)
	r.git("config", TrunkConfigKey, "main")
	if got, _, err := ForkPoint(r.root); err != nil || got != mainFork {
		t.Fatalf("config main: %s %v, want %s", got, err, mainFork)
	}
	t.Setenv(TrunkEnv, " sprint1/integration ")
	if got, _, err := ForkPoint(r.root); err != nil || got != trunkFork {
		t.Fatalf("env sprint1/integration: %s %v, want %s", got, err, trunkFork)
	}
	if got, err := Trunk(r.root); err != nil || got != "sprint1/integration" {
		t.Fatalf("Trunk = %q %v", got, err)
	}
	t.Setenv(TrunkEnv, "")
	if got, err := Trunk(r.root); err != nil || got != "main" {
		t.Fatalf("an empty env is no override: Trunk = %q %v", got, err)
	}
	r.git("config", "--unset", TrunkConfigKey)
	if got, err := Trunk(r.root); err != nil || got != "" {
		t.Fatalf("nothing set: Trunk = %q %v, want none", got, err)
	}
}

// unsetResolution is the default base and fork point with the setting unset, for comparing against configured runs.
func unsetResolution(t *testing.T, r *repo) (base, fork string, forked bool) {
	t.Helper()
	t.Setenv(TrunkEnv, "")
	saved := strings.TrimSpace(gitOut(r, "config", "--get", TrunkConfigKey))
	if saved != "" {
		r.git("config", "--unset", TrunkConfigKey)
		defer r.git("config", TrunkConfigKey, saved)
	}
	base, err := resolveBase(r.root, "")
	if err != nil {
		t.Fatalf("unset resolution: %v", err)
	}
	fork, forked, err = ForkPoint(r.root)
	if err != nil {
		t.Fatalf("unset fork point: %v", err)
	}
	return base, fork, forked
}

// gitOut runs git and returns its output, tolerating a nonzero exit.
func gitOut(r *repo, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.root
	out, _ := cmd.Output()
	return string(out)
}

// assertAsUnset checks that the configured resolution equals the unset one, the contract wherever no trunk applies.
func assertAsUnset(t *testing.T, r *repo, what string) {
	t.Helper()
	wantBase, wantFork, wantForked := unsetResolution(t, r)
	base, err := resolveBase(r.root, "")
	fork, forked, forkErr := ForkPoint(r.root)
	if err != nil || forkErr != nil || base != wantBase || fork != wantFork || forked != wantForked {
		t.Fatalf("%s: base %s fork %s %v (%v, %v); want as unset: base %s fork %s %v",
			what, base, fork, forked, err, forkErr, wantBase, wantFork, wantForked)
	}
}

// Standing on the trunk itself, or on main or master, resolution is exactly the unset one: the trunk measures the
// branches cut from it, not the trunks. On the trunk that keeps its own fork point from main, so blockers raised on
// its history (an integration-to-main PR) stay in scope; on main it keeps the HEAD~1 empty-range guard. Which branch
// HEAD is on is read by its full ref, so tags that make git abbreviate it as heads/<name> or refs/heads/<name> cannot
// hide it.
func TestStandingOnATrunkResolvesAsUnset(t *testing.T) {
	r, mainFork, _ := trunkRepo(t)
	r.git("config", TrunkConfigKey, "sprint1/integration")
	r.git("checkout", "-q", "sprint1/integration")
	r.git("tag", "sprint1/integration")
	r.git("tag", "heads/sprint1/integration")
	if got, err := resolveBase(r.root, ""); err != nil || got != mainFork {
		t.Fatalf("on the trunk with look-alike tags: base = %s %v, want its own fork from main %s", got, err, mainFork)
	}
	assertAsUnset(t, r, "on the trunk with look-alike tags")
	r.git("tag", "-d", "sprint1/integration", "heads/sprint1/integration")

	// On main, whether main has moved past the trunk or the trunk has merged main: HEAD~1, no fork point.
	r.git("checkout", "-q", "main")
	for i, merge := range []bool{false, true} {
		if merge {
			r.git("checkout", "-q", "sprint1/integration")
			r.git("merge", "-q", "--no-edit", "main")
			r.git("checkout", "-q", "main")
		}
		parent := strings.TrimSpace(r.git("rev-parse", "HEAD~1"))
		if got, err := resolveBase(r.root, ""); err != nil || got != parent {
			t.Fatalf("case %d, on main: base = %s %v, want HEAD~1 %s", i, got, err, parent)
		}
		assertAsUnset(t, r, fmt.Sprintf("case %d, on main", i))
	}
	// The same on master, a default branch ahead of the trunk.
	r.git("branch", "-q", "-m", "main", "master")
	r.write("m2.go", "package p\n")
	r.commit("master moves on")
	if got, err := resolveBase(r.root, ""); err != nil || got != strings.TrimSpace(r.git("rev-parse", "HEAD~1")) {
		t.Fatalf("on master: base = %s %v, want HEAD~1", got, err)
	}
	assertAsUnset(t, r, "on master")
}

// The trunk's fork point is used only when HEAD was cut from the trunk and has commits of its own past it. Where the
// trunk holds all of HEAD, or HEAD forked from main after the trunk did, resolution is the unset one — never an empty
// range, never main's commits counted as the branch's own.
func TestATrunkMeasuresOnlyBranchesCutFromIt(t *testing.T) {
	r, _, trunkFork := trunkRepo(t)
	r.git("config", TrunkConfigKey, "sprint1/integration")
	mainTip := strings.TrimSpace(r.git("rev-parse", "main"))

	// A hotfix cut from main after the trunk left it forks from main.
	r.git("checkout", "-q", "-b", "hotfix", "main")
	r.write("h.go", "package p\n")
	r.commit("hotfix")
	if got, ok, err := ForkPoint(r.root); err != nil || !ok || got != mainTip {
		t.Fatalf("hotfix from main: ForkPoint = %s %v %v, want main's tip %s", got, ok, err, mainTip)
	}
	assertAsUnset(t, r, "hotfix from main")

	// A branch the trunk holds all of — the trunk was cut from it, or has merged it — is not measured from the trunk:
	// that would be HEAD itself, an empty range over the branch's unreviewed commits.
	r.git("checkout", "-q", "-b", "parent", "feat")
	r.git("checkout", "-q", "-b", "child")
	r.write("c.go", "package p\n")
	r.commit("child")
	r.git("config", TrunkConfigKey, "child")
	r.git("checkout", "-q", "parent")
	if got, err := resolveBase(r.root, ""); err != nil || got == strings.TrimSpace(r.git("rev-parse", "HEAD")) {
		t.Fatalf("a branch the trunk contains must not get an empty range: base = %s %v", got, err)
	}
	assertAsUnset(t, r, "a branch the trunk contains")
	r.git("config", TrunkConfigKey, "sprint1/integration")

	// A branch cut from the trunk with no commits yet, or detached at the trunk's tip: as unset.
	r.git("checkout", "-q", "-b", "fresh", trunkFork)
	assertAsUnset(t, r, "an undiverged branch from the trunk")
	r.git("checkout", "-q", "--detach", trunkFork)
	assertAsUnset(t, r, "detached at the trunk's tip")

	// A HEAD main already holds — detached at main's tip, or a branch already merged into main — is not measured from
	// the trunk: main's fork point is HEAD there, the trunk's is behind it, and unset that is no fork point.
	r.git("checkout", "-q", "--detach", "main")
	assertAsUnset(t, r, "detached at main's tip")
	r.git("checkout", "-q", "-b", "merged", "hotfix")
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "--no-edit", "merged")
	r.git("checkout", "-q", "merged")
	assertAsUnset(t, r, "a branch already merged into main")
	r.git("checkout", "-q", "-b", "frommain", "main")
	assertAsUnset(t, r, "a branch just cut from main")

	// A branch cut from the trunk that has since merged main: the two fork points are unrelated, and the trunk's would
	// pull main's merged commits into the branch's range. As unset.
	r.git("checkout", "-q", "-b", "mergesmain", "feat")
	r.git("merge", "-q", "--no-edit", "main")
	assertAsUnset(t, r, "a branch cut from the trunk that merged main")

	// A branch cut from the trunk after the trunk merged main still forks from the trunk: main's fork point (its tip)
	// is an ancestor of the trunk's, not the other way round, so the trunk's is the nearer one.
	r.git("checkout", "-q", "sprint1/integration")
	r.git("merge", "-q", "--no-edit", "main")
	merged := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	r.git("checkout", "-q", "-b", "late")
	r.write("l.go", "package p\n")
	r.commit("late")
	if got, ok, err := ForkPoint(r.root); err != nil || !ok || got != merged {
		t.Fatalf("cut from a trunk that merged main: ForkPoint = %s %v %v, want %s (not main's tip %s)", got, ok, err, merged, mainTip)
	}
}

// A rebase in progress on the trunk is still on the trunk: HEAD is detached, but the branch being rewritten is the
// trunk, so resolution is the unset one. The rebase rewrites the trunk in place (onto its own HEAD~1), so the
// stopped HEAD is a fresh copy of its last commit: read as detached, the trunk would apply, its fork point would be
// HEAD~1, and the range would silently drop the trunk's earlier commits.
func TestARebaseOfTheTrunkResolvesAsUnset(t *testing.T) {
	r, mainFork, _ := trunkRepo(t)
	r.git("config", TrunkConfigKey, "sprint1/integration")
	r.git("checkout", "-q", "sprint1/integration")
	cmd := exec.Command("git", "rebase", "-q", "--no-ff", "--exec", "false", "HEAD~1") // stops after the first pick
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2030-01-01T00:00:00")
	cmd.Dir = r.root
	_ = cmd.Run()
	if out := gitOut(r, "symbolic-ref", "-q", "HEAD"); out != "" {
		t.Fatalf("the rebase must have stopped with HEAD detached, got %q", out)
	}
	if got, err := resolveBase(r.root, ""); err != nil || got != mainFork {
		t.Fatalf("mid-rebase on the trunk: base = %s %v, want its own fork from main %s", got, err, mainFork)
	}
	assertAsUnset(t, r, "mid-rebase on the trunk")
}

// An unborn HEAD (an orphan branch before its first commit) has no fork point, configured or not.
func TestAnUnbornHeadHasNoForkPointWithATrunk(t *testing.T) {
	r, _, _ := trunkRepo(t)
	r.git("config", TrunkConfigKey, "sprint1/integration")
	r.git("checkout", "-q", "--orphan", "empty")
	if _, ok, err := ForkPoint(r.root); err != nil || ok {
		t.Fatalf("unborn HEAD: ok=%v err=%v, want no fork point and no error", ok, err)
	}
}

// The trunk must be named exactly. A spelling that differs only in case resolves on a case-insensitive filesystem only
// while the ref is loose, so the answer would change with a gc; it is ErrTrunk on every filesystem. HEAD spelled in
// another case (a `git checkout Trunk` there) is still on the trunk, which errs toward the unconfigured answer.
func TestTrunkNamesMustMatchExactly(t *testing.T) {
	r, _, _ := trunkRepo(t)
	r.git("config", TrunkConfigKey, "Sprint1/Integration")
	if _, err := Trunk(r.root); !errors.Is(err, ErrTrunk) {
		t.Fatalf("a mis-cased trunk: err = %v, want ErrTrunk", err)
	}
	r.git("config", TrunkConfigKey, "sprint1")
	if _, err := Trunk(r.root); !errors.Is(err, ErrTrunk) {
		t.Fatalf("a prefix of a branch is not a branch: err = %v, want ErrTrunk", err)
	}
	installFakeGit(t, func(_ string, args ...string) (string, error) {
		switch args[0] {
		case "config":
			return "sprint1/integration", nil
		case "for-each-ref":
			return "refs/heads/sprint1/integration cafecafe", nil
		case "symbolic-ref":
			return "refs/heads/Sprint1/Integration", nil
		}
		return "", nil
	})
	if got, _, err := trunkForHead("root", "deadbeef"); err != nil || got != "" {
		t.Fatalf("HEAD on the trunk in another case: %q %v, want no trunk", got, err)
	}
}

// A trunk that does not exist is an error on every branch it would measure — never a silent fallback to main, which
// would scope the branch from the wrong fork point. On main it is never consulted.
func TestAMissingTrunkIsAnError(t *testing.T) {
	r, _, _ := trunkRepo(t)
	r.git("config", TrunkConfigKey, "sprint2/integration")
	if _, _, err := ForkPoint(r.root); !errors.Is(err, ErrTrunk) || !strings.Contains(err.Error(), "sprint2/integration") ||
		!strings.Contains(err.Error(), TrunkConfigKey) {
		t.Fatalf("ForkPoint: err = %v, want ErrTrunk naming the setting and the branch", err)
	}
	if _, err := Collect(r.root, ""); !errors.Is(err, ErrTrunk) {
		t.Fatalf("Collect with no --base: err = %v, want ErrTrunk", err)
	}
	// An explicit --base does not consult the trunk.
	if _, err := Collect(r.root, "main"); err != nil {
		t.Fatalf("an explicit base needs no trunk: %v", err)
	}
	// A remote-tracking ref or a tag of that name is not a local branch.
	r.git("tag", "sprint2/integration")
	r.git("update-ref", "refs/remotes/sprint2/integration", "HEAD")
	if _, _, err := ForkPoint(r.root); !errors.Is(err, ErrTrunk) {
		t.Fatalf("a tag or remote-tracking ref is not the trunk: err = %v", err)
	}
	// On main a stale trunk is never consulted — it could not affect main's range — so main resolves as unset.
	r.git("checkout", "-q", "main")
	assertAsUnset(t, r, "on main with a missing trunk")
	r.git("checkout", "-q", "feat")
	t.Setenv(TrunkEnv, "nope")
	if _, err := Trunk(r.root); !errors.Is(err, ErrTrunk) || !strings.Contains(err.Error(), TrunkEnv) {
		t.Fatalf("the env's trunk is checked too, and the error names the env: %v", err)
	}
	for _, bad := range []string{"-x", "a..b", "a b", "sprint1/*"} {
		t.Setenv(TrunkEnv, bad)
		if _, err := Trunk(r.root); !errors.Is(err, ErrTrunk) || !strings.Contains(err.Error(), "no local branch refs/heads/"+bad) {
			t.Fatalf("%q names no branch: err = %v", bad, err)
		}
	}
	// Any name git accepts for a branch is a trunk, not only those an explicit --base's pattern admits.
	r.git("branch", "release+1#rc", "main")
	t.Setenv(TrunkEnv, "release+1#rc")
	if got, err := Trunk(r.root); err != nil || got != "release+1#rc" {
		t.Fatalf("a branch named with + and #: Trunk = %q %v", got, err)
	}
}

// Every step of reading the setting and the trunk fails closed: a stall or a git failure aborts resolution, never
// reads as "unset" and never falls through to main.
func TestTrunkReadFailuresAbort(t *testing.T) {
	stalled := fmt.Errorf("stalled: %w", ErrTimeout)
	broken := &gitExitError{message: "fatal: broken", code: 128}
	cases := []struct {
		name string
		// fail returns the failure for one git call, or ok=false to let the default answer stand.
		fail    func(args []string) (string, error, bool)
		timeout bool
	}{
		{"config stalls", failOn("config", stalled), true},
		{"config is unreadable", failOn("config", broken), false},
		{"for-each-ref stalls", failOn("for-each-ref", stalled), true},
		{"for-each-ref fails", failOn("for-each-ref", broken), false},
		{"symbolic-ref stalls", failOn("symbolic-ref", stalled), true},
		{"symbolic-ref fails", failOn("symbolic-ref", broken), false},
		{"rebase lookup stalls", func(args []string) (string, error, bool) {
			switch {
			case args[0] == "symbolic-ref":
				return "", &gitExitError{code: 1}, true
			case argsHave(args, "--git-path"):
				return "", stalled, true
			}
			return "", nil, false
		}, true},
		{"trunk merge-base fails", func(args []string) (string, error, bool) {
			if args[0] == "merge-base" && argsHave(args, "cafecafe") {
				return "", &gitExitError{message: "fatal: could not parse commit", code: 128}, true
			}
			return "", nil, false
		}, false},
		{"main merge-base stalls", failOn("main", stalled), true},
		{"ancestry check stalls", failOn("--is-ancestor", stalled), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var mergeBases []string
			installFakeGit(t, func(_ string, args ...string) (string, error) {
				if out, err, ok := tc.fail(args); ok {
					return out, err
				}
				switch args[0] {
				case "config":
					return "sprint1/integration", nil
				case "for-each-ref":
					return "refs/heads/sprint1/integration cafecafe", nil
				case "symbolic-ref":
					return "refs/heads/feat", nil
				case "rev-parse":
					return "deadbeefdeadbeef", nil
				case "merge-base":
					mergeBases = append(mergeBases, args[len(args)-1])
					if args[len(args)-1] == "main" {
						return "bbbb", nil
					}
					return "aaaa", nil
				}
				return "", nil
			})
			_, _, err := ForkPoint("root")
			if err == nil || errors.Is(err, ErrTimeout) != tc.timeout || errors.Is(err, ErrTrunk) {
				t.Fatalf("err = %v, want a git failure (timeout=%v), not a verdict on the setting", err, tc.timeout)
			}
			for _, rev := range mergeBases {
				if rev == "master" {
					t.Fatalf("resolution must abort, not fall through to master: %v", mergeBases)
				}
			}
		})
	}
}

// failOn fails every git call that names token, as the subcommand or an argument.
func failOn(token string, err error) func(args []string) (string, error, bool) {
	return func(args []string) (string, error, bool) {
		if args[0] == token || argsHave(args, token) {
			return "", err, true
		}
		return "", nil, false
	}
}

// A trunk tried first still falls through to main when HEAD shares no history with it, and on main, main's own
// empty-range guard still applies.
func TestConfiguredTrunkFallsThroughWithoutAMergeBase(t *testing.T) {
	r, mainFork, _ := trunkRepo(t)
	r.git("checkout", "-q", "--orphan", "island")
	r.write("i.go", "package p\n")
	r.commit("unrelated history")
	r.git("config", TrunkConfigKey, "island")
	r.git("checkout", "-q", "feat")
	if got, ok, err := ForkPoint(r.root); err != nil || !ok || got != mainFork {
		t.Fatalf("no merge base with the trunk: ForkPoint = %s %v %v, want main's fork %s", got, ok, err, mainFork)
	}
	r.git("checkout", "-q", "main")
	if _, ok, err := ForkPoint(r.root); err != nil || ok {
		t.Fatalf("on main: ok=%v err=%v, want no fork point", ok, err)
	}
}

// TrunkLabel names the branches the fork point is looked for on, for error text.
func TestTrunkLabel(t *testing.T) {
	r, _, _ := trunkRepo(t)
	if got := TrunkLabel(r.root); got != "main or master" {
		t.Fatalf("unset: %q", got)
	}
	r.git("config", TrunkConfigKey, "sprint1/integration")
	if got := TrunkLabel(r.root); got != "sprint1/integration (metareview.trunk), main or master" {
		t.Fatalf("set: %q", got)
	}
	r.git("checkout", "-q", "sprint1/integration")
	if got := TrunkLabel(r.root); got != "main or master" {
		t.Fatalf("on the trunk, the trunk is not looked for: %q", got)
	}
	r.git("checkout", "-q", "feat")
	r.git("config", TrunkConfigKey, "gone")
	if got := TrunkLabel(r.root); got != "gone (metareview.trunk), main or master" {
		t.Fatalf("set to a missing branch, the label still names it: %q", got)
	}
	r.git("config", TrunkConfigKey, "main")
	if got := TrunkLabel(r.root); got != "main (metareview.trunk) or master" {
		t.Fatalf("set to main, main is named once: %q", got)
	}
	t.Setenv(TrunkEnv, "master")
	if got := TrunkLabel(r.root); got != "master (METAREVIEW_TRUNK) or main" {
		t.Fatalf("from the env: %q", got)
	}
}

// In a shallow clone a missing merge base with the trunk means the history is cut off, not unrelated: an error, as it
// is for an explicit --base, never a quiet fall-through to HEAD~1.
func TestAShallowCloneWithoutTheTrunksForkPointIsAnError(t *testing.T) {
	r, _, _ := trunkRepo(t)
	clone := &repo{t: t, root: t.TempDir()}
	clone.git("clone", "-q", "--depth", "1", "--no-single-branch", "file://"+r.root, ".")
	clone.git("branch", "-q", "sprint1/integration", "origin/sprint1/integration")
	clone.git("config", TrunkConfigKey, "sprint1/integration")
	clone.git("checkout", "-q", "feat")
	if _, _, err := ForkPoint(clone.root); err == nil || !strings.Contains(err.Error(), "shallow clone") {
		t.Fatalf("err = %v, want the shallow-clone refusal", err)
	}
	installFakeGit(t, func(_ string, args ...string) (string, error) {
		switch {
		case args[0] == "config":
			return "sprint1/integration", nil
		case args[0] == "for-each-ref":
			return "refs/heads/sprint1/integration cafecafe", nil
		case args[0] == "symbolic-ref":
			return "refs/heads/feat", nil
		case args[0] == "merge-base":
			return "", &gitExitError{code: 1}
		case argsHave(args, "--is-shallow-repository"):
			return "", fmt.Errorf("stalled: %w", ErrTimeout)
		case args[0] == "rev-parse":
			return "deadbeefdeadbeef", nil
		}
		return "", nil
	})
	if _, _, err := ForkPoint("root"); !errors.Is(err, ErrTimeout) {
		t.Fatalf("a stalled shallow check aborts: err = %v", err)
	}
}

// The other two ways a rebase of the trunk is in progress: the apply backend (rebase-apply/head-name) and a linked
// worktree, where `rev-parse --git-path` answers with an absolute path. Either read as detached would let the trunk
// apply to its own rewrite and narrow the range to its last commit.
func TestOtherRebasesOfTheTrunkResolveAsUnset(t *testing.T) {
	r, mainFork, trunkFork := trunkRepo(t)
	r.git("config", TrunkConfigKey, "sprint1/integration")

	// The apply backend stops on a conflict: rebase the trunk's last commit onto a sibling that edits the same file.
	r.git("checkout", "-q", "-b", "clash", trunkFork+"~1")
	r.write("s2.go", "package q\n")
	r.commit("clash")
	r.git("checkout", "-q", "sprint1/integration")
	cmd := exec.Command("git", "rebase", "-q", "--apply", "clash")
	cmd.Dir = r.root
	_ = cmd.Run()
	if _, err := os.Stat(filepath.Join(r.root, ".git", "rebase-apply", "head-name")); err != nil {
		t.Fatalf("the apply-backend rebase must have stopped: %v", err)
	}
	if got, err := resolveBase(r.root, ""); err != nil || got != mainFork {
		t.Fatalf("mid apply-backend rebase of the trunk: base = %s %v, want %s", got, err, mainFork)
	}
	assertAsUnset(t, r, "mid apply-backend rebase of the trunk")
	r.git("rebase", "--abort")
	r.git("checkout", "-q", "feat")

	// A linked worktree rebasing the trunk in place.
	wt := &repo{t: t, root: filepath.Join(t.TempDir(), "wt")}
	r.git("worktree", "add", "-q", wt.root, "sprint1/integration")
	cmd = exec.Command("git", "rebase", "-q", "--no-ff", "--exec", "false", "HEAD~1")
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2030-01-01T00:00:00")
	cmd.Dir = wt.root
	_ = cmd.Run()
	if out := gitOut(wt, "rev-parse", "--git-path", "rebase-merge/head-name"); !filepath.IsAbs(strings.TrimSpace(out)) {
		t.Fatalf("a linked worktree's --git-path must be absolute for this case, got %q", out)
	}
	if got, err := resolveBase(wt.root, ""); err != nil || got != mainFork {
		t.Fatalf("mid rebase of the trunk in a linked worktree: base = %s %v, want %s", got, err, mainFork)
	}
}

// A rebase begun on a detached HEAD writes "detached HEAD" to head-name: that is no branch, so the trunk applies.
func TestARebaseBegunDetachedIsOnNoBranch(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "rebase-merge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rebase-merge", "head-name"), []byte("detached HEAD\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	installFakeGit(t, func(_ string, args ...string) (string, error) {
		return filepath.Join(dir, "rebase-merge", "head-name"), nil
	})
	if got, err := rebasingBranch("root"); err != nil || got != "" {
		t.Fatalf("rebasingBranch = %q %v, want no branch", got, err)
	}
}

// The fork point is measured from the commit the listed trunk branch points at, never by name: on a case-insensitive
// filesystem `refs/heads/<trunk>` can resolve to a loose sibling spelled in another case before the packed branch.
func TestTheTrunkIsMeasuredFromItsListedCommit(t *testing.T) {
	var mergeBases []string
	installFakeGit(t, func(_ string, args ...string) (string, error) {
		switch args[0] {
		case "config":
			return "sprint", nil
		case "for-each-ref":
			return "refs/heads/sprint cafecafe", nil
		case "symbolic-ref":
			return "refs/heads/feat", nil
		case "merge-base":
			mergeBases = append(mergeBases, args[len(args)-1])
			return "", &gitExitError{code: 1}
		case "rev-parse":
			return "deadbeefdeadbeef", nil
		}
		return "", nil
	})
	if _, _, err := ForkPoint("root"); err != nil {
		t.Fatal(err)
	}
	if len(mergeBases) == 0 || mergeBases[0] != "cafecafe" {
		t.Fatalf("merge-bases = %v, want the trunk measured from its listed commit first", mergeBases)
	}
}

// A stall reading HEAD for the error text's label aborts there rather than reading as an unborn HEAD.
func TestTrunkForAbortsOnAStall(t *testing.T) {
	installFakeGit(t, func(_ string, args ...string) (string, error) {
		return "", fmt.Errorf("stalled: %w", ErrTimeout)
	})
	if _, err := trunkFor("root"); !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
}
