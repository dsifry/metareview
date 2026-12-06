package setup

import (
	"os"
	"path/filepath"
	"testing"
)

// Migrating a pre-#173 per-checkout install takes metareview's scripts out of <checkout>/.metareview/git-hooks
// and then removes the dir once empty. os.Remove unlinks a symlink whatever it points at, so a hook dir linked
// in from elsewhere lost its link. The link survives; only the scripts are taken out.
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
	if _, err := os.Stat(filepath.Join(elsewhere, "pre-push")); !os.IsNotExist(err) {
		t.Fatalf("metareview's own scripts are still taken out: %v", err)
	}
}

// A .metareview linked in from elsewhere (the reported project links it into a records repository): the
// emptied git-hooks dir beneath it belongs to that repository, and is left there.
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
	if _, err := os.Stat(filepath.Join(records, "git-hooks", "pre-push")); !os.IsNotExist(err) {
		t.Fatalf("metareview's own scripts are still taken out: %v", err)
	}
	if _, err := os.Stat(filepath.Join(records, "git-hooks")); err != nil {
		t.Fatalf("the emptied dir reached through the link is left alone: %v", err)
	}
}
