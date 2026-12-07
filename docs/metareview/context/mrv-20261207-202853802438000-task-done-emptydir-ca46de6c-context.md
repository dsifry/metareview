# metareview task-done context

Run ID: `mrv-20261207-202853802438000-task-done-emptydir-ca46de6c`

## Task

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


## Git

- Base: `28fb007c85c9e05927c55ce8cb7be111a132f487`
- Requested base: `main`
- Head: `30afa0eaff3ea029a73ee4de988ae2c90b01d1a7`
- Branch: `fix/cleanup-keeps-symlinks`
- Gate effect: `gate`

## Context Profile

- Raw diff bytes: `222121`
- Filtered diff bytes: `44358`
- Risk level: `none`
- Generated files excluded: docs/metareview/context/mrv-20261206-082625149298000-task-done-emptydir-ca46de6c-context.md, docs/metareview/context/mrv-20261206-082639001920000-pr-ready-branch-10d735e5-context.md, docs/metareview/fsm/mrv-20261206-081459379942000-fsm-sdlc-loop-clean-sdlc-loop-clean-bd2d3192/audit.redacted.jsonl, docs/metareview/fsm/mrv-20261206-081459379942000-fsm-sdlc-loop-clean-sdlc-loop-clean-bd2d3192/manifest.json, docs/metareview/fsm/mrv-20261206-081459379942000-fsm-sdlc-loop-clean-sdlc-loop-clean-bd2d3192/snapshot.json, docs/metareview/fsm/mrv-20261206-081459379942000-fsm-sdlc-loop-clean-sdlc-loop-clean-bd2d3192/workflow.yaml, docs/metareview/reviews/mrv-20261206-082625149298000-task-done-emptydir-ca46de6c.md, docs/metareview/reviews/mrv-20261206-082639001920000-pr-ready-branch-10d735e5.md

## Context Shard Plan

Not sharded.

## Review Manifest

- Manifest verdict: `PASS`
- Source manifest hash: not sharded
- Runtime assessment: static-only; runtime not assessed

### Source Paths

- docs/ARCHITECTURE.md
- internal/emptydir/emptydir.go
- internal/emptydir/emptydir_test.go
- internal/epicready/review.go
- internal/epicready/symlink_cleanup_test.go
- internal/learning/review.go
- internal/learning/symlink_cleanup_test.go
- internal/prready/review.go
- internal/prready/symlink_cleanup_test.go
- internal/rollback/rollback.go
- internal/rollback/rollback_test.go
- internal/setup/hooks.go
- internal/setup/symlink_hookdir_test.go
- internal/taskdone/review.go
- internal/taskdone/symlink_cleanup_test.go

### Path Dispositions

- docs/metareview/context/mrv-20261206-082625149298000-task-done-emptydir-ca46de6c-context.md: generated (metareview generated review artifact excluded from source manifest)
- docs/metareview/context/mrv-20261206-082639001920000-pr-ready-branch-10d735e5-context.md: generated (metareview generated review artifact excluded from source manifest)
- docs/metareview/fsm/mrv-20261206-081459379942000-fsm-sdlc-loop-clean-sdlc-loop-clean-bd2d3192/audit.redacted.jsonl: generated (metareview generated review artifact excluded from source manifest)
- docs/metareview/fsm/mrv-20261206-081459379942000-fsm-sdlc-loop-clean-sdlc-loop-clean-bd2d3192/manifest.json: generated (metareview generated review artifact excluded from source manifest)
- docs/metareview/fsm/mrv-20261206-081459379942000-fsm-sdlc-loop-clean-sdlc-loop-clean-bd2d3192/snapshot.json: generated (metareview generated review artifact excluded from source manifest)
- docs/metareview/fsm/mrv-20261206-081459379942000-fsm-sdlc-loop-clean-sdlc-loop-clean-bd2d3192/workflow.yaml: generated (metareview generated review artifact excluded from source manifest)
- docs/metareview/reviews/mrv-20261206-082625149298000-task-done-emptydir-ca46de6c.md: generated (metareview generated review artifact excluded from source manifest)
- docs/metareview/reviews/mrv-20261206-082639001920000-pr-ready-branch-10d735e5.md: generated (metareview generated review artifact excluded from source manifest)

### Manifest Blockers

No manifest blockers.

## Changed Files

- docs/ARCHITECTURE.md
- internal/emptydir/emptydir.go
- internal/emptydir/emptydir_test.go
- internal/epicready/review.go
- internal/epicready/symlink_cleanup_test.go
- internal/learning/review.go
- internal/learning/symlink_cleanup_test.go
- internal/prready/review.go
- internal/prready/symlink_cleanup_test.go
- internal/rollback/rollback.go
- internal/rollback/rollback_test.go
- internal/setup/hooks.go
- internal/setup/symlink_hookdir_test.go
- internal/taskdone/review.go
- internal/taskdone/symlink_cleanup_test.go

## Diff

```diff
diff --git a/docs/ARCHITECTURE.md b/docs/ARCHITECTURE.md
index 0e495b6..1650902 100644
--- a/docs/ARCHITECTURE.md
+++ b/docs/ARCHITECTURE.md
@@ -235,7 +235,10 @@ Enforces review-before-push **in git**, not in a command-string parser (which is
   `ClassifiedMarkdown`, shared by task-done, pr-ready and epic-ready.
 - **Gate rollback** (`internal/rollback`, #152): a failed task-done / pr-ready / epic-ready / learning run puts
   back the files it touched — write-temp-then-rename with the file's own mode, never a truncating write; a
-  symlinked output keeps its link — and removes what it created, the `FINDINGS.md` render included. A concurrent
+  symlinked output keeps its link, a dangling one included (a file written through a dangling link is left: Restore
+  cannot tell it from another writer's) — and removes what it created, the `FINDINGS.md` render included. The output directories it left empty are taken back by `internal/emptydir.Prune`, which
+  removes only a real, empty directory reached from the root through real directories: a project may link
+  `docs/metareview` (or `docs`, `.metareview`) into another repository, and that link survives. A concurrent
   render removed in that window is re-derived from its writer's ledger at that writer's next render; a render
   left behind would outlive the restored ledger, and the carry-over would keep its unknown lines forever.
 - **`FINDINGS.md` merges as a union (#181).** Two branches that each regenerate it (a new blocker, a new
@@ -481,7 +484,8 @@ list below is illustrative, omitting e.g. `judge`, `gate`, `converge`, `export`)
   rejection buckets; see `internal/lensoutput`'s package doc and the conformance corpus in
   `tests/go/test-lens-conformance.sh`).
 - **Review state & logs:** `reviewlog` (parse/discover `.md` logs), `reviewstate`, `reviewmanifest`,
-  `findings`, `runchain` (lineage), `state`/`jsonl` (append/scan), `reviewprompt`, `rollback` (gate-run restore).
+  `findings`, `runchain` (lineage), `state`/`jsonl` (append/scan), `reviewprompt`, `rollback` (gate-run restore),
+  `emptydir` (symlink-safe removal of the empty output dirs a failed run leaves).
 - **Gate & install:** `setup` (mode/prereqs + hook install), `status` (branch scope, `CommitGate`/`PushGate`,
   `BuildForBranch`, coverage/unreviewed), `session` (binds a host session to the worktree its work is in, so
   the Stop hook `hooks/pre-finish.sh` evaluates that worktree rather than the checkout the host launched in —
@@ -543,6 +547,9 @@ list below is illustrative, omitting e.g. `judge`, `gate`, `converge`, `export`)
 - Differential proof binds against `base..head`, not the fix diff — bind against `FixEntryHead..head`.
 - task-done scans untracked files: a finding's own TODO text can self-reference; clear via `--previous-run`
   to the opening run, and an untracked file over 4,000 bytes raises `UNTRACKED_TRUNCATED`.
+- `os.Remove` on a symlink unlinks the link, even one to a non-empty directory, and `os.Stat` calls a dangling
+  link absent. A failed gate run's cleanup deleted a linked `docs/metareview` this way. Remove a directory in
+  the user's tree only through `emptydir.Prune`, and snapshot with `os.Lstat`/`os.Readlink`, not `os.Stat` alone.
 - The module-root package is embed-only (no statements) so it stays out of the coverage profile — keep it
   that way and leave it in `tests/coverage-exclude.txt`; its embed integrity is guarded by
   `githookassets_test.go` instead of by coverage.
diff --git a/internal/emptydir/emptydir.go b/internal/emptydir/emptydir.go
new file mode 100644
index 0000000..a729584
--- /dev/null
+++ b/internal/emptydir/emptydir.go
@@ -0,0 +1,50 @@
+// Package emptydir takes back the empty output directories a failed gate run leaves behind, without removing a
+// symlink, a file, or anything reached through a symlink.
+//
+// The review gates (task-done, pr-ready, epic-ready, post-merge learning) create docs/metareview/... on
+// demand and, when a run fails, remove the ones left empty. They did it with os.Remove, which unlinks a
+// symlink whatever it points at, even a non-empty directory: a project that keeps its review records in
+// another repository by linking docs/metareview (or docs) there lost the link on every failed or refused run,
+// while the records it pointed at survived.
+//
+// The check and the removal are two calls, so the guarantee holds for a tree nobody swaps a link into in
+// between; this is best-effort cleanup of the caller's own output, not a defence against a concurrent attacker.
+package emptydir
+
+import (
+	"os"
+	"path/filepath"
+	"strings"
+)
+
+// Prune removes each root-relative rel, in the order given, when it is an empty directory that root reaches
+// through real directories only. Pass children before their parents. It is best effort, like the cleanup it
+// serves (it runs on a path that is already failing): a rel that is not such a directory is left alone, and
+// os.Remove itself refuses a directory that is not empty.
+func Prune(root string, rels ...string) {
+	for _, rel := range rels {
+		if RealDir(root, rel) {
+			_ = os.Remove(filepath.Join(root, rel))
+		}
+	}
+}
+
+// RealDir reports whether rel is local to root and every component of it under root is a real directory:
+// not a symlink, a file, or absent. os.Lstat does not follow the last component, and checking each component
+// in turn means no link on the way is followed either — a directory reached through a link belongs to
+// whatever the link points at. root itself is the caller's and may be a link (macOS's /tmp is one).
+func RealDir(root, rel string) bool {
+	rel = filepath.Clean(rel)
+	if !filepath.IsLocal(rel) || rel == "." { // IsLocal refuses "", absolute paths and "..", but not root itself
+		return false
+	}
+	path := root
+	for _, part := range strings.Split(rel, string(filepath.Separator)) {
+		path = filepath.Join(path, part)
+		info, err := os.Lstat(path)
+		if err != nil || !info.IsDir() {
+			return false
+		}
+	}
+	return true
+}
diff --git a/internal/emptydir/emptydir_test.go b/internal/emptydir/emptydir_test.go
new file mode 100644
index 0000000..9e8f229
--- /dev/null
+++ b/internal/emptydir/emptydir_test.go
@@ -0,0 +1,188 @@
+package emptydir
+
+import (
+	"os"
+	"path/filepath"
+	"testing"
+)
+
+// reviewDirs is the cleanup list the review gates pass: leaf first, so a parent is tried after its children.
+var reviewDirs = []string{
+	filepath.Join("docs", "metareview", "context"),
+	filepath.Join("docs", "metareview", "reviews"),
+	filepath.Join("docs", "metareview"),
+	"docs",
+}
+
+func mkdir(t *testing.T, path string) {
+	t.Helper()
+	if err := os.MkdirAll(path, 0o755); err != nil {
+		t.Fatal(err)
+	}
+}
+
+func symlink(t *testing.T, target, link string) {
+	t.Helper()
+	mkdir(t, filepath.Dir(link))
+	if err := os.Symlink(target, link); err != nil {
+		t.Fatal(err)
+	}
+}
+
+func isLink(t *testing.T, path string) bool {
+	t.Helper()
+	info, err := os.Lstat(path)
+	return err == nil && info.Mode()&os.ModeSymlink != 0
+}
+
+func exists(path string) bool {
+	_, err := os.Lstat(path)
+	return err == nil
+}
+
+// Today's behaviour for real directories is kept: the empty ones a failed run created are removed, leaf first,
+// up to and including docs.
+func TestPruneRemovesEmptyRealDirectories(t *testing.T) {
+	root := t.TempDir()
+	mkdir(t, filepath.Join(root, "docs", "metareview", "context"))
+	mkdir(t, filepath.Join(root, "docs", "metareview", "reviews"))
+	Prune(root, reviewDirs...)
+	if exists(filepath.Join(root, "docs")) {
+		t.Fatal("empty real review directories must be removed, docs included")
+	}
+}
+
+// A directory that holds anything stays, and so does every parent of it.
+func TestPruneKeepsNonEmptyDirectories(t *testing.T) {
+	root := t.TempDir()
+	mkdir(t, filepath.Join(root, "docs", "metareview", "context"))
+	keep := filepath.Join(root, "docs", "metareview", "reviews", "kept.md")
+	mkdir(t, filepath.Dir(keep))
+	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
+		t.Fatal(err)
+	}
+	Prune(root, reviewDirs...)
+	if exists(filepath.Join(root, "docs", "metareview", "context")) {
+		t.Fatal("the empty context directory must still be removed")
+	}
+	if !exists(keep) {
+		t.Fatal("a non-empty directory and its contents must survive")
+	}
+}
+
+// The reported bug: docs/metareview is a link to a directory in another repository. The link survives, and
+// nothing reached through it is removed — an empty reviews directory there is the other repository's.
+func TestPruneKeepsASymlinkedReviewDirectory(t *testing.T) {
+	root := t.TempDir()
+	elsewhere := t.TempDir()
+	mkdir(t, filepath.Join(elsewhere, "reviews"))
+	mkdir(t, filepath.Join(elsewhere, "context"))
+	link := filepath.Join(root, "docs", "metareview")
+	symlink(t, elsewhere, link)
+	Prune(root, reviewDirs...)
+	if !isLink(t, link) {
+		t.Fatal("a symlinked docs/metareview must survive the cleanup")
+	}
+	if !exists(filepath.Join(elsewhere, "reviews")) || !exists(filepath.Join(elsewhere, "context")) {
+		t.Fatal("directories reached through the link must be left alone")
+	}
+	if !exists(filepath.Join(root, "docs")) {
+		t.Fatal("docs holds the link, so it is not empty and must stay")
+	}
+}
+
+// The same holds for an empty link target: os.Remove would unlink the link whatever it points at.
+func TestPruneKeepsASymlinkToAnEmptyDirectory(t *testing.T) {
+	root := t.TempDir()
+	link := filepath.Join(root, "docs", "metareview")
+	symlink(t, t.TempDir(), link)
+	Prune(root, reviewDirs...)
+	if !isLink(t, link) {
+		t.Fatal("a symlink to an empty directory must survive")
+	}
+}
+
+// A symlinked docs: the link survives and nothing beneath it is touched.
+func TestPruneKeepsASymlinkedDocs(t *testing.T) {
+	root := t.TempDir()
+	elsewhere := t.TempDir()
+	mkdir(t, filepath.Join(elsewhere, "metareview", "reviews"))
+	link := filepath.Join(root, "docs")
+	symlink(t, elsewhere, link)
+	Prune(root, reviewDirs...)
+	if !isLink(t, link) {
+		t.Fatal("a symlinked docs must survive the cleanup")
+	}
+	if !exists(filepath.Join(elsewhere, "metareview", "reviews")) {
+		t.Fatal("directories under a symlinked docs must be left alone")
+	}
+}
+
+// A symlinked docs/metareview/reviews leaf: the link survives, and the real parents holding it stay.
+func TestPruneKeepsASymlinkedLeaf(t *testing.T) {
+	root := t.TempDir()
+	link := filepath.Join(root, "docs", "metareview", "reviews")
+	symlink(t, t.TempDir(), link)
+	mkdir(t, filepath.Join(root, "docs", "metareview", "context"))
+	Prune(root, reviewDirs...)
+	if !isLink(t, link) {
+		t.Fatal("a symlinked reviews directory must survive the cleanup")
+	}
+	if exists(filepath.Join(root, "docs", "metareview", "context")) {
+		t.Fatal("the empty real context directory beside it must still be removed")
+	}
+}
+
+// A dangling link is a link too: it stays.
+func TestPruneKeepsADanglingSymlink(t *testing.T) {
+	root := t.TempDir()
+	link := filepath.Join(root, "docs", "metareview")
+	symlink(t, filepath.Join(t.TempDir(), "gone"), link)
+	Prune(root, reviewDirs...)
+	if !isLink(t, link) {
+		t.Fatal("a dangling docs/metareview link must survive the cleanup")
+	}
+}
+
+// A regular file where a directory is expected, and a path that does not exist, are left alone.
+func TestPruneLeavesFilesAndMissingPathsAlone(t *testing.T) {
+	root := t.TempDir()
+	file := filepath.Join(root, "docs", "metareview")
+	mkdir(t, filepath.Dir(file))
+	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
+		t.Fatal(err)
+	}
+	Prune(root, reviewDirs...)
+	if !exists(file) {
+		t.Fatal("a regular file must never be removed")
+	}
+	Prune(t.TempDir(), reviewDirs...) // nothing there: no panic, nothing to do
+}
+
+// A rel that is not local to root — empty, the root itself, absolute, or climbing out — is never removed.
+func TestPruneRefusesNonLocalPaths(t *testing.T) {
+	parent := t.TempDir()
+	root := filepath.Join(parent, "repo")
+	sibling := filepath.Join(parent, "sibling")
+	mkdir(t, root)
+	mkdir(t, sibling)
+	Prune(root, "", ".", sibling, filepath.Join("..", "sibling"))
+	if !exists(root) || !exists(sibling) {
+		t.Fatal("only paths inside root may be removed")
+	}
+}
+
+// root itself may be reached through a link (macOS's /tmp is one); only the components under it are judged.
+func TestPruneAcceptsALinkedRoot(t *testing.T) {
+	real := t.TempDir()
+	mkdir(t, filepath.Join(real, "docs", "metareview", "reviews"))
+	linked := filepath.Join(t.TempDir(), "root")
+	symlink(t, real, linked)
+	Prune(linked, reviewDirs...)
+	if exists(filepath.Join(real, "docs")) {
+		t.Fatal("empty real directories under a linked root must still be removed")
+	}
+	if !isLink(t, linked) {
+		t.Fatal("the root link itself is never touched")
+	}
+}
diff --git a/internal/epicready/review.go b/internal/epicready/review.go
index db120f5..19ae204 100644
--- a/internal/epicready/review.go
+++ b/internal/epicready/review.go
@@ -8,6 +8,7 @@ import (
 	"time"
 
 	"github.com/dsifry/metareview/internal/contextprofile"
+	"github.com/dsifry/metareview/internal/emptydir"
 	"github.com/dsifry/metareview/internal/epicsource"
 	"github.com/dsifry/metareview/internal/findings"
 	"github.com/dsifry/metareview/internal/gitcontext"
@@ -686,15 +687,15 @@ func runChainMarkdown(runID, verdict string, meta reviewMetadata) string {
 	return builder.String()
 }
 
+// removeEmptyDirs takes back the review directories a failed run left empty. A symlinked one (a project that
+// keeps its review records in another repository) is never removed, nor anything reached through it.
 func removeEmptyDirs(root string) {
-	for _, rel := range []string{
+	emptydir.Prune(root,
 		filepath.Join("docs", "metareview", "context"),
 		filepath.Join("docs", "metareview", "reviews"),
 		filepath.Join("docs", "metareview"),
-		filepath.Join("docs"),
-	} {
-		_ = os.Remove(filepath.Join(root, rel))
-	}
+		"docs",
+	)
 }
 
 func markdownList(values []string, empty string) string {
diff --git a/internal/epicready/symlink_cleanup_test.go b/internal/epicready/symlink_cleanup_test.go
new file mode 100644
index 0000000..af23e04
--- /dev/null
+++ b/internal/epicready/symlink_cleanup_test.go
@@ -0,0 +1,54 @@
+package epicready
+
+import (
+	"errors"
+	"os"
+	"path/filepath"
+	"strings"
+	"testing"
+)
+
+// A project that keeps its review records in another repository links docs/metareview there. An epic-ready run
+// that fails after creating its review directories cleans the empty ones up; os.Remove unlinked the symlink
+// whatever it pointed at, so the link vanished. The failed run must leave it in place.
+func TestFailedRunKeepsASymlinkedReviewDirectory(t *testing.T) {
+	root := epicRepo(t)
+	records := t.TempDir()
+	link := filepath.Join(root, "docs", "metareview")
+	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
+		t.Fatal(err)
+	}
+	if err := os.Symlink(records, link); err != nil {
+		t.Fatal(err)
+	}
+	orig := writeFile
+	t.Cleanup(func() { writeFile = orig })
+	sentinel := errors.New("write review boom")
+	writeFile = func(path string, data []byte, perm os.FileMode) error {
+		if strings.Contains(path, filepath.Join("metareview", "reviews")) {
+			return sentinel
+		}
+		return orig(path, data, perm)
+	}
+	if _, err := Create(root, "epic-1", Options{Base: "main"}); !errors.Is(err, sentinel) {
+		t.Fatalf("expected the injected review-write failure, got %v", err)
+	}
+	info, err := os.Lstat(link)
+	if err != nil || info.Mode()&os.ModeSymlink == 0 {
+		t.Fatalf("the failed run must leave the docs/metareview symlink in place: %v", err)
+	}
+}
+
+// The cleanup on its own, for a real empty tree: today's behaviour is kept.
+func TestRemoveEmptyDirsKeepsRemovingRealEmptyDirectories(t *testing.T) {
+	root := t.TempDir()
+	for _, rel := range []string{"docs/metareview/context", "docs/metareview/reviews"} {
+		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755); err != nil {
+			t.Fatal(err)
+		}
+	}
+	removeEmptyDirs(root)
+	if _, err := os.Lstat(filepath.Join(root, "docs")); !os.IsNotExist(err) {
+		t.Fatalf("empty real review directories must be removed: %v", err)
+	}
+}
diff --git a/internal/learning/review.go b/internal/learning/review.go
index b3ee42f..798ddc4 100644
--- a/internal/learning/review.go
+++ b/internal/learning/review.go
@@ -6,6 +6,7 @@ import (
 	"strings"
 	"time"
 
+	"github.com/dsifry/metareview/internal/emptydir"
 	"github.com/dsifry/metareview/internal/findings"
 	"github.com/dsifry/metareview/internal/learnsource"
 	"github.com/dsifry/metareview/internal/markdown"
@@ -252,14 +253,14 @@ func availability(available bool, reason string) string {
 	return "unavailable (" + firstNonEmpty(reason, "unknown") + ")"
 }
 
+// removeEmptyLearningDirs takes back the output directories a failed run left empty. A symlinked one (a project
+// that keeps its review records in another repository) is never removed, nor anything reached through it.
 func removeEmptyLearningDirs(root string) {
-	for _, rel := range []string{
+	emptydir.Prune(root,
 		filepath.Join("docs", "metareview", "learning"),
 		filepath.Join("docs", "metareview"),
-		filepath.Join("docs"),
+		"docs",
 		filepath.Join(".metareview", "knowledge"),
 		filepath.Join(".beads", "knowledge"),
-	} {
-		_ = os.Remove(filepath.Join(root, rel))
-	}
+	)
 }
diff --git a/internal/learning/symlink_cleanup_test.go b/internal/learning/symlink_cleanup_test.go
new file mode 100644
index 0000000..bf9a48b
--- /dev/null
+++ b/internal/learning/symlink_cleanup_test.go
@@ -0,0 +1,56 @@
+package learning
+
+import (
+	"os"
+	"path/filepath"
+	"testing"
+	"time"
+)
+
+// A project that keeps its review records in another repository links docs/metareview there. A post-merge
+// learning run that fails cleans up its empty output directories; os.Remove unlinked the symlink whatever it
+// pointed at, so the link vanished. The failed run must leave it in place.
+func TestFailedLearningRunKeepsASymlinkedReviewDirectory(t *testing.T) {
+	root := newLearningRepo(t)
+	records := t.TempDir()
+	link := filepath.Join(root, "docs", "metareview")
+	mustDir(t, filepath.Dir(link))
+	if err := os.Symlink(records, link); err != nil {
+		t.Fatal(err)
+	}
+	// A ledger yielding a calibration candidate, and a directory where calibration.jsonl must be written, so
+	// the run fails late, after its learning log was written through the link.
+	ledger := `{"schemaVersion":1,"id":"mrvf-fp","status":"false-positive","title":"was a false positive","finding":"not real"}` + "\n"
+	if err := os.WriteFile(filepath.Join(root, ".metareview", "findings.jsonl"), []byte(ledger), 0o644); err != nil {
+		t.Fatal(err)
+	}
+	mustDir(t, filepath.Join(root, ".metareview", "calibration.jsonl"))
+	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
+	if _, err := RunPostMerge(root, ReviewOptions{PostMergePR: "9", Base: "HEAD", HomeDir: t.TempDir(), Now: now}); err == nil {
+		t.Fatal("a write failure must surface an error")
+	}
+	info, err := os.Lstat(link)
+	if err != nil || info.Mode()&os.ModeSymlink == 0 {
+		t.Fatalf("the failed run must leave the docs/metareview symlink in place: %v", err)
+	}
+}
+
+// The knowledge directories are cleaned the same way: a linked .metareview/knowledge or .beads/knowledge
+// survives, and so does a linked docs.
+func TestRemoveEmptyLearningDirsKeepsSymlinks(t *testing.T) {
+	root := t.TempDir()
+	for _, rel := range []string{"docs", filepath.Join(".metareview", "knowledge"), filepath.Join(".beads", "knowledge")} {
+		link := filepath.Join(root, rel)
+		mustDir(t, filepath.Dir(link))
+		if err := os.Symlink(t.TempDir(), link); err != nil {
+			t.Fatal(err)
+		}
+	}
+	removeEmptyLearningDirs(root)
+	for _, rel := range []string{"docs", filepath.Join(".metareview", "knowledge"), filepath.Join(".beads", "knowledge")} {
+		info, err := os.Lstat(filepath.Join(root, rel))
+		if err != nil || info.Mode()&os.ModeSymlink == 0 {
+			t.Fatalf("%s: a symlinked output directory must survive the cleanup: %v", rel, err)
+		}
+	}
+}
diff --git a/internal/prready/review.go b/internal/prready/review.go
index a3d3d18..b838f84 100644
--- a/internal/prready/review.go
+++ b/internal/prready/review.go
@@ -16,6 +16,7 @@ import (
 	"unicode/utf8"
 
 	"github.com/dsifry/metareview/internal/contextprofile"
+	"github.com/dsifry/metareview/internal/emptydir"
 	"github.com/dsifry/metareview/internal/evidence"
 	"github.com/dsifry/metareview/internal/findings"
 	"github.com/dsifry/metareview/internal/gitcontext"
@@ -1540,15 +1541,15 @@ func runChainMarkdown(runID, verdict string, meta reviewMetadata) string {
 	return builder.String()
 }
 
+// removeEmptyDirs takes back the review directories a failed run left empty. A symlinked one (a project that
+// keeps its review records in another repository) is never removed, nor anything reached through it.
 func removeEmptyDirs(root string) {
-	for _, rel := range []string{
+	emptydir.Prune(root,
 		filepath.Join("docs", "metareview", "context"),
 		filepath.Join("docs", "metareview", "reviews"),
 		filepath.Join("docs", "metareview"),
-		filepath.Join("docs"),
-	} {
-		_ = os.Remove(filepath.Join(root, rel))
-	}
+		"docs",
+	)
 }
 
 func markdownList(values []string, empty string) string {
diff --git a/internal/prready/symlink_cleanup_test.go b/internal/prready/symlink_cleanup_test.go
new file mode 100644
index 0000000..0f52e7d
--- /dev/null
+++ b/internal/prready/symlink_cleanup_test.go
@@ -0,0 +1,54 @@
+package prready
+
+import (
+	"errors"
+	"os"
+	"path/filepath"
+	"strings"
+	"testing"
+)
+
+// A project that keeps its review records in another repository links docs/metareview there. A pr-ready run
+// that fails after creating its review directories cleans the empty ones up; os.Remove unlinked the symlink
+// whatever it pointed at, so the link vanished. The failed run must leave it in place.
+func TestFailedRunKeepsASymlinkedReviewDirectory(t *testing.T) {
+	root := smallPRReadyRepo(t)
+	records := t.TempDir()
+	link := filepath.Join(root, "docs", "metareview")
+	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
+		t.Fatal(err)
+	}
+	if err := os.Symlink(records, link); err != nil {
+		t.Fatal(err)
+	}
+	orig := writeFile
+	t.Cleanup(func() { writeFile = orig })
+	sentinel := errors.New("write review boom")
+	writeFile = func(path string, data []byte, perm os.FileMode) error {
+		if strings.Contains(path, filepath.Join("metareview", "reviews")) {
+			return sentinel
+		}
+		return orig(path, data, perm)
+	}
+	if _, err := Create(root, Options{Base: "main"}); !errors.Is(err, sentinel) {
+		t.Fatalf("expected the injected review-write failure, got %v", err)
+	}
+	info, err := os.Lstat(link)
+	if err != nil || info.Mode()&os.ModeSymlink == 0 {
+		t.Fatalf("the failed run must leave the docs/metareview symlink in place: %v", err)
+	}
+}
+
+// The cleanup on its own, for a real empty tree: today's behaviour is kept.
+func TestRemoveEmptyDirsKeepsRemovingRealEmptyDirectories(t *testing.T) {
+	root := t.TempDir()
+	for _, rel := range []string{"docs/metareview/context", "docs/metareview/reviews"} {
+		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755); err != nil {
+			t.Fatal(err)
+		}
+	}
+	removeEmptyDirs(root)
+	if _, err := os.Lstat(filepath.Join(root, "docs")); !os.IsNotExist(err) {
+		t.Fatalf("empty real review directories must be removed: %v", err)
+	}
+}
diff --git a/internal/rollback/rollback.go b/internal/rollback/rollback.go
index d5980a9..6eb5023 100644
--- a/internal/rollback/rollback.go
+++ b/internal/rollback/rollback.go
@@ -13,13 +13,14 @@ import (
 // snapshot is one path's state before the run wrote it. For a symlinked path, link is the link's own text
 // and target the file it resolves to: the restore puts the target's content back and the link itself.
 type snapshot struct {
-	existed bool
-	unknown bool // Take could not read the path: Restore leaves it alone
-	isDir   bool
-	content []byte
-	mode    os.FileMode
-	target  string
-	link    string
+	existed  bool
+	unknown  bool // Take could not read the path: Restore leaves it alone
+	dangling bool // a symlink to nothing: os.Stat calls it absent, but removing it would lose the link
+	isDir    bool
+	content  []byte
+	mode     os.FileMode
+	target   string
+	link     string
 }
 
 // Set is the pre-run state of a gate run's output paths.
@@ -41,6 +42,9 @@ func Take(paths ...string) *Set {
 func take(path string) snapshot {
 	info, err := os.Stat(path)
 	if errors.Is(err, fs.ErrNotExist) {
+		if link, err := os.Readlink(path); err == nil {
+			return snapshot{dangling: true, link: link}
+		}
 		return snapshot{}
 	}
 	if err != nil {
@@ -76,7 +80,8 @@ func GateOutputs(contextPack, reviewLog, runs, ledger, findingsIndex string) *Se
 // never half of either. A symlinked path the run wrote through gets its target's content back; one the run
 // replaced with a regular file (the gates' write-temp-then-rename writers do) gets the link back. Where the
 // directory refuses the temp file (read-only, full), the old in-place write is the fallback, so a restore the
-// truncating writer could make still happens. A path the run created is removed; one whose state Take could not read is left alone. Restore is best
+// truncating writer could make still happens. A path the run created is removed; a dangling symlink is not one,
+// and it and whatever is behind it are left alone; one whose state Take could not read is left alone. Restore is best
 // effort: it runs on a path that is already failing, and each path is restored independently.
 func (s *Set) Restore() {
 	for path, snap := range s.files {
@@ -88,6 +93,12 @@ func (s *Set) Restore() {
 			// The run replaced the link with a file of its own: put the link back, and leave its target —
 			// which the run never wrote, and another writer may have — alone.
 			_ = relink(path, snap.link)
+		case snap.dangling:
+			// Still the link, which pointed at nothing: it is kept. Removing the path, as for one the run
+			// created, would unlink the link itself. Whatever now sits behind it is left alone too: Restore
+			// cannot tell a file the run wrote through the link from one another writer (a concurrent gate run,
+			// a user tool) created there meanwhile, nor follow a chain someone retargeted since — and that
+			// destination often lies outside the repository. A stray output there is the lesser harm.
 		case snap.existed:
 			_ = os.MkdirAll(filepath.Dir(snap.target), 0o755)
 			if replace(snap.target, snap.content, snap.mode) != nil {
@@ -111,6 +122,7 @@ var (
 	writeInPlace = os.WriteFile
 	evalSymlinks = filepath.EvalSymlinks
 	symlink      = os.Symlink
+	mkdirTemp    = os.MkdirTemp
 )
 
 // stillLinked reports whether path is still the symlink to link.
@@ -119,18 +131,20 @@ func stillLinked(path, link string) bool {
 	return err == nil && current == link
 }
 
-// relink makes path the symlink to link again: a temp link beside it, renamed over it.
+// relink makes path the symlink to link again: a temp link beside it, renamed over it. The temp link is made in
+// a staging directory created exclusively for this call, so it never removes a file of the same name, and two
+// restores never share one; the staging directory is removed on every path.
 func relink(path, link string) error {
-	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".link-tmp")
-	_ = os.Remove(tmp)
-	if err := symlink(link, tmp); err != nil {
+	stage, err := mkdirTemp(filepath.Dir(path), "."+filepath.Base(path)+".link-")
+	if err != nil {
 		return err
 	}
-	if err := rename(tmp, path); err != nil {
-		_ = os.Remove(tmp)
+	defer func() { _ = os.RemoveAll(stage) }()
+	tmp := filepath.Join(stage, "link")
+	if err := symlink(link, tmp); err != nil {
 		return err
 	}
-	return nil
+	return rename(tmp, path)
 }
 
 // replace writes content to a uniquely named temp file beside path (one filesystem, so the rename is
diff --git a/internal/rollback/rollback_test.go b/internal/rollback/rollback_test.go
index 185bb64..7b8df7c 100644
--- a/internal/rollback/rollback_test.go
+++ b/internal/rollback/rollback_test.go
@@ -240,11 +240,16 @@ func TestRestorePutsASymlinkedPathBack(t *testing.T) {
 // Relinking fails safe: a failed symlink or rename leaves no temp link behind.
 func TestRelinkFailures(t *testing.T) {
 	boom := errors.New("boom")
-	savedSymlink, savedRename := symlink, rename
-	t.Cleanup(func() { symlink, rename = savedSymlink, savedRename })
+	savedSymlink, savedRename, savedMkdirTemp := symlink, rename, mkdirTemp
+	t.Cleanup(func() { symlink, rename, mkdirTemp = savedSymlink, savedRename, savedMkdirTemp })
 	dir := t.TempDir()
 	path := filepath.Join(dir, "FINDINGS.md")
 	write(t, path, "regular", 0o644)
+	mkdirTemp = func(string, string) (string, error) { return "", boom }
+	if err := relink(path, "target"); !errors.Is(err, boom) {
+		t.Fatalf("staging: %v", err)
+	}
+	mkdirTemp = savedMkdirTemp
 	symlink = func(string, string) error { return boom }
 	if err := relink(path, "target"); !errors.Is(err, boom) {
 		t.Fatalf("symlink: %v", err)
@@ -253,8 +258,8 @@ func TestRelinkFailures(t *testing.T) {
 	if err := relink(path, "target"); !errors.Is(err, boom) {
 		t.Fatalf("rename: %v", err)
 	}
-	if _, err := os.Lstat(filepath.Join(dir, ".FINDINGS.md.link-tmp")); !os.IsNotExist(err) {
-		t.Fatalf("temp link left behind: %v", err)
+	if left, _ := filepath.Glob(filepath.Join(dir, ".FINDINGS.md.link-*")); len(left) != 0 {
+		t.Fatalf("staging left behind: %v", left)
 	}
 	if got := read(t, path); got != "regular" {
 		t.Fatalf("a failed relink must leave the path alone: %q", got)
@@ -316,3 +321,152 @@ func TestGateOutputs(t *testing.T) {
 		}
 	}
 }
+
+// A dangling symlink at an output path (say runs.jsonl linked into a records repository whose file is not
+// there yet) stats as absent, but it is not absent: Restore used to remove it as a path the run created, and
+// the link was lost. The link is put back as Take found it, whatever the run did; a file written through it is
+// left where it is, since Restore cannot tell the run's file from one another writer created there meanwhile.
+func TestRestoreKeepsADanglingSymlink(t *testing.T) {
+	cases := map[string]struct {
+		run        func(t *testing.T, link, target string)
+		wantTarget bool
+	}{
+		"untouched":       {func(t *testing.T, link, target string) {}, false},
+		"written through": {func(t *testing.T, link, target string) { write(t, target, "run output", 0o644) }, true},
+		"replaced": {func(t *testing.T, link, target string) {
+			tmp := link + ".new"
+			write(t, tmp, "run output", 0o644)
+			if err := os.Rename(tmp, link); err != nil {
+				t.Fatal(err)
+			}
+		}, false},
+	}
+	for name, c := range cases {
+		t.Run(name, func(t *testing.T) {
+			dir := t.TempDir()
+			target := filepath.Join(dir, "elsewhere", "runs.jsonl")
+			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
+				t.Fatal(err)
+			}
+			link := filepath.Join(dir, "runs.jsonl")
+			if err := os.Symlink(target, link); err != nil {
+				t.Fatal(err)
+			}
+			set := Take(link)
+			c.run(t, link, target)
+			set.Restore()
+			if got, err := os.Readlink(link); err != nil || got != target {
+				t.Fatalf("the dangling link must be put back: %q %v", got, err)
+			}
+			if _, err := os.Lstat(target); (err == nil) != c.wantTarget {
+				t.Fatalf("target present = %v, want %v", err == nil, c.wantTarget)
+			}
+		})
+	}
+}
+
+// Review finding c0d9e747b742: Restore removed the regular file at a dangling link's destination without proof
+// that the failing run created it. A file another writer (a concurrent gate run, a user tool) creates through the
+// link between Take and Restore must survive this run's rollback.
+func TestRestoreKeepsAFileAnotherWriterCreatedThroughADanglingLink(t *testing.T) {
+	dir := t.TempDir()
+	target := filepath.Join(dir, "records", "runs.jsonl")
+	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
+		t.Fatal(err)
+	}
+	link := filepath.Join(dir, "runs.jsonl")
+	if err := os.Symlink(target, link); err != nil {
+		t.Fatal(err)
+	}
+	set := Take(link)
+	if err := os.WriteFile(target, []byte("another run's record\n"), 0o644); err != nil {
+		t.Fatal(err)
+	}
+	set.Restore()
+	if body, err := os.ReadFile(target); err != nil || string(body) != "another run's record\n" {
+		t.Fatalf("another writer's file must survive the rollback: %q %v", body, err)
+	}
+	if got, err := os.Readlink(link); err != nil || got != target {
+		t.Fatalf("the link must be kept: %q %v", got, err)
+	}
+}
+
+// Codex review: a dangling link's chain can change between Take and Restore. A file that predates the run, which
+// a retargeted intermediate link now reaches, must survive.
+func TestRestoreKeepsWhatARetargetedDanglingChainReaches(t *testing.T) {
+	dir := t.TempDir()
+	valuable := filepath.Join(dir, "valuable.jsonl")
+	write(t, valuable, "keep me", 0o644)
+	intermediate := filepath.Join(dir, "intermediate")
+	link := filepath.Join(dir, "runs.jsonl")
+	if err := os.Symlink(intermediate, link); err != nil {
+		t.Fatal(err)
+	}
+	set := Take(link)
+	if err := os.Symlink(valuable, intermediate); err != nil { // another process, mid-run
+		t.Fatal(err)
+	}
+	set.Restore()
+	if got := read(t, valuable); got != "keep me" {
+		t.Fatalf("a file that predates the run must survive: %q", got)
+	}
+	if got, err := os.Readlink(link); err != nil || got != intermediate {
+		t.Fatalf("the link must be kept: %q %v", got, err)
+	}
+}
+
+// A directory that appears at a dangling link's end (another writer's) stays.
+func TestRestoreKeepsADirectoryAtADanglingLinksEnd(t *testing.T) {
+	dir := t.TempDir()
+	target := filepath.Join(dir, "runs.jsonl.d")
+	link := filepath.Join(dir, "runs.jsonl")
+	if err := os.Symlink(target, link); err != nil {
+		t.Fatal(err)
+	}
+	set := Take(link)
+	if err := os.Mkdir(target, 0o755); err != nil {
+		t.Fatal(err)
+	}
+	set.Restore()
+	if info, err := os.Stat(target); err != nil || !info.IsDir() {
+		t.Fatalf("a directory at the link's end must survive: %v", err)
+	}
+}
+
+// A dangling link whose missing end has no parent directory yet: a file that appears there mid-run is left alone.
+func TestRestoreRemovesNothingWhenTheDanglingEndHadNoParent(t *testing.T) {
+	dir := t.TempDir()
+	target := filepath.Join(dir, "absent", "runs.jsonl")
+	link := filepath.Join(dir, "runs.jsonl")
+	if err := os.Symlink(target, link); err != nil {
+		t.Fatal(err)
+	}
+	set := Take(link)
+	write(t, target, "another writer", 0o644)
+	set.Restore()
+	if got := read(t, target); got != "another writer" {
+		t.Fatalf("got %q", got)
+	}
+}
+
+// Codex review: relink staged its link at a fixed name and removed whatever was there first. It stages in a
+// fresh, exclusively created directory instead, so a file at the old name survives and nothing is left behind.
+func TestRelinkLeavesOtherFilesAlone(t *testing.T) {
+	dir := t.TempDir()
+	path := filepath.Join(dir, "runs.jsonl")
+	write(t, path, "regular", 0o644)
+	sentinel := filepath.Join(dir, ".runs.jsonl.link-tmp")
+	write(t, sentinel, "not ours", 0o644)
+	if err := relink(path, "target"); err != nil {
+		t.Fatal(err)
+	}
+	if got, err := os.Readlink(path); err != nil || got != "target" {
+		t.Fatalf("the path must be the link: %q %v", got, err)
+	}
+	if got := read(t, sentinel); got != "not ours" {
+		t.Fatalf("a file at the old staging name must survive: %q", got)
+	}
+	if left, _ := filepath.Glob(filepath.Join(dir, ".runs.jsonl.link-*")); len(left) != 1 {
+		t.Fatalf("staging left behind: %v", left)
+	}
+}
diff --git a/internal/setup/hooks.go b/internal/setup/hooks.go
index 68bf617..4c1fe27 100644
--- a/internal/setup/hooks.go
+++ b/internal/setup/hooks.go
@@ -15,6 +15,7 @@ import (
 	"strings"
 
 	hookassets "github.com/dsifry/metareview"
+	"github.com/dsifry/metareview/internal/emptydir"
 	"github.com/dsifry/metareview/internal/gitpolicy"
 )
 
@@ -197,13 +198,20 @@ func releaseHookDir(dir, common string, git GitRunner) {
 	if filepath.Base(filepath.Dir(dir)) != ".metareview" || !isPreviousHookDir(dir) {
 		return
 	}
-	if owner, err := commonDir(filepath.Dir(filepath.Dir(dir)), git); err != nil || owner != common {
+	checkout, rel := filepath.Dir(filepath.Dir(dir)), filepath.Join(".metareview", "git-hooks")
+	if owner, err := commonDir(checkout, git); err != nil || owner != common {
+		return
+	}
+	// A git-hooks or .metareview linked in from elsewhere is left entirely alone, like a user-level dir: the
+	// common-dir check above vouches for this checkout, not for whatever the link points at, which may be another
+	// repository's live gate. os.Remove would also unlink the link itself, whatever it points at.
+	if !emptydir.RealDir(checkout, rel) {
 		return
 	}
 	for name := range gitHookScripts {
 		_ = os.Remove(filepath.Join(dir, name))
 	}
-	_ = os.Remove(dir) // only succeeds when empty
+	emptydir.Prune(checkout, rel) // only once empty
 }
 
 // foreignHooksIn lists the files in a metareview hook dir that are not its own scripts: hooks a user or another tool
diff --git a/internal/setup/symlink_hookdir_test.go b/internal/setup/symlink_hookdir_test.go
new file mode 100644
index 0000000..9577a73
--- /dev/null
+++ b/internal/setup/symlink_hookdir_test.go
@@ -0,0 +1,71 @@
+package setup
+
+import (
+	"os"
+	"path/filepath"
+	"testing"
+)
+
+// Migrating a pre-#173 per-checkout install takes metareview's scripts out of <checkout>/.metareview/git-hooks
+// and then removes the dir once empty. os.Remove unlinks a symlink whatever it points at, so a hook dir linked
+// in from elsewhere lost its link. And the scripts were taken out through the link, so another repository that
+// gates its pushes from that dir silently lost its gate (Codex review). A linked hook dir is left entirely alone:
+// the link and every script behind it survive, as for a shared user-level dir.
+func TestMigrationKeepsASymlinkedPerCheckoutHookDir(t *testing.T) {
+	isolateHooksHome(t)
+	root, g := tempRepo(t)
+	elsewhere := filepath.Join(t.TempDir(), "hooks")
+	writeGateDir(t, elsewhere)
+	old := filepath.Join(root, ".metareview", "git-hooks")
+	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
+		t.Fatal(err)
+	}
+	if err := os.Symlink(elsewhere, old); err != nil {
+		t.Fatal(err)
+	}
+	if _, err := g(root, "config", "--local", "core.hooksPath", old); err != nil {
+		t.Fatal(err)
+	}
+	plan, err := PlanHookInstall(root, g)
+	if err != nil || len(plan.Conflicts) != 0 {
+		t.Fatalf("the linked per-checkout location is metareview's, not a conflict: %+v %v", plan, err)
+	}
+	if err := ApplyHookInstall(root, plan, false, g); err != nil {
+		t.Fatal(err)
+	}
+	if info, err := os.Lstat(old); err != nil || info.Mode()&os.ModeSymlink == 0 {
+		t.Fatalf("the symlinked hook dir must survive the migration: %v", err)
+	}
+	if _, err := os.Stat(filepath.Join(elsewhere, "pre-push")); err != nil {
+		t.Fatalf("the scripts behind the link may be another repository's gate and must survive: %v", err)
+	}
+}
+
+// A .metareview linked in from elsewhere (the reported project links it into a records repository): the
+// git-hooks dir beneath it, and its scripts, belong to that repository, and are left there.
+func TestMigrationKeepsAHookDirUnderASymlinkedMetareview(t *testing.T) {
+	isolateHooksHome(t)
+	root, g := tempRepo(t)
+	records := t.TempDir()
+	writeGateDir(t, filepath.Join(records, "git-hooks"))
+	if err := os.Symlink(records, filepath.Join(root, ".metareview")); err != nil {
+		t.Fatal(err)
+	}
+	old := filepath.Join(root, ".metareview", "git-hooks")
+	if _, err := g(root, "config", "--local", "core.hooksPath", old); err != nil {
+		t.Fatal(err)
+	}
+	plan, err := PlanHookInstall(root, g)
+	if err != nil || len(plan.Conflicts) != 0 {
+		t.Fatalf("the per-checkout location is metareview's, not a conflict: %+v %v", plan, err)
+	}
+	if err := ApplyHookInstall(root, plan, false, g); err != nil {
+		t.Fatal(err)
+	}
+	if info, err := os.Lstat(filepath.Join(root, ".metareview")); err != nil || info.Mode()&os.ModeSymlink == 0 {
+		t.Fatalf("the symlinked .metareview must survive the migration: %v", err)
+	}
+	if _, err := os.Stat(filepath.Join(records, "git-hooks", "pre-push")); err != nil {
+		t.Fatalf("the scripts reached through the link must survive: %v", err)
+	}
+}
diff --git a/internal/taskdone/review.go b/internal/taskdone/review.go
index cac3b95..6bec0b2 100644
--- a/internal/taskdone/review.go
+++ b/internal/taskdone/review.go
@@ -9,6 +9,7 @@ import (
 	"time"
 
 	"github.com/dsifry/metareview/internal/contextprofile"
+	"github.com/dsifry/metareview/internal/emptydir"
 	"github.com/dsifry/metareview/internal/findings"
 	"github.com/dsifry/metareview/internal/gitcontext"
 	"github.com/dsifry/metareview/internal/knowledge"
@@ -627,15 +628,15 @@ func runChainMarkdown(runID, verdict string, meta reviewMetadata) string {
 	return builder.String()
 }
 
+// removeEmptyDirs takes back the review directories a failed run left empty. A symlinked one (a project that
+// keeps its review records in another repository) is never removed, nor anything reached through it.
 func removeEmptyDirs(root string) {
-	for _, rel := range []string{
+	emptydir.Prune(root,
 		filepath.Join("docs", "metareview", "context"),
 		filepath.Join("docs", "metareview", "reviews"),
 		filepath.Join("docs", "metareview"),
-		filepath.Join("docs"),
-	} {
-		_ = os.Remove(filepath.Join(root, rel))
-	}
+		"docs",
+	)
 }
 
 func markdownList(values []string, empty string) string {
diff --git a/internal/taskdone/symlink_cleanup_test.go b/internal/taskdone/symlink_cleanup_test.go
new file mode 100644
index 0000000..ab8f0fc
--- /dev/null
+++ b/internal/taskdone/symlink_cleanup_test.go
@@ -0,0 +1,65 @@
+package taskdone
+
+import (
+	"os"
+	"path/filepath"
+	"strings"
+	"testing"
+	"time"
+)
+
+// The reported bug, end to end: a project keeps its review records in another repository by linking
+// docs/metareview there. A task-done run refused with "same target already escalated" cleaned up its empty
+// review directories with os.Remove, which unlinks a symlink whatever it points at — so the link vanished
+// (and docs with it), while the records it pointed at survived. The refusal must leave the link in place.
+func TestEscalationRefusalKeepsASymlinkedReviewDirectory(t *testing.T) {
+	root := smallTaskRepo(t)
+	// Beads makes the gate effect "gate", so the run's blocker escalates at its single allowed attempt.
+	if err := os.MkdirAll(filepath.Join(root, ".beads"), 0o755); err != nil {
+		t.Fatal(err)
+	}
+	if err := os.WriteFile(filepath.Join(root, ".beads", "issues.jsonl"), nil, 0o644); err != nil {
+		t.Fatal(err)
+	}
+	t.Setenv("METAREVIEW_ALLOW_MECHANICAL_PASS", "")
+	records := t.TempDir()
+	link := filepath.Join(root, "docs", "metareview")
+	if err := os.Symlink(records, link); err != nil {
+		t.Fatal(err)
+	}
+
+	at := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
+	first, err := Create(root, smallTarget, Options{Base: "main", Now: at, MaxAttempts: 1})
+	if err != nil {
+		t.Fatalf("first Create: %v", err)
+	}
+	if first.Verdict != "ESCALATED" {
+		t.Fatalf("the fixture needs an escalated first run, got %s", first.Verdict)
+	}
+
+	_, err = Create(root, smallTarget, Options{Base: "main", Now: at.Add(time.Hour)})
+	if err == nil || !strings.Contains(err.Error(), "same target already escalated") {
+		t.Fatalf("the second run must be refused as already escalated, got %v", err)
+	}
+	info, err := os.Lstat(link)
+	if err != nil || info.Mode()&os.ModeSymlink == 0 {
+		t.Fatalf("the refused run must leave the docs/metareview symlink in place: %v", err)
+	}
+	if _, err := os.Stat(filepath.Join(records, filepath.FromSlash(strings.TrimPrefix(first.ReviewRel, "docs/metareview/")))); err != nil {
+		t.Fatalf("the escalated run's review log must survive in the linked directory: %v", err)
+	}
+}
+
+// The cleanup on its own, for a real empty tree: today's behaviour is kept.
+func TestRemoveEmptyDirsKeepsRemovingRealEmptyDirectories(t *testing.T) {
+	root := t.TempDir()
+	for _, rel := range []string{"docs/metareview/context", "docs/metareview/reviews"} {
+		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755); err != nil {
+			t.Fatal(err)
+		}
+	}
+	removeEmptyDirs(root)
+	if _, err := os.Lstat(filepath.Join(root, "docs")); !os.IsNotExist(err) {
+		t.Fatalf("empty real review directories must be removed: %v", err)
+	}
+}



```

## Knowledge And Registries

Service inventory: none

No service inventory found.

Knowledge facts:

No Beads knowledge facts found.

## Evidence

Verification evidence (commands run at head 30afa0e, this worktree; later commits change only docs/metareview artifacts):
- gofmt -l . exited 0 with no output
- go vet ./... exited 0
- go test ./... -count=1 exited 0
- make cover exited 0 (coverage gate passed)
- git diff --check 28fb007..HEAD -- . ':(exclude)docs/metareview' exited 0 (generated review artifacts excluded: the context packs embed diff text with trailing whitespace)
- metareview fsm review-loop run mrv-20261207-202207087962000-fsm-review-loop-review-loop-0a2c955e reached DONE(reviewed): 10 lens reviewers (claude-opus-5, effort low), judge codex/gpt-6-astra effort high; 2 candidates, 1 rejected, 1 confirmed advisory (P3, internal/rollback/rollback_test.go:437, the test does not assert the link survives), 0 blockers
- golangci-lint not run locally (not installed); CI runs it
- shellcheck not run locally (not installed); no shell scripts changed

