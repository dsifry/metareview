package emptydir

import (
	"os"
	"path/filepath"
	"testing"
)

// reviewDirs is the cleanup list the review gates pass: leaf first, so a parent is tried after its children.
var reviewDirs = []string{
	filepath.Join("docs", "metareview", "context"),
	filepath.Join("docs", "metareview", "reviews"),
	filepath.Join("docs", "metareview"),
	"docs",
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	mkdir(t, filepath.Dir(link))
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func isLink(t *testing.T, path string) bool {
	t.Helper()
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Today's behaviour for real directories is kept: the empty ones a failed run created are removed, leaf first,
// up to and including docs.
func TestPruneRemovesEmptyRealDirectories(t *testing.T) {
	root := t.TempDir()
	mkdir(t, filepath.Join(root, "docs", "metareview", "context"))
	mkdir(t, filepath.Join(root, "docs", "metareview", "reviews"))
	Prune(root, reviewDirs...)
	if exists(filepath.Join(root, "docs")) {
		t.Fatal("empty real review directories must be removed, docs included")
	}
}

// A directory that holds anything stays, and so does every parent of it.
func TestPruneKeepsNonEmptyDirectories(t *testing.T) {
	root := t.TempDir()
	mkdir(t, filepath.Join(root, "docs", "metareview", "context"))
	keep := filepath.Join(root, "docs", "metareview", "reviews", "kept.md")
	mkdir(t, filepath.Dir(keep))
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	Prune(root, reviewDirs...)
	if exists(filepath.Join(root, "docs", "metareview", "context")) {
		t.Fatal("the empty context directory must still be removed")
	}
	if !exists(keep) {
		t.Fatal("a non-empty directory and its contents must survive")
	}
}

// The reported bug: docs/metareview is a link to a directory in another repository. The link survives, and
// nothing reached through it is removed — an empty reviews directory there is the other repository's.
func TestPruneKeepsASymlinkedReviewDirectory(t *testing.T) {
	root := t.TempDir()
	elsewhere := t.TempDir()
	mkdir(t, filepath.Join(elsewhere, "reviews"))
	mkdir(t, filepath.Join(elsewhere, "context"))
	link := filepath.Join(root, "docs", "metareview")
	symlink(t, elsewhere, link)
	Prune(root, reviewDirs...)
	if !isLink(t, link) {
		t.Fatal("a symlinked docs/metareview must survive the cleanup")
	}
	if !exists(filepath.Join(elsewhere, "reviews")) || !exists(filepath.Join(elsewhere, "context")) {
		t.Fatal("directories reached through the link must be left alone")
	}
	if !exists(filepath.Join(root, "docs")) {
		t.Fatal("docs holds the link, so it is not empty and must stay")
	}
}

// The same holds for an empty link target: os.Remove would unlink the link whatever it points at.
func TestPruneKeepsASymlinkToAnEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "docs", "metareview")
	symlink(t, t.TempDir(), link)
	Prune(root, reviewDirs...)
	if !isLink(t, link) {
		t.Fatal("a symlink to an empty directory must survive")
	}
}

// A symlinked docs: the link survives and nothing beneath it is touched.
func TestPruneKeepsASymlinkedDocs(t *testing.T) {
	root := t.TempDir()
	elsewhere := t.TempDir()
	mkdir(t, filepath.Join(elsewhere, "metareview", "reviews"))
	link := filepath.Join(root, "docs")
	symlink(t, elsewhere, link)
	Prune(root, reviewDirs...)
	if !isLink(t, link) {
		t.Fatal("a symlinked docs must survive the cleanup")
	}
	if !exists(filepath.Join(elsewhere, "metareview", "reviews")) {
		t.Fatal("directories under a symlinked docs must be left alone")
	}
}

// A symlinked docs/metareview/reviews leaf: the link survives, and the real parents holding it stay.
func TestPruneKeepsASymlinkedLeaf(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "docs", "metareview", "reviews")
	symlink(t, t.TempDir(), link)
	mkdir(t, filepath.Join(root, "docs", "metareview", "context"))
	Prune(root, reviewDirs...)
	if !isLink(t, link) {
		t.Fatal("a symlinked reviews directory must survive the cleanup")
	}
	if exists(filepath.Join(root, "docs", "metareview", "context")) {
		t.Fatal("the empty real context directory beside it must still be removed")
	}
}

// A dangling link is a link too: it stays.
func TestPruneKeepsADanglingSymlink(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "docs", "metareview")
	symlink(t, filepath.Join(t.TempDir(), "gone"), link)
	Prune(root, reviewDirs...)
	if !isLink(t, link) {
		t.Fatal("a dangling docs/metareview link must survive the cleanup")
	}
}

// A regular file where a directory is expected, and a path that does not exist, are left alone.
func TestPruneLeavesFilesAndMissingPathsAlone(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "docs", "metareview")
	mkdir(t, filepath.Dir(file))
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	Prune(root, reviewDirs...)
	if !exists(file) {
		t.Fatal("a regular file must never be removed")
	}
	Prune(t.TempDir(), reviewDirs...) // nothing there: no panic, nothing to do
}

// A rel that is not local to root — empty, the root itself, absolute, or climbing out — is never removed.
func TestPruneRefusesNonLocalPaths(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "repo")
	sibling := filepath.Join(parent, "sibling")
	mkdir(t, root)
	mkdir(t, sibling)
	Prune(root, "", ".", sibling, filepath.Join("..", "sibling"))
	if !exists(root) || !exists(sibling) {
		t.Fatal("only paths inside root may be removed")
	}
}

// root itself may be reached through a link (macOS's /tmp is one); only the components under it are judged.
func TestPruneAcceptsALinkedRoot(t *testing.T) {
	real := t.TempDir()
	mkdir(t, filepath.Join(real, "docs", "metareview", "reviews"))
	linked := filepath.Join(t.TempDir(), "root")
	symlink(t, real, linked)
	Prune(linked, reviewDirs...)
	if exists(filepath.Join(real, "docs")) {
		t.Fatal("empty real directories under a linked root must still be removed")
	}
	if !isLink(t, linked) {
		t.Fatal("the root link itself is never touched")
	}
}
