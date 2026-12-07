package status

import (
	"os/exec"
	"strings"
	"testing"
)

// The Stop gate and the hooks take no --base, so they measure the branch from the configured trunk. A trunk that
// does not exist must block, naming the setting — never fall back to main and judge a range the branch does not own.
func TestBranchGateWithAMissingTrunkBlocks(t *testing.T) {
	t.Setenv("METAREVIEW_TRUNK", "")
	root, base, _ := gitRepo(t)
	if got, err := ResolveBranchScope(root, "", nil); err != nil || got.Base != base {
		t.Fatalf("unset: base = %s %v, want main's fork %s", got.Base, err, base)
	}
	if out, err := exec.Command("git", "-C", root, "config", "metareview.trunk", "gone").CombinedOutput(); err != nil {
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
