package prready

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dsifry/metareview/internal/gitcontext"
)

// #175: the run record and the committed context pack name the --base as typed beside the SHA it resolved to.
func TestPRReadyRecordsTheRequestedBase(t *testing.T) {
	root := smallPRReadyRepo(t)
	result, err := Create(root, Options{Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	runs, err := os.ReadFile(filepath.Join(root, ".metareview", "runs.jsonl"))
	if err != nil || !strings.Contains(string(runs), `"requestedBase":"main"`) {
		t.Fatalf("the pr-ready run record must carry requestedBase (%v):\n%s", err, runs)
	}
	pack, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(result.ContextRel)))
	if err != nil || !strings.Contains(string(pack), "- Requested base: `main`") {
		t.Fatalf("the context pack must name the requested base (%v):\n%s", err, pack)
	}
}

// An incremental pr-ready (#176) reviews from the checkpoint but scopes blockers to the whole branch, and records
// the token it was asked for.
func TestPRReadyIncrementalRecordsTheToken(t *testing.T) {
	root := smallPRReadyRepo(t)
	if _, err := Create(root, Options{Base: "HEAD", Incremental: true}); err != nil {
		t.Fatal(err)
	}
	runs, err := os.ReadFile(filepath.Join(root, ".metareview", "runs.jsonl"))
	if err != nil || !strings.Contains(string(runs), `"requestedBase":"last-reviewed"`) {
		t.Fatalf("the run record must name the last-reviewed token (%v):\n%s", err, runs)
	}
}

// When the whole-branch blocker scope cannot be worked out, the incremental review fails rather than narrowing it.
func TestPRReadyIncrementalFailsWithoutAWholeBranchScope(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.email", "t@t"}, {"config", "user.name", "t"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-q", "-m", "only"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	// One commit on main: an explicit HEAD base resolves, but no default base (no fork point, no HEAD~1) exists.
	if _, err := Create(root, Options{Base: "HEAD", Incremental: true}); err == nil {
		t.Fatal("an incremental review with no whole-branch scope must fail")
	}
}

// An incremental review measures the whole-branch blocker scope from the configured trunk, so a trunk that does not
// exist fails it — naming the setting — rather than scoping blockers from main.
func TestPRReadyIncrementalNeedsAUsableTrunk(t *testing.T) {
	t.Setenv(gitcontext.TrunkEnv, "")
	root := smallPRReadyRepo(t)
	if out, err := exec.Command("git", "-C", root, "config", gitcontext.TrunkConfigKey, "gone").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	_, err := Create(root, Options{Base: "HEAD", Incremental: true})
	if err == nil || !strings.Contains(err.Error(), "no local branch refs/heads/gone") {
		t.Fatalf("err = %v, want the missing trunk named", err)
	}
}

// With no fork point, the incremental refusal names the configured trunk it looked for: here a branch with no commits
// past the trunk, in a repository with no main.
func TestPRReadyIncrementalNoForkPointNamesTheTrunk(t *testing.T) {
	root := smallPRReadyRepo(t) // on feature, one commit past main
	for _, args := range [][]string{{"branch", "sprint"}, {"config", gitcontext.TrunkConfigKey, "sprint"}, {"branch", "-D", "main"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	_, err := Create(root, Options{Base: "HEAD", Incremental: true})
	if err == nil || !strings.Contains(err.Error(), "no local sprint (metareview.trunk), main or master") {
		t.Fatalf("err = %v, want the configured trunk named", err)
	}
}
