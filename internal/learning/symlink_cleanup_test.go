package learning

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A project that keeps its review records in another repository links docs/metareview there. A post-merge
// learning run that fails cleans up its empty output directories; os.Remove unlinked the symlink whatever it
// pointed at, so the link vanished. The failed run must leave it in place.
func TestFailedLearningRunKeepsASymlinkedReviewDirectory(t *testing.T) {
	root := newLearningRepo(t)
	records := t.TempDir()
	link := filepath.Join(root, "docs", "metareview")
	mustDir(t, filepath.Dir(link))
	if err := os.Symlink(records, link); err != nil {
		t.Fatal(err)
	}
	// A ledger yielding a calibration candidate, and a directory where calibration.jsonl must be written, so
	// the run fails late, after its learning log was written through the link.
	ledger := `{"schemaVersion":1,"id":"mrvf-fp","status":"false-positive","title":"was a false positive","finding":"not real"}` + "\n"
	if err := os.WriteFile(filepath.Join(root, ".metareview", "findings.jsonl"), []byte(ledger), 0o644); err != nil {
		t.Fatal(err)
	}
	mustDir(t, filepath.Join(root, ".metareview", "calibration.jsonl"))
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	if _, err := RunPostMerge(root, ReviewOptions{PostMergePR: "9", Base: "HEAD", HomeDir: t.TempDir(), Now: now}); err == nil {
		t.Fatal("a write failure must surface an error")
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the failed run must leave the docs/metareview symlink in place: %v", err)
	}
}

// The knowledge directories are cleaned the same way: a linked .metareview/knowledge or .beads/knowledge
// survives, and so does a linked docs.
func TestRemoveEmptyLearningDirsKeepsSymlinks(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"docs", filepath.Join(".metareview", "knowledge"), filepath.Join(".beads", "knowledge")} {
		link := filepath.Join(root, rel)
		mustDir(t, filepath.Dir(link))
		if err := os.Symlink(t.TempDir(), link); err != nil {
			t.Fatal(err)
		}
	}
	removeEmptyLearningDirs(root)
	for _, rel := range []string{"docs", filepath.Join(".metareview", "knowledge"), filepath.Join(".beads", "knowledge")} {
		info, err := os.Lstat(filepath.Join(root, rel))
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s: a symlinked output directory must survive the cleanup: %v", rel, err)
		}
	}
}
