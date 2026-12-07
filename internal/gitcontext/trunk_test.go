package gitcontext

import (
	"errors"
	"fmt"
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
}

// The empty-range guard holds for a configured trunk whose name has a slash: standing on the trunk itself is not an
// empty range (HEAD~1, and no fork point), while an undiverged branch cut from it is — the truth for a branch with no
// commits of its own.
func TestConfiguredTrunkKeepsTheEmptyRangeGuard(t *testing.T) {
	r, _, trunkFork := trunkRepo(t)
	r.git("config", TrunkConfigKey, "sprint1/integration")
	r.git("checkout", "-q", "sprint1/integration")
	parent := strings.TrimSpace(r.git("rev-parse", "HEAD~1"))
	if got, err := resolveBase(r.root, ""); err != nil || got != parent {
		t.Fatalf("on the trunk: base = %s %v, want HEAD~1 %s", got, err, parent)
	}
	if _, ok, err := ForkPoint(r.root); err != nil || ok {
		t.Fatalf("on the trunk there is no fork point: ok=%v err=%v", ok, err)
	}
	// A tag sharing the trunk's name makes git spell the branch heads/sprint1/integration; it is still the trunk.
	r.git("tag", "sprint1/integration")
	if got, err := resolveBase(r.root, ""); err != nil || got != parent {
		t.Fatalf("on the trunk with a same-named tag: base = %s %v, want HEAD~1 %s", got, err, parent)
	}
	r.git("checkout", "-q", "-b", "fresh")
	if got, err := resolveBase(r.root, ""); err != nil || got != trunkFork {
		t.Fatalf("an undiverged branch from the trunk owns no commits: base = %s %v, want %s", got, err, trunkFork)
	}
}

// A trunk that does not exist is an error everywhere the default base is used — never a silent fallback to main,
// which would scope the branch from the wrong fork point.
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
	if _, _, err := ForkPoint(r.root); !errors.Is(err, ErrTrunk) {
		t.Fatalf("a tag is not the trunk: err = %v", err)
	}
	t.Setenv(TrunkEnv, "nope")
	if _, err := Trunk(r.root); !errors.Is(err, ErrTrunk) || !strings.Contains(err.Error(), TrunkEnv) {
		t.Fatalf("the env's trunk is checked too, and the error names the env: %v", err)
	}
	for _, bad := range []string{"-x", "a..b", "a b"} {
		t.Setenv(TrunkEnv, bad)
		if _, err := Trunk(r.root); !errors.Is(err, ErrTrunk) {
			t.Fatalf("%q is not a branch name: err = %v", bad, err)
		}
	}
}

// Reading the setting fails closed: a git config failure or a stall aborts resolution, and neither is read as "unset".
func TestTrunkReadFailuresAbort(t *testing.T) {
	t.Setenv(TrunkEnv, "")
	cases := []struct {
		name    string
		fail    func(args []string) (string, error)
		timeout bool
	}{
		{"config stalls", func(args []string) (string, error) {
			if args[0] == "config" {
				return "", fmt.Errorf("stalled: %w", ErrTimeout)
			}
			return "", nil
		}, true},
		{"config is unreadable", func(args []string) (string, error) {
			if args[0] == "config" {
				return "", &gitExitError{message: "fatal: bad config line 1", code: 128}
			}
			return "", nil
		}, false},
		{"show-ref stalls", func(args []string) (string, error) {
			switch args[0] {
			case "config":
				return "sprint1/integration", nil
			case "show-ref":
				return "", fmt.Errorf("stalled: %w", ErrTimeout)
			}
			return "", nil
		}, true},
		{"show-ref fails", func(args []string) (string, error) {
			switch args[0] {
			case "config":
				return "sprint1/integration", nil
			case "show-ref":
				return "", &gitExitError{message: "fatal: broken", code: 128}
			}
			return "", nil
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			installFakeGit(t, func(_ string, args ...string) (string, error) {
				calls = append(calls, args[0])
				if args[0] == "rev-parse" {
					return "deadbeefdeadbeef", nil
				}
				return tc.fail(args)
			})
			_, _, err := ForkPoint("root")
			if err == nil || errors.Is(err, ErrTimeout) != tc.timeout {
				t.Fatalf("err = %v, want a failure (timeout=%v)", err, tc.timeout)
			}
			for _, c := range calls {
				if c == "merge-base" {
					t.Fatalf("resolution must stop at the setting, not fall through to a merge-base: %v", calls)
				}
			}
		})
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
	r.git("config", TrunkConfigKey, "gone")
	if got := TrunkLabel(r.root); got != "gone (metareview.trunk), main or master" {
		t.Fatalf("set to a missing branch, the label still names it: %q", got)
	}
}
