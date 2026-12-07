package status

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/dsifry/metareview/internal/gitcontext"
)

// The Stop gate and the hooks take no --base, so they measure the branch from the configured trunk. A trunk that
// does not exist must block, naming the setting — never fall back to main and judge a range the branch does not own.
func TestBranchGateWithAMissingTrunkBlocks(t *testing.T) {
	t.Setenv(gitcontext.TrunkEnv, "")
	root, base, _ := gitRepo(t)
	if got, err := ResolveBranchScope(root, "", nil); err != nil || got.Base != base {
		t.Fatalf("unset: base = %s %v, want main's fork %s", got.Base, err, base)
	}
	if out, err := exec.Command("git", "-C", root, "config", gitcontext.TrunkConfigKey, "gone").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	got, err := BuildForBranch(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Blocked {
		t.Fatal("a missing trunk must block the branch gate")
	}
	named := false
	for _, b := range got.MustClear {
		named = named || (b.Verdict == VerdictUnscoped && strings.Contains(b.Target, "no local branch refs/heads/gone"))
	}
	if !named {
		t.Fatalf("must_clear must name the missing trunk: %+v", got.MustClear)
	}
}

// Codex's reproduction: standing on the configured trunk with tags named <trunk> and heads/<trunk>, git abbreviates
// the branch as refs/heads/<trunk>. A check on that spelling read HEAD as off the trunk, measured from the trunk to
// itself, and the push gate passed an empty range. On the trunk, resolution is as unset, so the push gate blocks.
func TestPushGateOnTheTrunkWithLookAlikeTagsBlocks(t *testing.T) {
	root, base, _ := gitRepo(t) // on work, one unreviewed commit past main
	for _, args := range [][]string{{"config", gitcontext.TrunkConfigKey, "work"}, {"tag", "work"}, {"tag", "heads/work"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	if got, err := ResolveBranchScope(root, "", nil); err != nil || got.Base != base || len(got.Files) == 0 {
		t.Fatalf("on the trunk the range is its own fork from main: %+v %v, want base %s", got, err, base)
	}
	blocked, msg, err := PushGate(root, "", nil)
	if err != nil || !blocked || !strings.Contains(msg, "a.go") {
		t.Fatalf("the push gate must block the unreviewed commit: blocked=%v msg=%q err=%v", blocked, msg, err)
	}
}
