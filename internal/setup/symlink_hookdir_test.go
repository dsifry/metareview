package setup

import (
	"os"
	"path/filepath"
	"testing"
)

// Migrating a pre-#173 per-checkout install takes metareview's scripts out of <checkout>/.metareview/git-hooks
// and then removes the dir once empty. os.Remove unlinks a symlink whatever it points at, so a hook dir linked
// in from elsewhere lost its link. And the scripts were taken out through the link, so another repository that
// gates its pushes from that dir silently lost its gate (Codex review). A linked hook dir is left entirely alone:
// the link and every script behind it survive, as for a shared user-level dir.
func TestMigrationKeepsASymlinkedPerCheckoutHookDir(t *testing.T) {
	isolateHooksHome(t)
	root, g := tempRepo(t)
	elsewhere := filepath.Join(t.TempDir(), "hooks")
	writeGateDir(t, elsewhere)
	old := filepath.Join(root, ".metareview", "git-hooks")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, old); err != nil {
		t.Fatal(err)
	}
	if _, err := g(root, "config", "--local", "core.hooksPath", old); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanHookInstall(root, g)
	if err != nil || len(plan.Conflicts) != 0 {
		t.Fatalf("the linked per-checkout location is metareview's, not a conflict: %+v %v", plan, err)
	}
	if err := ApplyHookInstall(root, plan, false, g); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(old); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the symlinked hook dir must survive the migration: %v", err)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "pre-push")); err != nil {
		t.Fatalf("the scripts behind the link may be another repository's gate and must survive: %v", err)
	}
}

// A .metareview linked in from elsewhere (the reported project links it into a records repository): the
// git-hooks dir beneath it, and its scripts, belong to that repository, and are left there.
func TestMigrationKeepsAHookDirUnderASymlinkedMetareview(t *testing.T) {
	isolateHooksHome(t)
	root, g := tempRepo(t)
	records := t.TempDir()
	writeGateDir(t, filepath.Join(records, "git-hooks"))
	if err := os.Symlink(records, filepath.Join(root, ".metareview")); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, ".metareview", "git-hooks")
	if _, err := g(root, "config", "--local", "core.hooksPath", old); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanHookInstall(root, g)
	if err != nil || len(plan.Conflicts) != 0 {
		t.Fatalf("the per-checkout location is metareview's, not a conflict: %+v %v", plan, err)
	}
	if err := ApplyHookInstall(root, plan, false, g); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(filepath.Join(root, ".metareview")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the symlinked .metareview must survive the migration: %v", err)
	}
	if _, err := os.Stat(filepath.Join(records, "git-hooks", "pre-push")); err != nil {
		t.Fatalf("the scripts reached through the link must survive: %v", err)
	}
}
