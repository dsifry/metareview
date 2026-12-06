package epicready

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A project that keeps its review records in another repository links docs/metareview there. An epic-ready run
// that fails after creating its review directories cleans the empty ones up; os.Remove unlinked the symlink
// whatever it pointed at, so the link vanished. The failed run must leave it in place.
func TestFailedRunKeepsASymlinkedReviewDirectory(t *testing.T) {
	root := epicRepo(t)
	records := t.TempDir()
	link := filepath.Join(root, "docs", "metareview")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(records, link); err != nil {
		t.Fatal(err)
	}
	orig := writeFile
	t.Cleanup(func() { writeFile = orig })
	sentinel := errors.New("write review boom")
	writeFile = func(path string, data []byte, perm os.FileMode) error {
		if strings.Contains(path, filepath.Join("metareview", "reviews")) {
			return sentinel
		}
		return orig(path, data, perm)
	}
	if _, err := Create(root, "epic-1", Options{Base: "main"}); !errors.Is(err, sentinel) {
		t.Fatalf("expected the injected review-write failure, got %v", err)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the failed run must leave the docs/metareview symlink in place: %v", err)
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
