package taskdone

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The reported bug, end to end: a project keeps its review records in another repository by linking
// docs/metareview there. A task-done run refused with "same target already escalated" cleaned up its empty
// review directories with os.Remove, which unlinks a symlink whatever it points at — so the link vanished
// (and docs with it), while the records it pointed at survived. The refusal must leave the link in place.
func TestEscalationRefusalKeepsASymlinkedReviewDirectory(t *testing.T) {
	root := smallTaskRepo(t)
	// Beads makes the gate effect "gate", so the run's blocker escalates at its single allowed attempt.
	if err := os.MkdirAll(filepath.Join(root, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".beads", "issues.jsonl"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("METAREVIEW_ALLOW_MECHANICAL_PASS", "")
	records := t.TempDir()
	link := filepath.Join(root, "docs", "metareview")
	if err := os.Symlink(records, link); err != nil {
		t.Fatal(err)
	}

	at := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	first, err := Create(root, smallTarget, Options{Base: "main", Now: at, MaxAttempts: 1})
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}
	if first.Verdict != "ESCALATED" {
		t.Fatalf("the fixture needs an escalated first run, got %s", first.Verdict)
	}

	_, err = Create(root, smallTarget, Options{Base: "main", Now: at.Add(time.Hour)})
	if err == nil || !strings.Contains(err.Error(), "same target already escalated") {
		t.Fatalf("the second run must be refused as already escalated, got %v", err)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the refused run must leave the docs/metareview symlink in place: %v", err)
	}
	if _, err := os.Stat(filepath.Join(records, filepath.FromSlash(strings.TrimPrefix(first.ReviewRel, "docs/metareview/")))); err != nil {
		t.Fatalf("the escalated run's review log must survive in the linked directory: %v", err)
	}
}

// The cleanup on its own, for a real empty tree: today's behaviour is kept.
func TestRemoveEmptyDirsKeepsRemovingRealEmptyDirectories(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"docs/metareview/context", "docs/metareview/reviews"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	removeEmptyDirs(root)
	if _, err := os.Lstat(filepath.Join(root, "docs")); !os.IsNotExist(err) {
		t.Fatalf("empty real review directories must be removed: %v", err)
	}
}
