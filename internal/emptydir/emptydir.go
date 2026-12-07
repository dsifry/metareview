// Package emptydir takes back the empty output directories a failed gate run leaves behind, without removing a
// symlink, a file, or anything reached through a symlink.
//
// The review gates (task-done, pr-ready, epic-ready, post-merge learning) create docs/metareview/... on
// demand and, when a run fails, remove the ones left empty. They did it with os.Remove, which unlinks a
// symlink whatever it points at, even a non-empty directory: a project that keeps its review records in
// another repository by linking docs/metareview (or docs) there lost the link on every failed or refused run,
// while the records it pointed at survived.
//
// The check and the removal are two calls, so the guarantee holds for a tree nobody swaps a link into in
// between; this is best-effort cleanup of the caller's own output, not a defence against a concurrent attacker.
package emptydir

import (
	"os"
	"path/filepath"
	"strings"
)

// Prune removes each root-relative rel, in the order given, when it is an empty directory that root reaches
// through real directories only. Pass children before their parents. It is best effort, like the cleanup it
// serves (it runs on a path that is already failing): a rel that is not such a directory is left alone, and
// os.Remove itself refuses a directory that is not empty.
func Prune(root string, rels ...string) {
	for _, rel := range rels {
		if RealDir(root, rel) {
			_ = os.Remove(filepath.Join(root, rel))
		}
	}
}

// RealDir reports whether rel is local to root and every component of it under root is a real directory:
// not a symlink, a file, or absent. os.Lstat does not follow the last component, and checking each component
// in turn means no link on the way is followed either — a directory reached through a link belongs to
// whatever the link points at. root itself is the caller's and may be a link (macOS's /tmp is one).
func RealDir(root, rel string) bool {
	rel = filepath.Clean(rel)
	if !filepath.IsLocal(rel) || rel == "." { // IsLocal refuses "", absolute paths and "..", but not root itself
		return false
	}
	path := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}
